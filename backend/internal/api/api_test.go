package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/facundogirardi/health-hub/internal/blob"
	"github.com/facundogirardi/health-hub/internal/store"
)

type client struct {
	t   *testing.T
	url string
	h   *http.Client
}

func newServer(t *testing.T) (*httptest.Server, *Server) {
	t.Helper()
	st, _ := store.NewMemory("")
	s := New(Config{Version: "test"}, st, blob.Local{Dir: t.TempDir()}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := s.Bootstrap(t.Context(), "admin", "Clave-inicial-1"); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	// El admin inicial arranca con clave temporal: hasta cambiarla no puede operar.
	c := login(t, ts.URL, "admin", "Clave-inicial-1")
	c.do("GET", "/api/persons", nil, 403)
	c.do("POST", "/api/auth/password", map[string]string{"current": "Clave-inicial-1", "new": "Raiz-segura-123"}, 200)
	return ts, s
}

func newClient(t *testing.T, url string) *client {
	jar := &clockJar{c: map[string]*http.Cookie{}}
	return &client{t: t, url: url, h: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, want int) map[string]any {
	c.t.Helper()
	var rd io.Reader
	ctype := "application/json"
	switch b := body.(type) {
	case nil:
	case *multipartBody:
		rd, ctype = b.buf, b.ctype
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(method, c.url+path, rd)
	req.Header.Set("Content-Type", ctype)
	req.Header.Set("X-Requested-With", "health-hub")
	resp, err := c.h.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		c.t.Fatalf("%s %s: status %d, quiero %d: %s", method, path, resp.StatusCode, want, raw)
	}
	var out map[string]any
	if len(raw) > 0 && raw[0] == '{' {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (c *client) list(path string) []any {
	c.t.Helper()
	resp, err := c.h.Get(c.url + path)
	if err != nil || resp.StatusCode != 200 {
		c.t.Fatalf("GET %s: %v %v", path, resp.Status, err)
	}
	defer resp.Body.Close()
	var out []any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out
}

type multipartBody struct {
	buf   *bytes.Buffer
	ctype string
}

func file(name string, data []byte, fields map[string]string) *multipartBody {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	fw, _ := w.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	w.Close()
	return &multipartBody{&b, w.FormDataContentType()}
}

func login(t *testing.T, url, user, pw string) *client {
	c := newClient(t, url)
	c.do("POST", "/api/auth/login", map[string]string{"username": user, "password": pw}, 200)
	return c
}

func TestFlujoCompleto(t *testing.T) {
	ts, s := newServer(t)
	admin := login(t, ts.URL, "admin", "Raiz-segura-123")

	// Alta de un usuario con contraseña temporal: debe cambiarla antes de usar la app.
	admin.do("POST", "/api/users", map[string]string{"username": "Facundo", "password": "Temporal-123", "display_name": "Facu"}, 201)
	admin.do("POST", "/api/users", map[string]string{"username": "facundo", "password": "Temporal-123"}, 409)
	admin.do("POST", "/api/users", map[string]string{"username": "otro", "password": "corta"}, 400)
	admin.do("POST", "/api/users", map[string]string{"username": "marta", "password": "Temporal-456"}, 201)

	fa := login(t, ts.URL, "facundo", "Temporal-123")
	fa.do("GET", "/api/persons", nil, 403)
	fa.do("POST", "/api/auth/password", map[string]string{"current": "Temporal-123", "new": "Nueva-clave-2026"}, 200)
	if fa.list("/api/persons") == nil {
		t.Fatal("después de cambiar la contraseña debería poder usar la app")
	}

	// Personas
	p := fa.do("POST", "/api/persons", map[string]any{"name": "Facundo", "relation": "yo", "birth_date": "1985-04-10", "blood_type": "a+", "height_cm": 178, "allergies": []string{"Penicilina", " "}}, 201)
	pid := p["id"].(string)
	if p["blood_type"] != "A+" || len(p["allergies"].([]any)) != 1 {
		t.Errorf("persona: %v", p)
	}
	fa.do("POST", "/api/persons", map[string]any{"name": "", "relation": "hijo"}, 400)
	hijo := fa.do("POST", "/api/persons", map[string]any{"name": "Benja", "relation": "hijo", "birth_date": "2018-02-01"}, 201)

	// Otro usuario no ve ni puede tocar la ficha (404, no 403: no revela que existe).
	ma := login(t, ts.URL, "marta", "Temporal-456")
	ma.do("POST", "/api/auth/password", map[string]string{"current": "Temporal-456", "new": "Rosales-clave-99"}, 200)
	ma.do("GET", "/api/persons/"+pid, nil, 404)
	ma.do("GET", "/api/persons/"+pid+"/documents", nil, 404)
	// tampoco por URL directa a cualquier otra parte de una ficha ajena
	for _, p := range []string{"/overview", "/records", "/metrics", "/metrics/export", "/members"} {
		ma.do("GET", "/api/persons/"+pid+p, nil, 404)
	}
	ma.do("POST", "/api/persons/"+pid+"/records", map[string]string{"date": "2026-01-01", "type": "consulta", "title": "x"}, 404)
	ma.do("POST", "/api/persons/"+pid+"/metrics", map[string]any{"date": "2026-01-01", "values": map[string]float64{"steps": 1}}, 404)
	if len(ma.list("/api/persons")) != 0 {
		t.Error("marta no debería ver personas")
	}
	// El admin tampoco ve las fichas ajenas.
	admin.do("GET", "/api/persons/"+pid, nil, 404)

	// Compartir el hijo con marta.
	fa.do("POST", "/api/persons/"+hijo["id"].(string)+"/members", map[string]string{"username": "marta"}, 200)
	if len(ma.list("/api/persons")) != 1 {
		t.Error("marta debería ver al hijo compartido")
	}
	ma.do("DELETE", "/api/persons/"+hijo["id"].(string), nil, 403)

	// Historia clínica
	rec := fa.do("POST", "/api/persons/"+pid+"/records", map[string]any{"date": "2026-10-20", "type": "consulta", "title": "Control anual", "professional": "Dra. Pérez", "tags": []string{"clínica"}}, 201)
	fa.do("POST", "/api/persons/"+pid+"/records", map[string]any{"date": "2026-13-01", "type": "consulta", "title": "x"}, 400)
	fa.do("POST", "/api/persons/"+pid+"/records", map[string]any{"date": "2026-10-01", "type": "magia", "title": "x"}, 400)

	// Documentos: PDF válido, adjunto al registro.
	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF")
	doc := fa.do("POST", "/api/persons/"+pid+"/documents", file("../../estudio<script>.pdf", pdf, map[string]string{"category": "laboratorio", "date": "2026-10-20", "record_id": rec["id"].(string)}), 201)
	if doc["filename"] != "estudio_script_.pdf" || doc["content_type"] != "application/pdf" {
		t.Errorf("documento: %v", doc)
	}
	fa.do("POST", "/api/persons/"+pid+"/documents", file("copia.pdf", pdf, nil), 409) // duplicado
	fa.do("POST", "/api/persons/"+pid+"/documents", file("virus.pdf", []byte("MZ\x90\x00 ejecutable"), nil), 415)
	fa.do("POST", "/api/persons/"+pid+"/documents", file("x.html", []byte("<html><script>alert(1)</script>"), nil), 415)

	recs := fa.list("/api/persons/" + pid + "/records")
	if ids := recs[0].(map[string]any)["document_ids"].([]any); len(ids) != 1 {
		t.Errorf("el registro debería tener el adjunto: %v", recs[0])
	}
	resp, _ := fa.h.Get(ts.URL + "/api/persons/" + pid + "/documents/" + doc["id"].(string) + "/file")
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !bytes.Equal(got, pdf) || resp.Header.Get("Content-Type") != "application/pdf" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Errorf("descarga: %d %v", len(got), resp.Header)
	}
	resp, _ = ma.h.Get(ts.URL + "/api/persons/" + pid + "/documents/" + doc["id"].(string) + "/file")
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Error("marta no debería poder descargar")
	}

	// Métricas: carga manual, importación de Takeout y exportación.
	fa.do("POST", "/api/persons/"+pid+"/metrics", map[string]any{"date": "2026-11-01", "values": map[string]float64{"bp_sys": 120, "bp_dia": 80}}, 200)
	fa.do("POST", "/api/persons/"+pid+"/metrics", map[string]any{"date": "2026-11-01", "values": map[string]float64{"bp_sys": 900}}, 400)
	// la altura más reciente actualiza la ficha; una medición vieja no la pisa
	fa.do("POST", "/api/persons/"+pid+"/metrics", map[string]any{"date": "2026-09-20", "values": map[string]float64{"height_cm": 121}}, 200)
	fa.do("POST", "/api/persons/"+pid+"/metrics", map[string]any{"date": "2026-06-01", "values": map[string]float64{"height_cm": 117}}, 200)
	if h := fa.do("GET", "/api/persons/"+pid, nil, 200)["height_cm"]; h != 121.0 {
		t.Errorf("altura de la ficha = %v, want 121", h)
	}
	csv := "Date,Step count,Average weight (kg)\n2026-11-01,8000,80\n2026-11-02,9000,79.5\n"
	imp := fa.do("POST", "/api/persons/"+pid+"/metrics/import", file("Daily activity metrics.csv", []byte(csv), nil), 200)
	if imp["days"].(float64) != 2 || imp["values"].(float64) != 4 {
		t.Errorf("import: %v", imp)
	}
	m := fa.do("GET", "/api/persons/"+pid+"/metrics?from=2026-10-01&to=2026-11-30", nil, 200)
	days := m["days"].([]any)
	if len(days) != 2 || len(days[0].(map[string]any)["values"].(map[string]any)) != 4 {
		t.Errorf("la importación debería combinarse con la carga manual: %v", days)
	}
	resp, _ = fa.h.Get(ts.URL + "/api/persons/" + pid + "/metrics/export?format=csv&from=2026-10-01&to=2026-11-30")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "2026-11-02,9000,,,79.5") || !strings.Contains(resp.Header.Get("Content-Disposition"), "metricas-facundo") {
		t.Errorf("export:\n%s", body)
	}

	ov := fa.do("GET", "/api/persons/"+pid+"/overview", nil, 200)
	if ov["record_count"].(float64) != 1 || ov["document_count"].(float64) != 1 || ov["age_years"] == nil {
		t.Errorf("overview: %v", ov)
	}

	// Admin: panel y métricas
	adm := admin.do("GET", "/api/admin/overview", nil, 200)
	if adm["users"].(float64) != 3 || adm["documents"].(float64) != 1 || len(adm["audit"].([]any)) == 0 {
		t.Errorf("admin: %v", adm)
	}
	fa.do("GET", "/api/admin/overview", nil, 403)
	resp, _ = admin.h.Get(ts.URL + "/metrics")
	prom, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(prom), `healthhub_events_total{event="login_ok"}`) {
		t.Errorf("prometheus:\n%s", prom)
	}
	resp, _ = http.Get(ts.URL + "/metrics")
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Error("/metrics sin sesión debería ser 401")
	}

	// Borrar la persona borra también sus archivos.
	fa.do("DELETE", "/api/persons/"+pid, nil, 204)
	fa.do("GET", "/api/persons/"+pid, nil, 404)
	if n, _, _ := s.store.DocumentStats(t.Context()); n != 0 {
		t.Error("los documentos deberían haberse borrado")
	}

	// Logout invalida la sesión.
	fa.do("POST", "/api/auth/logout", nil, 204)
	fa.do("GET", "/api/auth/me", nil, 401)
}

func TestSeguridad(t *testing.T) {
	ts, _ := newServer(t)
	// CSRF: sin la cabecera, una escritura se rechaza aunque haya sesión.
	c := login(t, ts.URL, "admin", "Raiz-segura-123")
	req, _ := http.NewRequest("POST", ts.URL+"/api/persons", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, _ := c.h.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Errorf("CSRF: %d", resp.StatusCode)
	}
	// Cookie HttpOnly + SameSite=Strict
	r2 := newClient(t, ts.URL)
	req, _ = http.NewRequest("POST", ts.URL+"/api/auth/login", strings.NewReader(`{"username":"admin","password":"Raiz-segura-123"}`))
	req.Header.Set("X-Requested-With", "health-hub")
	resp, _ = r2.h.Do(req)
	resp.Body.Close()
	sc := resp.Header.Get("Set-Cookie")
	if !strings.Contains(sc, "HttpOnly") || !strings.Contains(sc, "SameSite=Strict") {
		t.Errorf("cookie: %s", sc)
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" || resp.Header.Get("Content-Security-Policy") == "" {
		t.Error("faltan cabeceras de seguridad")
	}
	// Sin sesión: 401
	newClient(t, ts.URL).do("GET", "/api/persons", nil, 401)
	// Bloqueo por fuerza bruta: 5 fallos bloquean al usuario (aun con la clave correcta).
	b := newClient(t, ts.URL)
	for i := 0; i < 5; i++ {
		b.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "mala-clave-1"}, 401)
	}
	b.do("POST", "/api/auth/login", map[string]string{"username": "admin", "password": "Raiz-segura-123"}, 429)
	// Usuario inexistente: mismo mensaje que clave incorrecta.
	out := newClient(t, ts.URL).do("POST", "/api/auth/login", map[string]string{"username": "nadie", "password": "x"}, 401)
	if out["error"] != "usuario o contraseña incorrectos" {
		t.Errorf("%v", out)
	}
}

// clockJar guarda las cookies sin mirar su vencimiento: los tests simulan fechas (s.now) y una
// sesión creada "en el pasado" no tiene que perderse por el reloj real. Vence solo con MaxAge < 0.
type clockJar struct {
	mu sync.Mutex
	c  map[string]*http.Cookie
}

func (j *clockJar) SetCookies(_ *url.URL, cs []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, c := range cs {
		if c.MaxAge < 0 || c.Value == "" {
			delete(j.c, c.Name)
		} else {
			j.c[c.Name] = &http.Cookie{Name: c.Name, Value: c.Value}
		}
	}
}

func (j *clockJar) Cookies(_ *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]*http.Cookie, 0, len(j.c))
	for _, c := range j.c {
		out = append(out, c)
	}
	return out
}

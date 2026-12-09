package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// Sin sesión (o con una cookie inventada) ninguna ruta de la API devuelve datos,
// tampoco con variantes de URL que a veces saltean controles por prefijo.
func TestNoAPIAccessWithoutLogin(t *testing.T) {
	ts, _ := newServer(t)
	routes := []string{
		"GET /api/auth/me", "POST /api/auth/password", "GET /api/persons", "POST /api/persons",
		"GET /api/persons/X", "PUT /api/persons/X", "DELETE /api/persons/X", "GET /api/persons/X/overview",
		"GET /api/persons/X/members", "POST /api/persons/X/members", "DELETE /api/persons/X/members/Y",
		"GET /api/persons/X/records", "POST /api/persons/X/records", "PUT /api/persons/X/records/Y", "DELETE /api/persons/X/records/Y",
		"GET /api/prescriptions", "GET /api/persons/X/prescriptions", "POST /api/persons/X/prescriptions",
		"PUT /api/persons/X/prescriptions/Y", "DELETE /api/persons/X/prescriptions/Y",
		"GET /api/persons/X/documents", "POST /api/persons/X/documents", "PUT /api/persons/X/documents/Y",
		"GET /api/persons/X/documents/Y/file", "DELETE /api/persons/X/documents/Y",
		"GET /api/persons/X/metrics", "POST /api/persons/X/metrics", "DELETE /api/persons/X/metrics/2026-01-01/steps",
		"POST /api/persons/X/metrics/import", "GET /api/persons/X/metrics/export",
		"GET /api/users", "POST /api/users", "PATCH /api/users/Y", "DELETE /api/users/Y", "GET /api/admin/overview",
		"GET /api/ruta-que-no-existe",
	}
	cookies := []string{"", cookieName + "=" + strings.Repeat("A", 43), cookieName + "=admin"}
	for _, rt := range routes {
		method, path, _ := strings.Cut(rt, " ")
		for _, p := range []string{path, path + "/", strings.Replace(path, "/api/", "/api//", 1), "/x/.." + path} {
			for _, c := range cookies {
				req, _ := http.NewRequest(method, ts.URL+p, strings.NewReader("{}"))
				req.Header.Set("X-Requested-With", "health-hub")
				req.Header.Set("Content-Type", "application/json")
				if c != "" {
					req.Header.Set("Cookie", c)
				}
				// sin seguir redirecciones: una redirección a la ruta limpia vuelve a pasar por el control
				res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
				if err != nil {
					t.Fatal(err)
				}
				body, _ := io.ReadAll(res.Body)
				res.Body.Close()
				switch res.StatusCode {
				case 401, 301, 307, 308, 404, 405:
				default:
					t.Errorf("%s %s (cookie %q) = %d %s", method, p, c, res.StatusCode, body)
				}
			}
		}
	}
}

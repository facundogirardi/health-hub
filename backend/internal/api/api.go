// Package api expone la API REST y sirve el frontend.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/facundogirardi/health-hub/internal/auth"
	"github.com/facundogirardi/health-hub/internal/blob"
	"github.com/facundogirardi/health-hub/internal/model"
	"github.com/facundogirardi/health-hub/internal/obs"
	"github.com/facundogirardi/health-hub/internal/store"
)

// Config de la API.
type Config struct {
	StaticDir     string        // frontend compilado; vacío = no se sirve
	SecureCookies bool          // true detrás de HTTPS (Cloud Run)
	SessionTTL    time.Duration // duración de la sesión
	RememberTTL   time.Duration // duración con "recordarme en este dispositivo"
	MaxUploadMB   int64         // por documento
	MaxStorageMB  int64         // total de documentos (protege la capa gratuita)
	MetricsToken  string        // token para /metrics (además de la sesión de admin)
	Version       string
	Demo          bool          // modo demo libre: datos ficticios + botón de ingreso rápido
}

// Server es la aplicación HTTP.
type Server struct {
	cfg     Config
	store   store.Store
	blobs   blob.Store
	obs     *obs.Registry
	log     *slog.Logger
	ipLimit *auth.Limiter
	usLimit *auth.Limiter
	cache   *sessionCache
	now     func() time.Time
}

// New crea el servidor.
func New(cfg Config, st store.Store, bl blob.Store, log *slog.Logger) *Server {
	if cfg.SessionTTL == 0 {
		cfg.SessionTTL = 12 * time.Hour
	}
	if cfg.RememberTTL == 0 {
		cfg.RememberTTL = 30 * 24 * time.Hour
	}
	if cfg.MaxUploadMB == 0 {
		cfg.MaxUploadMB = 20
	}
	if cfg.MaxStorageMB == 0 {
		cfg.MaxStorageMB = 4500
	}
	return &Server{
		cfg: cfg, store: st, blobs: bl, obs: obs.New(), log: log,
		ipLimit: auth.NewLimiter(20, 15*time.Minute, 15*time.Minute),
		usLimit: auth.NewLimiter(5, 15*time.Minute, 15*time.Minute),
		cache:   &sessionCache{m: map[string]cachedSession{}},
		now:     time.Now,
	}
}

// Obs devuelve el registro de métricas (para tests).
func (s *Server) Obs() *obs.Registry { return s.obs }

// Handler arma todas las rutas.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	// Públicas
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok", "version": s.cfg.Version})
	})
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("GET /api/meta", s.meta)

	// Con sesión
	a := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.requireUser(h)) }
	ad := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.requireUser(s.requireAdmin(h))) }

	a("POST /api/auth/logout", s.logout)
	a("GET /api/auth/me", s.me)
	a("POST /api/auth/password", s.changePassword)

	a("GET /api/persons", s.listPersons)
	a("POST /api/persons", s.createPerson)
	a("GET /api/persons/{pid}", s.getPerson)
	a("PUT /api/persons/{pid}", s.updatePerson)
	a("DELETE /api/persons/{pid}", s.deletePerson)
	a("GET /api/persons/{pid}/overview", s.overview)
	a("GET /api/persons/{pid}/members", s.listMembers)
	a("POST /api/persons/{pid}/members", s.addMember)
	a("DELETE /api/persons/{pid}/members/{uid}", s.removeMember)

	a("GET /api/persons/{pid}/records", s.listRecords)
	a("POST /api/persons/{pid}/records", s.createRecord)
	a("PUT /api/persons/{pid}/records/{rid}", s.updateRecord)
	a("DELETE /api/persons/{pid}/records/{rid}", s.deleteRecord)

	a("GET /api/prescriptions", s.allPrescriptions)
	a("GET /api/persons/{pid}/prescriptions", s.listPrescriptions)
	a("POST /api/persons/{pid}/prescriptions", s.createPrescription)
	a("PUT /api/persons/{pid}/prescriptions/{xid}", s.updatePrescription)
	a("DELETE /api/persons/{pid}/prescriptions/{xid}", s.deletePrescription)
	a("POST /api/persons/{pid}/prescriptions/{xid}/pickups", s.addPickup)
	a("DELETE /api/persons/{pid}/prescriptions/{xid}/pickups/{kid}", s.deletePickup)
	a("DELETE /api/persons/{pid}/prescriptions/{xid}/pickups", s.clearPickups)
	a("POST /api/persons/{pid}/prescriptions/{xid}/intakes", s.addIntake)
	a("DELETE /api/persons/{pid}/prescriptions/{xid}/intakes/{iid}", s.deleteIntake)

	a("GET /api/persons/{pid}/documents", s.listDocuments)
	a("POST /api/persons/{pid}/documents", s.uploadDocument)
	a("PUT /api/persons/{pid}/documents/{did}", s.updateDocument)
	a("GET /api/persons/{pid}/documents/{did}/file", s.downloadDocument)
	a("DELETE /api/persons/{pid}/documents/{did}", s.deleteDocument)

	a("GET /api/persons/{pid}/metrics", s.listMetrics)
	a("POST /api/persons/{pid}/metrics", s.addMetrics)
	a("DELETE /api/persons/{pid}/metrics/{date}/{metric}", s.deleteMetric)
	a("POST /api/persons/{pid}/metrics/import", s.importMetrics)
	a("GET /api/persons/{pid}/metrics/export", s.exportMetrics)

	ad("GET /api/users", s.listUsers)
	ad("POST /api/users", s.createUser)
	ad("PATCH /api/users/{uid}", s.updateUser)
	ad("DELETE /api/users/{uid}", s.deleteUser)
	ad("GET /api/admin/overview", s.adminOverview)
	mux.HandleFunc("GET /metrics", s.prometheus)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { writeErr(w, 404, "ruta inexistente") })
	if s.cfg.StaticDir != "" {
		mux.Handle("/", spa(s.cfg.StaticDir))
	}
	return s.observe(securityHeaders(csrf(s.denyByDefault(mux))))
}

// publicAPI son las únicas rutas de /api que responden sin sesión.
var publicAPI = map[string]bool{"/api/health": true, "/api/meta": true, "/api/auth/login": true}

// denyByDefault es una segunda capa: aunque una ruta nueva se registre sin requireUser,
// nada de /api responde sin una sesión válida, salvo las rutas de publicAPI.
func (s *Server) denyByDefault(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && !publicAPI[r.URL.Path] {
			if _, ok := s.currentUser(r); !ok {
				writeErr(w, http.StatusUnauthorized, "sesión vencida o inexistente")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ---- middleware

type ctxKey int

const (
	userKey ctxKey = iota + 1
	infoKey
)

// reqInfo lo crea observe y lo completa requireUser, para loguear quién hizo el pedido.
type reqInfo struct{ userID string }

func userFrom(r *http.Request) model.User { u, _ := r.Context().Value(userKey).(model.User); return u }

const cookieName = "hh_session"

func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := s.currentUser(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "sesión vencida o inexistente")
			return
		}
		// Con contraseña temporal solo se puede cambiar la contraseña, ver la sesión o salir.
		if u.MustChange && !strings.HasPrefix(r.URL.Path, "/api/auth/") {
			writeErr(w, http.StatusForbidden, "tenés que cambiar la contraseña antes de continuar")
			return
		}
		if info, ok := r.Context().Value(infoKey).(*reqInfo); ok {
			info.userID = u.ID
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
	})
}

func (s *Server) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if userFrom(r).Role != model.RoleAdmin {
			writeErr(w, http.StatusForbidden, "solo para administradores")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// currentUser valida la cookie. Usa una caché corta para no leer la base en cada pedido.
func (s *Server) currentUser(r *http.Request) (model.User, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || len(c.Value) < 20 || len(c.Value) > 100 {
		return model.User{}, false
	}
	id := auth.TokenID(c.Value)
	if u, ok := s.cache.get(id, s.now()); ok {
		return u, true
	}
	sess, err := s.store.GetSession(r.Context(), id)
	if err != nil || s.now().After(sess.ExpiresAt) {
		return model.User{}, false
	}
	u, err := s.store.GetUser(r.Context(), sess.UserID)
	if err != nil || u.Disabled {
		return model.User{}, false
	}
	s.cache.put(id, u, minTime(sess.ExpiresAt, s.now().Add(30*time.Second)))
	return u, true
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

type cachedSession struct {
	u       model.User
	expires time.Time
}

type sessionCache struct {
	mu sync.Mutex
	m  map[string]cachedSession
}

func (c *sessionCache) get(id string, now time.Time) (model.User, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[id]
	if !ok || now.After(e.expires) {
		delete(c.m, id)
		return model.User{}, false
	}
	return e.u, true
}

func (c *sessionCache) put(id string, u model.User, exp time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) > 10000 {
		c.m = map[string]cachedSession{}
	}
	c.m[id] = cachedSession{u, exp}
}

// invalidateUser saca de la caché todas las sesiones de un usuario.
func (c *sessionCache) invalidateUser(userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.m {
		if e.u.ID == userID {
			delete(c.m, k)
		}
	}
}

// csrf: toda escritura a la API debe traer X-Requested-With. Un formulario de otro sitio
// no puede agregar cabeceras, y un fetch cross-origin con esa cabecera requiere CORS (no habilitado).
func csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-Requested-With") != "health-hub" {
				writeErr(w, http.StatusForbidden, "falta la cabecera X-Requested-With")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if !strings.HasSuffix(r.URL.Path, "/file") {
			h.Set("X-Frame-Options", "DENY")
			h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; frame-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(c int) { r.status = c; r.ResponseWriter.WriteHeader(c) }

func (s *Server) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &recorder{ResponseWriter: w, status: 200}
		info := &reqInfo{}
		r = r.WithContext(context.WithValue(r.Context(), infoKey, info))
		next.ServeHTTP(rec, r)
		pattern := r.Pattern
		if pattern == "" || pattern == "/" {
			pattern = r.Method + " (estáticos)"
		}
		d := time.Since(start)
		s.obs.Observe(pattern, rec.status, d)
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/health" {
			// Nunca se loguean cuerpos ni parámetros: pueden tener datos de salud.
			s.log.Info("req", "method", r.Method, "route", pattern, "status", rec.status, "ms", d.Milliseconds(), "user", info.userID)
		}
	})
}

// spa sirve archivos estáticos y devuelve index.html para las rutas del frontend.
func spa(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(dir, filepath.FromSlash(filepath.Clean("/"+r.URL.Path)))
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fs.ServeHTTP(w, r)
	})
}

// ---- helpers

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("error interno", "route", r.Pattern, "err", err)
	writeErr(w, 500, "error interno")
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeErr(w, 400, "JSON inválido: "+err.Error())
		return false
	}
	return true
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) audit(r *http.Request, action, target string) {
	u := userFrom(r)
	e := model.AuditEntry{Time: s.now().UTC(), UserID: u.ID, Username: u.Username, Action: action, Target: target, IP: clientIP(r)}
	if err := s.store.AddAudit(context.WithoutCancel(r.Context()), e); err != nil {
		s.log.Warn("auditoría", "err", err)
	}
}

// person carga la persona y verifica que el usuario tenga acceso. Si no, responde 404
// (no revela si la persona existe).
func (s *Server) person(w http.ResponseWriter, r *http.Request) (model.Person, bool) {
	p, err := s.store.GetPerson(r.Context(), r.PathValue("pid"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && !p.HasMember(userFrom(r).ID)) {
		writeErr(w, 404, "persona inexistente")
		return p, false
	}
	if err != nil {
		s.internal(w, r, err)
		return p, false
	}
	return p, true
}

func validDate(s string) bool {
	t, err := time.Parse("2006-01-02", s)
	return err == nil && t.Year() >= 1900 && t.Year() <= 2200
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func clipList(xs []string, maxItems, maxLen int) []string {
	out := []string{}
	for _, x := range xs {
		if x = clip(x, maxLen); x != "" && len(out) < maxItems {
			out = append(out, x)
		}
	}
	return out
}

package api

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/facundogirardi/health-hub/internal/fit"
	"github.com/facundogirardi/health-hub/internal/model"
	"github.com/facundogirardi/health-hub/internal/store"
)

const maxImportMB = 30 // Cloud Run acepta hasta 32 MiB por pedido HTTP/1

func (s *Server) dateRange(r *http.Request, defDays int) (string, string, error) {
	today := s.now().UTC()
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if to == "" {
		to = today.Format("2006-01-02")
	}
	if from == "" {
		from = today.AddDate(0, 0, -defDays).Format("2006-01-02")
	}
	if from == "all" {
		from = "1900-01-01"
	}
	if !validDate(from) || !validDate(to) || from > to {
		return "", "", errors.New("rango de fechas inválido")
	}
	return from, to, nil
}

func (s *Server) listMetrics(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	from, to, err := s.dateRange(r, 90)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	days, err := s.store.ListMetricDays(r.Context(), p.ID, from, to)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if days == nil {
		days = []model.MetricDay{}
	}
	stats := fit.Summarize(days, s.now().UTC())
	if stats == nil {
		stats = []fit.Stat{}
	}
	writeJSON(w, 200, map[string]any{"from": from, "to": to, "days": days, "stats": stats})
}

func (s *Server) addMetrics(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	var in struct {
		Date   string             `json:"date"`
		Values map[string]float64 `json:"values"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !validDate(in.Date) || in.Date > s.now().UTC().AddDate(0, 0, 1).Format("2006-01-02") {
		writeErr(w, 400, "fecha inválida")
		return
	}
	if len(in.Values) == 0 {
		writeErr(w, 400, "no hay valores")
		return
	}
	day := model.MetricDay{PersonID: p.ID, Date: in.Date, Values: map[string]float64{}, Sources: map[string]string{}}
	for k, v := range in.Values {
		t, ok := model.MetricTypeByKey(k)
		if !ok {
			writeErr(w, 400, "métrica desconocida: "+k)
			return
		}
		if v < t.Min || v > t.Max {
			writeErr(w, 400, fmt.Sprintf("%s fuera de rango (%g a %g %s)", t.Label, t.Min, t.Max, t.Unit))
			return
		}
		day.Values[k], day.Sources[k] = v, "manual"
	}
	if err := s.store.UpsertMetricDays(r.Context(), []model.MetricDay{day}); err != nil {
		s.internal(w, r, err)
		return
	}
	if h, ok := day.Values["height_cm"]; ok {
		if err := s.syncHeight(r, p, in.Date, h); err != nil {
			s.internal(w, r, err)
			return
		}
	}
	s.audit(r, "metricas.carga", p.ID+"/"+in.Date)
	writeJSON(w, 200, day)
}

func (s *Server) deleteMetric(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	date, metric := r.PathValue("date"), r.PathValue("metric")
	if _, ok := model.MetricTypeByKey(metric); !ok || !validDate(date) {
		writeErr(w, 400, "métrica o fecha inválida")
		return
	}
	err := s.store.DeleteMetric(r.Context(), p.ID, date, metric)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "no hay datos para ese día")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) importMetrics(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportMB<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("el archivo supera los %d MB: subí solo el CSV de métricas diarias de la carpeta Fit", maxImportMB))
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "falta el archivo (campo file)")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	res, err := fit.Import(p.ID, hdr.Filename, data)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if r.FormValue("dry_run") != "true" {
		for i := 0; i < len(res.Days); i += 400 {
			end := min(i+400, len(res.Days))
			if err := s.store.UpsertMetricDays(r.Context(), res.Days[i:end]); err != nil {
				s.internal(w, r, err)
				return
			}
		}
		s.obs.Event("metrics_imported_values", int64(res.Values))
		s.audit(r, "metricas.importacion", fmt.Sprintf("%s (%d días)", p.ID, res.DayCount))
	}
	writeJSON(w, 200, res)
}

func (s *Server) exportMetrics(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	from, to, err := s.dateRange(r, 365)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	days, err := s.store.ListMetricDays(r.Context(), p.ID, from, to)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	name := fmt.Sprintf("metricas-%s-%s_%s", slug(p.Name), from, to)
	s.audit(r, "metricas.exportacion", p.ID)
	switch r.URL.Query().Get("format") {
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.json"`)
		_ = fit.ExportJSON(w, p.Name, days)
	default:
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
		_, _ = w.Write([]byte("\xef\xbb\xbf")) // BOM: Excel lo abre con acentos
		_ = fit.ExportCSV(w, days)
	}
}

func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// ---- administración

func (s *Server) adminOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	docs, bytes, err := s.store.DocumentStats(ctx)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	audit, err := s.store.ListAudit(ctx, 100)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if audit == nil {
		audit = []model.AuditEntry{}
	}
	active := 0
	for _, u := range users {
		if !u.Disabled && s.now().Sub(u.LastLogin) < 30*24*time.Hour {
			active++
		}
	}
	writeJSON(w, 200, map[string]any{
		"app": s.obs.Summary(), "users": len(users), "active_users_30d": active,
		"documents": docs, "document_bytes": bytes, "storage_limit_bytes": s.cfg.MaxStorageMB << 20,
		"audit": audit, "version": s.cfg.Version,
	})
}

// prometheus: requiere sesión de administrador o Authorization: Bearer METRICS_TOKEN.
func (s *Server) prometheus(w http.ResponseWriter, r *http.Request) {
	allowed := false
	if tok := s.cfg.MetricsToken; tok != "" {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		allowed = subtle.ConstantTimeCompare([]byte(got), []byte(tok)) == 1
	}
	if !allowed {
		if u, ok := s.currentUser(r); ok && u.Role == model.RoleAdmin {
			allowed = true
		}
	}
	if !allowed {
		writeErr(w, 401, "no autorizado")
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	s.obs.WritePrometheus(w)
}

// syncHeight actualiza la altura de la ficha (que se usa para el IMC) cuando la
// medición cargada es la más reciente. Así la altura de los chicos sigue su crecimiento
// sin pisar el dato actual al cargar mediciones viejas.
func (s *Server) syncHeight(r *http.Request, p model.Person, date string, h float64) error {
	later, err := s.store.ListMetricDays(r.Context(), p.ID, date, "9999-12-31")
	if err != nil {
		return err
	}
	for _, d := range later {
		if _, ok := d.Values["height_cm"]; ok && d.Date > date {
			return nil
		}
	}
	if p.HeightCm == h {
		return nil
	}
	p.HeightCm = h
	return s.store.UpdatePerson(r.Context(), p)
}

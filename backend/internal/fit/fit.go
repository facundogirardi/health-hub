// Package fit importa y exporta métricas de salud.
//
// Formatos de importación:
//   - Google Takeout de Google Fit: el ZIP completo o el CSV "Daily activity metrics" /
//     "Métricas de actividad diarias" (encabezados en inglés o en español).
//   - CSV ancho: fecha + una columna por métrica (clave, nombre o encabezado de Fit).
//   - CSV largo: fecha,tipo,valor.
//
// La API REST de Google Fit fue discontinuada: Takeout es la forma estable y gratuita de
// sacar los datos (takeout.google.com → Fit).
package fit

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/facundogirardi/health-hub/internal/model"
)

// Límites de importación.
const (
	MaxZipFiles     = 5000
	MaxUncompressed = 200 << 20
	MaxDays         = 20000
)

// Result es el resultado de una importación.
type Result struct {
	Days     []model.MetricDay `json:"-"`
	Files    []string          `json:"files"`
	DayCount int               `json:"days"`
	Values   int               `json:"values"`
	ByMetric map[string]int    `json:"by_metric"`
	Skipped  int               `json:"skipped"`
	From     string            `json:"from"`
	To       string            `json:"to"`
	Warnings []string          `json:"warnings,omitempty"`
}

// Import detecta el formato por contenido (ZIP o CSV) y devuelve los días.
func Import(personID, filename string, data []byte) (*Result, error) {
	res := &Result{ByMetric: map[string]int{}}
	days := map[string]*model.MetricDay{}
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		if err := importZip(data, res, days); err != nil {
			return nil, err
		}
	} else {
		if err := importCSV(filename, data, "csv", res, days); err != nil {
			return nil, err
		}
		res.Files = append(res.Files, filename)
	}
	if len(days) == 0 {
		return nil, errors.New("no se encontraron métricas en el archivo: se espera el ZIP de Google Takeout (Fit), el CSV de métricas diarias o un CSV con columnas fecha y métricas")
	}
	for _, d := range days {
		d.PersonID = personID
		d.Key = model.MetricKey(personID, d.Date)
		res.Days = append(res.Days, *d)
		res.Values += len(d.Values)
	}
	sort.Slice(res.Days, func(i, j int) bool { return res.Days[i].Date < res.Days[j].Date })
	res.DayCount = len(res.Days)
	res.From, res.To = res.Days[0].Date, res.Days[len(res.Days)-1].Date
	return res, nil
}

func importZip(data []byte, res *Result, days map[string]*model.MetricDay) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("ZIP inválido: %w", err)
	}
	if len(zr.File) > MaxZipFiles {
		return fmt.Errorf("el ZIP tiene demasiados archivos (%d)", len(zr.File))
	}
	var total uint64
	for _, f := range zr.File {
		name := f.Name
		if !strings.EqualFold(path.Ext(name), ".csv") || !isFitAggregate(name) {
			continue
		}
		total += f.UncompressedSize64
		if total > MaxUncompressed {
			return errors.New("el contenido del ZIP es demasiado grande")
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(rc, MaxUncompressed))
		rc.Close()
		if err != nil {
			return err
		}
		if err := importCSV(name, b, "google-fit", res, days); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		res.Files = append(res.Files, name)
	}
	return nil
}

var minRE = regexp.MustCompile(`(^|\W)min(\W|$)|minim`)

var dateFile = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

// isFitAggregate se queda con el CSV agregado por día (los archivos por día se llaman AAAA-MM-DD.csv).
func isFitAggregate(name string) bool {
	n := normalize(name)
	if !strings.Contains(n, "fit") {
		return false
	}
	return !dateFile.MatchString(path.Base(name))
}

// column describe cómo leer una columna.
type column struct {
	metric string
	scale  float64
}

// matchHeader reconoce encabezados de Google Fit (inglés y español), claves y nombres.
func matchHeader(h string) (column, bool) {
	n := normalize(h)
	for _, t := range model.MetricTypes {
		if n == t.Key || n == normalize(t.Label) {
			return column{t.Key, 1}, true
		}
	}
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(n, s) {
				return true
			}
		}
		return false
	}
	isMin := minRE.MatchString(n)
	switch {
	case has("heart rate", "frecuencia cardiaca", "ritmo cardiaco"):
		switch {
		case has("average", "media", "medio", "promedio", "avg"):
			return column{"hr_avg", 1}, true
		case has("max"):
			return column{"hr_max", 1}, true
		case isMin:
			return column{"hr_min", 1}, true
		}
	case has("step", "pasos"):
		return column{"steps", 1}, true
	case has("distance", "distancia"):
		return column{"distance_km", 0.001}, true // Fit exporta metros
	case has("calorie", "calorias"):
		return column{"calories", 1}, true
	case has("move minutes", "minutos de movimiento", "minutos activos", "active minutes"):
		return column{"active_minutes", 1}, true
	case has("heart points", "puntos cardio"):
		return column{"heart_points", 1}, true
	case has("weight", "peso"):
		if has("average", "media", "medio", "promedio") || !has("max", "min") {
			return column{"weight_kg", 1}, true
		}
	case has("sleep", "sueno"):
		switch {
		case has("(ms)"):
			return column{"sleep_hours", 1.0 / 3600000}, true
		case has("(min)", "minutes", "minutos"):
			return column{"sleep_hours", 1.0 / 60}, true
		default:
			return column{"sleep_hours", 1}, true
		}
	case has("systolic", "sistolica"):
		return column{"bp_sys", 1}, true
	case has("diastolic", "diastolica"):
		return column{"bp_dia", 1}, true
	case has("glucose", "glucosa", "glucemia"):
		return column{"glucose_mg_dl", 1}, true
	case has("spo2", "oxygen", "oxigeno"):
		return column{"spo2", 1}, true
	case has("temperature", "temperatura"):
		return column{"temperature_c", 1}, true
	}
	return column{}, false
}

func importCSV(name string, data []byte, source string, res *Result, days map[string]*model.MetricDay) error {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // BOM
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.Comma = sniffComma(data)
	header, err := r.Read()
	if err != nil {
		return fmt.Errorf("CSV inválido: %w", err)
	}
	dateCol, typeCol, valueCol := -1, -1, -1
	cols := map[int]column{}
	for i, h := range header {
		n := normalize(h)
		switch n {
		case "date", "fecha", "dia", "day":
			dateCol = i
			continue
		case "tipo", "type", "metrica", "metric":
			typeCol = i
			continue
		case "valor", "value":
			valueCol = i
			continue
		}
		if c, ok := matchHeader(h); ok {
			if _, dup := firstFor(cols, c.metric); !dup {
				cols[i] = c
			}
		}
	}
	if dateCol < 0 {
		return errors.New("falta la columna de fecha (Date / Fecha)")
	}
	long := typeCol >= 0 && valueCol >= 0
	if !long && len(cols) == 0 {
		return errors.New("no se reconoció ninguna columna de métricas")
	}
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("CSV inválido: %w", err)
		}
		if dateCol >= len(row) {
			continue
		}
		date, ok := parseDate(row[dateCol])
		if !ok {
			res.Skipped++
			continue
		}
		add := func(metric, raw string, scale float64) {
			if strings.TrimSpace(raw) == "" {
				return
			}
			v, ok := parseNumber(raw)
			if !ok {
				res.Skipped++
				return
			}
			v = round(v*scale, 3)
			t, known := model.MetricTypeByKey(metric)
			if !known || v < t.Min || v > t.Max {
				res.Skipped++
				return
			}
			d := days[date]
			if d == nil {
				if len(days) >= MaxDays {
					res.Skipped++
					return
				}
				d = &model.MetricDay{Date: date, Values: map[string]float64{}, Sources: map[string]string{}}
				days[date] = d
			}
			d.Values[metric] = v
			d.Sources[metric] = source
			res.ByMetric[metric]++
		}
		if long {
			if typeCol < len(row) && valueCol < len(row) {
				if c, ok := matchHeader(row[typeCol]); ok {
					add(c.metric, row[valueCol], c.scale)
				} else {
					res.Skipped++
				}
			}
			continue
		}
		for i, c := range cols {
			if i < len(row) {
				add(c.metric, row[i], c.scale)
			}
		}
	}
	return nil
}

func firstFor(cols map[int]column, metric string) (int, bool) {
	for i, c := range cols {
		if c.metric == metric {
			return i, true
		}
	}
	return 0, false
}

func sniffComma(data []byte) rune {
	line, _, _ := bytes.Cut(data, []byte("\n"))
	if bytes.Count(line, []byte(";")) > bytes.Count(line, []byte(",")) {
		return ';'
	}
	return ','
}

var dateLayouts = []string{"2006-01-02", "02/01/2006", "2/1/2006", "2006/01/02", "2006-01-02T15:04:05Z07:00", "2006-01-02 15:04:05"}

func parseDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			if t.Year() < 1900 || t.After(time.Now().AddDate(0, 0, 2)) {
				return "", false
			}
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

func parseNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, ",") && !strings.Contains(s, ".") {
		s = strings.ReplaceAll(s, ",", ".")
	} else {
		s = strings.ReplaceAll(s, ",", "")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func round(v float64, dec int) float64 {
	p := math.Pow(10, float64(dec))
	return math.Round(v*p) / p
}

// normalize pasa a minúsculas y quita acentos.
func normalize(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(strings.TrimSpace(out))
}

// ---- exportación

// ExportCSV escribe una fila por día y una columna por métrica presente.
func ExportCSV(w io.Writer, days []model.MetricDay) error {
	present := map[string]bool{}
	for _, d := range days {
		for k := range d.Values {
			present[k] = true
		}
	}
	var keys []string
	header := []string{"fecha"}
	for _, t := range model.MetricTypes {
		if present[t.Key] {
			keys = append(keys, t.Key)
			header = append(header, fmt.Sprintf("%s (%s)", t.Key, t.Unit))
		}
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, d := range days {
		row := []string{d.Date}
		for _, k := range keys {
			if v, ok := d.Values[k]; ok {
				row = append(row, strconv.FormatFloat(v, 'f', -1, 64))
			} else {
				row = append(row, "")
			}
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ExportJSON escribe los días con el catálogo de métricas.
func ExportJSON(w io.Writer, person string, days []model.MetricDay) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"persona": person, "exportado": time.Now().UTC().Format(time.RFC3339), "metricas": model.MetricTypes, "dias": days,
	})
}

// ---- resumen

// Stat resume una métrica.
type Stat struct {
	Metric     string  `json:"metric"`
	Last       float64 `json:"last"`
	LastDate   string  `json:"last_date"`
	Avg7       float64 `json:"avg_7d"`
	Avg30      float64 `json:"avg_30d"`
	AvgPrev30  float64 `json:"avg_prev_30d"`
	Trend      float64 `json:"trend_pct"` // variación % de los últimos 30 días vs. los 30 anteriores
	Count      int     `json:"count"`
	Min        float64 `json:"min"`
	Max        float64 `json:"max"`
	DaysWith30 int     `json:"days_30d"`
}

// Summarize calcula estadísticas por métrica tomando como referencia la fecha today.
func Summarize(days []model.MetricDay, today time.Time) []Stat {
	type acc struct {
		s                    Stat
		sum7, sum30, sumPrev float64
		n7, n30, nPrev       int
	}
	by := map[string]*acc{}
	d7 := today.AddDate(0, 0, -7).Format("2006-01-02")
	d30 := today.AddDate(0, 0, -30).Format("2006-01-02")
	d60 := today.AddDate(0, 0, -60).Format("2006-01-02")
	for _, d := range days {
		for k, v := range d.Values {
			a := by[k]
			if a == nil {
				a = &acc{s: Stat{Metric: k, Min: v, Max: v}}
				by[k] = a
			}
			a.s.Count++
			a.s.Min, a.s.Max = math.Min(a.s.Min, v), math.Max(a.s.Max, v)
			if d.Date >= a.s.LastDate {
				a.s.Last, a.s.LastDate = v, d.Date
			}
			switch {
			case d.Date > d7:
				a.sum7 += v
				a.n7++
				a.sum30 += v
				a.n30++
			case d.Date > d30:
				a.sum30 += v
				a.n30++
			case d.Date > d60:
				a.sumPrev += v
				a.nPrev++
			}
		}
	}
	var out []Stat
	for _, t := range model.MetricTypes {
		a := by[t.Key]
		if a == nil {
			continue
		}
		if a.n7 > 0 {
			a.s.Avg7 = round(a.sum7/float64(a.n7), 2)
		}
		if a.n30 > 0 {
			a.s.Avg30 = round(a.sum30/float64(a.n30), 2)
		}
		if a.nPrev > 0 {
			a.s.AvgPrev30 = round(a.sumPrev/float64(a.nPrev), 2)
			if a.s.AvgPrev30 != 0 && a.n30 > 0 {
				a.s.Trend = round((a.s.Avg30-a.s.AvgPrev30)*100/a.s.AvgPrev30, 1)
			}
		}
		a.s.DaysWith30 = a.n30
		out = append(out, a.s)
	}
	return out
}

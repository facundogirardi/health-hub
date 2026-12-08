package fit

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/facundogirardi/health-hub/internal/model"
)

const takeoutEN = `Date,Move Minutes count,Calories (kcal),Distance (m),Heart Points,Heart Minutes,Average heart rate (bpm),Max heart rate (bpm),Min heart rate (bpm),Average speed (m/s),Step count,Average weight (kg),Max weight (kg),Min weight (kg)
2026-11-01,45,2100.5,5230.2,20,18,72.3,140,55,1.2,8452,80.5,81,80
2026-11-02,,1900,,,,,,,,3021,,,
`

const takeoutES = "\xef\xbb\xbf" + "Fecha;Recuento de minutos de movimiento;Calorías (kcal);Distancia (m);Puntos cardio;Frecuencia cardíaca media (ppm);Frecuencia cardíaca máxima (ppm);Frecuencia cardíaca mínima (ppm);Recuento de pasos;Peso medio (kg)\n2026-11-03;30;1800,5;4000;10;70;130;50;6000;79,8\n"

func TestImportTakeoutIngles(t *testing.T) {
	res, err := Import("p1", "Daily activity metrics.csv", []byte(takeoutEN))
	if err != nil {
		t.Fatal(err)
	}
	if res.DayCount != 2 || res.From != "2026-11-01" || res.To != "2026-11-02" {
		t.Fatalf("%+v", res)
	}
	d := res.Days[0]
	want := map[string]float64{"steps": 8452, "calories": 2100.5, "distance_km": 5.23, "active_minutes": 45, "heart_points": 20, "hr_avg": 72.3, "hr_max": 140, "hr_min": 55, "weight_kg": 80.5}
	for k, v := range want {
		if d.Values[k] != v {
			t.Errorf("%s = %v, quiero %v", k, d.Values[k], v)
		}
	}
	if len(d.Values) != len(want) {
		t.Errorf("valores de más: %v", d.Values)
	}
	if d.Key != model.MetricKey("p1", "2026-11-01") || d.Sources["steps"] != "csv" {
		t.Errorf("clave/origen: %+v", d)
	}
	if len(res.Days[1].Values) != 2 {
		t.Errorf("celdas vacías no deberían cargarse: %v", res.Days[1].Values)
	}
}

func TestImportTakeoutEspanolConPuntoYComa(t *testing.T) {
	res, err := Import("p1", "Métricas de actividad diarias.csv", []byte(takeoutES))
	if err != nil {
		t.Fatal(err)
	}
	v := res.Days[0].Values
	if v["calories"] != 1800.5 || v["weight_kg"] != 79.8 || v["hr_min"] != 50 || v["hr_max"] != 130 || v["steps"] != 6000 || v["distance_km"] != 4 {
		t.Errorf("%v", v)
	}
}

func TestImportZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) {
		w, _ := zw.Create(name)
		w.Write([]byte(content))
	}
	add("Takeout/Fit/Daily activity metrics/Daily activity metrics.csv", takeoutEN)
	add("Takeout/Fit/Daily activity metrics/2026-11-01.csv", "Start time,End time,Step count\n00:00,00:15,100\n")
	add("Takeout/Calendar/x.csv", "Date,Step count\n2020-01-01,99999\n")
	zw.Close()
	res, err := Import("p1", "takeout.zip", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if res.DayCount != 2 || len(res.Files) != 1 || res.Days[0].Sources["steps"] != "google-fit" {
		t.Fatalf("%+v", res)
	}
}

func TestImportLargoYRangos(t *testing.T) {
	csv := "fecha,tipo,valor\n01/11/2026,peso,81.2\n2026-11-02,steps,500\n2026-11-02,hr_avg,999\n2026-11-03,desconocida,1\nnofecha,steps,1\n"
	res, err := Import("p", "x.csv", []byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if res.DayCount != 2 || res.Days[0].Values["weight_kg"] != 81.2 || res.Skipped != 3 {
		t.Fatalf("%+v %v", res, res.Days)
	}
}

func TestImportErrores(t *testing.T) {
	for name, data := range map[string]string{"sin fecha": "a,b\n1,2\n", "sin métricas": "fecha,nada\n2026-01-01,1\n", "vacío": ""} {
		if _, err := Import("p", "x.csv", []byte(data)); err == nil {
			t.Errorf("%s: debería fallar", name)
		}
	}
}

func TestExportYResumen(t *testing.T) {
	res, _ := Import("p1", "x.csv", []byte(takeoutEN))
	var b strings.Builder
	if err := ExportCSV(&b, res.Days); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "fecha,steps (pasos)") || !strings.HasPrefix(lines[1], "2026-11-01,8452,") {
		t.Errorf("csv:\n%s", b.String())
	}
	stats := Summarize(res.Days, time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC))
	if stats[0].Metric != "steps" || stats[0].Last != 3021 || stats[0].Avg7 != 5736.5 || stats[0].Count != 2 {
		t.Errorf("%+v", stats[0])
	}
}

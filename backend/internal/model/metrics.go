package model

// MetricType describe un tipo de métrica de salud.
type MetricType struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Unit  string  `json:"unit"`
	Group string  `json:"group"`
	Agg   string  `json:"agg"` // sum o avg: cómo se agrega en semanas/meses
	Min   float64 `json:"min"` // rango válido para cargas manuales
	Max   float64 `json:"max"`
}

// MetricTypes es el catálogo de métricas soportadas.
var MetricTypes = []MetricType{
	{"steps", "Pasos", "pasos", "actividad", "sum", 0, 200000},
	{"distance_km", "Distancia", "km", "actividad", "sum", 0, 300},
	{"calories", "Calorías", "kcal", "actividad", "sum", 0, 20000},
	{"active_minutes", "Minutos activos", "min", "actividad", "sum", 0, 1440},
	{"heart_points", "Puntos cardio", "pts", "actividad", "sum", 0, 1000},
	{"hr_avg", "Frecuencia cardíaca media", "lpm", "corazón", "avg", 20, 250},
	{"hr_min", "Frecuencia cardíaca mínima", "lpm", "corazón", "avg", 20, 250},
	{"hr_max", "Frecuencia cardíaca máxima", "lpm", "corazón", "avg", 20, 250},
	{"bp_sys", "Presión sistólica", "mmHg", "corazón", "avg", 50, 260},
	{"bp_dia", "Presión diastólica", "mmHg", "corazón", "avg", 30, 160},
	{"weight_kg", "Peso", "kg", "cuerpo", "avg", 1, 400},
	{"height_cm", "Altura", "cm", "cuerpo", "avg", 30, 250},
	{"sleep_hours", "Sueño", "h", "descanso", "avg", 0, 24},
	{"glucose_mg_dl", "Glucemia", "mg/dL", "laboratorio", "avg", 20, 600},
	{"spo2", "Saturación de oxígeno", "%", "corazón", "avg", 50, 100},
	{"temperature_c", "Temperatura", "°C", "cuerpo", "avg", 30, 45},
}

// MetricTypeByKey busca un tipo.
func MetricTypeByKey(k string) (MetricType, bool) {
	for _, t := range MetricTypes {
		if t.Key == k {
			return t, true
		}
	}
	return MetricType{}, false
}

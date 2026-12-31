package api

import (
	"errors"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/facundogirardi/health-hub/internal/model"
	"github.com/facundogirardi/health-hub/internal/store"
)

// La app es para Argentina: "hoy" para la vigencia de una receta es el día en UTC-3
// (sin depender de los datos de zonas horarias del contenedor).
var argentina = time.FixedZone("ART", -3*60*60)

var alarmRE = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

type prescriptionInput struct {
	Medication    string   `json:"medication"`
	Drug          string   `json:"drug"`
	Presentation  string   `json:"presentation"`
	Dose          string   `json:"dose"`
	Instructions  string   `json:"instructions"`
	Quantity      string   `json:"quantity"`
	Professional  string   `json:"professional"`
	ValidFrom     string   `json:"valid_from"`
	ValidTo       string   `json:"valid_to"`
	TreatmentFrom *string  `json:"treatment_from"`
	TreatmentTo   *string  `json:"treatment_to"`
	Chronic       bool     `json:"chronic"`
	Alarms        []string `json:"alarms"`
	// Horarios con su cantidad y alarma. Puntero: las apps viejas no lo mandan (usan alarms y
	// pills_per_day repartidas en partes iguales).
	Schedule    *[]model.ScheduleSlot `json:"schedule"`
	Weekdays    []int                 `json:"weekdays"`
	RemindDays  int                   `json:"remind_days"`
	RemindRef   string                `json:"remind_ref"`
	Notes       string                `json:"notes"`
	DocumentIDs []string              `json:"document_ids"`
	// Punteros: las versiones viejas de la app no los mandan y no tienen que borrar el stock.
	PillsStock     *float64 `json:"pills_stock"`
	PillsPerDay    *float64 `json:"pills_per_day"`
	StockAlertDays *int     `json:"stock_alert_days"`
	StockCounted   bool     `json:"stock_counted"` // "las acabo de contar": reinicia el conteo aunque la cantidad sea la misma
	// Punteros: si no vienen (apps viejas) se mantiene lo que había.
	Kind      *string `json:"kind"`
	Suspended *bool   `json:"suspended"`
}

func (s *Server) applyPrescription(r *http.Request, in prescriptionInput, x *model.Prescription) error {
	x.Medication, x.Drug = clip(in.Medication, 120), clip(in.Drug, 120)
	if x.Medication == "" && x.Drug == "" {
		return errors.New("cargá el medicamento o la droga")
	}
	kind := x.Kind
	if in.Kind != nil {
		kind = *in.Kind
	}
	switch kind {
	case "", model.KindRx:
		kind = model.KindRx
	case model.KindOTC:
	default:
		return errors.New("tipo inválido: receta o venta_libre")
	}
	x.Kind = kind
	if in.Suspended != nil {
		x.Suspended = *in.Suspended
	}
	if kind == model.KindOTC {
		// Venta libre: sin vigencia obligatoria ni aviso para pedir receta.
		if (in.ValidFrom != "" && !validDate(in.ValidFrom)) || (in.ValidTo != "" && !validDate(in.ValidTo)) {
			return errors.New("fechas inválidas")
		}
		if in.ValidFrom != "" && in.ValidTo != "" && in.ValidTo < in.ValidFrom {
			return errors.New("la fecha «hasta» no puede ser anterior a «desde»")
		}
		in.RemindDays, in.RemindRef, in.Chronic = 0, "hasta", false
	} else {
		if !validDate(in.ValidFrom) || !validDate(in.ValidTo) {
			return errors.New("fechas de vigencia inválidas")
		}
		if in.ValidTo < in.ValidFrom {
			return errors.New("la vigencia «hasta» no puede ser anterior a «desde»")
		}
	}
	if in.RemindDays < 0 || in.RemindDays > 120 {
		return errors.New("el aviso tiene que ser entre 0 y 120 días antes")
	}
	switch in.RemindRef {
	case "":
		in.RemindRef = "hasta"
	case "hasta", "desde":
	default:
		return errors.New("el aviso se calcula desde «desde» o «hasta»")
	}
	alarms := []string{}
	for _, a := range in.Alarms {
		if !alarmRE.MatchString(a) {
			return errors.New("horario de alarma inválido (HH:MM): " + clip(a, 10))
		}
		if !slices.Contains(alarms, a) {
			alarms = append(alarms, a)
		}
	}
	if len(alarms) > 12 {
		return errors.New("máximo 12 alarmas por día")
	}
	slices.Sort(alarms)
	schedule, err := parseSchedule(in.Schedule)
	if err != nil {
		return err
	}
	days := []int{}
	for _, d := range in.Weekdays {
		if d < 1 || d > 7 {
			return errors.New("día de la semana inválido (1 = lunes … 7 = domingo)")
		}
		if !slices.Contains(days, d) {
			days = append(days, d)
		}
	}
	slices.Sort(days)
	if len(days) == 7 {
		days = []int{}
	}
	x.Presentation, x.Dose, x.Quantity = clip(in.Presentation, 120), clip(in.Dose, 120), clip(in.Quantity, 60)
	x.Instructions, x.Professional, x.Notes = clip(in.Instructions, 1000), clip(in.Professional, 120), clip(in.Notes, 4000)
	x.ValidFrom, x.ValidTo, x.Chronic = in.ValidFrom, in.ValidTo, in.Chronic
	if in.TreatmentFrom != nil {
		tf := strings.TrimSpace(*in.TreatmentFrom)
		if tf != "" && !validDate(tf) {
			return errors.New("fecha de inicio del tratamiento inválida")
		}
		x.TreatmentFrom = tf
	}
	if in.TreatmentTo != nil {
		tt := strings.TrimSpace(*in.TreatmentTo)
		if tt != "" && !validDate(tt) {
			return errors.New("fecha de fin del tratamiento inválida")
		}
		x.TreatmentTo = tt
	}
	if x.TreatmentFrom != "" && x.TreatmentTo != "" && x.TreatmentTo < x.TreatmentFrom {
		return errors.New("la fecha de fin del tratamiento no puede ser anterior al inicio")
	}
	x.Weekdays, x.RemindDays, x.RemindRef = days, in.RemindDays, in.RemindRef
	if in.PillsStock != nil {
		if *in.PillsStock < 0 || *in.PillsStock > 100000 {
			return errors.New("la cantidad de pastillas tiene que ser entre 0 y 100000")
		}
		// Cambiar la cantidad es "las conté hoy": desde hoy se descuentan las tomas.
		if in.StockCounted || *in.PillsStock != x.PillsStock || x.StockDate == "" {
			x.PillsStock, x.StockDate, x.StockAt = *in.PillsStock, s.now().In(argentina).Format("2006-01-02"), s.now().UTC()
		}
	}
	if in.PillsPerDay != nil {
		if *in.PillsPerDay < 0 || *in.PillsPerDay > 100 {
			return errors.New("las pastillas por día tienen que ser entre 0 y 100")
		}
		x.PillsPerDay = *in.PillsPerDay
	}
	switch {
	case schedule != nil:
		// Con horarios, las alarmas y las pastillas por día salen de ellos.
		x.Schedule, x.Alarms = schedule, []string{}
		if len(schedule) > 0 {
			x.PillsPerDay = 0
		}
		for _, sl := range schedule {
			if sl.Alarm {
				x.Alarms = append(x.Alarms, sl.Time)
			}
			x.PillsPerDay += sl.Pills
		}
		x.PillsPerDay = math.Round(x.PillsPerDay*100) / 100
	case !slices.Equal(alarms, alarmTimes(x.Schedule)) || math.Abs(x.PillsPerDay-sumPills(x.Schedule)) > 1e-6:
		// App vieja que cambió las alarmas o las pastillas por día: se reparten en partes iguales.
		x.Schedule, x.Alarms = nil, alarms
	default:
		x.Alarms = alarms
	}
	if in.StockAlertDays != nil {
		if *in.StockAlertDays < 0 || *in.StockAlertDays > 120 {
			return errors.New("el aviso de stock tiene que ser entre 0 y 120 días antes")
		}
		x.StockAlertDays = *in.StockAlertDays
	}
	x.DocumentIDs = []string{}
	for _, id := range in.DocumentIDs {
		d, err := s.store.GetDocument(r.Context(), id)
		if err != nil || d.PersonID != x.PersonID {
			return errors.New("documento adjunto inexistente")
		}
		if !slices.Contains(x.DocumentIDs, id) && len(x.DocumentIDs) < 10 {
			x.DocumentIDs = append(x.DocumentIDs, id)
		}
	}
	return nil
}

// decorate calcula el estado de la receta y la fecha del aviso para pedir otra.
func (s *Server) decorate(x *model.Prescription) {
	today := s.now().In(argentina).Format("2006-01-02")
	if x.Kind == "" {
		x.Kind = model.KindRx
	}
	switch {
	case x.Suspended:
		x.Status = "suspendida"
	case x.ValidFrom != "" && today < x.ValidFrom:
		x.Status = "futura"
	case x.ValidTo != "" && today > x.ValidTo:
		x.Status = "vencida"
	default:
		x.Status = "vigente"
	}
	x.RemindOn, x.RemindDue = "", false
	if x.RemindDays > 0 && x.Kind == model.KindRx && !x.Suspended {
		ref := x.ValidTo
		if x.RemindRef == "desde" {
			ref = x.ValidFrom
		}
		if t, err := time.Parse("2006-01-02", ref); err == nil {
			x.RemindOn = t.AddDate(0, 0, -x.RemindDays).Format("2006-01-02")
			x.RemindDue = today >= x.RemindOn && today <= x.ValidTo
		}
	}
	if len(x.Schedule) == 0 {
		x.Schedule = legacySchedule(x)
	}
	stock(x, s.now().In(argentina))
	doses(x, s.now().In(argentina))
	if x.Intakes == nil {
		x.Intakes = []model.Intake{}
	}
	if x.Alarms == nil {
		x.Alarms = []string{}
	}
	if x.Weekdays == nil {
		x.Weekdays = []int{}
	}
	if x.DocumentIDs == nil {
		x.DocumentIDs = []string{}
	}
	if x.Pickups == nil {
		x.Pickups = []model.Pickup{}
	}
	// El historial, del más reciente al más viejo.
	slices.SortStableFunc(x.Pickups, func(a, b model.Pickup) int {
		if a.Date != b.Date {
			return strings.Compare(b.Date, a.Date)
		}
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	x.PickedUp, x.LastPickup = len(x.Pickups) > 0, ""
	if x.PickedUp {
		x.LastPickup = x.Pickups[0].Date
	}
	x.TreatmentDays = 0
	if x.TreatmentFrom != "" && x.TreatmentTo != "" {
		if tf, err1 := time.Parse("2006-01-02", x.TreatmentFrom); err1 == nil {
			if tt, err2 := time.Parse("2006-01-02", x.TreatmentTo); err2 == nil && !tt.Before(tf) {
				x.TreatmentDays = int(tt.Sub(tf).Hours()/24) + 1
			}
		}
	}
}

func medMatchKeys(x model.Prescription) []string {
	var keys []string
	if m := strings.ToLower(strings.TrimSpace(x.Medication)); m != "" {
		keys = append(keys, m)
	}
	if d := strings.ToLower(strings.TrimSpace(x.Drug)); d != "" && (len(keys) == 0 || d != keys[0]) {
		keys = append(keys, d)
	}
	return keys
}

func sameMedication(a, b model.Prescription) bool {
	ka, kb := medMatchKeys(a), medMatchKeys(b)
	for _, x := range ka {
		for _, y := range kb {
			if x == y {
				return true
			}
		}
	}
	return false
}

// markRenewalStatus marca si cada receta crónica tiene una receta posterior cargada.
func markRenewalStatus(xs []model.Prescription) {
	for i := range xs {
		x := &xs[i]
		x.HasNextRx = false
		x.NeedsRenewal = false
		if x.Kind != model.KindRx || !x.Chronic || x.Suspended || x.ValidTo == "" {
			continue
		}
		for j := range xs {
			if i == j {
				continue
			}
			y := &xs[j]
			if y.Kind != model.KindRx || y.Suspended || y.ValidTo == "" {
				continue
			}
			if y.ValidTo > x.ValidTo && sameMedication(*x, *y) {
				x.HasNextRx = true
				break
			}
		}
		x.NeedsRenewal = !x.HasNextRx
	}
}

func (s *Server) decorateWithSiblings(r *http.Request, x *model.Prescription) {
	s.decorate(x)
	if x.Kind != model.KindRx || !x.Chronic || x.Suspended || x.ValidTo == "" {
		return
	}
	xs, err := s.store.ListPrescriptions(r.Context(), x.PersonID)
	if err != nil {
		return
	}
	x.HasNextRx = false
	for _, y := range xs {
		if y.ID == x.ID || y.Kind == model.KindOTC || y.Suspended || y.ValidTo == "" {
			continue
		}
		if y.ValidTo > x.ValidTo && sameMedication(*x, y) {
			x.HasNextRx = true
			break
		}
	}
	x.NeedsRenewal = !x.HasNextRx
}

func (s *Server) prescriptionsOf(r *http.Request, personID string) ([]model.Prescription, error) {
	xs, err := s.store.ListPrescriptions(r.Context(), personID)
	if err != nil {
		return nil, err
	}
	if xs == nil {
		xs = []model.Prescription{}
	}
	for i := range xs {
		s.decorate(&xs[i])
	}
	markRenewalStatus(xs)
	return xs, nil
}

func (s *Server) listPrescriptions(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	xs, err := s.prescriptionsOf(r, p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, 200, xs)
}

type prescriptionView struct {
	model.Prescription
	PersonName string `json:"person_name"`
}

// allPrescriptions devuelve las recetas de todas las personas del usuario: la app
// Android las usa para programar alarmas y avisos.
func (s *Server) allPrescriptions(w http.ResponseWriter, r *http.Request) {
	ps, err := s.store.ListPersons(r.Context(), userFrom(r).ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := []prescriptionView{}
	for _, p := range ps {
		xs, err := s.prescriptionsOf(r, p.ID)
		if err != nil {
			s.internal(w, r, err)
			return
		}
		for _, x := range xs {
			out = append(out, prescriptionView{x, p.Name})
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) createPrescription(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	var in prescriptionInput
	if !readJSON(w, r, &in) {
		return
	}
	if xs, err := s.store.ListPrescriptions(r.Context(), p.ID); err == nil && len(xs) >= 500 {
		writeErr(w, 400, "llegaste al máximo de 500 recetas para esta persona")
		return
	}
	x := model.Prescription{PersonID: p.ID, CreatedBy: userFrom(r).ID}
	if err := s.applyPrescription(r, in, &x); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	x, err := s.store.CreatePrescription(r.Context(), x)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "receta.alta", p.ID+"/"+x.ID)
	s.decorateWithSiblings(r, &x)
	writeJSON(w, 201, x)
}

func (s *Server) prescription(w http.ResponseWriter, r *http.Request, p model.Person) (model.Prescription, bool) {
	x, err := s.store.GetPrescription(r.Context(), r.PathValue("xid"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && x.PersonID != p.ID) {
		writeErr(w, 404, "receta inexistente")
		return x, false
	}
	if err != nil {
		s.internal(w, r, err)
		return x, false
	}
	return x, true
}

func (s *Server) updatePrescription(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	x, ok := s.prescription(w, r, p)
	if !ok {
		return
	}
	var in prescriptionInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.applyPrescription(r, in, &x); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.store.UpdatePrescription(r.Context(), x); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "receta.modificacion", p.ID+"/"+x.ID)
	s.decorateWithSiblings(r, &x)
	writeJSON(w, 200, x)
}

func (s *Server) deletePrescription(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	x, ok := s.prescription(w, r, p)
	if !ok {
		return
	}
	if err := s.store.DeletePrescription(r.Context(), x.ID); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "receta.baja", p.ID+"/"+x.ID)
	w.WriteHeader(http.StatusNoContent)
}

// takesOn indica si el día d es día de toma (los días elegidos de la semana, o todos).
func takesOn(x *model.Prescription, d time.Time) bool {
	if len(x.Weekdays) == 0 {
		return true
	}
	wd := int(d.Weekday())
	if wd == 0 {
		wd = 7
	}
	return slices.Contains(x.Weekdays, wd)
}

// parseSchedule valida los horarios de toma: HH:MM sin repetir, de 0 a 50 pastillas cada uno
// (en mitades o cuartos: ½, 1, 1½…). nil si no vino (app vieja).
func parseSchedule(in *[]model.ScheduleSlot) ([]model.ScheduleSlot, error) {
	if in == nil {
		return nil, nil
	}
	out := []model.ScheduleSlot{}
	for _, sl := range *in {
		if !alarmRE.MatchString(sl.Time) {
			return nil, errors.New("horario de toma inválido (HH:MM): " + clip(sl.Time, 10))
		}
		if sl.Pills < 0 || sl.Pills > 50 || math.IsNaN(sl.Pills) {
			return nil, errors.New("cada toma tiene que ser entre 0 y 50 pastillas")
		}
		if slices.ContainsFunc(out, func(o model.ScheduleSlot) bool { return o.Time == sl.Time }) {
			return nil, errors.New("el horario " + sl.Time + " está repetido")
		}
		sl.Pills = math.Round(sl.Pills*100) / 100
		out = append(out, sl)
	}
	if len(out) > 12 {
		return nil, errors.New("máximo 12 tomas por día")
	}
	slices.SortFunc(out, func(a, b model.ScheduleSlot) int { return strings.Compare(a.Time, b.Time) })
	return out, nil
}

func alarmTimes(s []model.ScheduleSlot) []string {
	out := []string{}
	for _, sl := range s {
		if sl.Alarm {
			out = append(out, sl.Time)
		}
	}
	return out
}

func sumPills(s []model.ScheduleSlot) float64 {
	t := 0.0
	for _, sl := range s {
		t += sl.Pills
	}
	return math.Round(t*100) / 100
}

// legacySchedule arma los horarios de una receta cargada antes de que existieran: las alarmas,
// con las pastillas por día repartidas en partes iguales.
func legacySchedule(x *model.Prescription) []model.ScheduleSlot {
	out := []model.ScheduleSlot{}
	for _, a := range x.Alarms {
		out = append(out, model.ScheduleSlot{Time: a, Pills: x.PillsPerDay / float64(len(x.Alarms)), Alarm: true})
	}
	return out
}

// doseSlots son las tomas de un día con cuántas pastillas descuenta cada una. Sin horarios es
// una sola toma sin hora con todas las pastillas del día.
func doseSlots(x *model.Prescription) []model.ScheduleSlot {
	if len(x.Schedule) > 0 {
		return x.Schedule
	}
	return []model.ScheduleSlot{{Pills: x.PillsPerDay}}
}

// doseAt es el momento de una toma del día d. Sin horario, cuenta desde el principio del día.
func doseAt(d time.Time, slot string) time.Time {
	h, m := 0, 0
	if t, err := time.Parse("15:04", slot); err == nil {
		h, m = t.Hour(), t.Minute()
	}
	return time.Date(d.Year(), d.Month(), d.Day(), h, m, 0, 0, argentina)
}

// stockFrom es el momento del último conteo: las tomas posteriores se descuentan. Los conteos
// viejos solo guardaban el día: cuentan desde el final de ese día.
func stockFrom(x *model.Prescription) (time.Time, bool) {
	if !x.StockAt.IsZero() {
		return x.StockAt.In(argentina), true
	}
	d, err := time.ParseInLocation("2006-01-02", x.StockDate, argentina)
	if err != nil {
		return time.Time{}, false
	}
	return d.Add(24*time.Hour - time.Second), true
}

func marked(x *model.Prescription) map[string]model.Intake {
	m := map[string]model.Intake{}
	for _, k := range x.Intakes {
		m[k.Date+"|"+k.Time] = k
	}
	return m
}

// doses arma las tomas de hoy: las marcadas con «Tomé» y las que ya pasaron sin marcar,
// que el sistema da por tomadas.
func doses(x *model.Prescription, now time.Time) {
	x.DosesToday = []model.Dose{}
	day := now.Format("2006-01-02")
	d, _ := time.ParseInLocation("2006-01-02", day, argentina)
	if x.Status != "vigente" || !takesOn(x, d) {
		return
	}
	if (x.TreatmentFrom != "" && day < x.TreatmentFrom) || (x.TreatmentTo != "" && day > x.TreatmentTo) {
		return
	}
	m := marked(x)
	for _, sl := range doseSlots(x) {
		t := sl.Time
		ds := model.Dose{Time: t, Pills: math.Round(sl.Pills*100) / 100, Due: !doseAt(d, t).After(now)}
		if k, ok := m[day+"|"+t]; ok {
			ds.Taken, ds.IntakeID, ds.By = true, k.ID, k.By
		} else {
			ds.Auto = ds.Due
		}
		x.DosesToday = append(x.DosesToday, ds)
	}
}

// stock calcula cuántas pastillas quedan ahora y qué día se terminan. Cada toma posterior al
// último conteo se descuenta sola al llegar su horario, salvo las marcadas con «Tomé», que ya se
// restaron de PillsStock al marcarlas. La proyección sigue igual hacia adelante.
func stock(x *model.Prescription, now time.Time) {
	x.PillsLeft, x.RunsOutOn, x.StockAlertOn, x.StockDue = 0, "", "", false
	from, ok := stockFrom(x)
	if !ok || x.PillsPerDay <= 0 {
		return
	}
	slots := doseSlots(x)
	m := marked(x)
	const eps = 1e-9
	left, leftNow := x.PillsStock, -1.0
	first := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, argentina)
loop:
	for d, i := first, 0; i < 3660; d, i = d.AddDate(0, 0, 1), i+1 {
		if !takesOn(x, d) {
			continue
		}
		for _, sl := range slots {
			t, per := sl.Time, sl.Pills
			at := doseAt(d, t)
			if !at.After(from) {
				continue
			}
			if _, done := m[d.Format("2006-01-02")+"|"+t]; done {
				continue
			}
			if leftNow < 0 && at.After(now) {
				leftNow = left
			}
			if left+eps < per {
				x.RunsOutOn = d.Format("2006-01-02")
				break loop
			}
			left -= per
		}
	}
	if leftNow < 0 {
		leftNow = left
	}
	x.PillsLeft = math.Round(max(0, leftNow)*100) / 100
	today := now.Format("2006-01-02")
	if x.RunsOutOn != "" && x.StockAlertDays > 0 {
		on, _ := time.Parse("2006-01-02", x.RunsOutOn)
		x.StockAlertOn = on.AddDate(0, 0, -x.StockAlertDays).Format("2006-01-02")
		x.StockDue = today >= x.StockAlertOn && x.Status != "vencida" && x.Status != "suspendida"
	}
}

// rebase pasa lo descontado solo hasta ahora a un conteo nuevo (PillsStock, StockAt = ahora).
func (s *Server) rebase(x *model.Prescription) {
	if x.PillsPerDay <= 0 || x.StockDate == "" {
		return
	}
	s.decorate(x)
	now := s.now()
	x.PillsStock, x.StockDate, x.StockAt = x.PillsLeft, now.In(argentina).Format("2006-01-02"), now.UTC()
}

type intakeInput struct {
	Time string `json:"time"`
}

// addIntake registra una toma de hoy con «Tomé» antes de su horario: descuenta sus pastillas
// ahora (si no se marca, se descuenta sola al llegar el horario).
func (s *Server) addIntake(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	x, ok := s.prescription(w, r, p)
	if !ok {
		return
	}
	var in intakeInput
	if !readJSON(w, r, &in) {
		return
	}
	s.decorate(&x)
	i := slices.IndexFunc(x.DosesToday, func(d model.Dose) bool { return d.Time == in.Time })
	switch {
	case i < 0:
		writeErr(w, 400, "hoy no hay una toma en ese horario")
		return
	case x.DosesToday[i].Taken:
		writeErr(w, 409, "esa toma ya está registrada")
		return
	case x.DosesToday[i].Auto:
		writeErr(w, 409, "esa toma ya se descontó sola al llegar su horario")
		return
	}
	dose := x.DosesToday[i]
	s.rebase(&x)
	pills := 0.0
	if x.PillsPerDay > 0 && x.StockDate != "" {
		pills = min(dose.Pills, x.PillsStock)
		x.PillsStock = math.Round((x.PillsStock-pills)*100) / 100
	}
	now := s.now()
	from := now.In(argentina).AddDate(0, 0, -30).Format("2006-01-02")
	x.Intakes = slices.DeleteFunc(x.Intakes, func(k model.Intake) bool { return k.Date < from })
	x.Intakes = append(x.Intakes, model.Intake{ID: store.NewID(), Date: now.In(argentina).Format("2006-01-02"), Time: in.Time, Pills: pills, By: userFrom(r).Username, At: now.UTC()})
	if err := s.store.UpdatePrescription(r.Context(), x); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "receta.toma", p.ID+"/"+x.ID)
	s.decorateWithSiblings(r, &x)
	writeJSON(w, 201, x)
}

// deleteIntake deshace una toma marcada cuyo horario todavía no llegó: las pastillas vuelven
// al stock y, si no se vuelve a marcar, se descuenta sola a su horario.
func (s *Server) deleteIntake(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	x, ok := s.prescription(w, r, p)
	if !ok {
		return
	}
	i := slices.IndexFunc(x.Intakes, func(k model.Intake) bool { return k.ID == r.PathValue("iid") })
	if i < 0 {
		writeErr(w, 404, "toma inexistente")
		return
	}
	k := x.Intakes[i]
	if d, err := time.ParseInLocation("2006-01-02", k.Date, argentina); err != nil || !doseAt(d, k.Time).After(s.now()) {
		writeErr(w, 409, "ya pasó el horario de esa toma: cuenta como tomada")
		return
	}
	s.rebase(&x)
	if x.StockDate != "" {
		x.PillsStock = math.Round((x.PillsStock+k.Pills)*100) / 100
	}
	x.Intakes = slices.Delete(x.Intakes, i, i+1)
	if err := s.store.UpdatePrescription(r.Context(), x); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "receta.toma.baja", p.ID+"/"+x.ID)
	s.decorateWithSiblings(r, &x)
	writeJSON(w, 200, x)
}

// clearPickups reinicia los retiros: borra el historial y la receta vuelve a quedar pendiente
// de retirar. El stock no cambia.
func (s *Server) clearPickups(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	x, ok := s.prescription(w, r, p)
	if !ok {
		return
	}
	x.Pickups = []model.Pickup{}
	if err := s.store.UpdatePrescription(r.Context(), x); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "receta.retiros.reinicio", p.ID+"/"+x.ID)
	s.decorateWithSiblings(r, &x)
	writeJSON(w, 200, x)
}

type pickupInput struct {
	Date     string  `json:"date"`
	Pharmacy string  `json:"pharmacy"`
	Quantity string  `json:"quantity"`
	Pills    float64 `json:"pills"`
	Price    float64 `json:"price"`
	Notes    string  `json:"notes"`
}

// addPickup registra que se retiró la receta de la farmacia (o que se compró el medicamento de
// venta libre). Las pastillas que trae se suman al stock de hoy.
func (s *Server) addPickup(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	x, ok := s.prescription(w, r, p)
	if !ok {
		return
	}
	var in pickupInput
	if !readJSON(w, r, &in) {
		return
	}
	today := s.now().In(argentina).Format("2006-01-02")
	if in.Date == "" {
		in.Date = today
	}
	switch {
	case !validDate(in.Date) || in.Date > today:
		writeErr(w, 400, "fecha inválida: no puede ser posterior a hoy")
		return
	case in.Pills < 0 || in.Pills > 10000:
		writeErr(w, 400, "las pastillas tienen que ser entre 0 y 10000")
		return
	case in.Price < 0 || in.Price > 1e9:
		writeErr(w, 400, "precio inválido")
		return
	case len(x.Pickups) >= 300:
		writeErr(w, 400, "llegaste al máximo de 300 retiros para este medicamento")
		return
	}
	if in.Pills > 0 {
		s.decorate(&x) // calcula cuántas quedan hoy
		base := x.PillsStock
		if x.PillsPerDay > 0 && x.StockDate != "" {
			base = x.PillsLeft
		}
		x.PillsStock, x.StockDate, x.StockAt = math.Round((base+in.Pills)*100)/100, today, s.now().UTC()
	}
	x.Pickups = append(x.Pickups, model.Pickup{
		ID: store.NewID(), Date: in.Date, Pharmacy: clip(in.Pharmacy, 120), Quantity: clip(in.Quantity, 60),
		Pills: in.Pills, Price: in.Price, Notes: clip(in.Notes, 1000), By: userFrom(r).Username, CreatedAt: s.now().UTC(),
	})
	if err := s.store.UpdatePrescription(r.Context(), x); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "receta.retiro", p.ID+"/"+x.ID)
	s.decorateWithSiblings(r, &x)
	writeJSON(w, 201, x)
}

// deletePickup borra un retiro del historial (no cambia el stock: se corrige aparte).
func (s *Server) deletePickup(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	x, ok := s.prescription(w, r, p)
	if !ok {
		return
	}
	i := slices.IndexFunc(x.Pickups, func(k model.Pickup) bool { return k.ID == r.PathValue("kid") })
	if i < 0 {
		writeErr(w, 404, "retiro inexistente")
		return
	}
	x.Pickups = slices.Delete(x.Pickups, i, i+1)
	if err := s.store.UpdatePrescription(r.Context(), x); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "receta.retiro.baja", p.ID+"/"+x.ID)
	s.decorateWithSiblings(r, &x)
	writeJSON(w, 200, x)
}

package api

import (
	"errors"
	"math"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/facundogirardi/health-hub/internal/model"
	"github.com/facundogirardi/health-hub/internal/store"
)

// La app es para Argentina: "hoy" para la vigencia de una receta es el día en UTC-3
// (sin depender de los datos de zonas horarias del contenedor).
var argentina = time.FixedZone("ART", -3*60*60)

var alarmRE = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

type prescriptionInput struct {
	Medication   string   `json:"medication"`
	Drug         string   `json:"drug"`
	Presentation string   `json:"presentation"`
	Dose         string   `json:"dose"`
	Instructions string   `json:"instructions"`
	Quantity     string   `json:"quantity"`
	Professional string   `json:"professional"`
	ValidFrom    string   `json:"valid_from"`
	ValidTo      string   `json:"valid_to"`
	Chronic      bool     `json:"chronic"`
	Alarms       []string `json:"alarms"`
	Weekdays     []int    `json:"weekdays"`
	RemindDays   int      `json:"remind_days"`
	RemindRef    string   `json:"remind_ref"`
	Notes        string   `json:"notes"`
	DocumentIDs  []string `json:"document_ids"`
	// Punteros: las versiones viejas de la app no los mandan y no tienen que borrar el stock.
	PillsStock     *float64 `json:"pills_stock"`
	PillsPerDay    *float64 `json:"pills_per_day"`
	StockAlertDays *int     `json:"stock_alert_days"`
	StockCounted   bool     `json:"stock_counted"` // "las acabo de contar": reinicia el conteo aunque la cantidad sea la misma
}

func (s *Server) applyPrescription(r *http.Request, in prescriptionInput, x *model.Prescription) error {
	x.Medication, x.Drug = clip(in.Medication, 120), clip(in.Drug, 120)
	if x.Medication == "" && x.Drug == "" {
		return errors.New("cargá el medicamento o la droga")
	}
	if !validDate(in.ValidFrom) || !validDate(in.ValidTo) {
		return errors.New("fechas de vigencia inválidas")
	}
	if in.ValidTo < in.ValidFrom {
		return errors.New("la vigencia «hasta» no puede ser anterior a «desde»")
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
	x.Alarms, x.Weekdays, x.RemindDays, x.RemindRef = alarms, days, in.RemindDays, in.RemindRef
	if in.PillsStock != nil {
		if *in.PillsStock < 0 || *in.PillsStock > 100000 {
			return errors.New("la cantidad de pastillas tiene que ser entre 0 y 100000")
		}
		// Cambiar la cantidad es "las conté hoy": desde hoy se descuentan las tomas.
		if in.StockCounted || *in.PillsStock != x.PillsStock || x.StockDate == "" {
			x.PillsStock, x.StockDate = *in.PillsStock, s.now().In(argentina).Format("2006-01-02")
		}
	}
	if in.PillsPerDay != nil {
		if *in.PillsPerDay < 0 || *in.PillsPerDay > 100 {
			return errors.New("las pastillas por día tienen que ser entre 0 y 100")
		}
		x.PillsPerDay = *in.PillsPerDay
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
	switch {
	case today < x.ValidFrom:
		x.Status = "futura"
	case today > x.ValidTo:
		x.Status = "vencida"
	default:
		x.Status = "vigente"
	}
	x.RemindOn, x.RemindDue = "", false
	if x.RemindDays > 0 {
		ref := x.ValidTo
		if x.RemindRef == "desde" {
			ref = x.ValidFrom
		}
		if t, err := time.Parse("2006-01-02", ref); err == nil {
			x.RemindOn = t.AddDate(0, 0, -x.RemindDays).Format("2006-01-02")
			x.RemindDue = today >= x.RemindOn && today <= x.ValidTo
		}
	}
	stock(x, today)
	if x.Alarms == nil {
		x.Alarms = []string{}
	}
	if x.Weekdays == nil {
		x.Weekdays = []int{}
	}
	if x.DocumentIDs == nil {
		x.DocumentIDs = []string{}
	}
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
	s.decorate(&x)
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
	s.decorate(&x)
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

// stock estima cuántas pastillas quedan hoy y qué día se terminan, descontando PillsPerDay cada día
// de toma (los días elegidos de la semana, o todos) desde el día siguiente a StockDate.
func stock(x *model.Prescription, today string) {
	x.PillsLeft, x.RunsOutOn, x.StockAlertOn, x.StockDue = 0, "", "", false
	start, err := time.Parse("2006-01-02", x.StockDate)
	if err != nil || x.PillsPerDay <= 0 {
		return
	}
	now, err := time.Parse("2006-01-02", today)
	if err != nil {
		return
	}
	takes := func(d time.Time) bool {
		if len(x.Weekdays) == 0 {
			return true
		}
		wd := int(d.Weekday())
		if wd == 0 {
			wd = 7
		}
		return slices.Contains(x.Weekdays, wd)
	}
	const eps = 1e-9
	left, leftToday := x.PillsStock, -1.0
	if !now.After(start) {
		leftToday = left
	}
	for d, i := start.AddDate(0, 0, 1), 0; i < 3660; d, i = d.AddDate(0, 0, 1), i+1 {
		if takes(d) {
			if left+eps < x.PillsPerDay {
				x.RunsOutOn = d.Format("2006-01-02")
				break
			}
			left -= x.PillsPerDay
		}
		if d.Equal(now) {
			leftToday = left
		}
	}
	if leftToday < 0 {
		leftToday = left
	}
	x.PillsLeft = math.Round(leftToday*100) / 100
	if x.RunsOutOn != "" && x.StockAlertDays > 0 {
		on, _ := time.Parse("2006-01-02", x.RunsOutOn)
		x.StockAlertOn = on.AddDate(0, 0, -x.StockAlertDays).Format("2006-01-02")
		x.StockDue = today >= x.StockAlertOn && x.Status != "vencida"
	}
}

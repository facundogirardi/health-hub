package api

import (
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/facundogirardi/health-hub/internal/fit"
	"github.com/facundogirardi/health-hub/internal/model"
	"github.com/facundogirardi/health-hub/internal/store"
)

type personInput struct {
	Name        string             `json:"name"`
	Relation    string             `json:"relation"`
	BirthDate   string             `json:"birth_date"`
	Sex         string             `json:"sex"`
	BloodType   string             `json:"blood_type"`
	DocumentID  string             `json:"document_id"`
	Insurance   string             `json:"insurance"`
	InsuranceID string             `json:"insurance_id"`
	HeightCm    float64            `json:"height_cm"`
	Allergies   []string           `json:"allergies"`
	Conditions  []string           `json:"conditions"`
	Medications []model.Medication `json:"medications"`
	Contacts    []model.Contact    `json:"contacts"`
	Notes       string             `json:"notes"`
	Color       string             `json:"color"`
}

var bloodTypes = []string{"", "0+", "0-", "A+", "A-", "B+", "B-", "AB+", "AB-"}

func (in personInput) apply(p *model.Person) error {
	p.Name = clip(in.Name, 80)
	if p.Name == "" {
		return errors.New("el nombre es obligatorio")
	}
	if in.BirthDate != "" && !validDate(in.BirthDate) {
		return errors.New("fecha de nacimiento inválida")
	}
	if !slices.Contains(bloodTypes, strings.ToUpper(in.BloodType)) {
		return errors.New("grupo sanguíneo inválido")
	}
	if in.HeightCm < 0 || in.HeightCm > 260 {
		return errors.New("altura inválida")
	}
	p.Relation, p.BirthDate, p.Sex = clip(in.Relation, 40), in.BirthDate, clip(in.Sex, 20)
	p.BloodType, p.DocumentID = strings.ToUpper(in.BloodType), clip(in.DocumentID, 20)
	p.Insurance, p.InsuranceID, p.HeightCm = clip(in.Insurance, 80), clip(in.InsuranceID, 40), in.HeightCm
	p.Allergies, p.Conditions = clipList(in.Allergies, 50, 120), clipList(in.Conditions, 50, 120)
	p.Medications = []model.Medication{}
	for _, m := range in.Medications {
		if m.Name = clip(m.Name, 120); m.Name != "" && len(p.Medications) < 50 {
			p.Medications = append(p.Medications, model.Medication{Name: m.Name, Dose: clip(m.Dose, 120), Notes: clip(m.Notes, 300)})
		}
	}
	p.Contacts = []model.Contact{}
	for _, c := range in.Contacts {
		if c.Name = clip(c.Name, 80); c.Name != "" && len(p.Contacts) < 10 {
			p.Contacts = append(p.Contacts, model.Contact{Name: c.Name, Relation: clip(c.Relation, 40), Phone: clip(c.Phone, 40)})
		}
	}
	p.Notes, p.Color = clip(in.Notes, 4000), clip(in.Color, 20)
	return nil
}

func (s *Server) listPersons(w http.ResponseWriter, r *http.Request) {
	ps, err := s.store.ListPersons(r.Context(), userFrom(r).ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if ps == nil {
		ps = []model.Person{}
	}
	writeJSON(w, 200, ps)
}

func (s *Server) createPerson(w http.ResponseWriter, r *http.Request) {
	var in personInput
	if !readJSON(w, r, &in) {
		return
	}
	u := userFrom(r)
	if ps, err := s.store.ListPersons(r.Context(), u.ID); err == nil && len(ps) >= 50 {
		writeErr(w, 400, "llegaste al máximo de 50 personas")
		return
	}
	p := model.Person{OwnerID: u.ID, Members: []string{u.ID}}
	if err := in.apply(&p); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	p, err := s.store.CreatePerson(r.Context(), p)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "persona.alta", p.ID)
	writeJSON(w, 201, p)
}

func (s *Server) getPerson(w http.ResponseWriter, r *http.Request) {
	if p, ok := s.person(w, r); ok {
		writeJSON(w, 200, p)
	}
}

func (s *Server) updatePerson(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	var in personInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := in.apply(&p); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.store.UpdatePerson(r.Context(), p); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "persona.modificacion", p.ID)
	writeJSON(w, 200, p)
}

func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	if p.OwnerID != userFrom(r).ID {
		writeErr(w, 403, "solo quien creó la ficha puede borrarla")
		return
	}
	docs, err := s.store.ListDocuments(r.Context(), p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	for _, d := range docs {
		if err := s.blobs.Delete(r.Context(), d.BlobKey); err != nil {
			s.internal(w, r, err)
			return
		}
	}
	if err := s.store.DeletePerson(r.Context(), p.ID); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "persona.baja", p.ID)
	w.WriteHeader(http.StatusNoContent)
}

// ---- compartir

type memberView struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Owner       bool   `json:"owner"`
}

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	out := []memberView{}
	for _, id := range p.Members {
		u, err := s.store.GetUser(r.Context(), id)
		if err != nil {
			continue
		}
		out = append(out, memberView{u.ID, u.Username, u.DisplayName, u.ID == p.OwnerID})
	}
	writeJSON(w, 200, out)
}

func (s *Server) addMember(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	if p.OwnerID != userFrom(r).ID {
		writeErr(w, 403, "solo quien creó la ficha puede compartirla")
		return
	}
	var in struct {
		Username string `json:"username"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	u, err := s.store.GetUserByUsername(r.Context(), strings.ToLower(strings.TrimSpace(in.Username)))
	if errors.Is(err, store.ErrNotFound) || u.Disabled {
		writeErr(w, 404, "no existe ese usuario")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if !p.HasMember(u.ID) {
		p.Members = append(p.Members, u.ID)
		if err := s.store.UpdatePerson(r.Context(), p); err != nil {
			s.internal(w, r, err)
			return
		}
		s.audit(r, "persona.compartir", p.ID+" → "+u.Username)
	}
	writeJSON(w, 200, memberView{u.ID, u.Username, u.DisplayName, false})
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	uid, me := r.PathValue("uid"), userFrom(r).ID
	if p.OwnerID != me && uid != me {
		writeErr(w, 403, "solo quien creó la ficha puede quitar a otros")
		return
	}
	if uid == p.OwnerID {
		writeErr(w, 400, "no se puede quitar a quien creó la ficha")
		return
	}
	p.Members = removeString(p.Members, uid)
	if err := s.store.UpdatePerson(r.Context(), p); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "persona.dejar_de_compartir", p.ID)
	w.WriteHeader(http.StatusNoContent)
}

// ---- resumen

type overview struct {
	Person        model.Person      `json:"person"`
	AgeYears      *int              `json:"age_years"`
	BMI           *float64          `json:"bmi"`
	RecordCount   int               `json:"record_count"`
	DocumentCount int               `json:"document_count"`
	DocumentBytes int64             `json:"document_bytes"`
	RecordsByType map[string]int    `json:"records_by_type"`
	RecentRecords []model.Record    `json:"recent_records"`
	RecentDocs    []model.Document  `json:"recent_documents"`
	Stats         []fit.Stat        `json:"metric_stats"`
	Series        []model.MetricDay `json:"series_90d"`
	// Recetas vigentes o futuras (las vencidas quedan en la pestaña Recetas).
	Prescriptions []model.Prescription `json:"prescriptions"`
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	recs, err := s.store.ListRecords(ctx, p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	docs, err := s.store.ListDocuments(ctx, p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	today := s.now().UTC()
	days, err := s.store.ListMetricDays(ctx, p.ID, today.AddDate(0, 0, -90).Format("2006-01-02"), today.Format("2006-01-02"))
	if err != nil {
		s.internal(w, r, err)
		return
	}
	o := overview{Person: p, RecordCount: len(recs), DocumentCount: len(docs), RecordsByType: map[string]int{},
		RecentRecords: first(recs, 5), RecentDocs: first(docs, 5), Stats: fit.Summarize(days, today), Series: days}
	if o.Series == nil {
		o.Series = []model.MetricDay{}
	}
	rxs, err := s.prescriptionsOf(r, p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	o.Prescriptions = []model.Prescription{}
	for _, x := range rxs {
		if x.Status != "vencida" && x.Status != "suspendida" {
			o.Prescriptions = append(o.Prescriptions, x)
		}
	}
	if o.Stats == nil {
		o.Stats = []fit.Stat{}
	}
	for _, rc := range recs {
		o.RecordsByType[rc.Type]++
	}
	for _, d := range docs {
		o.DocumentBytes += d.Size
	}
	if p.BirthDate != "" {
		if b, err := time.Parse("2006-01-02", p.BirthDate); err == nil {
			age := today.Year() - b.Year()
			if today.YearDay() < b.YearDay() {
				age--
			}
			o.AgeYears = &age
		}
	}
	for _, st := range o.Stats {
		if st.Metric == "weight_kg" && p.HeightCm > 0 {
			m := p.HeightCm / 100
			bmi := math.Round(st.Last/(m*m)*10) / 10
			o.BMI = &bmi
		}
	}
	writeJSON(w, 200, o)
}

func first[T any](xs []T, n int) []T {
	if len(xs) > n {
		xs = xs[:n]
	}
	if xs == nil {
		return []T{}
	}
	return xs
}

// ---- historia clínica

type recordInput struct {
	Date         string   `json:"date"`
	Type         string   `json:"type"`
	Title        string   `json:"title"`
	Professional string   `json:"professional"`
	Specialty    string   `json:"specialty"`
	Institution  string   `json:"institution"`
	Diagnosis    string   `json:"diagnosis"`
	Notes        string   `json:"notes"`
	Tags         []string `json:"tags"`
	DocumentIDs  []string `json:"document_ids"`
}

func (s *Server) applyRecord(r *http.Request, in recordInput, rec *model.Record) error {
	if !validDate(in.Date) {
		return errors.New("fecha inválida")
	}
	if !slices.Contains(model.RecordTypes, in.Type) {
		return errors.New("tipo de registro inválido")
	}
	rec.Title = clip(in.Title, 200)
	if rec.Title == "" {
		return errors.New("el título es obligatorio")
	}
	rec.Date, rec.Type = in.Date, in.Type
	rec.Professional, rec.Specialty, rec.Institution = clip(in.Professional, 120), clip(in.Specialty, 80), clip(in.Institution, 120)
	rec.Diagnosis, rec.Notes = clip(in.Diagnosis, 1000), clip(in.Notes, 10000)
	rec.Tags = clipList(in.Tags, 20, 40)
	rec.DocumentIDs = []string{}
	for _, id := range in.DocumentIDs {
		d, err := s.store.GetDocument(r.Context(), id)
		if err != nil || d.PersonID != rec.PersonID {
			return errors.New("documento adjunto inexistente")
		}
		if !slices.Contains(rec.DocumentIDs, id) && len(rec.DocumentIDs) < 30 {
			rec.DocumentIDs = append(rec.DocumentIDs, id)
		}
	}
	return nil
}

func (s *Server) listRecords(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	rs, err := s.store.ListRecords(r.Context(), p.ID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if rs == nil {
		rs = []model.Record{}
	}
	writeJSON(w, 200, rs)
}

func (s *Server) createRecord(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	var in recordInput
	if !readJSON(w, r, &in) {
		return
	}
	rec := model.Record{PersonID: p.ID, CreatedBy: userFrom(r).ID}
	if err := s.applyRecord(r, in, &rec); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	rec, err := s.store.CreateRecord(r.Context(), rec)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "registro.alta", p.ID+"/"+rec.ID)
	writeJSON(w, 201, rec)
}

func (s *Server) record(w http.ResponseWriter, r *http.Request, p model.Person) (model.Record, bool) {
	rec, err := s.store.GetRecord(r.Context(), r.PathValue("rid"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && rec.PersonID != p.ID) {
		writeErr(w, 404, "registro inexistente")
		return rec, false
	}
	if err != nil {
		s.internal(w, r, err)
		return rec, false
	}
	return rec, true
}

func (s *Server) updateRecord(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	rec, ok := s.record(w, r, p)
	if !ok {
		return
	}
	var in recordInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.applyRecord(r, in, &rec); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if err := s.store.UpdateRecord(r.Context(), rec); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "registro.modificacion", p.ID+"/"+rec.ID)
	writeJSON(w, 200, rec)
}

func (s *Server) deleteRecord(w http.ResponseWriter, r *http.Request) {
	p, ok := s.person(w, r)
	if !ok {
		return
	}
	rec, ok := s.record(w, r, p)
	if !ok {
		return
	}
	if err := s.store.DeleteRecord(r.Context(), rec.ID); err != nil {
		s.internal(w, r, err)
		return
	}
	s.audit(r, "registro.baja", p.ID+"/"+rec.ID)
	w.WriteHeader(http.StatusNoContent)
}

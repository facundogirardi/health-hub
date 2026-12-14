package store

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/facundogirardi/health-hub/internal/model"
)

// Memory guarda todo en memoria. Si path no está vacío, persiste en un archivo (gob)
// después de cada escritura (para desarrollo local).
type Memory struct {
	mu   sync.RWMutex
	path string
	d    memData
}

type memData struct {
	Users     map[string]model.User         `json:"users"`
	Sessions  map[string]model.Session      `json:"sessions"`
	Persons   map[string]model.Person       `json:"persons"`
	Records   map[string]model.Record       `json:"records"`
	Rx        map[string]model.Prescription `json:"prescriptions"`
	Documents map[string]model.Document     `json:"documents"`
	Metrics   map[string]model.MetricDay    `json:"metrics"`
	Audit     []model.AuditEntry            `json:"audit"`
}

// NewMemory crea el store. Con path, carga el archivo si existe.
func NewMemory(path string) (*Memory, error) {
	m := &Memory{path: path, d: memData{
		Users: map[string]model.User{}, Sessions: map[string]model.Session{}, Persons: map[string]model.Person{},
		Records: map[string]model.Record{}, Rx: map[string]model.Prescription{}, Documents: map[string]model.Document{}, Metrics: map[string]model.MetricDay{},
	}}
	if path == "" {
		return m, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := gob.NewDecoder(bytes.NewReader(b)).Decode(&m.d); err != nil {
		return nil, err
	}
	if m.d.Rx == nil { // archivo de una versión sin recetas
		m.d.Rx = map[string]model.Prescription{}
	}
	return m, nil
}

// save debe llamarse con el lock tomado.
func (m *Memory) save() error {
	if m.path == "" {
		return nil
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(m.d); err != nil {
		return err
	}
	b := buf.Bytes()
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}

func (m *Memory) Close() error { return nil }

// ---- usuarios

func (m *Memory) CountUsers(context.Context) (int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.d.Users), nil
}

func (m *Memory) ListUsers(context.Context) ([]model.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := slices.Collect(maps.Values(m.d.Users))
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out, nil
}

func (m *Memory) GetUser(_ context.Context, id string) (model.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.d.Users[id]
	if !ok {
		return u, ErrNotFound
	}
	return u, nil
}

func (m *Memory) GetUserByUsername(_ context.Context, username string) (model.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, u := range m.d.Users {
		if strings.EqualFold(u.Username, username) {
			return u, nil
		}
	}
	return model.User{}, ErrNotFound
}

func (m *Memory) CreateUser(_ context.Context, u model.User) (model.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.d.Users {
		if strings.EqualFold(x.Username, u.Username) {
			return u, ErrConflict
		}
	}
	u.ID, u.CreatedAt = NewID(), now()
	m.d.Users[u.ID] = u
	return u, m.save()
}

func (m *Memory) UpdateUser(_ context.Context, u model.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.d.Users[u.ID]; !ok {
		return ErrNotFound
	}
	m.d.Users[u.ID] = u
	return m.save()
}

func (m *Memory) DeleteUser(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.d.Users, id)
	for k, s := range m.d.Sessions {
		if s.UserID == id {
			delete(m.d.Sessions, k)
		}
	}
	return m.save()
}

// ---- sesiones

func (m *Memory) CreateSession(_ context.Context, s model.Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.d.Sessions[s.ID] = s
	// limpieza oportunista de sesiones vencidas
	for k, x := range m.d.Sessions {
		if s.CreatedAt.After(x.ExpiresAt) { // con el reloj de la app (en los tests, simulado)
			delete(m.d.Sessions, k)
		}
	}
	return m.save()
}

func (m *Memory) GetSession(_ context.Context, id string) (model.Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.d.Sessions[id]
	if !ok {
		return s, ErrNotFound
	}
	return s, nil
}

func (m *Memory) DeleteSession(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.d.Sessions, id)
	return m.save()
}

func (m *Memory) DeleteUserSessions(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, s := range m.d.Sessions {
		if s.UserID == userID {
			delete(m.d.Sessions, k)
		}
	}
	return m.save()
}

// ---- personas

func (m *Memory) ListPersons(_ context.Context, userID string) ([]model.Person, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.Person
	for _, p := range m.d.Persons {
		if p.HasMember(userID) {
			p.Members = slices.Clone(p.Members)
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *Memory) GetPerson(_ context.Context, id string) (model.Person, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.d.Persons[id]
	if !ok {
		return p, ErrNotFound
	}
	p.Members = slices.Clone(p.Members)
	return p, nil
}

func (m *Memory) CreatePerson(_ context.Context, p model.Person) (model.Person, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p.ID, p.CreatedAt, p.UpdatedAt = NewID(), now(), now()
	m.d.Persons[p.ID] = p
	return p, m.save()
}

func (m *Memory) UpdatePerson(_ context.Context, p model.Person) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.d.Persons[p.ID]; !ok {
		return ErrNotFound
	}
	p.UpdatedAt = now()
	m.d.Persons[p.ID] = p
	return m.save()
}

func (m *Memory) DeletePerson(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.d.Persons, id)
	for k, r := range m.d.Records {
		if r.PersonID == id {
			delete(m.d.Records, k)
		}
	}
	for k, d := range m.d.Documents {
		if d.PersonID == id {
			delete(m.d.Documents, k)
		}
	}
	for k, x := range m.d.Rx {
		if x.PersonID == id {
			delete(m.d.Rx, k)
		}
	}
	for k, d := range m.d.Metrics {
		if d.PersonID == id {
			delete(m.d.Metrics, k)
		}
	}
	return m.save()
}

// ---- registros

func (m *Memory) ListRecords(_ context.Context, personID string) ([]model.Record, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.Record
	for _, r := range m.d.Records {
		if r.PersonID == personID {
			out = append(out, r)
		}
	}
	SortRecords(out)
	return out, nil
}

func (m *Memory) GetRecord(_ context.Context, id string) (model.Record, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.d.Records[id]
	if !ok {
		return r, ErrNotFound
	}
	return r, nil
}

func (m *Memory) CreateRecord(_ context.Context, r model.Record) (model.Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r.ID, r.CreatedAt, r.UpdatedAt = NewID(), now(), now()
	m.d.Records[r.ID] = r
	return r, m.save()
}

func (m *Memory) UpdateRecord(_ context.Context, r model.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.d.Records[r.ID]; !ok {
		return ErrNotFound
	}
	r.UpdatedAt = now()
	m.d.Records[r.ID] = r
	return m.save()
}

func (m *Memory) DeleteRecord(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.d.Records, id)
	return m.save()
}

// ---- recetas

func (m *Memory) ListPrescriptions(_ context.Context, personID string) ([]model.Prescription, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.Prescription
	for _, x := range m.d.Rx {
		if x.PersonID == personID {
			x.Schedule, x.Alarms, x.Weekdays, x.DocumentIDs, x.Pickups, x.Intakes = slices.Clone(x.Schedule), slices.Clone(x.Alarms), slices.Clone(x.Weekdays), slices.Clone(x.DocumentIDs), slices.Clone(x.Pickups), slices.Clone(x.Intakes)
			out = append(out, x)
		}
	}
	SortPrescriptions(out)
	return out, nil
}

func (m *Memory) GetPrescription(_ context.Context, id string) (model.Prescription, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	x, ok := m.d.Rx[id]
	if !ok {
		return x, ErrNotFound
	}
	x.Schedule, x.Alarms, x.Weekdays, x.DocumentIDs, x.Pickups, x.Intakes = slices.Clone(x.Schedule), slices.Clone(x.Alarms), slices.Clone(x.Weekdays), slices.Clone(x.DocumentIDs), slices.Clone(x.Pickups), slices.Clone(x.Intakes)
	return x, nil
}

func (m *Memory) CreatePrescription(_ context.Context, x model.Prescription) (model.Prescription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	x.ID, x.CreatedAt, x.UpdatedAt = NewID(), now(), now()
	m.d.Rx[x.ID] = x
	return x, m.save()
}

func (m *Memory) UpdatePrescription(_ context.Context, x model.Prescription) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.d.Rx[x.ID]; !ok {
		return ErrNotFound
	}
	x.UpdatedAt = now()
	m.d.Rx[x.ID] = x
	return m.save()
}

func (m *Memory) DeletePrescription(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.d.Rx, id)
	return m.save()
}

// ---- documentos

func (m *Memory) ListDocuments(_ context.Context, personID string) ([]model.Document, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.Document
	for _, d := range m.d.Documents {
		if d.PersonID == personID {
			out = append(out, d)
		}
	}
	SortDocuments(out)
	return out, nil
}

func (m *Memory) GetDocument(_ context.Context, id string) (model.Document, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.d.Documents[id]
	if !ok {
		return d, ErrNotFound
	}
	return d, nil
}

func (m *Memory) CreateDocument(_ context.Context, d model.Document) (model.Document, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d.ID == "" {
		d.ID = NewID()
	}
	d.CreatedAt = now()
	m.d.Documents[d.ID] = d
	return d, m.save()
}

func (m *Memory) UpdateDocument(_ context.Context, d model.Document) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.d.Documents[d.ID]; !ok {
		return ErrNotFound
	}
	m.d.Documents[d.ID] = d
	return m.save()
}

func (m *Memory) DocumentStats(context.Context) (int, int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var total int64
	for _, d := range m.d.Documents {
		total += d.Size
	}
	return len(m.d.Documents), total, nil
}

func (m *Memory) DeleteDocument(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.d.Documents, id)
	return m.save()
}

// ---- métricas

func (m *Memory) ListMetricDays(_ context.Context, personID, from, to string) ([]model.MetricDay, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.MetricDay
	for _, d := range m.d.Metrics {
		if d.PersonID == personID && d.Date >= from && d.Date <= to {
			out = append(out, cloneDay(d))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, nil
}

func (m *Memory) UpsertMetricDays(_ context.Context, days []model.MetricDay) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range days {
		key := model.MetricKey(d.PersonID, d.Date)
		cur, ok := m.d.Metrics[key]
		if !ok {
			cur = model.MetricDay{PersonID: d.PersonID, Date: d.Date, Key: key, Values: map[string]float64{}, Sources: map[string]string{}}
		}
		MergeDay(&cur, d)
		m.d.Metrics[key] = cur
	}
	return m.save()
}

func (m *Memory) DeleteMetric(_ context.Context, personID, date, metric string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := model.MetricKey(personID, date)
	d, ok := m.d.Metrics[key]
	if !ok {
		return ErrNotFound
	}
	delete(d.Values, metric)
	delete(d.Sources, metric)
	if len(d.Values) == 0 {
		delete(m.d.Metrics, key)
	} else {
		m.d.Metrics[key] = d
	}
	return m.save()
}

// ---- auditoría

func (m *Memory) AddAudit(_ context.Context, e model.AuditEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e.ID = NewID()
	m.d.Audit = append(m.d.Audit, e)
	if len(m.d.Audit) > 2000 {
		m.d.Audit = m.d.Audit[len(m.d.Audit)-2000:]
	}
	return m.save()
}

func (m *Memory) ListAudit(_ context.Context, limit int) ([]model.AuditEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []model.AuditEntry
	for i := len(m.d.Audit) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, m.d.Audit[i])
	}
	return out, nil
}

// ---- helpers compartidos

// MergeDay copia los valores de src sobre dst (dst debe tener los mapas inicializados).
func MergeDay(dst *model.MetricDay, src model.MetricDay) {
	if dst.Values == nil {
		dst.Values = map[string]float64{}
	}
	if dst.Sources == nil {
		dst.Sources = map[string]string{}
	}
	for k, v := range src.Values {
		dst.Values[k] = v
		dst.Sources[k] = src.Sources[k]
	}
}

func cloneDay(d model.MetricDay) model.MetricDay {
	d.Values = maps.Clone(d.Values)
	d.Sources = maps.Clone(d.Sources)
	return d
}

// SortRecords ordena del más reciente al más viejo.
func SortRecords(rs []model.Record) {
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].Date != rs[j].Date {
			return rs[i].Date > rs[j].Date
		}
		return rs[i].CreatedAt.After(rs[j].CreatedAt)
	})
}

// SortPrescriptions ordena por fin de vigencia, la más reciente primero.
func SortPrescriptions(xs []model.Prescription) {
	sort.Slice(xs, func(i, j int) bool {
		if xs[i].ValidTo != xs[j].ValidTo {
			return xs[i].ValidTo > xs[j].ValidTo
		}
		return xs[i].CreatedAt.After(xs[j].CreatedAt)
	})
}

// SortDocuments ordena del más reciente al más viejo.
func SortDocuments(ds []model.Document) {
	sort.Slice(ds, func(i, j int) bool {
		if ds[i].Date != ds[j].Date {
			return ds[i].Date > ds[j].Date
		}
		return ds[i].CreatedAt.After(ds[j].CreatedAt)
	})
}

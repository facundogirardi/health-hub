package store

import (
	"context"
	"errors"
	"strings"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/facundogirardi/health-hub/internal/model"
)

// Colecciones.
const (
	colUsers     = "users"
	colSessions  = "sessions"
	colPersons   = "persons"
	colRecords   = "records"
	colRx        = "prescriptions"
	colDocuments = "documents"
	colMetrics   = "metric_days"
	colAudit     = "audit"
)

// Firestore persiste en Firestore (modo nativo). Todas las consultas usan índices de un
// solo campo (automáticos): no hace falta crear índices compuestos.
type Firestore struct {
	c *firestore.Client
}

// NewFirestore conecta con la base indicada (vacía = (default)).
func NewFirestore(ctx context.Context, projectID, databaseID string) (*Firestore, error) {
	if databaseID == "" {
		databaseID = firestore.DefaultDatabaseID
	}
	c, err := firestore.NewClientWithDatabase(ctx, projectID, databaseID)
	if err != nil {
		return nil, err
	}
	return &Firestore{c: c}, nil
}

func (s *Firestore) Close() error { return s.c.Close() }

func notFound(err error) bool { return status.Code(err) == codes.NotFound }

func get[T any](ctx context.Context, c *firestore.Client, col, id string, setID func(*T, string)) (T, error) {
	var v T
	d, err := c.Collection(col).Doc(id).Get(ctx)
	if notFound(err) {
		return v, ErrNotFound
	}
	if err != nil {
		return v, err
	}
	if err := d.DataTo(&v); err != nil {
		return v, err
	}
	setID(&v, d.Ref.ID)
	return v, nil
}

func all[T any](it *firestore.DocumentIterator, setID func(*T, string)) ([]T, error) {
	defer it.Stop()
	var out []T
	for {
		d, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		var v T
		if err := d.DataTo(&v); err != nil {
			return nil, err
		}
		setID(&v, d.Ref.ID)
		out = append(out, v)
	}
}

func setUserID(u *model.User, id string)         { u.ID = id }
func setPersonID(p *model.Person, id string)     { p.ID = id }
func setRecordID(r *model.Record, id string)     { r.ID = id }
func setRxID(x *model.Prescription, id string)   { x.ID = id }
func setDocumentID(d *model.Document, id string) { d.ID = id }
func setSessionID(x *model.Session, id string)   { x.ID = id }
func setAuditID(a *model.AuditEntry, id string)  { a.ID = id }
func noID(*model.MetricDay, string)              {}

// ---- usuarios

func (s *Firestore) CountUsers(ctx context.Context) (int, error) {
	res, err := s.c.Collection(colUsers).NewAggregationQuery().WithCount("n").Get(ctx)
	if err != nil {
		return 0, err
	}
	return int(aggInt(res["n"])), nil
}

func (s *Firestore) ListUsers(ctx context.Context) ([]model.User, error) {
	return all(s.c.Collection(colUsers).OrderBy("username", firestore.Asc).Documents(ctx), setUserID)
}

func (s *Firestore) GetUser(ctx context.Context, id string) (model.User, error) {
	return get(ctx, s.c, colUsers, id, setUserID)
}

func (s *Firestore) GetUserByUsername(ctx context.Context, username string) (model.User, error) {
	us, err := all(s.c.Collection(colUsers).Where("username", "==", strings.ToLower(username)).Limit(1).Documents(ctx), setUserID)
	if err != nil {
		return model.User{}, err
	}
	if len(us) == 0 {
		return model.User{}, ErrNotFound
	}
	return us[0], nil
}

func (s *Firestore) CreateUser(ctx context.Context, u model.User) (model.User, error) {
	u.Username = strings.ToLower(u.Username)
	u.ID, u.CreatedAt = NewID(), now()
	// Unicidad del username: un documento índice con ID = username, creado en la misma transacción.
	err := s.c.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		idx := s.c.Collection("usernames").Doc(u.Username)
		if err := tx.Create(idx, map[string]string{"user_id": u.ID}); err != nil {
			return err
		}
		return tx.Create(s.c.Collection(colUsers).Doc(u.ID), u)
	})
	if status.Code(err) == codes.AlreadyExists {
		return u, ErrConflict
	}
	return u, err
}

func (s *Firestore) UpdateUser(ctx context.Context, u model.User) error {
	_, err := s.c.Collection(colUsers).Doc(u.ID).Set(ctx, u)
	return err
}

func (s *Firestore) DeleteUser(ctx context.Context, id string) error {
	u, err := s.GetUser(ctx, id)
	if err != nil {
		return err
	}
	if err := s.DeleteUserSessions(ctx, id); err != nil {
		return err
	}
	if _, err := s.c.Collection("usernames").Doc(u.Username).Delete(ctx); err != nil {
		return err
	}
	_, err = s.c.Collection(colUsers).Doc(id).Delete(ctx)
	return err
}

// ---- sesiones

func (s *Firestore) CreateSession(ctx context.Context, x model.Session) error {
	_, err := s.c.Collection(colSessions).Doc(x.ID).Set(ctx, x)
	return err
}

func (s *Firestore) GetSession(ctx context.Context, id string) (model.Session, error) {
	return get(ctx, s.c, colSessions, id, setSessionID)
}

func (s *Firestore) DeleteSession(ctx context.Context, id string) error {
	_, err := s.c.Collection(colSessions).Doc(id).Delete(ctx)
	return err
}

func (s *Firestore) DeleteUserSessions(ctx context.Context, userID string) error {
	return s.deleteWhere(ctx, s.c.Collection(colSessions).Where("user_id", "==", userID))
}

// deleteWhere borra todos los documentos de una consulta en lotes.
func (s *Firestore) deleteWhere(ctx context.Context, q firestore.Query) error {
	for {
		docs, err := q.Limit(400).Documents(ctx).GetAll()
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return nil
		}
		bw := s.c.BulkWriter(ctx)
		for _, d := range docs {
			if _, err := bw.Delete(d.Ref); err != nil {
				return err
			}
		}
		bw.End()
	}
}

// ---- personas

func (s *Firestore) ListPersons(ctx context.Context, userID string) ([]model.Person, error) {
	ps, err := all(s.c.Collection(colPersons).Where("members", "array-contains", userID).Documents(ctx), setPersonID)
	if err != nil {
		return nil, err
	}
	sortPersons(ps)
	return ps, nil
}

func sortPersons(ps []model.Person) {
	for i := 1; i < len(ps); i++ {
		for j := i; j > 0 && ps[j].CreatedAt.Before(ps[j-1].CreatedAt); j-- {
			ps[j], ps[j-1] = ps[j-1], ps[j]
		}
	}
}

func (s *Firestore) GetPerson(ctx context.Context, id string) (model.Person, error) {
	return get(ctx, s.c, colPersons, id, setPersonID)
}

func (s *Firestore) CreatePerson(ctx context.Context, p model.Person) (model.Person, error) {
	p.ID, p.CreatedAt, p.UpdatedAt = NewID(), now(), now()
	_, err := s.c.Collection(colPersons).Doc(p.ID).Set(ctx, p)
	return p, err
}

func (s *Firestore) UpdatePerson(ctx context.Context, p model.Person) error {
	p.UpdatedAt = now()
	_, err := s.c.Collection(colPersons).Doc(p.ID).Set(ctx, p)
	return err
}

func (s *Firestore) DeletePerson(ctx context.Context, id string) error {
	for _, col := range []string{colRecords, colRx, colDocuments, colMetrics} {
		if err := s.deleteWhere(ctx, s.c.Collection(col).Where("person_id", "==", id)); err != nil {
			return err
		}
	}
	_, err := s.c.Collection(colPersons).Doc(id).Delete(ctx)
	return err
}

// ---- registros

func (s *Firestore) ListRecords(ctx context.Context, personID string) ([]model.Record, error) {
	rs, err := all(s.c.Collection(colRecords).Where("person_id", "==", personID).Documents(ctx), setRecordID)
	if err != nil {
		return nil, err
	}
	SortRecords(rs)
	return rs, nil
}

func (s *Firestore) GetRecord(ctx context.Context, id string) (model.Record, error) {
	return get(ctx, s.c, colRecords, id, setRecordID)
}

func (s *Firestore) CreateRecord(ctx context.Context, r model.Record) (model.Record, error) {
	r.ID, r.CreatedAt, r.UpdatedAt = NewID(), now(), now()
	_, err := s.c.Collection(colRecords).Doc(r.ID).Set(ctx, r)
	return r, err
}

func (s *Firestore) UpdateRecord(ctx context.Context, r model.Record) error {
	r.UpdatedAt = now()
	_, err := s.c.Collection(colRecords).Doc(r.ID).Set(ctx, r)
	return err
}

func (s *Firestore) DeleteRecord(ctx context.Context, id string) error {
	_, err := s.c.Collection(colRecords).Doc(id).Delete(ctx)
	return err
}

// ---- recetas

func (s *Firestore) ListPrescriptions(ctx context.Context, personID string) ([]model.Prescription, error) {
	xs, err := all(s.c.Collection(colRx).Where("person_id", "==", personID).Documents(ctx), setRxID)
	if err != nil {
		return nil, err
	}
	SortPrescriptions(xs)
	return xs, nil
}

func (s *Firestore) GetPrescription(ctx context.Context, id string) (model.Prescription, error) {
	return get(ctx, s.c, colRx, id, setRxID)
}

func (s *Firestore) CreatePrescription(ctx context.Context, x model.Prescription) (model.Prescription, error) {
	x.ID, x.CreatedAt, x.UpdatedAt = NewID(), now(), now()
	_, err := s.c.Collection(colRx).Doc(x.ID).Set(ctx, x)
	return x, err
}

func (s *Firestore) UpdatePrescription(ctx context.Context, x model.Prescription) error {
	x.UpdatedAt = now()
	_, err := s.c.Collection(colRx).Doc(x.ID).Set(ctx, x)
	return err
}

func (s *Firestore) DeletePrescription(ctx context.Context, id string) error {
	_, err := s.c.Collection(colRx).Doc(id).Delete(ctx)
	return err
}

// ---- documentos

func (s *Firestore) ListDocuments(ctx context.Context, personID string) ([]model.Document, error) {
	ds, err := all(s.c.Collection(colDocuments).Where("person_id", "==", personID).Documents(ctx), setDocumentID)
	if err != nil {
		return nil, err
	}
	SortDocuments(ds)
	return ds, nil
}

func (s *Firestore) GetDocument(ctx context.Context, id string) (model.Document, error) {
	return get(ctx, s.c, colDocuments, id, setDocumentID)
}

func (s *Firestore) CreateDocument(ctx context.Context, d model.Document) (model.Document, error) {
	if d.ID == "" {
		d.ID = NewID()
	}
	d.CreatedAt = now()
	_, err := s.c.Collection(colDocuments).Doc(d.ID).Set(ctx, d)
	return d, err
}

func (s *Firestore) UpdateDocument(ctx context.Context, d model.Document) error {
	_, err := s.c.Collection(colDocuments).Doc(d.ID).Set(ctx, d)
	return err
}

func (s *Firestore) DeleteDocument(ctx context.Context, id string) error {
	_, err := s.c.Collection(colDocuments).Doc(id).Delete(ctx)
	return err
}

// ---- métricas

func (s *Firestore) ListMetricDays(ctx context.Context, personID, from, to string) ([]model.MetricDay, error) {
	// Rango sobre un único campo ("key" = persona|fecha): índice automático.
	q := s.c.Collection(colMetrics).
		Where("key", ">=", model.MetricKey(personID, from)).
		Where("key", "<=", model.MetricKey(personID, to)).
		OrderBy("key", firestore.Asc)
	return all(q.Documents(ctx), noID)
}

func (s *Firestore) UpsertMetricDays(ctx context.Context, days []model.MetricDay) error {
	bw := s.c.BulkWriter(ctx)
	var jobs []*firestore.BulkWriterJob
	for _, d := range days {
		key := model.MetricKey(d.PersonID, d.Date)
		upd := map[string]any{"person_id": d.PersonID, "date": d.Date, "key": key}
		vals, srcs := map[string]any{}, map[string]any{}
		for k, v := range d.Values {
			vals[k] = v
			srcs[k] = d.Sources[k]
		}
		upd["values"], upd["sources"] = vals, srcs
		// MergeAll combina mapas anidados: pisa solo los tipos que vienen.
		j, err := bw.Set(s.c.Collection(colMetrics).Doc(docID(key)), upd, firestore.MergeAll)
		if err != nil {
			return err
		}
		jobs = append(jobs, j)
	}
	bw.End()
	for _, j := range jobs {
		if _, err := j.Results(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Firestore) DeleteMetric(ctx context.Context, personID, date, metric string) error {
	ref := s.c.Collection(colMetrics).Doc(docID(model.MetricKey(personID, date)))
	_, err := ref.Update(ctx, []firestore.Update{
		{FieldPath: firestore.FieldPath{"values", metric}, Value: firestore.Delete},
		{FieldPath: firestore.FieldPath{"sources", metric}, Value: firestore.Delete},
	})
	if notFound(err) {
		return ErrNotFound
	}
	return err
}

// docID convierte la clave en un ID válido ("/" no está permitido).
func docID(key string) string { return strings.ReplaceAll(key, "/", "_") }

// ---- auditoría

func (s *Firestore) AddAudit(ctx context.Context, e model.AuditEntry) error {
	e.ID = NewID()
	_, err := s.c.Collection(colAudit).Doc(e.ID).Set(ctx, e)
	return err
}

func (s *Firestore) ListAudit(ctx context.Context, limit int) ([]model.AuditEntry, error) {
	return all(s.c.Collection(colAudit).OrderBy("time", firestore.Desc).Limit(limit).Documents(ctx), setAuditID)
}

func (s *Firestore) DocumentStats(ctx context.Context) (int, int64, error) {
	res, err := s.c.Collection(colDocuments).NewAggregationQuery().WithCount("n").WithSum("size", "bytes").Get(ctx)
	if err != nil {
		return 0, 0, err
	}
	return int(aggInt(res["n"])), aggInt(res["bytes"]), nil
}

// aggInt lee un resultado de agregación (int64 o *firestorepb.Value).
func aggInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	case interface{ GetIntegerValue() int64 }:
		if f, ok := v.(interface{ GetDoubleValue() float64 }); ok && x.GetIntegerValue() == 0 {
			return int64(f.GetDoubleValue())
		}
		return x.GetIntegerValue()
	}
	return 0
}

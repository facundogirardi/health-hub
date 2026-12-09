// Package store persiste los datos: en memoria con archivo JSON (local y tests) o en
// Firestore (GCP).
package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/facundogirardi/health-hub/internal/model"
)

// Errores comunes.
var (
	ErrNotFound = errors.New("no encontrado")
	ErrConflict = errors.New("ya existe")
)

// Store abstrae la persistencia.
type Store interface {
	// Usuarios
	CountUsers(ctx context.Context) (int, error)
	ListUsers(ctx context.Context) ([]model.User, error)
	GetUser(ctx context.Context, id string) (model.User, error)
	GetUserByUsername(ctx context.Context, username string) (model.User, error)
	CreateUser(ctx context.Context, u model.User) (model.User, error) // ErrConflict si el username existe
	UpdateUser(ctx context.Context, u model.User) error
	DeleteUser(ctx context.Context, id string) error

	// Sesiones
	CreateSession(ctx context.Context, s model.Session) error
	GetSession(ctx context.Context, id string) (model.Session, error)
	DeleteSession(ctx context.Context, id string) error
	DeleteUserSessions(ctx context.Context, userID string) error

	// Personas
	ListPersons(ctx context.Context, userID string) ([]model.Person, error)
	GetPerson(ctx context.Context, id string) (model.Person, error)
	CreatePerson(ctx context.Context, p model.Person) (model.Person, error)
	UpdatePerson(ctx context.Context, p model.Person) error
	DeletePerson(ctx context.Context, id string) error // borra también registros, recetas, documentos y métricas

	// Historia clínica
	ListRecords(ctx context.Context, personID string) ([]model.Record, error)
	GetRecord(ctx context.Context, id string) (model.Record, error)
	CreateRecord(ctx context.Context, r model.Record) (model.Record, error)
	UpdateRecord(ctx context.Context, r model.Record) error
	DeleteRecord(ctx context.Context, id string) error

	// Recetas
	ListPrescriptions(ctx context.Context, personID string) ([]model.Prescription, error)
	GetPrescription(ctx context.Context, id string) (model.Prescription, error)
	CreatePrescription(ctx context.Context, p model.Prescription) (model.Prescription, error)
	UpdatePrescription(ctx context.Context, p model.Prescription) error
	DeletePrescription(ctx context.Context, id string) error

	// Documentos
	ListDocuments(ctx context.Context, personID string) ([]model.Document, error)
	GetDocument(ctx context.Context, id string) (model.Document, error)
	CreateDocument(ctx context.Context, d model.Document) (model.Document, error)
	UpdateDocument(ctx context.Context, d model.Document) error
	DeleteDocument(ctx context.Context, id string) error
	// DocumentStats devuelve la cantidad y el tamaño total de todos los documentos.
	DocumentStats(ctx context.Context) (count int, bytes int64, err error)

	// Métricas: un documento por persona y día. from/to inclusive (AAAA-MM-DD).
	ListMetricDays(ctx context.Context, personID, from, to string) ([]model.MetricDay, error)
	// UpsertMetricDays combina los valores con los existentes (pisa por tipo).
	UpsertMetricDays(ctx context.Context, days []model.MetricDay) error
	DeleteMetric(ctx context.Context, personID, date, metric string) error

	// Auditoría
	AddAudit(ctx context.Context, e model.AuditEntry) error
	ListAudit(ctx context.Context, limit int) ([]model.AuditEntry, error)

	Close() error
}

// NewID genera un ID aleatorio.
func NewID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

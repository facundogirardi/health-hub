// Package model define las entidades de la aplicación.
package model

import (
	"slices"
	"time"
)

// Roles de usuario.
const (
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// User es una cuenta que puede iniciar sesión.
type User struct {
	ID           string    `json:"id" firestore:"-"`
	Username     string    `json:"username" firestore:"username"`
	DisplayName  string    `json:"display_name" firestore:"display_name"`
	Role         string    `json:"role" firestore:"role"`
	PasswordHash string    `json:"-" firestore:"password_hash"`
	Disabled     bool      `json:"disabled" firestore:"disabled"`
	MustChange   bool      `json:"must_change_password" firestore:"must_change"`
	CreatedAt    time.Time `json:"created_at" firestore:"created_at"`
	LastLogin    time.Time `json:"last_login,omitzero" firestore:"last_login"`
}

// Session es una sesión iniciada. El ID es el hash SHA-256 del token de la cookie:
// si alguien lee la base, no puede usar las sesiones.
type Session struct {
	ID        string    `firestore:"-"`
	UserID    string    `firestore:"user_id"`
	CreatedAt time.Time `firestore:"created_at"`
	ExpiresAt time.Time `firestore:"expires_at"`
	IP        string    `firestore:"ip"`
	UserAgent string    `firestore:"user_agent"`
}

// Contact es un contacto de emergencia.
type Contact struct {
	Name     string `json:"name" firestore:"name"`
	Relation string `json:"relation" firestore:"relation"`
	Phone    string `json:"phone" firestore:"phone"`
}

// Medication es un medicamento de uso habitual.
type Medication struct {
	Name  string `json:"name" firestore:"name"`
	Dose  string `json:"dose" firestore:"dose"`
	Notes string `json:"notes" firestore:"notes"`
}

// Person es un paciente: el propio usuario, un hijo, un padre... Una persona puede
// estar compartida con varios usuarios (Members).
type Person struct {
	ID            string       `json:"id" firestore:"-"`
	Name          string       `json:"name" firestore:"name"`
	Relation      string       `json:"relation" firestore:"relation"` // yo, hijo/a, madre...
	BirthDate     string       `json:"birth_date" firestore:"birth_date"`
	Sex           string       `json:"sex" firestore:"sex"`
	BloodType     string       `json:"blood_type" firestore:"blood_type"`
	DocumentID    string       `json:"document_id" firestore:"document_id"` // DNI
	Insurance     string       `json:"insurance" firestore:"insurance"`     // obra social / prepaga
	InsuranceID   string       `json:"insurance_id" firestore:"insurance_id"`
	HeightCm      float64      `json:"height_cm" firestore:"height_cm"`
	Allergies     []string     `json:"allergies" firestore:"allergies"`
	Conditions    []string     `json:"conditions" firestore:"conditions"`
	Medications   []Medication `json:"medications" firestore:"medications"`
	Contacts      []Contact    `json:"contacts" firestore:"contacts"`
	Notes         string       `json:"notes" firestore:"notes"`
	Color         string       `json:"color" firestore:"color"`
	Members       []string     `json:"members" firestore:"members"` // IDs de usuario con acceso
	OwnerID       string       `json:"owner_id" firestore:"owner_id"`
	CreatedAt     time.Time    `json:"created_at" firestore:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at" firestore:"updated_at"`
	DocumentCount int          `json:"document_count" firestore:"-"`
	RecordCount   int          `json:"record_count" firestore:"-"`
}

// HasMember indica si el usuario tiene acceso a la persona.
func (p *Person) HasMember(userID string) bool { return slices.Contains(p.Members, userID) }

// Tipos de registro clínico.
var RecordTypes = []string{"consulta", "estudio", "laboratorio", "imagen", "vacuna", "cirugia", "internacion", "receta", "urgencia", "otro"}

// Record es un evento de la historia clínica.
type Record struct {
	ID           string    `json:"id" firestore:"-"`
	PersonID     string    `json:"person_id" firestore:"person_id"`
	Date         string    `json:"date" firestore:"date"` // AAAA-MM-DD
	Type         string    `json:"type" firestore:"type"`
	Title        string    `json:"title" firestore:"title"`
	Professional string    `json:"professional" firestore:"professional"`
	Specialty    string    `json:"specialty" firestore:"specialty"`
	Institution  string    `json:"institution" firestore:"institution"`
	Diagnosis    string    `json:"diagnosis" firestore:"diagnosis"`
	Notes        string    `json:"notes" firestore:"notes"`
	Tags         []string  `json:"tags" firestore:"tags"`
	DocumentIDs  []string  `json:"document_ids" firestore:"document_ids"`
	CreatedBy    string    `json:"created_by" firestore:"created_by"`
	CreatedAt    time.Time `json:"created_at" firestore:"created_at"`
	UpdatedAt    time.Time `json:"updated_at" firestore:"updated_at"`
}

// Categorías de documento.
var DocumentCategories = []string{"estudio", "laboratorio", "imagen", "receta", "informe", "certificado", "vacunas", "otro"}

// Document es un archivo subido (PDF o imagen).
type Document struct {
	ID          string    `json:"id" firestore:"-"`
	PersonID    string    `json:"person_id" firestore:"person_id"`
	RecordID    string    `json:"record_id,omitempty" firestore:"record_id"`
	Filename    string    `json:"filename" firestore:"filename"`
	ContentType string    `json:"content_type" firestore:"content_type"`
	Size        int64     `json:"size" firestore:"size"`
	SHA256      string    `json:"sha256" firestore:"sha256"`
	Category    string    `json:"category" firestore:"category"`
	Date        string    `json:"date" firestore:"date"` // fecha del estudio, no de la subida
	Description string    `json:"description" firestore:"description"`
	BlobKey     string    `json:"-" firestore:"blob_key"`
	UploadedBy  string    `json:"uploaded_by" firestore:"uploaded_by"`
	CreatedAt   time.Time `json:"created_at" firestore:"created_at"`
}

// MetricDay agrupa las métricas de una persona en un día (un documento por día
// ahorra lecturas y escrituras en Firestore).
type MetricDay struct {
	PersonID string             `json:"person_id" firestore:"person_id"`
	Date     string             `json:"date" firestore:"date"` // AAAA-MM-DD
	Values   map[string]float64 `json:"values" firestore:"values"`
	Sources  map[string]string  `json:"sources" firestore:"sources"` // origen de cada valor
	Key      string             `json:"-" firestore:"key"`           // personID|fecha, para consultar por rango
}

// MetricKey arma la clave ordenable de un día.
func MetricKey(personID, date string) string { return personID + "|" + date }

// AuditEntry registra una acción relevante.
type AuditEntry struct {
	ID       string    `json:"id" firestore:"-"`
	Time     time.Time `json:"time" firestore:"time"`
	UserID   string    `json:"user_id" firestore:"user_id"`
	Username string    `json:"username" firestore:"username"`
	Action   string    `json:"action" firestore:"action"`
	Target   string    `json:"target" firestore:"target"`
	IP       string    `json:"ip" firestore:"ip"`
}

// Tipos de medicamento: con receta o de venta libre (aspirinetas, ibuprofeno…). Los de venta
// libre no tienen vigencia ni aviso para pedir receta, pero sí stock y aviso para comprar.
const (
	KindRx  = "receta"
	KindOTC = "venta_libre"
)

// Pickup es un retiro de la farmacia (receta) o una compra (venta libre). Si trae Pills, se
// sumaron al stock el día que se cargó.
type Pickup struct {
	ID        string    `json:"id" firestore:"id"`
	Date      string    `json:"date" firestore:"date"` // AAAA-MM-DD
	Pharmacy  string    `json:"pharmacy" firestore:"pharmacy"`
	Quantity  string    `json:"quantity" firestore:"quantity"` // ej.: 2 cajas
	Pills     float64   `json:"pills" firestore:"pills"`       // pastillas sumadas al stock
	Price     float64   `json:"price" firestore:"price"`       // lo que se pagó (opcional)
	Notes     string    `json:"notes" firestore:"notes"`
	By        string    `json:"by" firestore:"by"` // usuario que lo cargó
	CreatedAt time.Time `json:"created_at" firestore:"created_at"`
}

// Intake es una toma registrada con el botón «Tomé»: descontó Pills del stock.
type Intake struct {
	ID    string    `json:"id" firestore:"id"`
	Date  string    `json:"date" firestore:"date"` // AAAA-MM-DD (Argentina)
	Time  string    `json:"time" firestore:"time"` // horario de la toma (HH:MM) o vacío si no tiene alarmas
	Pills float64   `json:"pills" firestore:"pills"`
	By    string    `json:"by" firestore:"by"`
	At    time.Time `json:"at" firestore:"at"`
}

// ScheduleSlot es un horario de toma: cuántas pastillas (½, 1, 1½…) y si suena la alarma.
type ScheduleSlot struct {
	Time  string  `json:"time" firestore:"time"`   // HH:MM
	Pills float64 `json:"pills" firestore:"pills"` // 0 = no se cuenta para el stock
	Alarm bool    `json:"alarm" firestore:"alarm"` // suena en los teléfonos con la app
}

// Dose es una toma que corresponde hoy y si ya se registró.
type Dose struct {
	Time     string  `json:"time"`
	Pills    float64 `json:"pills"`
	Taken    bool    `json:"taken"` // marcada con «Tomé»
	Auto     bool    `json:"auto"`  // pasó su horario sin marcar: se descontó sola
	Due      bool    `json:"due"`   // ya llegó su horario
	IntakeID string  `json:"intake_id"`
	By       string  `json:"by"`
}

// Prescription es una receta cargada a mano: qué medicamento, cómo tomarlo, la vigencia
// y los avisos. Las alarmas de toma (Alarms) las programa cada teléfono con la app.
// Con Kind = venta_libre es un medicamento sin receta: ValidFrom/ValidTo pueden quedar vacíos.
type Prescription struct {
	ID            string         `json:"id" firestore:"-"`
	PersonID      string         `json:"person_id" firestore:"person_id"`
	Kind          string         `json:"kind" firestore:"kind"`                 // receta (o vacío, las viejas) o venta_libre
	Suspended     bool           `json:"suspended" firestore:"suspended"`       // ya no se toma: sin alarmas ni avisos
	Pickups       []Pickup       `json:"pickups" firestore:"pickups"`           // historial de retiros / compras
	Intakes       []Intake       `json:"intakes" firestore:"intakes"`           // tomas registradas (últimos 30 días)
	Medication    string         `json:"medication" firestore:"medication"`     // nombre comercial
	Drug          string         `json:"drug" firestore:"drug"`                 // droga / principio activo
	Presentation  string         `json:"presentation" firestore:"presentation"` // ej.: comprimidos 10 mg x 30
	Dose          string         `json:"dose" firestore:"dose"`                 // ej.: 1 comprimido
	Instructions  string         `json:"instructions" firestore:"instructions"` // cómo tomarla
	Quantity      string         `json:"quantity" firestore:"quantity"`         // cantidad recetada (cajas)
	Professional  string         `json:"professional" firestore:"professional"`
	ValidFrom     string         `json:"valid_from" firestore:"valid_from"`         // AAAA-MM-DD
	ValidTo       string         `json:"valid_to" firestore:"valid_to"`             // AAAA-MM-DD
	TreatmentFrom string         `json:"treatment_from" firestore:"treatment_from"` // AAAA-MM-DD (inicio de toma opcional)
	TreatmentTo   string         `json:"treatment_to" firestore:"treatment_to"`     // AAAA-MM-DD (fin de toma opcional)
	Chronic       bool           `json:"chronic" firestore:"chronic"`               // tratamiento prolongado: hay que renovar
	Schedule      []ScheduleSlot `json:"schedule" firestore:"schedule"`             // horarios de toma con su cantidad y alarma
	Alarms        []string       `json:"alarms" firestore:"alarms"`                 // horarios con alarma HH:MM (derivado de Schedule)
	Weekdays      []int          `json:"weekdays" firestore:"weekdays"`             // 1=lunes … 7=domingo; vacío = todos
	RemindDays    int            `json:"remind_days" firestore:"remind_days"`       // aviso N días antes de RemindRef; 0 = sin aviso
	RemindRef     string         `json:"remind_ref" firestore:"remind_ref"`         // "hasta" (fin de vigencia) o "desde"
	Notes         string         `json:"notes" firestore:"notes"`
	DocumentIDs   []string       `json:"document_ids" firestore:"document_ids"` // foto o PDF de la receta

	// Stock de pastillas: cuántas había el día StockDate y cuántas se toman por día de toma.
	// Con eso se estima cuándo se terminan y se avisa StockAlertDays antes (0 = sin aviso).
	PillsStock     float64   `json:"pills_stock" firestore:"pills_stock"`
	PillsPerDay    float64   `json:"pills_per_day" firestore:"pills_per_day"`
	StockDate      string    `json:"stock_date" firestore:"stock_date"` // AAAA-MM-DD
	StockAt        time.Time `json:"stock_at" firestore:"stock_at"`     // momento del conteo (vacío en los viejos: fin de StockDate)
	StockAlertDays int       `json:"stock_alert_days" firestore:"stock_alert_days"`
	CreatedBy      string    `json:"created_by" firestore:"created_by"`
	CreatedAt      time.Time `json:"created_at" firestore:"created_at"`
	UpdatedAt      time.Time `json:"updated_at" firestore:"updated_at"`

	// Calculados al responder.
	Status     string `json:"status" firestore:"-"`      // futura, vigente, vencida, suspendida
	PickedUp   bool   `json:"picked_up" firestore:"-"`   // tiene al menos un retiro / compra
	LastPickup string `json:"last_pickup" firestore:"-"` // fecha del último
	RemindOn   string `json:"remind_on" firestore:"-"`   // fecha del aviso para pedir otra receta
	RemindDue  bool   `json:"remind_due" firestore:"-"`  // ya pasó la fecha del aviso y la receta no venció

	PillsLeft     float64 `json:"pills_left" firestore:"-"`     // estimado para hoy
	RunsOutOn     string  `json:"runs_out_on" firestore:"-"`    // primer día sin pastillas suficientes
	StockAlertOn  string  `json:"stock_alert_on" firestore:"-"` // fecha del aviso de stock
	StockDue      bool    `json:"stock_due" firestore:"-"`      // ya pasó la fecha del aviso de stock
	DosesToday    []Dose  `json:"doses_today" firestore:"-"`    // tomas de hoy (vacío si hoy no toca)
	TreatmentDays int     `json:"treatment_days" firestore:"-"` // duración en días del tratamiento (inclusivo)
	HasNextRx     bool    `json:"has_next_rx" firestore:"-"`    // existe otra receta posterior para el mismo medicamento
	NeedsRenewal  bool    `json:"needs_renewal" firestore:"-"`  // tratamiento crónico sin receta posterior cargada
}

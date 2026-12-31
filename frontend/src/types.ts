export interface User {
  id: string;
  username: string;
  display_name: string;
  role: "admin" | "member";
  disabled: boolean;
  must_change_password: boolean;
  created_at: string;
  last_login?: string;
}

export interface Medication { name: string; dose: string; notes: string }
export interface Contact { name: string; relation: string; phone: string }

export interface Person {
  id: string;
  name: string;
  relation: string;
  birth_date: string;
  sex: string;
  blood_type: string;
  document_id: string;
  insurance: string;
  insurance_id: string;
  height_cm: number;
  allergies: string[] | null;
  conditions: string[] | null;
  medications: Medication[] | null;
  contacts: Contact[] | null;
  notes: string;
  color: string;
  members: string[];
  owner_id: string;
  created_at: string;
  updated_at: string;
}

export interface HealthRecord {
  id: string;
  person_id: string;
  date: string;
  type: string;
  title: string;
  professional: string;
  specialty: string;
  institution: string;
  diagnosis: string;
  notes: string;
  tags: string[] | null;
  document_ids: string[] | null;
  created_at: string;
}

export interface Prescription {
  id: string;
  person_id: string;
  medication: string;
  drug: string;
  presentation: string;
  dose: string;
  instructions: string;
  quantity: string;
  professional: string;
  valid_from: string;
  valid_to: string;
  treatment_from?: string;
  treatment_to?: string;
  treatment_days?: number;
  has_next_rx?: boolean;
  needs_renewal?: boolean;
  chronic: boolean;
  /** Horarios de toma con su cantidad (½, 1…) y si suena la alarma. */
  schedule: ScheduleSlot[];
  /** Horarios con alarma (salen de schedule). */
  alarms: string[];
  weekdays: number[];
  remind_days: number;
  remind_ref: "hasta" | "desde";
  notes: string;
  document_ids: string[];
  created_at: string;
  status: "futura" | "vigente" | "vencida" | "suspendida";
  remind_on: string;
  remind_due: boolean;
  pills_stock: number;
  pills_per_day: number;
  stock_date: string;
  stock_alert_days: number;
  pills_left: number;
  runs_out_on: string;
  stock_alert_on: string;
  stock_due: boolean;
  /** receta o venta libre (aspirinetas, ibuprofeno…): sin vigencia ni aviso de receta, con stock. */
  kind: "receta" | "venta_libre";
  /** Ya no se toma: sin alarmas ni avisos. */
  suspended: boolean;
  pickups: Pickup[];
  picked_up: boolean;
  last_pickup: string;
  /** Tomas de hoy (vacío si hoy no toca): se marcan con «Tomé» y descuentan del stock. */
  doses_today: Dose[];
}

export interface ScheduleSlot {
  time: string;
  pills: number;
  alarm: boolean;
}

export interface Dose {
  time: string;
  pills: number;
  /** Marcada con «Tomé». */
  taken: boolean;
  /** Pasó su horario sin marcar: el sistema la descontó sola. */
  auto: boolean;
  /** Ya llegó su horario. */
  due: boolean;
  intake_id: string;
  by: string;
}

/** Retiro de la farmacia (receta) o compra (venta libre). */
export interface Pickup {
  id: string;
  date: string;
  pharmacy: string;
  quantity: string;
  pills: number;
  price: number;
  notes: string;
  by: string;
  created_at: string;
}

export interface Doc {
  id: string;
  person_id: string;
  record_id?: string;
  filename: string;
  content_type: string;
  size: number;
  category: string;
  date: string;
  description: string;
  created_at: string;
}

export interface MetricType {
  key: string;
  label: string;
  unit: string;
  group: string;
  agg: "sum" | "avg";
  min: number;
  max: number;
}

export interface MetricDay {
  person_id: string;
  date: string;
  values: Record<string, number>;
  sources: Record<string, string>;
}

export interface Stat {
  metric: string;
  last: number;
  last_date: string;
  avg_7d: number;
  avg_30d: number;
  avg_prev_30d: number;
  trend_pct: number;
  count: number;
  min: number;
  max: number;
  days_30d: number;
}

export interface Meta {
  version: string;
  metric_types: MetricType[];
  record_types: string[];
  document_categories: string[];
  max_upload_mb: number;
  min_password: number;
}

export interface Overview {
  person: Person;
  age_years: number | null;
  bmi: number | null;
  record_count: number;
  document_count: number;
  document_bytes: number;
  records_by_type: Record<string, number>;
  recent_records: HealthRecord[];
  recent_documents: Doc[];
  metric_stats: Stat[];
  series_90d: MetricDay[];
  prescriptions: Prescription[];
}

export interface ImportResult {
  files: string[];
  days: number;
  values: number;
  by_metric: Record<string, number>;
  skipped: number;
  from: string;
  to: string;
  warnings?: string[];
}

export interface Member { id: string; username: string; display_name: string; owner: boolean }

export interface AuditEntry { id: string; time: string; user_id: string; username: string; action: string; target: string; ip: string }

export interface AdminOverview {
  version: string;
  users: number;
  active_users_30d: number;
  documents: number;
  document_bytes: number;
  storage_limit_bytes: number;
  audit: AuditEntry[];
  app: {
    uptime: string;
    requests: number;
    errors: number;
    p50_ms: number;
    p95_ms: number;
    p99_ms: number;
    routes: { route: string; count: number; errors: number; client_errors: number; avg_ms: number }[];
    events: Record<string, number>;
  };
}

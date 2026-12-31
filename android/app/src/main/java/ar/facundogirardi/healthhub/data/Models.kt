package ar.facundogirardi.healthhub.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class User(
    val id: String = "",
    val username: String = "",
    @SerialName("display_name") val displayName: String = "",
    val role: String = "member",
    @SerialName("must_change_password") val mustChangePassword: Boolean = false,
    val disabled: Boolean = false,
    @SerialName("last_login") val lastLogin: String = "",
)

@Serializable
data class Medication(val name: String = "", val dose: String = "", val notes: String = "")

@Serializable
data class Contact(val name: String = "", val relation: String = "", val phone: String = "")

@Serializable
data class Person(
    val id: String = "",
    val name: String = "",
    val relation: String = "",
    @SerialName("birth_date") val birthDate: String = "",
    val sex: String = "",
    @SerialName("blood_type") val bloodType: String = "",
    @SerialName("document_id") val documentId: String = "",
    val insurance: String = "",
    @SerialName("insurance_id") val insuranceId: String = "",
    @SerialName("height_cm") val heightCm: Double = 0.0,
    val allergies: List<String>? = null,
    val conditions: List<String>? = null,
    val medications: List<Medication>? = null,
    val contacts: List<Contact>? = null,
    val notes: String = "",
)

@Serializable
data class HealthRecord(
    val id: String = "",
    val date: String = "",
    val type: String = "",
    val title: String = "",
    val professional: String = "",
    val specialty: String = "",
    val institution: String = "",
    val diagnosis: String = "",
    val notes: String = "",
    val tags: List<String>? = null,
    @SerialName("document_ids") val documentIds: List<String>? = null,
)

/** Receta cargada a mano. status, remind_on y remind_due los calcula el servidor. */
@Serializable
data class Prescription(
    val id: String = "",
    @SerialName("person_id") val personId: String = "",
    @SerialName("person_name") val personName: String = "",
    val medication: String = "",
    val drug: String = "",
    val presentation: String = "",
    val dose: String = "",
    val instructions: String = "",
    val quantity: String = "",
    val professional: String = "",
    @SerialName("valid_from") val validFrom: String = "",
    @SerialName("valid_to") val validTo: String = "",
    @SerialName("treatment_from") val treatmentFrom: String = "",
    @SerialName("treatment_to") val treatmentTo: String = "",
    @SerialName("treatment_days") val treatmentDays: Int = 0,
    @SerialName("has_next_rx") val hasNextRx: Boolean = false,
    @SerialName("needs_renewal") val needsRenewal: Boolean = false,
    val chronic: Boolean = false,
    /** Horarios de toma con su cantidad (½, 1…) y si suena la alarma. */
    val schedule: List<ScheduleSlot> = emptyList(),
    /** Horarios con alarma (salen de schedule). */
    val alarms: List<String> = emptyList(),
    val weekdays: List<Int> = emptyList(),
    @SerialName("remind_days") val remindDays: Int = 0,
    @SerialName("remind_ref") val remindRef: String = "hasta",
    val notes: String = "",
    @SerialName("document_ids") val documentIds: List<String> = emptyList(),
    val status: String = "",
    @SerialName("remind_on") val remindOn: String = "",
    @SerialName("remind_due") val remindDue: Boolean = false,
    @SerialName("pills_stock") val pillsStock: Double = 0.0,
    @SerialName("pills_per_day") val pillsPerDay: Double = 0.0,
    @SerialName("stock_date") val stockDate: String = "",
    @SerialName("stock_alert_days") val stockAlertDays: Int = 0,
    @SerialName("pills_left") val pillsLeft: Double = 0.0,
    @SerialName("runs_out_on") val runsOutOn: String = "",
    @SerialName("stock_alert_on") val stockAlertOn: String = "",
    @SerialName("stock_due") val stockDue: Boolean = false,
    /** receta o venta_libre (aspirinetas, ibuprofeno…): sin vigencia ni aviso de receta, con stock. */
    val kind: String = "receta",
    /** Ya no se toma: sin alarmas ni avisos. */
    val suspended: Boolean = false,
    val pickups: List<Pickup> = emptyList(),
    @SerialName("picked_up") val pickedUp: Boolean = false,
    @SerialName("last_pickup") val lastPickup: String = "",
    /** Tomas de hoy (vacío si hoy no toca): «Tomé» descuenta sus pastillas del stock. */
    @SerialName("doses_today") val dosesToday: List<Dose> = emptyList(),
) {
    val name: String get() = medication.ifBlank { drug }
    val isOtc: Boolean get() = kind == "venta_libre"
    /** Se está tomando: ni vencida ni suspendida. */
    val isActive: Boolean get() = status != "vencida" && status != "suspendida"
}

/** Horario de toma: cuántas pastillas y si suena la alarma en el teléfono. */
@Serializable
data class ScheduleSlot(
    val time: String = "",
    val pills: Double = 1.0,
    val alarm: Boolean = true,
)

/** Toma de hoy: horario (vacío si no tiene alarmas) y si ya se marcó «Tomé». */
@Serializable
data class Dose(
    val time: String = "",
    val pills: Double = 0.0,
    /** Marcada con «Tomé». */
    val taken: Boolean = false,
    /** Pasó su horario sin marcar: el sistema la descontó sola. */
    val auto: Boolean = false,
    /** Ya llegó su horario. */
    val due: Boolean = false,
    @SerialName("intake_id") val intakeId: String = "",
    val by: String = "",
)

/** Retiro de la farmacia (receta) o compra (venta libre). */
@Serializable
data class Pickup(
    val id: String = "",
    val date: String = "",
    val pharmacy: String = "",
    val quantity: String = "",
    val pills: Double = 0.0,
    val price: Double = 0.0,
    val notes: String = "",
    val by: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class PickupInput(
    val date: String,
    val pharmacy: String,
    val quantity: String,
    val pills: Double,
    val price: Double,
    val notes: String,
)

/** Lo que se manda al crear o modificar una receta. */
@Serializable
data class PrescriptionInput(
    val medication: String,
    val drug: String,
    val presentation: String,
    val dose: String,
    val instructions: String,
    val quantity: String,
    val professional: String,
    @SerialName("valid_from") val validFrom: String,
    @SerialName("valid_to") val validTo: String,
    @SerialName("treatment_from") val treatmentFrom: String? = null,
    @SerialName("treatment_to") val treatmentTo: String? = null,
    val chronic: Boolean,
    val alarms: List<String>,
    /** null: el servidor conserva los horarios si no cambian las alarmas ni las pastillas por día. */
    val schedule: List<ScheduleSlot>? = null,
    val weekdays: List<Int>,
    @SerialName("remind_days") val remindDays: Int,
    @SerialName("remind_ref") val remindRef: String,
    val notes: String,
    @SerialName("document_ids") val documentIds: List<String>,
    @SerialName("pills_stock") val pillsStock: Double? = null,
    @SerialName("pills_per_day") val pillsPerDay: Double? = null,
    @SerialName("stock_alert_days") val stockAlertDays: Int? = null,
    @SerialName("stock_counted") val stockCounted: Boolean = false,
    val kind: String? = null,
    val suspended: Boolean? = null,
)

@Serializable
data class Doc(
    val id: String = "",
    @SerialName("person_id") val personId: String = "",
    @SerialName("record_id") val recordId: String? = null,
    val filename: String = "",
    @SerialName("content_type") val contentType: String = "",
    val size: Long = 0,
    val category: String = "",
    val date: String = "",
    val description: String = "",
)

@Serializable
data class MetricType(
    val key: String = "",
    val label: String = "",
    val unit: String = "",
    val group: String = "",
    val agg: String = "avg",
    val min: Double = 0.0,
    val max: Double = 0.0,
)

@Serializable
data class MetricDay(
    val date: String = "",
    val values: Map<String, Double> = emptyMap(),
)

@Serializable
data class Stat(
    val metric: String = "",
    val last: Double = 0.0,
    @SerialName("last_date") val lastDate: String = "",
    @SerialName("avg_7d") val avg7d: Double = 0.0,
    @SerialName("avg_30d") val avg30d: Double = 0.0,
    @SerialName("trend_pct") val trendPct: Double = 0.0,
    val count: Int = 0,
)

@Serializable
data class Meta(
    val version: String = "",
    @SerialName("metric_types") val metricTypes: List<MetricType> = emptyList(),
    @SerialName("record_types") val recordTypes: List<String> = emptyList(),
    @SerialName("document_categories") val documentCategories: List<String> = emptyList(),
    @SerialName("max_upload_mb") val maxUploadMb: Int = 20,
    @SerialName("min_password") val minPassword: Int = 10,
)

@Serializable
data class Overview(
    val person: Person = Person(),
    @SerialName("age_years") val ageYears: Int? = null,
    val bmi: Double? = null,
    @SerialName("record_count") val recordCount: Int = 0,
    @SerialName("document_count") val documentCount: Int = 0,
    @SerialName("recent_records") val recentRecords: List<HealthRecord>? = null,
    @SerialName("metric_stats") val metricStats: List<Stat>? = null,
    @SerialName("series_90d") val series90d: List<MetricDay>? = null,
    val prescriptions: List<Prescription>? = null,
)

@Serializable
data class MetricsResponse(
    val from: String = "",
    val to: String = "",
    val days: List<MetricDay>? = null,
    val stats: List<Stat>? = null,
)

val RECORD_LABELS = mapOf(
    "consulta" to "Consulta", "estudio" to "Estudio", "laboratorio" to "Laboratorio", "imagen" to "Imagen",
    "vacuna" to "Vacuna", "cirugia" to "Cirugía", "internacion" to "Internación", "receta" to "Receta",
    "urgencia" to "Urgencia", "otro" to "Otro",
)

val CATEGORY_LABELS = mapOf(
    "estudio" to "Estudio", "laboratorio" to "Laboratorio", "imagen" to "Imagen", "receta" to "Receta",
    "informe" to "Informe", "certificado" to "Certificado", "vacunas" to "Vacunas", "otro" to "Otro",
)

@Serializable
data class AuditEntry(
    val id: String = "",
    val time: String = "",
    val username: String = "",
    val action: String = "",
    val target: String = "",
    val ip: String = "",
)

@Serializable
data class AppStats(
    val uptime: String = "",
    val requests: Long = 0,
    val errors: Long = 0,
    @SerialName("p50_ms") val p50Ms: Double = 0.0,
    @SerialName("p95_ms") val p95Ms: Double = 0.0,
    val events: Map<String, Long> = emptyMap(),
)

@Serializable
data class AdminOverview(
    val version: String = "",
    val users: Int = 0,
    @SerialName("active_users_30d") val activeUsers30d: Int = 0,
    val documents: Int = 0,
    @SerialName("document_bytes") val documentBytes: Long = 0,
    @SerialName("storage_limit_bytes") val storageLimitBytes: Long = 0,
    val audit: List<AuditEntry>? = null,
    val app: AppStats = AppStats(),
)

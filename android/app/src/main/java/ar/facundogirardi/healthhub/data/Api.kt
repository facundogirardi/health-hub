package ar.facundogirardi.healthhub.data

import android.content.Context
import androidx.core.content.edit
import ar.facundogirardi.healthhub.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.serializer
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit

/** Error HTTP de la API, con el mensaje que manda el backend. */
class ApiException(val code: Int, message: String) : Exception(message)

/**
 * Cliente de la API de health-hub. Usa la misma sesión que la web: una cookie HttpOnly que se
 * guarda en las preferencias privadas de la app (no salen del teléfono: allowBackup=false).
 */
class Api(context: Context) {
    private val prefs = context.getSharedPreferences("session", Context.MODE_PRIVATE)
    private val cacheDir = context.cacheDir

    val json = Json {
        ignoreUnknownKeys = true
        explicitNulls = false
        coerceInputValues = true
    }

    var server: String
        get() = prefs.getString("server", null) ?: BuildConfig.DEFAULT_SERVER
        set(value) = prefs.edit { putString("server", value.trim().trimEnd('/')) }

    // Para mandar JSON con todos los campos, aunque tengan el valor por defecto.
    private val out = Json { encodeDefaults = true }

    private val cookies = object : CookieJar {
        override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
            prefs.edit {
                for (c in cookies) {
                    if (c.expiresAt < System.currentTimeMillis() || c.value.isEmpty()) remove("cookie_${c.name}")
                    else putString("cookie_${c.name}", c.toString())
                }
            }
        }

        override fun loadForRequest(url: HttpUrl): List<Cookie> =
            prefs.all.filterKeys { it.startsWith("cookie_") }.values
                .mapNotNull { (it as? String)?.let { s -> Cookie.parse(url, s) } }
                .filter { it.expiresAt > System.currentTimeMillis() && it.matches(url) }
    }

    private val client = OkHttpClient.Builder()
        .cookieJar(cookies)
        .addInterceptor { chain ->
            // El backend rechaza pedidos sin este encabezado (protección CSRF).
            chain.proceed(chain.request().newBuilder().header("X-Requested-With", "health-hub").build())
        }
        .connectTimeout(20, TimeUnit.SECONDS)
        .readTimeout(90, TimeUnit.SECONDS)
        .writeTimeout(90, TimeUnit.SECONDS)
        .build()

    fun clearSession() = prefs.edit { prefs.all.keys.filter { it.startsWith("cookie_") }.forEach { remove(it) } }

    private fun url(path: String) = (server + path).toHttpUrl()

    private suspend fun send(req: Request): String = withContext(Dispatchers.IO) {
        try {
            client.newCall(req).execute().use { r ->
                val body = r.body.string()
                if (!r.isSuccessful) throw ApiException(r.code, errorMessage(r.code, body))
                body
            }
        } catch (e: IOException) {
            throw ApiException(0, "Sin conexión con el servidor. Revisá internet e intentá de nuevo.")
        }
    }

    private fun errorMessage(code: Int, body: String): String =
        runCatching { json.parseToJsonElement(body).jsonObject["error"]?.jsonPrimitive?.content }.getOrNull()
            ?: when (code) {
                401 -> "Tu sesión venció: ingresá de nuevo."
                429 -> "Demasiados intentos: esperá unos minutos."
                else -> "Error del servidor ($code)."
            }

    private suspend inline fun <reified T> get(path: String): T =
        json.decodeFromString(serializer<T>(), send(Request.Builder().url(url(path)).build()))

    private suspend inline fun <reified T> postJson(path: String, body: Map<String, String>): T {
        val rb = json.encodeToString(MapSerializer(String.serializer(), String.serializer()), body).toRequestBody(JSON)
        return json.decodeFromString(serializer<T>(), send(Request.Builder().url(url(path)).post(rb).build()))
    }

    // En el teléfono la sesión se recuerda 30 días (remember), igual que con "Recordarme" en la web.
    suspend fun login(username: String, password: String): User {
        val body = buildJsonObject {
            put("username", JsonPrimitive(username))
            put("password", JsonPrimitive(password))
            put("remember", JsonPrimitive(true))
        }.toString().toRequestBody(JSON)
        return json.decodeFromString(serializer<User>(), send(Request.Builder().url(url("/api/auth/login")).post(body).build()))
    }

    suspend fun me(): User = get("/api/auth/me")

    suspend fun logout() {
        runCatching { send(Request.Builder().url(url("/api/auth/logout")).post(ByteArray(0).toRequestBody()).build()) }
        clearSession()
    }

    suspend fun changePassword(current: String, new: String): User = postJson("/api/auth/password", mapOf("current" to current, "new" to new))

    suspend fun meta(): Meta = get("/api/meta")

    suspend fun persons(): List<Person> = get("/api/persons")

    suspend fun overview(pid: String): Overview = get("/api/persons/$pid/overview")

    suspend fun records(pid: String): List<HealthRecord> = get("/api/persons/$pid/records")

    suspend fun documents(pid: String): List<Doc> = get("/api/persons/$pid/documents")

    suspend fun metrics(pid: String, from: String, to: String): MetricsResponse = get("/api/persons/$pid/metrics?from=$from&to=$to")

    suspend fun prescriptions(pid: String): List<Prescription> = get("/api/persons/$pid/prescriptions")

    /** Recetas de todas las personas: con esto se programan las alarmas del teléfono. */
    suspend fun allPrescriptions(): List<Prescription> = get("/api/prescriptions")

    suspend fun savePrescription(pid: String, id: String, input: PrescriptionInput): Prescription {
        val rb = out.encodeToString(PrescriptionInput.serializer(), input).toRequestBody(JSON)
        val req = if (id.isEmpty()) {
            Request.Builder().url(url("/api/persons/$pid/prescriptions")).post(rb)
        } else {
            Request.Builder().url(url("/api/persons/$pid/prescriptions/$id")).put(rb)
        }
        return json.decodeFromString(Prescription.serializer(), send(req.build()))
    }

    suspend fun deletePrescription(pid: String, id: String) {
        send(Request.Builder().url(url("/api/persons/$pid/prescriptions/$id")).delete().build())
    }

    /** Marca la receta como retirada (o el de venta libre como comprado): queda en el historial y suma al stock. */
    suspend fun addPickup(pid: String, id: String, input: PickupInput): Prescription {
        val rb = out.encodeToString(PickupInput.serializer(), input).toRequestBody(JSON)
        val req = Request.Builder().url(url("/api/persons/$pid/prescriptions/$id/pickups")).post(rb).build()
        return json.decodeFromString(Prescription.serializer(), send(req))
    }

    suspend fun deletePickup(pid: String, id: String, pickupId: String): Prescription {
        val req = Request.Builder().url(url("/api/persons/$pid/prescriptions/$id/pickups/$pickupId")).delete().build()
        return json.decodeFromString(Prescription.serializer(), send(req))
    }

    /** Reinicia los retiros: borra el historial y la receta vuelve a quedar pendiente de retirar. */
    suspend fun clearPickups(pid: String, id: String): Prescription {
        val req = Request.Builder().url(url("/api/persons/$pid/prescriptions/$id/pickups")).delete().build()
        return json.decodeFromString(Prescription.serializer(), send(req))
    }

    /** «Tomé» antes del horario: registra la toma y descuenta sus pastillas ahora. */
    suspend fun addIntake(pid: String, id: String, time: String): Prescription {
        val body = buildJsonObject { put("time", JsonPrimitive(time)) }.toString().toRequestBody(JSON)
        val req = Request.Builder().url(url("/api/persons/$pid/prescriptions/$id/intakes")).post(body).build()
        return json.decodeFromString(Prescription.serializer(), send(req))
    }

    /** Deshace una toma: las pastillas vuelven al stock. */
    suspend fun deleteIntake(pid: String, id: String, intakeId: String): Prescription {
        val req = Request.Builder().url(url("/api/persons/$pid/prescriptions/$id/intakes/$intakeId")).delete().build()
        return json.decodeFromString(Prescription.serializer(), send(req))
    }

    /** Carga un control: valores de métricas de un día (peso, presión, glucemia…). */
    suspend fun addMetrics(pid: String, date: String, values: Map<String, Double>) {
        val body = buildJsonObject {
            put("date", JsonPrimitive(date))
            put("values", buildJsonObject { values.forEach { (k, v) -> put(k, JsonPrimitive(v)) } })
        }.toString().toRequestBody(JSON)
        send(Request.Builder().url(url("/api/persons/$pid/metrics")).post(body).build())
    }

    // ---- administración (solo admin)

    suspend fun users(): List<User> = get("/api/users")

    suspend fun adminOverview(): AdminOverview = get("/api/admin/overview")

    suspend fun createUser(username: String, displayName: String, password: String, role: String) {
        val body = buildJsonObject {
            put("username", JsonPrimitive(username))
            put("display_name", JsonPrimitive(displayName))
            put("password", JsonPrimitive(password))
            put("role", JsonPrimitive(role))
        }.toString().toRequestBody(JSON)
        send(Request.Builder().url(url("/api/users")).post(body).build())
    }

    /** Cambia rol, habilitado o contraseña (la nueva queda como temporal). */
    suspend fun updateUser(id: String, role: String? = null, disabled: Boolean? = null, password: String? = null) {
        val body = buildJsonObject {
            role?.let { put("role", JsonPrimitive(it)) }
            disabled?.let { put("disabled", JsonPrimitive(it)) }
            password?.let { put("password", JsonPrimitive(it)) }
        }.toString().toRequestBody(JSON)
        send(Request.Builder().url(url("/api/users/$id")).patch(body).build())
    }

    suspend fun deleteUser(id: String) {
        send(Request.Builder().url(url("/api/users/$id")).delete().build())
    }

    /** Descarga un documento al caché privado de la app (se comparte con el visor por FileProvider). */
    suspend fun download(doc: Doc): File = withContext(Dispatchers.IO) {
        val dir = File(cacheDir, "docs").apply { mkdirs() }
        val safe = doc.filename.replace(Regex("[^A-Za-z0-9._ -]"), "_").ifBlank { "documento" }
        val out = File(dir, "${doc.id}-$safe")
        if (out.exists() && out.length() == doc.size) return@withContext out
        val req = Request.Builder().url(url("/api/persons/${doc.personId}/documents/${doc.id}/file")).build()
        try {
            client.newCall(req).execute().use { r ->
                if (!r.isSuccessful) throw ApiException(r.code, errorMessage(r.code, r.body.string()))
                out.outputStream().use { r.body.byteStream().copyTo(it) }
            }
        } catch (e: IOException) {
            out.delete()
            throw ApiException(0, "No se pudo descargar el documento.")
        }
        out
    }

    suspend fun upload(pid: String, filename: String, mime: String, bytes: ByteArray, category: String, date: String, description: String): Doc {
        val body: RequestBody = MultipartBody.Builder().setType(MultipartBody.FORM)
            .addFormDataPart("file", filename, bytes.toRequestBody(mime.toMediaType()))
            .addFormDataPart("category", category)
            .addFormDataPart("date", date)
            .addFormDataPart("description", description)
            .build()
        return json.decodeFromString(Doc.serializer(), send(Request.Builder().url(url("/api/persons/$pid/documents")).post(body).build()))
    }

    companion object {
        private val JSON = "application/json".toMediaType()
    }
}

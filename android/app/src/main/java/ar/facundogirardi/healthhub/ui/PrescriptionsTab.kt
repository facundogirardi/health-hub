@file:OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)

package ar.facundogirardi.healthhub.ui

import android.Manifest
import android.app.DatePickerDialog
import android.app.TimePickerDialog
import android.content.Context
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.InputChip
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import ar.facundogirardi.healthhub.data.Api
import ar.facundogirardi.healthhub.data.ApiException
import ar.facundogirardi.healthhub.data.Meta
import ar.facundogirardi.healthhub.data.Prescription
import ar.facundogirardi.healthhub.data.PrescriptionInput
import ar.facundogirardi.healthhub.reminders.Reminders
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.temporal.ChronoUnit
import java.util.Locale

internal val WEEKDAYS = listOf(1 to "Lu", 2 to "Ma", 3 to "Mi", 4 to "Ju", 5 to "Vi", 6 to "Sá", 7 to "Do")
private val WARN = Color(0xFFB26A00)

/** Trae las recetas de todas las personas y reprograma las alarmas del teléfono. */
suspend fun syncReminders(api: Api, ctx: Context): List<Prescription>? =
    runCatching { api.allPrescriptions() }.getOrNull()?.also { Reminders.sync(ctx, it) }

/**
 * Sincroniza las alarmas al abrir la app y pide el permiso de notificaciones (Android 13+)
 * cuando hay alguna receta con alarmas o avisos.
 */
@Composable
fun ReminderSync(api: Api) {
    val ctx = LocalContext.current
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { }
    LaunchedEffect(Unit) {
        val list = syncReminders(api, ctx) ?: return@LaunchedEffect
        if (Build.VERSION.SDK_INT >= 33 && Reminders.hasAnyReminder(list) && !Reminders.canNotify(ctx)) {
            ask.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
}

/** Texto del aviso para pedir otra receta. */
fun remindText(x: Prescription): String {
    if (x.remindOn.isBlank() || x.status == "vencida") return ""
    if (x.remindDue) {
        return if (x.remindRef == "desde") "Pedí la receta: empieza a valer el ${fmtDate(x.validFrom)}" else "Pedí otra receta: vence el ${fmtDate(x.validTo)}"
    }
    return "Aviso para pedir otra receta el ${fmtDate(x.remindOn)}"
}

/** Texto del stock de pastillas (aparte del aviso para pedir receta). */
fun stockText(x: Prescription): String {
    if (x.runsOutOn.isBlank() || x.status == "vencida") return ""
    val n = runCatching { ChronoUnit.DAYS.between(LocalDate.now(), LocalDate.parse(x.runsOutOn)) }.getOrDefault(0L)
    if (n <= 0) return "Se terminaron las pastillas (${fmtDate(x.runsOutOn)}). Cargá las que compraste."
    val left = fmtNum(x.pillsLeft) + if (x.pillsLeft == 1.0) " pastilla" else " pastillas"
    val whenTxt = "se terminan el ${fmtDate(x.runsOutOn)} (en $n día${if (n == 1L) "" else "s"})"
    return if (x.stockDue) "Quedan $left: $whenTxt. Comprá más." else "Quedan $left, $whenTxt"
}

fun Prescription.toInput(pillsStock: Double? = this.pillsStock, counted: Boolean = false) = PrescriptionInput(
    medication = medication, drug = drug, presentation = presentation, dose = dose, instructions = instructions, quantity = quantity,
    professional = professional, validFrom = validFrom, validTo = validTo, chronic = chronic, alarms = alarms, weekdays = weekdays,
    remindDays = remindDays, remindRef = remindRef, notes = notes, documentIds = documentIds,
    pillsStock = pillsStock, pillsPerDay = pillsPerDay, stockAlertDays = stockAlertDays, stockCounted = counted,
)

private fun num(s: String): Double? = s.trim().replace(",", ".").toDoubleOrNull()

private fun statusLabel(x: Prescription) = when (x.status) {
    "vigente" -> "Vigente"
    "futura" -> "Todavía no vigente"
    "vencida" -> "Vencida"
    else -> ""
}

private fun plusDays(iso: String, n: Long) = runCatching { LocalDate.parse(iso).plusDays(n).toString() }.getOrDefault(iso)

// En Argentina una receta común vale 30 días.
private fun blankRx() = Prescription(validFrom = today(), validTo = plusDays(today(), 29), remindDays = 7, remindRef = "hasta", stockAlertDays = 5)

/** La receta siguiente: misma indicación, vigencia del mismo largo a partir del día después. */
private fun renewed(x: Prescription): Prescription {
    val len = runCatching { ChronoUnit.DAYS.between(LocalDate.parse(x.validFrom), LocalDate.parse(x.validTo)) }.getOrDefault(29L)
    val from = if (x.validTo < today()) today() else plusDays(x.validTo, 1)
    return x.copy(id = "", validFrom = from, validTo = plusDays(from, len), documentIds = emptyList(), status = "", remindOn = "", remindDue = false)
}

@Composable
fun PrescriptionsTab(api: Api, pid: String, meta: Meta, snack: SnackbarHostState) {
    val data = rememberLoad(pid) { api.prescriptions(pid) }
    var editing by remember { mutableStateOf<Prescription?>(null) }
    var deleting by remember { mutableStateOf<Prescription?>(null) }
    var restocking by remember { mutableStateOf<Prescription?>(null) }
    var showOld by rememberSaveable { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val ctx = LocalContext.current
    val onAuthLost = LocalOnAuthLost.current
    var photo by remember { mutableStateOf<android.net.Uri?>(null) }
    val camera = rememberCamera(prefix = "receta") { photo = it }

    Box(Modifier.fillMaxSize()) {
        LoadView(data) { list ->
            val current = list.filter { it.status != "vencida" }.sortedWith(compareByDescending<Prescription> { it.stockDue || it.remindDue }.thenBy { it.validTo })
            val old = list.filter { it.status == "vencida" }
            PullToRefreshBox(isRefreshing = data.refreshing, onRefresh = data.reload) {
                LazyColumn(
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 16.dp, bottom = 96.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    if (current.isEmpty()) item { Empty("No hay recetas vigentes. Cargá una con el botón de abajo: medicamento, cómo tomarla, vigencia, alarmas y aviso para pedir la próxima.") }
                    items(current, key = { it.id }) { x -> RxCard(x, onEdit = { editing = x }, onRenew = { editing = renewed(x) }, onDelete = { deleting = x }, onRestock = { restocking = x }) }
                    if (old.isNotEmpty()) item {
                        TextButton(onClick = { showOld = !showOld }) { Text((if (showOld) "▾" else "▸") + " Vencidas (${old.size})") }
                    }
                    if (showOld) items(old, key = { it.id }) { x -> RxCard(x, onEdit = { editing = x }, onRenew = { editing = renewed(x) }, onDelete = { deleting = x }, onRestock = { restocking = x }) }
                }
            }
        }
        Row(Modifier.align(Alignment.BottomEnd).padding(20.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            ExtendedFloatingActionButton(onClick = camera, containerColor = MaterialTheme.colorScheme.secondaryContainer) { Text("📷 Foto") }
            ExtendedFloatingActionButton(onClick = { editing = blankRx() }) { Text("＋ Nueva receta") }
        }
    }
    photo?.let { uri ->
        UploadDialog(api, pid, uri, meta, onDismiss = { photo = null }, onDone = { photo = null }, snack = snack, initialCategory = "receta", retake = camera)
    }

    editing?.let { x ->
        RxEditor(api, pid, x, onDismiss = { editing = null }, onSaved = {
            editing = null
            data.reload()
            scope.launch {
                syncReminders(api, ctx)
                snack.showSnackbar("Receta guardada")
            }
        })
    }
    restocking?.let { x ->
        var count by remember(x.id) { mutableStateOf(if (x.pillsPerDay > 0) fmtNum(x.pillsLeft) else "") }
        var perDay by remember(x.id) { mutableStateOf(if (x.pillsPerDay > 0) fmtNum(x.pillsPerDay) else maxOf(1, x.alarms.size).toString()) }
        AlertDialog(
            onDismissRequest = { restocking = null },
            title = { Text("📦 Stock de ${x.name}") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("¿Cuántas pastillas tenés ahora? Desde hoy se descuentan las tomas.", style = MaterialTheme.typography.bodyMedium)
                    OutlinedTextField(count, { count = it }, label = { Text("Pastillas que tengo") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
                    OutlinedTextField(perDay, { perDay = it }, label = { Text("Pastillas por día") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
                }
            },
            confirmButton = {
                TextButton(onClick = {
                    val n = num(count) ?: return@TextButton
                    val pd = num(perDay)?.takeIf { it > 0 } ?: return@TextButton
                    restocking = null
                    scope.launch {
                        try {
                            api.savePrescription(pid, x.id, x.copy(pillsPerDay = pd, stockAlertDays = x.stockAlertDays.takeIf { it > 0 } ?: 5).toInput(pillsStock = n, counted = true))
                            data.reload()
                            syncReminders(api, ctx)
                            snack.showSnackbar("Stock actualizado")
                        } catch (e: ApiException) {
                            if (e.code == 401) onAuthLost() else snack.showSnackbar(e.message ?: "Error")
                        }
                    }
                }) { Text("Guardar") }
            },
            dismissButton = { TextButton(onClick = { restocking = null }) { Text("Cancelar") } },
        )
    }
    deleting?.let { x ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text("¿Borrar la receta?") },
            text = { Text("${x.name} (${fmtDate(x.validFrom)} al ${fmtDate(x.validTo)}). También se quitan sus alarmas.") },
            confirmButton = {
                TextButton(onClick = {
                    deleting = null
                    scope.launch {
                        try {
                            api.deletePrescription(pid, x.id)
                            data.reload()
                            syncReminders(api, ctx)
                            snack.showSnackbar("Receta borrada")
                        } catch (e: ApiException) {
                            if (e.code == 401) onAuthLost() else snack.showSnackbar(e.message ?: "Error")
                        }
                    }
                }) { Text("Borrar", color = MaterialTheme.colorScheme.error) }
            },
            dismissButton = { TextButton(onClick = { deleting = null }) { Text("Cancelar") } },
        )
    }
}

@Composable
private fun RxCard(x: Prescription, onEdit: () -> Unit, onRenew: () -> Unit, onDelete: () -> Unit, onRestock: () -> Unit) {
    val ctx = LocalContext.current
    var enabled by remember(x.id) { mutableStateOf(!Reminders.isMuted(ctx, x.id)) }
    Card(
        Modifier.fillMaxWidth(),
        colors = if (x.stockDue) CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer) else if (x.remindDue) CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.tertiaryContainer) else CardDefaults.cardColors(),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(statusLabel(x) + if (x.chronic) " · crónica" else "", style = MaterialTheme.typography.labelMedium, color = if (x.status == "vencida") MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.primary)
            Text(x.name, style = MaterialTheme.typography.titleMedium)
            if (x.medication.isNotBlank() && x.drug.isNotBlank()) Text(x.drug, color = MaterialTheme.colorScheme.onSurfaceVariant)
            val info = listOf(x.presentation, x.dose, if (x.quantity.isNotBlank()) "Cantidad: ${x.quantity}" else "", x.professional).filter { it.isNotBlank() }
            if (info.isNotEmpty()) Text(info.joinToString(" · "), style = MaterialTheme.typography.bodyMedium)
            if (x.instructions.isNotBlank()) Text("Cómo tomarla: ${x.instructions}", style = MaterialTheme.typography.bodyMedium)
            Text("Vigencia: ${fmtDate(x.validFrom)} al ${fmtDate(x.validTo)}", style = MaterialTheme.typography.bodyMedium)
            val rt = remindText(x)
            if (rt.isNotBlank()) Text("🔔 $rt", style = MaterialTheme.typography.bodyMedium, fontWeight = if (x.remindDue) FontWeight.Bold else FontWeight.Normal, color = if (x.remindDue) WARN else MaterialTheme.colorScheme.onSurface)
            val st = stockText(x)
            if (st.isNotBlank()) Text("💊 $st", style = MaterialTheme.typography.bodyMedium, fontWeight = if (x.stockDue) FontWeight.Bold else FontWeight.Normal, color = if (x.stockDue) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface)
            if (x.alarms.isNotEmpty()) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    x.alarms.forEach { AssistChip(onClick = {}, label = { Text("⏰ $it") }) }
                    if (x.weekdays.isNotEmpty()) AssistChip(onClick = {}, label = { Text(WEEKDAYS.filter { it.first in x.weekdays }.joinToString(" ") { it.second }) })
                }
            }
            if (x.notes.isNotBlank()) Text(x.notes, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (x.status != "vencida" && (x.alarms.isNotEmpty() || x.remindDays > 0 || x.stockAlertDays > 0)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text("Alarmas y avisos en este teléfono", Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                    Switch(checked = enabled, onCheckedChange = { enabled = it; Reminders.setMuted(ctx, x.id, !it) })
                }
            }
            HorizontalDivider()
            Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                if (x.status != "vencida") TextButton(onClick = onRestock) { Text("📦 Stock") }
                TextButton(onClick = onRenew) { Text("↻ Renovar") }
                TextButton(onClick = onEdit) { Text("Editar") }
                TextButton(onClick = onDelete) { Text("Borrar", color = MaterialTheme.colorScheme.error) }
            }
        }
    }
}

@Composable
fun DateButton(label: String, value: String, onChange: (String) -> Unit, modifier: Modifier = Modifier) {
    val ctx = LocalContext.current
    OutlinedButton(modifier = modifier, onClick = {
        val d = runCatching { LocalDate.parse(value) }.getOrDefault(LocalDate.now())
        DatePickerDialog(ctx, { _, y, m, day -> onChange(LocalDate.of(y, m + 1, day).toString()) }, d.year, d.monthValue - 1, d.dayOfMonth).show()
    }) {
        Column {
            Text(label, style = MaterialTheme.typography.labelSmall)
            Text(fmtDate(value))
        }
    }
}

private fun hhmm(h: Int, m: Int) = String.format(Locale.ROOT, "%02d:%02d", h, m)

@Composable
private fun RxEditor(api: Api, pid: String, x: Prescription, onDismiss: () -> Unit, onSaved: () -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val onAuthLost = LocalOnAuthLost.current
    var medication by remember { mutableStateOf(x.medication) }
    var drug by remember { mutableStateOf(x.drug) }
    var presentation by remember { mutableStateOf(x.presentation) }
    var dose by remember { mutableStateOf(x.dose) }
    var instructions by remember { mutableStateOf(x.instructions) }
    var quantity by remember { mutableStateOf(x.quantity) }
    var professional by remember { mutableStateOf(x.professional) }
    var from by remember { mutableStateOf(x.validFrom) }
    var to by remember { mutableStateOf(x.validTo) }
    var chronic by remember { mutableStateOf(x.chronic) }
    var alarms by remember { mutableStateOf(x.alarms) }
    var weekdays by remember { mutableStateOf(x.weekdays) }
    var remindDays by remember { mutableStateOf(x.remindDays.toString()) }
    var remindRef by remember { mutableStateOf(x.remindRef.ifBlank { "hasta" }) }
    var notes by remember { mutableStateOf(x.notes) }
    var count by remember { mutableStateOf(if (x.pillsPerDay > 0) fmtNum(x.pillsLeft) else if (x.pillsStock > 0) fmtNum(x.pillsStock) else "") }
    var counted by remember { mutableStateOf(false) }
    var perDay by remember { mutableStateOf(if (x.pillsPerDay > 0) fmtNum(x.pillsPerDay) else "") }
    var stockDays by remember { mutableStateOf(x.stockAlertDays.toString()) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    val days = remindDays.trim().toIntOrNull() ?: 0
    val remindOn = if (days > 0) plusDays(if (remindRef == "desde") from else to, -days.toLong()) else ""

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text(if (x.id.isEmpty()) "Nueva receta" else "Editar receta") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(medication, { medication = it }, label = { Text("Medicamento (nombre comercial)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(drug, { drug = it }, label = { Text("Droga / principio activo") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(presentation, { presentation = it }, label = { Text("Presentación (ej.: comp. 50 mg x 30)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(dose, { dose = it }, label = { Text("Dosis (ej.: 1 comprimido)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(instructions, { instructions = it }, label = { Text("Cómo tomarla") }, minLines = 2, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(quantity, { quantity = it }, label = { Text("Cantidad recetada") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(professional, { professional = it }, label = { Text("Médico/a") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Text("Vigencia", style = MaterialTheme.typography.titleSmall)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    DateButton("Desde", from, { from = it; if (to < it) to = plusDays(it, 29) }, Modifier.weight(1f))
                    DateButton("Hasta", to, { to = it }, Modifier.weight(1f))
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Checkbox(chronic, { chronic = it })
                    Text("Tratamiento prolongado (hay que renovar)")
                }

                HorizontalDivider()
                Text("⏰ Alarmas de toma", style = MaterialTheme.typography.titleSmall)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    alarms.forEach { a ->
                        InputChip(selected = false, onClick = { alarms = alarms - a }, label = { Text("$a  ✕") })
                    }
                    if (alarms.size < 12) AssistChip(onClick = {
                        val last = alarms.lastOrNull()?.split(":")?.mapNotNull { it.toIntOrNull() }
                        TimePickerDialog(ctx, { _, h, m ->
                            alarms = (alarms + hhmm(h, m)).distinct().sorted()
                        }, last?.getOrNull(0) ?: 8, last?.getOrNull(1) ?: 0, true).show()
                    }, label = { Text("＋ Horario") })
                }
                if (alarms.isNotEmpty()) {
                    Text("Días (sin marcar ninguno = todos)", style = MaterialTheme.typography.labelMedium)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                        WEEKDAYS.forEach { (d, l) ->
                            FilterChip(
                                selected = weekdays.isEmpty() || d in weekdays,
                                onClick = {
                                    val cur = weekdays.ifEmpty { WEEKDAYS.map { it.first } }
                                    val next = if (d in cur) cur - d else (cur + d).sorted()
                                    if (next.isNotEmpty()) weekdays = if (next.size == 7) emptyList() else next
                                },
                                label = { Text(l) },
                            )
                        }
                    }
                }

                HorizontalDivider()
                Text("🔔 Aviso para pedir otra receta", style = MaterialTheme.typography.titleSmall)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        remindDays, { s -> remindDays = s.filter { it.isDigit() }.take(3) },
                        label = { Text("Días") }, singleLine = true, modifier = Modifier.width(90.dp),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    )
                    Text("días antes de que")
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    FilterChip(selected = remindRef == "hasta", onClick = { remindRef = "hasta" }, label = { Text("venza (hasta)") })
                    FilterChip(selected = remindRef == "desde", onClick = { remindRef = "desde" }, label = { Text("empiece (desde)") })
                }
                Text(
                    if (remindOn.isNotBlank()) "El aviso llega el ${fmtDate(remindOn)} a las 9." else "Con 0 días no hay aviso.",
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                HorizontalDivider()
                Text("💊 Stock de pastillas", style = MaterialTheme.typography.titleSmall)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(count, { count = it; counted = true }, label = { Text("Tengo") }, singleLine = true, modifier = Modifier.weight(1f), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
                    OutlinedTextField(perDay, { perDay = it }, label = { Text("Por día") }, placeholder = { Text(maxOf(1, alarms.size).toString()) }, singleLine = true, modifier = Modifier.weight(1f), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
                }
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        stockDays, { s -> stockDays = s.filter { it.isDigit() }.take(3) },
                        label = { Text("Días") }, singleLine = true, modifier = Modifier.width(90.dp),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    )
                    Text("días antes de quedarme sin pastillas")
                }
                Text("Aviso aparte del de pedir receta. Cuando compres, actualizá la cantidad.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                OutlinedTextField(notes, { notes = it }, label = { Text("Notas") }, modifier = Modifier.fillMaxWidth())
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = {
            TextButton(enabled = !busy, onClick = {
                if (medication.isBlank() && drug.isBlank()) { error = "Cargá el medicamento o la droga"; return@TextButton }
                if (days > 120) { error = "El aviso puede ser hasta 120 días antes"; return@TextButton }
                val sDays = stockDays.trim().toIntOrNull() ?: 0
                if (sDays > 120) { error = "El aviso de stock puede ser hasta 120 días antes"; return@TextButton }
                val stockN = num(count) ?: 0.0
                val pd = num(perDay) ?: if ((counted || x.id.isEmpty()) && stockN > 0) maxOf(1, alarms.size).toDouble() else 0.0
                busy = true
                error = null
                scope.launch {
                    try {
                        api.savePrescription(
                            pid, x.id,
                            PrescriptionInput(
                                medication = medication.trim(), drug = drug.trim(), presentation = presentation.trim(), dose = dose.trim(),
                                instructions = instructions.trim(), quantity = quantity.trim(), professional = professional.trim(),
                                validFrom = from, validTo = to, chronic = chronic, alarms = alarms, weekdays = weekdays,
                                remindDays = days, remindRef = remindRef, notes = notes.trim(), documentIds = x.documentIds,
                                pillsStock = if (counted || x.id.isEmpty()) stockN else x.pillsStock, pillsPerDay = pd, stockAlertDays = sDays, stockCounted = counted,
                            ),
                        )
                        onSaved()
                    } catch (e: ApiException) {
                        if (e.code == 401) onAuthLost() else error = e.message
                    } finally {
                        busy = false
                    }
                }
            }) { Text("Guardar") }
        },
        dismissButton = { TextButton(enabled = !busy, onClick = onDismiss) { Text("Cancelar") } },
    )
}

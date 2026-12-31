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
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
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
import ar.facundogirardi.healthhub.data.Pickup
import ar.facundogirardi.healthhub.data.PickupInput
import ar.facundogirardi.healthhub.data.Prescription
import ar.facundogirardi.healthhub.data.PrescriptionInput
import ar.facundogirardi.healthhub.data.ScheduleSlot
import ar.facundogirardi.healthhub.reminders.Reminders
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.temporal.ChronoUnit
import java.util.Locale

internal val WEEKDAYS = listOf(1 to "Lu", 2 to "Ma", 3 to "Mi", 4 to "Ju", 5 to "Vi", 6 to "Sá", 7 to "Do")
private val WARN = Color(0xFFB26A00)
private val OK_GREEN = Color(0xFF1B7F3B)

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
    if (x.remindOn.isBlank() || !x.isActive) return ""
    if (x.remindDue) {
        return if (x.remindRef == "desde") "Pedí la receta: empieza a valer el ${fmtDate(x.validFrom)}" else "Pedí otra receta: vence el ${fmtDate(x.validTo)}"
    }
    return "Aviso para pedir otra receta el ${fmtDate(x.remindOn)}"
}

/** Texto del stock de pastillas (aparte del aviso para pedir receta). */
fun stockText(x: Prescription): String {
    if (x.runsOutOn.isBlank() || !x.isActive) return ""
    val n = runCatching { ChronoUnit.DAYS.between(LocalDate.now(), LocalDate.parse(x.runsOutOn)) }.getOrDefault(0L)
    val buy = if (x.isOtc) "Comprá más." else "Retirá más en la farmacia (o pedí la receta)."
    if (n <= 0) return "Se terminaron las pastillas (${fmtDate(x.runsOutOn)}). $buy"
    val left = fmtNum(x.pillsLeft) + if (x.pillsLeft == 1.0) " pastilla" else " pastillas"
    val whenTxt = "se terminan el ${fmtDate(x.runsOutOn)} (en $n día${if (n == 1L) "" else "s"})"
    return if (x.stockDue) "Quedan $left: $whenTxt. $buy" else "Quedan $left, $whenTxt"
}

/** Si la receta ya se retiró de la farmacia (o cuándo se compró el de venta libre). */
fun pickupText(x: Prescription): String {
    val last = x.pickups.firstOrNull()
    val where = if (last != null && last.pharmacy.isNotBlank()) " en ${last.pharmacy}" else ""
    if (x.isOtc) return if (last != null) "Última compra el ${fmtDate(last.date)}$where" else ""
    if (last != null) return "Retirada el ${fmtDate(last.date)}$where" + if (x.pickups.size > 1) " (${x.pickups.size} retiros)" else ""
    return if (x.isActive) "Todavía no la retiraste de la farmacia" else ""
}

fun Prescription.toInput(pillsStock: Double? = this.pillsStock, counted: Boolean = false) = PrescriptionInput(
    medication = medication, drug = drug, presentation = presentation, dose = dose, instructions = instructions, quantity = quantity,
    professional = professional, validFrom = validFrom, validTo = validTo, treatmentFrom = treatmentFrom, treatmentTo = treatmentTo, chronic = chronic, alarms = alarms, schedule = schedule.takeIf { it.isNotEmpty() }, weekdays = weekdays,
    remindDays = remindDays, remindRef = remindRef, notes = notes, documentIds = documentIds,
    pillsStock = pillsStock, pillsPerDay = pillsPerDay, stockAlertDays = stockAlertDays, stockCounted = counted,
    kind = kind, suspended = suspended,
)

fun treatmentText(x: Prescription): String {
    if (x.treatmentFrom.isBlank() && x.treatmentTo.isBlank()) return ""
    if (x.treatmentFrom.isNotBlank() && x.treatmentTo.isNotBlank()) {
        val days = if (x.treatmentDays > 0) x.treatmentDays else runCatching { ChronoUnit.DAYS.between(LocalDate.parse(x.treatmentFrom), LocalDate.parse(x.treatmentTo)).toInt() + 1 }.getOrDefault(0)
        return "Tratamiento: ${fmtDate(x.treatmentFrom)} al ${fmtDate(x.treatmentTo)}" + if (days > 0) " ($days día${if (days == 1) "" else "s"})" else ""
    }
    return if (x.treatmentFrom.isNotBlank()) "Tratamiento desde el ${fmtDate(x.treatmentFrom)}" else "Tratamiento hasta el ${fmtDate(x.treatmentTo)}"
}

private fun num(s: String): Double? = s.trim().replace(",", ".").toDoubleOrNull()

private fun statusLabel(x: Prescription) = when {
    x.status == "suspendida" -> "Suspendida"
    x.isOtc -> "Venta libre"
    x.status == "vigente" -> "Vigente"
    x.status == "futura" -> "Todavía no vigente"
    x.status == "vencida" -> "Vencida"
    else -> ""
}

private fun plusDays(iso: String, n: Long) = runCatching { LocalDate.parse(iso).plusDays(n).toString() }.getOrDefault(iso)

// En Argentina una receta común vale 30 días. Los de venta libre no vencen.
private fun blankRx(otc: Boolean = false) = if (otc) {
    Prescription(kind = "venta_libre", validFrom = "", validTo = "", remindDays = 0, remindRef = "hasta", stockAlertDays = 5)
} else {
    Prescription(validFrom = today(), validTo = plusDays(today(), 29), remindDays = 7, remindRef = "hasta", stockAlertDays = 5)
}

/** La receta siguiente: misma indicación, vigencia del mismo largo a partir del día después. */
private fun renewed(x: Prescription): Prescription {
    val len = runCatching { ChronoUnit.DAYS.between(LocalDate.parse(x.validFrom), LocalDate.parse(x.validTo)) }.getOrDefault(29L)
    val from = if (x.validTo < today()) today() else plusDays(x.validTo, 1)
    return x.copy(
        id = "", validFrom = from, validTo = plusDays(from, len), documentIds = emptyList(), status = "", remindOn = "", remindDue = false,
        suspended = false, pickups = emptyList(), pickedUp = false, lastPickup = "",
    )
}

private fun boxSize(x: Prescription) = Regex("""x\s*(\d+)""", RegexOption.IGNORE_CASE).find(x.presentation)?.groupValues?.get(1)?.toIntOrNull() ?: 0

@Composable
fun PrescriptionsTab(api: Api, pid: String, meta: Meta, snack: SnackbarHostState) {
    val data = rememberLoad(pid) { api.prescriptions(pid) }
    var editing by remember { mutableStateOf<Prescription?>(null) }
    var deleting by remember { mutableStateOf<Prescription?>(null) }
    var restocking by remember { mutableStateOf<Prescription?>(null) }
    var pickingUp by remember { mutableStateOf<Prescription?>(null) }
    var showOld by rememberSaveable { mutableStateOf(false) }
    var showSuspended by rememberSaveable { mutableStateOf(false) }
    var showHistory by rememberSaveable { mutableStateOf(false) }
    var hidePending by rememberSaveable { mutableStateOf(false) }
    var hidePicked by rememberSaveable { mutableStateOf(false) }
    var hideOtc by rememberSaveable { mutableStateOf(false) }
    var newMenu by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val ctx = LocalContext.current
    val onAuthLost = LocalOnAuthLost.current
    var photo by remember { mutableStateOf<android.net.Uri?>(null) }
    val camera = rememberCamera(prefix = "receta") { photo = it }

    // Acciones que guardan y refrescan: lista, alarmas del teléfono y aviso.
    fun act(msg: String, block: suspend () -> Unit) {
        scope.launch {
            try {
                block()
                data.reload()
                syncReminders(api, ctx)
                snack.showSnackbar(msg)
            } catch (e: ApiException) {
                if (e.code == 401) onAuthLost() else snack.showSnackbar(e.message ?: "Error")
            }
        }
    }

    Box(Modifier.fillMaxSize()) {
        LoadView(data) { list ->
            val current = list.filter { it.isActive }.sortedWith(compareByDescending<Prescription> { it.stockDue || it.remindDue }.thenBy { it.validTo.ifBlank { "9" } })
            val suspended = list.filter { it.status == "suspendida" }
            val old = list.filter { it.status == "vencida" }
            val history = list.flatMap { rx -> rx.pickups.map { rx to it } }.sortedWith(compareByDescending<Pair<Prescription, Pickup>> { it.second.date }.thenByDescending { it.second.createdAt })
            val card: @Composable (Prescription) -> Unit = { x ->
                RxCard(
                    x, onEdit = { editing = x }, onRenew = { editing = renewed(x) }, onDelete = { deleting = x }, onRestock = { restocking = x },
                    onPickup = { pickingUp = x },
                    onSuspend = {
                        act(if (x.suspended) "Reanudada: vuelven las alarmas y avisos" else "Suspendida: sin alarmas ni avisos") {
                            api.savePrescription(pid, x.id, x.toInput().copy(suspended = !x.suspended))
                        }
                    },
                    onDeletePickup = { k -> act("Borrado del historial") { api.deletePickup(pid, x.id, k.id) } },
                )
            }
            PullToRefreshBox(isRefreshing = data.refreshing, onRefresh = data.reload) {
                LazyColumn(
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 16.dp, bottom = 96.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    if (current.isEmpty()) item { Empty("No hay medicamentos activos ni recetas vigentes. Cargá uno con el botón de abajo: duración del tratamiento, alarmas, stock y avisos.") }
                    listOf(
                        Triple("pendientes", "⏳ Pendientes de retirar", current.filter { !it.isOtc && !it.pickedUp }),
                        Triple("retiradas", "✔ Retiradas", current.filter { !it.isOtc && it.pickedUp }),
                        Triple("venta_libre", "🛒 Venta libre", current.filter { it.isOtc }),
                    ).filter { it.third.isNotEmpty() }.forEach { (key, title, xs) ->
                        val hidden = when (key) {
                            "pendientes" -> hidePending
                            "retiradas" -> hidePicked
                            else -> hideOtc
                        }
                        item(key = "sec-$key") {
                            Card(
                                onClick = {
                                    when (key) {
                                        "pendientes" -> hidePending = !hidePending
                                        "retiradas" -> hidePicked = !hidePicked
                                        else -> hideOtc = !hideOtc
                                    }
                                },
                                modifier = Modifier.fillMaxWidth(),
                                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow),
                            ) {
                                Row(Modifier.padding(horizontal = 16.dp, vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                                    Text(if (hidden) "▸" else "▾", color = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(end = 8.dp), fontWeight = FontWeight.Bold)
                                    Text(title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f))
                                    Text("${xs.size}", style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.primary)
                                }
                            }
                        }
                        if (!hidden) items(xs, key = { it.id }) { x -> card(x) }
                    }
                    if (suspended.isNotEmpty()) item {
                        TextButton(onClick = { showSuspended = !showSuspended }) { Text((if (showSuspended) "▾" else "▸") + " Suspendidas (${suspended.size})") }
                    }
                    if (showSuspended) items(suspended, key = { it.id }) { x -> card(x) }
                    if (old.isNotEmpty()) item {
                        TextButton(onClick = { showOld = !showOld }) { Text((if (showOld) "▾" else "▸") + " Vencidas (${old.size})") }
                    }
                    if (showOld) items(old, key = { it.id }) { x -> card(x) }
                    if (history.isNotEmpty()) item {
                        TextButton(onClick = { showHistory = !showHistory }) { Text((if (showHistory) "▾" else "▸") + " 🧾 Historial de retiros y compras (${history.size})") }
                    }
                    if (showHistory) items(history, key = { "h" + it.second.id }) { (rx, k) ->
                        Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)) {
                            Column(Modifier.padding(horizontal = 16.dp, vertical = 10.dp)) {
                                Text("${fmtDate(k.date)} · ${rx.name}", fontWeight = FontWeight.Medium)
                                Text(pickupDetail(k, rx.isOtc), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }
                }
            }
        }
        Row(Modifier.align(Alignment.BottomEnd).padding(20.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            ExtendedFloatingActionButton(onClick = camera, containerColor = MaterialTheme.colorScheme.secondaryContainer) { Text("📷 Foto") }
            Box {
                ExtendedFloatingActionButton(onClick = { newMenu = true }) { Text("＋ Nuevo") }
                DropdownMenu(expanded = newMenu, onDismissRequest = { newMenu = false }) {
                    DropdownMenuItem(text = { Text("📝 Receta") }, onClick = { newMenu = false; editing = blankRx() })
                    DropdownMenuItem(text = { Text("🛒 Venta libre (aspirinetas, vitaminas…)") }, onClick = { newMenu = false; editing = blankRx(otc = true) })
                }
            }
        }
    }
    photo?.let { uri ->
        UploadDialog(api, pid, uri, meta, onDismiss = { photo = null }, onDone = { photo = null }, snack = snack, initialCategory = "receta", retake = camera)
    }

    editing?.let { x ->
        RxEditor(api, pid, x, onDismiss = { editing = null }, onSaved = { otc ->
            editing = null
            data.reload()
            scope.launch {
                syncReminders(api, ctx)
                snack.showSnackbar(if (otc) "Medicamento guardado" else "Receta guardada")
            }
        })
    }
    pickingUp?.let { x ->
        val loaded = data.state
        val pharmacies = (if (loaded is Load.Ok) loaded.value else emptyList()).flatMap { r -> r.pickups.map { it.pharmacy } }.filter { it.isNotBlank() }.distinct()
        PickupDialog(api, pid, x, pharmacies, onDismiss = { pickingUp = null }, onDone = { msg ->
            pickingUp = null
            data.reload()
            scope.launch { snack.showSnackbar(msg) }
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
                    Text("¿Cuántas pastillas tenés ahora? Desde ahora cada toma se descuenta sola a su horario.", style = MaterialTheme.typography.bodyMedium)
                    OutlinedTextField(count, { count = it }, label = { Text("Pastillas que tengo") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
                    OutlinedTextField(perDay, { perDay = it }, label = { Text("Pastillas por día") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
                }
            },
            confirmButton = {
                TextButton(onClick = {
                    val n = num(count) ?: return@TextButton
                    val pd = num(perDay)?.takeIf { it > 0 } ?: return@TextButton
                    restocking = null
                    act("Stock actualizado") {
                        api.savePrescription(pid, x.id, x.withPerDay(pd).copy(stockAlertDays = x.stockAlertDays.takeIf { it > 0 } ?: 5).toInput(pillsStock = n, counted = true))
                    }
                }) { Text("Guardar") }
            },
            dismissButton = { TextButton(onClick = { restocking = null }) { Text("Cancelar") } },
        )
    }
    deleting?.let { x ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text(if (x.isOtc) "¿Borrar el medicamento?" else "¿Borrar la receta?") },
            text = { Text(x.name + (if (x.isOtc) "" else " (${fmtDate(x.validFrom)} al ${fmtDate(x.validTo)})") + ". También se quitan sus alarmas y el historial de retiros.") },
            confirmButton = {
                TextButton(onClick = {
                    deleting = null
                    act(if (x.isOtc) "Medicamento borrado" else "Receta borrada") { api.deletePrescription(pid, x.id) }
                }) { Text("Borrar", color = MaterialTheme.colorScheme.error) }
            },
            dismissButton = { TextButton(onClick = { deleting = null }) { Text("Cancelar") } },
        )
    }
}

private fun pickupDetail(k: Pickup, otc: Boolean): String = listOf(
    if (otc) "compra" else "retiro",
    k.pharmacy, k.quantity,
    if (k.pills > 0) "+${fmtNum(k.pills)} pastillas" else "",
    if (k.price > 0) "$ ${fmtNum(k.price, 2)}" else "",
    k.notes, k.by,
).filter { it.isNotBlank() }.joinToString(" · ")

@Composable
private fun RxCard(
    x: Prescription, onEdit: () -> Unit, onRenew: () -> Unit, onDelete: () -> Unit, onRestock: () -> Unit,
    onPickup: () -> Unit, onSuspend: () -> Unit, onDeletePickup: (Pickup) -> Unit,
) {
    val ctx = LocalContext.current
    var enabled by remember(x.id) { mutableStateOf(!Reminders.isMuted(ctx, x.id)) }
    var showPickups by remember(x.id) { mutableStateOf(false) }
    var deletingPickup by remember(x.id) { mutableStateOf<Pickup?>(null) }
    Card(
        Modifier.fillMaxWidth(),
        colors = if (x.stockDue) CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer) else if (x.remindDue) CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.tertiaryContainer) else CardDefaults.cardColors(),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(statusLabel(x) + if (x.chronic) " · crónica" else "", style = MaterialTheme.typography.labelMedium, color = if (!x.isActive) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.primary)
            Text((if (x.isOtc) "🛒 " else "") + x.name, style = MaterialTheme.typography.titleMedium)
            if (x.medication.isNotBlank() && x.drug.isNotBlank()) Text(x.drug, color = MaterialTheme.colorScheme.onSurfaceVariant)
            val info = listOf(x.presentation, x.dose, if (x.quantity.isNotBlank()) "Cantidad: ${x.quantity}" else "", x.professional).filter { it.isNotBlank() }
            if (info.isNotEmpty()) Text(info.joinToString(" · "), style = MaterialTheme.typography.bodyMedium)
            if (x.instructions.isNotBlank()) Text("Cómo tomarla: ${x.instructions}", style = MaterialTheme.typography.bodyMedium)
            if (!x.isOtc) Text("Vigencia de la receta: ${fmtDate(x.validFrom)} al ${fmtDate(x.validTo)}", style = MaterialTheme.typography.bodyMedium)
            val tt = treatmentText(x)
            if (tt.isNotBlank()) Text("📅 $tt", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
            val pt = pickupText(x)
            if (pt.isNotBlank()) Text(
                (if (x.pickedUp) (if (x.isOtc) "🛒 " else "✔ ") else "⏳ ") + pt,
                style = MaterialTheme.typography.bodyMedium, color = if (x.pickedUp) OK_GREEN else MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (!x.isOtc && x.chronic && x.pickedUp && x.needsRenewal) {
                Card(
                    Modifier.fillMaxWidth(),
                    colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.tertiaryContainer),
                ) {
                    Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(
                            "⚠ Tratamiento crónico sin próxima receta: esta vence el ${fmtDate(x.validTo)}. Recordá pedir una nueva al médico.",
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.onTertiaryContainer,
                        )
                        TextButton(onClick = onRenew) { Text("↻ Cargar próxima receta") }
                    }
                }
            }
            val rt = remindText(x)
            if (rt.isNotBlank()) Text("🔔 $rt", style = MaterialTheme.typography.bodyMedium, fontWeight = if (x.remindDue) FontWeight.Bold else FontWeight.Normal, color = if (x.remindDue) WARN else MaterialTheme.colorScheme.onSurface)
            val st = stockText(x)
            if (st.isNotBlank()) Text("💊 $st", style = MaterialTheme.typography.bodyMedium, fontWeight = if (x.stockDue) FontWeight.Bold else FontWeight.Normal, color = if (x.stockDue) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface)
            if (x.schedule.isNotEmpty()) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    x.schedule.forEach { sl -> AssistChip(onClick = {}, label = { Text((if (sl.alarm) "⏰ " else "🔕 ") + sl.time + if (sl.pills > 0) " · " + fmtPills(sl.pills) else "") }) }
                    if (x.weekdays.isNotEmpty()) AssistChip(onClick = {}, label = { Text(WEEKDAYS.filter { it.first in x.weekdays }.joinToString(" ") { it.second }) })
                }
            }
            if (x.pickups.isNotEmpty()) {
                TextButton(onClick = { showPickups = !showPickups }) { Text((if (showPickups) "▾" else "▸") + " 🧾 Historial (${x.pickups.size})") }
                if (showPickups) x.pickups.forEach { k ->
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(fmtDate(k.date), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
                            Text(pickupDetail(k, x.isOtc), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        TextButton(onClick = { deletingPickup = k }) { Text("✕") }
                    }
                }
            }
            if (x.notes.isNotBlank()) Text(x.notes, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (x.isActive && (x.alarms.isNotEmpty() || x.remindDays > 0 || x.stockAlertDays > 0)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text("Alarmas y avisos en este teléfono", Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                    Switch(checked = enabled, onCheckedChange = { enabled = it; Reminders.setMuted(ctx, x.id, !it) })
                }
            }
            HorizontalDivider()
            FlowRow(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                if (x.status != "vencida") {
                    if (x.pickedUp || x.isOtc) OutlinedButton(onClick = onPickup) { Text(if (x.isOtc) "🛒 Compré" else "✔ Retirada") }
                    else Button(onClick = onPickup) { Text("✔ Retirada") }
                }
                if (x.isActive) TextButton(onClick = onRestock) { Text("📦 Stock") }
                if (!x.isOtc) TextButton(onClick = onRenew) { Text("↻ Renovar") }
                if (x.status != "vencida") TextButton(onClick = onSuspend) { Text(if (x.suspended) "▶ Reanudar" else "⏸ Suspender") }
                TextButton(onClick = onEdit) { Text("Editar") }
                TextButton(onClick = onDelete) { Text("Borrar", color = MaterialTheme.colorScheme.error) }
            }
        }
    }
    deletingPickup?.let { k ->
        AlertDialog(
            onDismissRequest = { deletingPickup = null },
            title = { Text("¿Borrar del historial?") },
            text = { Text("${if (x.isOtc) "Compra" else "Retiro"} del ${fmtDate(k.date)}. El stock no cambia: si hace falta, corregilo con «Stock».") },
            confirmButton = { TextButton(onClick = { deletingPickup = null; onDeletePickup(k) }) { Text("Borrar", color = MaterialTheme.colorScheme.error) } },
            dismissButton = { TextButton(onClick = { deletingPickup = null }) { Text("Cancelar") } },
        )
    }
}

/** Retiro de la farmacia (receta) o compra (venta libre): queda en el historial y suma al stock. */
@Composable
internal fun PickupDialog(api: Api, pid: String, x: Prescription, pharmacies: List<String>, onDismiss: () -> Unit, onDone: (String) -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val onAuthLost = LocalOnAuthLost.current
    val tracked = x.pillsPerDay > 0 && x.stockDate.isNotBlank()
    var date by remember { mutableStateOf(today()) }
    var pharmacy by remember { mutableStateOf(x.pickups.firstOrNull()?.pharmacy.orEmpty()) }
    var quantity by remember { mutableStateOf(if (x.isOtc) "1 caja" else x.quantity) }
    var pills by remember { mutableStateOf(boxSize(x).takeIf { it > 0 }?.toString().orEmpty()) }
    var price by remember { mutableStateOf("") }
    var notes by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val n = num(pills) ?: 0.0
    val decimal = KeyboardOptions(keyboardType = KeyboardType.Decimal)

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text((if (x.isOtc) "Compré " else "Retiré ") + x.name) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                DateButton(if (x.isOtc) "Fecha de compra" else "Fecha de retiro", date, { date = if (it > today()) today() else it }, Modifier.fillMaxWidth())
                OutlinedTextField(pharmacy, { pharmacy = it }, label = { Text("Farmacia") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                val suggestions = pharmacies.filter { it != pharmacy && (pharmacy.isBlank() || it.contains(pharmacy, ignoreCase = true)) }.take(4)
                if (suggestions.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    suggestions.forEach { s -> AssistChip(onClick = { pharmacy = s }, label = { Text(s) }) }
                }
                OutlinedTextField(quantity, { quantity = it }, label = { Text("Cantidad (ej.: 2 cajas)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(pills, { pills = it }, label = { Text("Pastillas a sumar al stock") }, placeholder = { Text("0 = no tocar el stock") }, singleLine = true, keyboardOptions = decimal, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(price, { price = it }, label = { Text("Precio (opcional)") }, prefix = { Text("$ ") }, singleLine = true, keyboardOptions = decimal, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(notes, { notes = it }, label = { Text("Notas") }, modifier = Modifier.fillMaxWidth())
                if (!x.isOtc && x.chronic && !x.hasNextRx) {
                    Card(
                        Modifier.fillMaxWidth(),
                        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.tertiaryContainer),
                    ) {
                        Text(
                            "⚠ Tratamiento crónico sin próxima receta: esta vence el ${fmtDate(x.validTo)}. Recordá pedir una nueva al médico.",
                            modifier = Modifier.padding(12.dp),
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.onTertiaryContainer,
                        )
                    }
                }
                if (n > 0) Text(
                    if (tracked) "Tenés ${fmtNum(x.pillsLeft)} + ${fmtNum(n)} = ${fmtNum(x.pillsLeft + n)} pastillas (unos ${((x.pillsLeft + n) / x.pillsPerDay).toInt()} días de toma)."
                    else "Se cargan ${fmtNum(x.pillsStock + n)} pastillas. Para saber cuándo se terminan, indicá cuántas tomás por día en «Stock».",
                    style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium,
                )
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = {
            TextButton(enabled = !busy, onClick = {
                if (n < 0) { error = "Cantidad de pastillas inválida"; return@TextButton }
                busy = true
                error = null
                scope.launch {
                    try {
                        val pr = price.trim().replace(".", "").replace(",", ".").toDoubleOrNull() ?: 0.0
                        api.addPickup(pid, x.id, PickupInput(date, pharmacy.trim(), quantity.trim(), n, pr, notes.trim()))
                        syncReminders(api, ctx)
                        val msg = if (!x.isOtc && x.chronic && !x.hasNextRx) {
                            "⚠ Retirada. Atención: tratamiento crónico sin próxima receta (vence ${fmtDate(x.validTo)})."
                        } else if (x.isOtc) {
                            "Compra registrada"
                        } else {
                            "Receta marcada como retirada"
                        }
                        onDone(msg)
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

/** Un horario de toma en el editor: hora, cantidad (de a ½) y si suena la alarma. */
@Composable
private fun ScheduleRow(sl: ScheduleSlot, onTime: (String) -> Unit, onChange: (ScheduleSlot) -> Unit, onRemove: () -> Unit) {
    val ctx = LocalContext.current
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(2.dp)) {
        AssistChip(onClick = {
            val hm = sl.time.split(":").mapNotNull { it.toIntOrNull() }
            TimePickerDialog(ctx, { _, h, m -> onTime(hhmm(h, m)) }, hm.getOrNull(0) ?: 8, hm.getOrNull(1) ?: 0, true).show()
        }, label = { Text(sl.time) })
        TextButton(onClick = { onChange(sl.copy(pills = maxOf(0.5, sl.pills - 0.5))) }, enabled = sl.pills > 0.5) { Text("−") }
        Text(fmtPills(sl.pills), style = MaterialTheme.typography.titleMedium, modifier = Modifier.width(36.dp), textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        TextButton(onClick = { onChange(sl.copy(pills = minOf(10.0, sl.pills + 0.5))) }) { Text("+") }
        FilterChip(selected = sl.alarm, onClick = { onChange(sl.copy(alarm = !sl.alarm)) }, label = { Text(if (sl.alarm) "⏰" else "🔕") })
        TextButton(onClick = onRemove) { Text("✕") }
    }
}

@Composable
private fun RxEditor(api: Api, pid: String, x: Prescription, onDismiss: () -> Unit, onSaved: (otc: Boolean) -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val onAuthLost = LocalOnAuthLost.current
    var kind by remember { mutableStateOf(x.kind.ifBlank { "receta" }) }
    var medication by remember { mutableStateOf(x.medication) }
    var drug by remember { mutableStateOf(x.drug) }
    var presentation by remember { mutableStateOf(x.presentation) }
    var dose by remember { mutableStateOf(x.dose) }
    var instructions by remember { mutableStateOf(x.instructions) }
    var quantity by remember { mutableStateOf(x.quantity) }
    var professional by remember { mutableStateOf(x.professional) }
    var from by remember { mutableStateOf(x.validFrom) }
    var to by remember { mutableStateOf(x.validTo) }
    var txFrom by remember { mutableStateOf(x.treatmentFrom) }
    var txTo by remember { mutableStateOf(x.treatmentTo) }
    var chronic by remember { mutableStateOf(x.chronic) }
    var schedule by remember { mutableStateOf(x.schedule.sortedBy { it.time }) }
    val scheduledPerDay = schedule.sumOf { it.pills }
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

    var confirmReset by remember { mutableStateOf(false) }
    val otc = kind == "venta_libre"
    val days = if (otc) 0 else remindDays.trim().toIntOrNull() ?: 0

    // Reiniciar retiros: borra el historial y vuelve a quedar pendiente de retirar (el stock no cambia).
    if (confirmReset) {
        AlertDialog(
            onDismissRequest = { confirmReset = false },
            title = { Text(if (otc) "¿Reiniciar compras?" else "¿Reiniciar retiros?") },
            text = { Text("Se borra el historial (${x.pickups.size}) de ${x.name}" + (if (otc) "." else " y vuelve a quedar pendiente de retirar.") + " El stock no cambia.") },
            confirmButton = {
                TextButton(onClick = {
                    confirmReset = false
                    busy = true
                    scope.launch {
                        try {
                            api.clearPickups(pid, x.id)
                            onSaved(otc)
                        } catch (e: ApiException) {
                            if (e.code == 401) onAuthLost() else error = e.message
                        } finally {
                            busy = false
                        }
                    }
                }) { Text("Reiniciar") }
            },
            dismissButton = { TextButton(onClick = { confirmReset = false }) { Text("Cancelar") } },
        )
    }
    val remindOn = if (days > 0) plusDays(if (remindRef == "desde") from else to, -days.toLong()) else ""

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text(if (otc) (if (x.id.isEmpty()) "Nuevo de venta libre" else "Editar venta libre") else if (x.id.isEmpty()) "Nuevo medicamento" else "Editar medicamento") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    FilterChip(selected = !otc, onClick = {
                        kind = "receta"
                        if (from.isBlank()) from = today()
                        if (to.isBlank()) to = plusDays(from, 29)
                        if (remindDays == "0") remindDays = "7"
                    }, label = { Text("📝 Con receta") })
                    FilterChip(selected = otc, onClick = { kind = "venta_libre" }, label = { Text("🛒 Venta libre") })
                }
                if (otc) Text("Sin vigencia: se controla el stock y te avisa cuándo comprar.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                OutlinedTextField(medication, { medication = it }, label = { Text("Medicamento (nombre comercial)") }, placeholder = { Text(if (otc) "Ej.: Aspirinetas" else "Ej.: Losacor") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(drug, { drug = it }, label = { Text("Droga / principio activo") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(presentation, { presentation = it }, label = { Text("Presentación (ej.: comp. 50 mg x 30)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(dose, { dose = it }, label = { Text("Dosis (ej.: 1 comprimido)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(instructions, { instructions = it }, label = { Text("Cómo tomarla") }, minLines = 2, modifier = Modifier.fillMaxWidth())
                if (!otc) {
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
                }

                HorizontalDivider()
                Text("📅 Duración del tratamiento (fechas de toma)", style = MaterialTheme.typography.titleSmall)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    DateButton("Inicio toma", if (txFrom.isBlank()) today() else txFrom, { txFrom = it; if (txTo.isNotBlank() && txTo < it) txTo = it }, Modifier.weight(1f))
                    DateButton("Fin toma", if (txTo.isBlank()) today() else txTo, { txTo = it }, Modifier.weight(1f))
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    listOf(7L, 10L, 14L, 30L).forEach { d ->
                        val start = txFrom.ifBlank { today() }
                        val selected = txFrom.isNotBlank() && txTo == plusDays(start, d - 1)
                        FilterChip(selected = selected, onClick = { txFrom = start; txTo = plusDays(start, d - 1) }, label = { Text("$d días") })
                    }
                    if (txFrom.isNotBlank() || txTo.isNotBlank()) {
                        AssistChip(onClick = { txFrom = ""; txTo = "" }, label = { Text("Sin fin") })
                    }
                }
                val txDays = if (txFrom.isNotBlank() && txTo.isNotBlank() && txTo >= txFrom) {
                    runCatching { ChronoUnit.DAYS.between(LocalDate.parse(txFrom), LocalDate.parse(txTo)).toInt() + 1 }.getOrDefault(0)
                } else 0
                Text(
                    if (txDays > 0) "Duración: $txDays día${if (txDays == 1) "" else "s"} (del ${fmtDate(txFrom)} al ${fmtDate(txTo)})." else "Opcional: indicá desde cuándo hasta cuándo tomás este medicamento.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )

                HorizontalDivider()
                Text("⏰ Horarios de toma", style = MaterialTheme.typography.titleSmall)
                schedule.forEachIndexed { i, sl ->
                    ScheduleRow(
                        sl,
                        onTime = { t -> if (schedule.none { it.time == t }) schedule = schedule.mapIndexed { j, o -> if (j == i) o.copy(time = t) else o }.sortedBy { it.time } },
                        onChange = { n -> schedule = schedule.mapIndexed { j, o -> if (j == i) n else o } },
                        onRemove = { schedule = schedule.filterIndexed { j, _ -> j != i } },
                    )
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (schedule.size < 12) AssistChip(onClick = {
                        val last = schedule.lastOrNull()?.time?.split(":")?.mapNotNull { it.toIntOrNull() }
                        TimePickerDialog(ctx, { _, h, m ->
                            val t = hhmm(h, m)
                            if (schedule.none { it.time == t }) schedule = (schedule + ScheduleSlot(t, schedule.lastOrNull()?.pills ?: 1.0, true)).sortedBy { it.time }
                        }, last?.getOrNull(0) ?: 8, last?.getOrNull(1) ?: 0, true).show()
                    }, label = { Text("＋ Horario") })
                    AssistChip(onClick = {
                        schedule = listOf(ScheduleSlot("08:00", 0.5, true), ScheduleSlot("20:00", 0.5, true))
                    }, label = { Text("½ + ½ (1/día dividida)") })
                }
                if (schedule.isNotEmpty()) Text(
                    "Por día: ${fmtPills(scheduledPerDay)} pastilla${if (scheduledPerDay == 1.0) "" else "s"}. Tocá la cantidad para cambiarla (½, 1, 1½…) y ⏰ / 🔕 para prender o apagar la alarma.",
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                if (schedule.isNotEmpty()) {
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
                if (!otc) {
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
                }
                HorizontalDivider()
                Text(if (otc) "💊 Stock y aviso para comprar" else "💊 Stock de pastillas", style = MaterialTheme.typography.titleSmall)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(count, { count = it; counted = true }, label = { Text("Tengo") }, singleLine = true, modifier = Modifier.weight(1f), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
                    if (schedule.isEmpty()) OutlinedTextField(perDay, { perDay = it }, label = { Text("Por día") }, placeholder = { Text("1") }, singleLine = true, modifier = Modifier.weight(1f), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
                    else OutlinedTextField(fmtPills(scheduledPerDay), {}, label = { Text("Por día") }, readOnly = true, enabled = false, singleLine = true, modifier = Modifier.weight(1f))
                }
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        stockDays, { s -> stockDays = s.filter { it.isDigit() }.take(3) },
                        label = { Text("Días") }, singleLine = true, modifier = Modifier.width(90.dp),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    )
                    Text("días antes de quedarme sin pastillas")
                }
                Text(if (otc) "Ese día te llega el aviso para comprar. Cuando compres, tocá «Compré» y se suman al stock." else "Aviso aparte del de pedir receta. Las tomas se descuentan solas a su horario. Cuando retires, tocá «Retirada» y se suman al stock.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                OutlinedTextField(notes, { notes = it }, label = { Text("Notas") }, modifier = Modifier.fillMaxWidth())
                if (x.id.isNotEmpty() && x.pickups.isNotEmpty()) {
                    TextButton(enabled = !busy, onClick = { confirmReset = true }) {
                        Text("↺ Reiniciar ${if (otc) "compras" else "retiros"} (${x.pickups.size})")
                    }
                }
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
                val pd = if (schedule.isNotEmpty()) scheduledPerDay else num(perDay) ?: if ((counted || x.id.isEmpty()) && stockN > 0) 1.0 else 0.0
                // Sin contar las pastillas (y sin conteo anterior) no se lleva el stock.
                val stockIn = when {
                    count.isBlank() && x.stockDate.isBlank() -> null
                    counted || x.id.isEmpty() -> stockN
                    else -> x.pillsStock
                }
                busy = true
                error = null
                scope.launch {
                    try {
                        api.savePrescription(
                            pid, x.id,
                            PrescriptionInput(
                                medication = medication.trim(), drug = drug.trim(), presentation = presentation.trim(), dose = dose.trim(),
                                instructions = instructions.trim(), quantity = quantity.trim(), professional = professional.trim(),
                                validFrom = if (otc) "" else from, validTo = if (otc) "" else to, treatmentFrom = txFrom, treatmentTo = txTo, chronic = chronic && !otc, alarms = schedule.filter { it.alarm }.map { it.time }, schedule = schedule, weekdays = weekdays,
                                remindDays = days, remindRef = remindRef, notes = notes.trim(), documentIds = x.documentIds,
                                pillsStock = stockIn, pillsPerDay = pd, stockAlertDays = sDays, stockCounted = counted,
                                kind = kind, suspended = x.suspended,
                            ),
                        )
                        onSaved(otc)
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

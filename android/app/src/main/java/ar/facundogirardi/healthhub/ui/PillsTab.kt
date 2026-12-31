package ar.facundogirardi.healthhub.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import ar.facundogirardi.healthhub.data.Api
import ar.facundogirardi.healthhub.data.ApiException
import ar.facundogirardi.healthhub.data.Prescription
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.temporal.ChronoUnit

// Control de pastillas: cuántas tengo y cuántas tomo de cada receta vigente y de los de venta libre
// (igual que en la web). Comprar o retirar queda en el historial y suma al stock.
// Los datos viven en la receta; el servidor descuenta las tomas y calcula cuándo se terminan.

private enum class PillMode { CORREGIR, CONFIG }

private val OK = Color(0xFF1B7F3B)
private val WARN_PILL = Color(0xFFB26A00)

private fun tracked(x: Prescription) = x.pillsPerDay > 0 && x.stockDate.isNotBlank()
private fun daysTo(iso: String) = runCatching { ChronoUnit.DAYS.between(LocalDate.now(), LocalDate.parse(iso)) }.getOrDefault(0L)
private fun num(s: String) = s.trim().replace(",", ".").toDoubleOrNull()

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PillsTab(api: Api, pid: String, snack: SnackbarHostState) {
    val data = rememberLoad(pid) { api.prescriptions(pid) }
    var edit by remember { mutableStateOf<Pair<Prescription, PillMode>?>(null) }
    var pickingUp by remember { mutableStateOf<Prescription?>(null) }
    val scope = rememberCoroutineScope()
    LoadView(data) { list ->
        val active = list.filter { it.isActive }
        val withStock = active.filter(::tracked).sortedBy { it.runsOutOn.ifBlank { "9" } }
        val without = active.filterNot(::tracked)
        PullToRefreshBox(isRefreshing = data.refreshing, onRefresh = data.reload) {
            LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.fillMaxSize()) {
                item {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Stat("${withStock.size}", "con control", Modifier.weight(1f))
                        Stat(fmtNum(withStock.sumOf { it.pillsPerDay }), "por día", Modifier.weight(1f))
                        val alerts = withStock.count { it.stockDue }
                        Stat("$alerts", "por terminarse", Modifier.weight(1f), if (alerts > 0) MaterialTheme.colorScheme.error else null)
                    }
                }
                if (active.isEmpty()) item { Empty("No hay medicamentos activos. Cargalos en la pestaña Medicamentos (＋ Nuevo → Con receta o Venta libre).") }
                items(withStock, key = { it.id }) { x -> PillCard(x, onEdit = { m -> edit = x to m }, onPickup = { pickingUp = x }) }
                if (without.isNotEmpty()) {
                    item { Text("Sin control de pastillas", style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 6.dp)) }
                    items(without, key = { "n" + it.id }) { x ->
                        Card(Modifier.fillMaxWidth()) {
                            Row(Modifier.padding(horizontal = 16.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                                Column(Modifier.weight(1f)) {
                                    Text(x.name, fontWeight = FontWeight.Medium)
                                    val info = listOf(if (x.isOtc) "venta libre" else "", x.presentation, x.dose).filter { it.isNotBlank() }.joinToString(" · ")
                                    if (info.isNotBlank()) Text(info, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                TextButton(onClick = { edit = x to PillMode.CONFIG }) { Text("Controlar") }
                            }
                        }
                    }
                }
            }
        }
    }
    edit?.let { (x, mode) -> PillDialog(api, pid, x, mode, onDismiss = { edit = null }, onDone = { msg -> edit = null; data.reload(); scope.launch { snack.showSnackbar(msg) } }) }
    pickingUp?.let { x ->
        val loaded = data.state
        val pharmacies = (if (loaded is Load.Ok) loaded.value else emptyList()).flatMap { r -> r.pickups.map { it.pharmacy } }.filter { it.isNotBlank() }.distinct()
        PickupDialog(api, pid, x, pharmacies, onDismiss = { pickingUp = null }, onDone = { msg -> pickingUp = null; data.reload(); scope.launch { snack.showSnackbar(msg) } })
    }
}

@Composable
private fun Stat(value: String, label: String, modifier: Modifier, color: Color? = null) {
    Card(modifier, colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.secondaryContainer)) {
        Column(Modifier.fillMaxWidth().padding(vertical = 12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Text(value, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Medium, color = color ?: MaterialTheme.colorScheme.onSecondaryContainer)
            Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSecondaryContainer)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PillCard(x: Prescription, onEdit: (PillMode) -> Unit, onPickup: () -> Unit) {
    val days = if (x.runsOutOn.isBlank()) 0L else daysTo(x.runsOutOn)
    val out = days <= 0
    val tone = when {
        out -> MaterialTheme.colorScheme.error
        x.stockDue -> WARN_PILL
        else -> OK
    }
    Card(
        Modifier.fillMaxWidth(),
        colors = if (x.stockDue) CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer) else CardDefaults.cardColors(),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.Bottom) {
                Text((if (x.isOtc) "🛒 " else "💊 ") + x.name, Modifier.weight(1f), style = MaterialTheme.typography.titleMedium)
                if (x.dose.isNotBlank()) Text(x.dose, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Row(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(18.dp)).background(MaterialTheme.colorScheme.surfaceContainerHigh).padding(vertical = 10.dp),
            ) {
                Big(fmtNum(x.pillsLeft), "tengo", Modifier.weight(1f))
                Big(fmtNum(x.pillsPerDay), "tomo por día", Modifier.weight(1f))
                Big(if (out) "0" else "$days", "días", Modifier.weight(1f), tone)
            }
            Box(Modifier.fillMaxWidth().height(10.dp).clip(RoundedCornerShape(50)).background(MaterialTheme.colorScheme.surfaceContainerHighest)) {
                Box(Modifier.fillMaxHeight().fillMaxWidth((days / 30f).coerceIn(0.03f, 1f)).clip(RoundedCornerShape(50)).background(tone))
            }
            if (x.schedule.isNotEmpty()) {
                Column(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(MaterialTheme.colorScheme.surfaceContainerLow).padding(10.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        x.schedule.forEach { sl ->
                            AssistChip(
                                onClick = {},
                                label = {
                                    Text((if (sl.alarm) "⏰ " else "🔕 ") + sl.time + " · " + fmtPills(sl.pills) + if (sl.pills > 1.0) " pastillas" else " pastilla")
                                },
                            )
                        }
                    }
                    if (x.schedule.size == 2 && x.schedule.all { it.pills == 0.5 }) {
                        Text(
                            "1 pastilla por día dividida: ½ a las ${x.schedule[0].time} y ½ a las ${x.schedule[1].time}",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
            val untilTxt = if (out) "Se terminaron el ${fmtDate(x.runsOutOn)}" else "Alcanzan hasta el ${fmtDate(LocalDate.parse(x.runsOutOn).minusDays(1).toString())}"
            Text(
                untilTxt + if (!out && x.stockAlertOn.isNotBlank()) " · aviso el ${fmtDate(x.stockAlertOn)}" else "",
                style = MaterialTheme.typography.bodyMedium, color = if (x.stockDue) tone else MaterialTheme.colorScheme.onSurface,
                fontWeight = if (x.stockDue) FontWeight.Bold else FontWeight.Normal,
            )
            Text(
                "Contadas el ${fmtDate(x.stockDate)}" +
                    (if (x.lastPickup.isNotBlank()) " · ${if (x.isOtc) "comprada" else "retirada"} el ${fmtDate(x.lastPickup)}" else "") +
                    if (x.treatmentDays > 0) " · tratamiento ${x.treatmentDays} días" else "",
                style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                Button(onClick = onPickup) { Text(if (x.isOtc) "🛒 Compré" else "✔ Retiré") }
                OutlinedButton(onClick = { onEdit(PillMode.CORREGIR) }) { Text("Modificar") }
                TextButton(onClick = { onEdit(PillMode.CONFIG) }) { Text("Control") }
            }
        }
    }
}

@Composable
private fun Big(value: String, label: String, modifier: Modifier, color: Color? = null) {
    Column(modifier, horizontalAlignment = Alignment.CenterHorizontally) {
        Text(value, style = MaterialTheme.typography.headlineMedium, color = color ?: MaterialTheme.colorScheme.onSurface)
        Text(label, style = MaterialTheme.typography.labelSmall, textAlign = TextAlign.Center, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun PillDialog(api: Api, pid: String, x: Prescription, mode: PillMode, onDismiss: () -> Unit, onDone: (String) -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val onAuthLost = LocalOnAuthLost.current
    val has = tracked(x)
    var amount by remember { mutableStateOf(if (has) fmtNum(x.pillsLeft) else if (x.pillsStock > 0) fmtNum(x.pillsStock) else "") }
    var perDay by remember { mutableStateOf(if (x.pillsPerDay > 0) fmtNum(x.pillsPerDay) else maxOf(1, x.alarms.size).toString()) }
    var alertDays by remember { mutableStateOf((x.stockAlertDays.takeIf { it > 0 } ?: 5).toString()) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val a = num(amount)
    val pd = num(perDay)
    val total = a ?: 0.0
    val decimal = KeyboardOptions(keyboardType = KeyboardType.Decimal)

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text(if (mode == PillMode.CORREGIR) "Modificar ${x.name}" else "Control de ${x.name}") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(amount, { amount = it }, label = { Text("¿Cuántas tenés ahora?") }, singleLine = true, keyboardOptions = decimal)
                OutlinedTextField(perDay, { perDay = it }, label = { Text("¿Cuántas tomás por día?") }, singleLine = true, keyboardOptions = decimal)
                if (mode == PillMode.CONFIG) OutlinedTextField(alertDays, { s -> alertDays = s.filter { it.isDigit() }.take(3) }, label = { Text("Avisarme días antes de que se terminen") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
                if (pd != null && pd > 0 && total > 0) {
                    Text(
                        "Alcanzan para unos ${(total / pd).toInt()} días de toma.",
                        style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium,
                    )
                }
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = {
            TextButton(enabled = !busy, onClick = {
                if (a == null || a < 0) { error = "Indicá una cantidad válida"; return@TextButton }
                if (pd == null || pd <= 0) { error = "Indicá cuántas tomás por día"; return@TextButton }
                busy = true
                error = null
                scope.launch {
                    try {
                        val ad = alertDays.toIntOrNull()?.coerceIn(0, 120) ?: 5
                        api.savePrescription(pid, x.id, x.withPerDay(pd).copy(stockAlertDays = ad).toInput(pillsStock = total, counted = true))
                        syncReminders(api, ctx)
                        onDone("Control actualizado")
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

package ar.facundogirardi.healthhub.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import ar.facundogirardi.healthhub.data.Api
import ar.facundogirardi.healthhub.data.ApiException
import ar.facundogirardi.healthhub.data.Dose
import ar.facundogirardi.healthhub.data.Prescription
import kotlinx.coroutines.launch

private val TAKEN = Color(0xFF1B7F3B)

/** Las recetas para la tarjeta «Tomas de hoy»: de una persona, o de todas si pid es null. */
@Composable
fun rememberTodayDoses(api: Api, pid: String?): Loaded<List<Prescription>> =
    rememberLoad(pid) { if (pid == null) api.allPrescriptions() else api.prescriptions(pid) }

/**
 * Tomas de hoy con un botón «Tomé» por toma. Las que no se marcan se descuentan solas al llegar
 * su horario. No muestra nada si hoy no hay tomas.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TodayDoses(api: Api, data: Loaded<List<Prescription>>, snack: SnackbarHostState, onChange: () -> Unit = {}) {
    val list = (data.state as? Load.Ok)?.value ?: return
    val rxs = list.filter { it.dosesToday.isNotEmpty() }
    if (rxs.isEmpty()) return
    val scope = rememberCoroutineScope()
    val onAuthLost = LocalOnAuthLost.current
    var busy by remember { mutableStateOf("") }
    var undo by remember { mutableStateOf<Pair<Prescription, Dose>?>(null) }
    val many = rxs.map { it.personId }.distinct().size > 1
    val pending = rxs.sumOf { x -> x.dosesToday.count { !it.taken && !it.auto } }

    fun toggle(x: Prescription, d: Dose) {
        busy = x.id + d.time
        scope.launch {
            try {
                if (d.taken) api.deleteIntake(x.personId, x.id, d.intakeId) else api.addIntake(x.personId, x.id, d.time)
                data.reload()
                onChange()
                snack.showSnackbar(if (d.taken) "Toma deshecha" else "Toma registrada: ${x.name}")
            } catch (e: ApiException) {
                if (e.code == 401) onAuthLost() else snack.showSnackbar(e.message ?: "Error")
            } finally {
                busy = ""
            }
        }
    }

    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer)) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("💊 Tomas de hoy", Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onPrimaryContainer)
                Text(if (pending > 0) "Faltan $pending" else "✔ Todas tomadas", style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onPrimaryContainer)
            }
            Text("Si no la marcás, se descuenta sola al llegar el horario.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onPrimaryContainer)
            rxs.forEachIndexed { i, x ->
                if (i > 0) HorizontalDivider()
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text((if (x.isOtc) "🛒 " else "") + x.name, fontWeight = FontWeight.Medium, color = MaterialTheme.colorScheme.onPrimaryContainer)
                    val info = listOfNotNull(
                        if (many) x.personName.ifBlank { null } else null,
                        x.dose.ifBlank { null },
                        if (x.pillsPerDay > 0 && x.stockDate.isNotBlank()) "quedan ${fmtNum(x.pillsLeft)}" else null,
                    )
                    if (info.isNotEmpty()) Text(info.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onPrimaryContainer)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        x.dosesToday.forEach { d ->
                            // Cantidad de la toma cuando no es una entera (½, 1½…).
                            val qty = if (d.pills > 0 && d.pills != 1.0) " · " + fmtPills(d.pills) else ""
                            val enabled = busy != x.id + d.time
                            if (d.auto || (d.taken && d.due)) {
                                // Ya pasó el horario: cuenta como tomada (marcada o automática).
                                AssistChip(onClick = {}, label = { Text("✔ " + d.time.ifBlank { "Tomada" } + if (d.auto) " · auto" else "", color = TAKEN) })
                            } else if (d.taken) {
                                OutlinedButton(onClick = { undo = x to d }, enabled = enabled) {
                                    Text("✔ " + d.time.ifBlank { "Tomada" } + qty, color = TAKEN)
                                }
                            } else {
                                Button(onClick = { toggle(x, d) }, enabled = enabled) {
                                    Text("Tomé" + (if (d.time.isNotBlank()) " ${d.time}" else "") + qty)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
    undo?.let { (x, d) ->
        AlertDialog(
            onDismissRequest = { undo = null },
            title = { Text("¿Deshacer la toma?") },
            text = { Text("${x.name}${if (d.time.isNotBlank()) " de las ${d.time}" else ""}" + (if (d.by.isNotBlank()) " (la marcó ${d.by})" else "") + ". Las pastillas vuelven al stock.") },
            confirmButton = { TextButton(onClick = { undo = null; toggle(x, d) }) { Text("Deshacer") } },
            dismissButton = { TextButton(onClick = { undo = null }) { Text("Cancelar") } },
        )
    }
}

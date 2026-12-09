@file:OptIn(ExperimentalLayoutApi::class)

package ar.facundogirardi.healthhub.ui

import android.app.DatePickerDialog
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import ar.facundogirardi.healthhub.data.Api
import ar.facundogirardi.healthhub.data.ApiException
import ar.facundogirardi.healthhub.data.Meta
import kotlinx.coroutines.launch
import java.time.LocalDate

internal class Field(val key: String, val label: String, val hint: String)
internal class Kind(val id: String, val label: String, val icon: String, val fields: List<Field>)

// Lo que se puede cargar a mano (igual que en la web). Primero se elige qué y después solo esos campos.
internal val KINDS = listOf(
    Kind("bp", "Presión", "🩺", listOf(Field("bp_sys", "Máx.", "120"), Field("bp_dia", "Mín.", "80"))),
    Kind("weight_kg", "Peso", "⚖️", listOf(Field("weight_kg", "Peso (kg)", "72,5"))),
    Kind("glucose_mg_dl", "Glucemia", "🩸", listOf(Field("glucose_mg_dl", "Glucemia (mg/dL)", "95"))),
    Kind("hr_avg", "Pulso", "❤️", listOf(Field("hr_avg", "Pulso (lpm)", "68"))),
    Kind("temperature_c", "Temperatura", "🌡️", listOf(Field("temperature_c", "Temperatura (°C)", "36,5"))),
    Kind("spo2", "Saturación", "🫁", listOf(Field("spo2", "Saturación (%)", "98"))),
    Kind("height_cm", "Altura", "📏", listOf(Field("height_cm", "Altura (cm)", "168"))),
)

private fun num(s: String): Double? = s.trim().replace(",", ".").toDoubleOrNull()

/** Carga de un control en dos pasos: "¿Qué querés cargar?" y después solo esos valores. */
@Composable
fun CheckupDialog(api: Api, pid: String, heightCm: Double, meta: Meta, onDismiss: () -> Unit, onDone: () -> Unit, initial: String? = null) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val onAuthLost = LocalOnAuthLost.current
    var date by remember { mutableStateOf(today()) }
    val sel = remember { mutableStateListOf<String>().apply { initial?.let { add(it) } } }
    val vals = remember { mutableStateMapOf<String, String>() }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    // Las métricas del catálogo sin botón propio (pasos, sueño…) aparecen como "otros valores".
    val known = KINDS.flatMap { k -> k.fields.map { it.key } }.toSet()
    val others = meta.metricTypes.filter { it.key !in known }.map { t ->
        Kind(t.key, t.label, "📊", listOf(Field(t.key, "${t.label} (${t.unit})", "${fmtNum(t.min, 0)}–${fmtNum(t.max, 0)}")))
    }
    val kinds = KINDS + others
    val chosen = sel.mapNotNull { id -> kinds.find { it.id == id } }

    val weight = num(vals["weight_kg"].orEmpty()) ?: 0.0
    val height = num(vals["height_cm"].orEmpty()) ?: heightCm
    val bmi = if (weight > 0 && height > 0) weight / ((height / 100) * (height / 100)) else 0.0

    fun save() {
        val values = mutableMapOf<String, Double>()
        for (k in chosen) for (f in k.fields) {
            val v = vals[f.key].orEmpty()
            if (v.isBlank()) continue
            val n = num(v)
            val t = meta.metricTypes.find { it.key == f.key }
            if (n == null || (t != null && t.max > 0 && (n < t.min || n > t.max))) {
                error = "${t?.label ?: f.label}: el valor tiene que estar entre ${fmtNum(t?.min ?: 0.0)} y ${fmtNum(t?.max ?: 0.0)} ${t?.unit.orEmpty()}"
                return
            }
            values[f.key] = n
        }
        if (("bp_sys" in values) != ("bp_dia" in values)) { error = "Para la presión cargá los dos valores: máxima y mínima."; return }
        if (values.isEmpty()) { error = "Cargá al menos un valor."; return }
        busy = true
        error = null
        scope.launch {
            try {
                api.addMetrics(pid, date, values)
                onDone()
            } catch (e: ApiException) {
                if (e.code == 401) onAuthLost() else error = e.message
            } finally {
                busy = false
            }
        }
    }

    // Paso 1: qué se quiere cargar.
    if (chosen.isEmpty()) {
        AlertDialog(
            onDismissRequest = onDismiss,
            title = { Text("¿Qué querés cargar?") },
            text = {
                Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    KINDS.chunked(2).forEach { row ->
                        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            row.forEach { k ->
                                OutlinedButton(onClick = { sel.add(k.id) }, modifier = Modifier.weight(1f).height(64.dp)) {
                                    Text(k.icon, style = MaterialTheme.typography.titleLarge)
                                    Text("  " + k.label, maxLines = 1)
                                }
                            }
                            if (row.size == 1) Spacer(Modifier.weight(1f))
                        }
                    }
                    if (others.isNotEmpty()) {
                        Text("Otros valores", style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(top = 4.dp))
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            others.forEach { k -> AssistChip(onClick = { sel.add(k.id) }, label = { Text(k.label) }) }
                        }
                    }
                }
            },
            confirmButton = {},
            dismissButton = { TextButton(onClick = onDismiss) { Text("Cancelar") } },
        )
        return
    }

    // Paso 2: solo los campos de lo elegido.
    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text(if (chosen.size == 1) "${chosen[0].icon} ${chosen[0].label}" else "Cargar control") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = {
                    val d = runCatching { LocalDate.parse(date) }.getOrDefault(LocalDate.now())
                    DatePickerDialog(ctx, { _, y, m, day -> date = LocalDate.of(y, m + 1, day).toString() }, d.year, d.monthValue - 1, d.dayOfMonth)
                        .apply { datePicker.maxDate = System.currentTimeMillis() }
                        .show()
                }, modifier = Modifier.fillMaxWidth()) { Text("Fecha: ${fmtDate(date)}") }
                chosen.forEach { k ->
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text("${k.icon} ${k.label}", Modifier.weight(1f), style = MaterialTheme.typography.titleSmall)
                        TextButton(enabled = !busy, onClick = {
                            sel.remove(k.id)
                            k.fields.forEach { vals.remove(it.key) }
                        }) { Text("Quitar") }
                    }
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        k.fields.forEachIndexed { i, f ->
                            if (i > 0 && k.id == "bp") Text("/")
                            OutlinedTextField(
                                vals[f.key].orEmpty(), { vals[f.key] = it },
                                label = { Text(f.label) }, placeholder = { Text(f.hint) }, singleLine = true,
                                keyboardOptions = KeyboardOptions(keyboardType = if (k.id == "bp") KeyboardType.Number else KeyboardType.Decimal),
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }
                }
                if (bmi > 0) Text(
                    "IMC con estos datos: ${fmtNum(bmi)}" + if (vals["height_cm"].isNullOrBlank()) " (altura de la ficha: ${fmtNum(heightCm, 0)} cm)" else "",
                    fontWeight = FontWeight.Medium,
                )
                val rest = kinds.filter { it.id !in sel }
                if (rest.isNotEmpty()) {
                    Text("¿Mediste algo más el mismo día?", style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(top = 4.dp))
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        rest.forEach { k -> AssistChip(onClick = { sel.add(k.id) }, label = { Text("＋ ${k.label}") }) }
                    }
                }
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = { TextButton(enabled = !busy, onClick = { save() }) { Text("Guardar") } },
        dismissButton = { TextButton(enabled = !busy, onClick = onDismiss) { Text("Cancelar") } },
    )
}

/** Accesos rápidos tipo "¿qué medís hoy?": un toque y se abre el formulario de ese valor. */
@Composable
fun QuickAdd(onPick: (String?) -> Unit) {
    Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(14.dp)) {
        (KINDS.take(6).map { Triple<String?, String, String>(it.id, it.icon, it.label) } + Triple<String?, String, String>(null, "＋", "Otro")).forEach { (id, icon, label) ->
            Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.width(64.dp)) {
                FilledTonalIconButton(onClick = { onPick(id) }, modifier = Modifier.size(56.dp)) { Text(icon, style = MaterialTheme.typography.titleLarge) }
                Text(label, style = MaterialTheme.typography.labelSmall, maxLines = 1)
            }
        }
    }
}

package ar.facundogirardi.healthhub.ui

import android.app.DatePickerDialog
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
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

// Lo que se mide en un control: en la consulta, en la farmacia o en casa (igual que en la web).
private val FIELDS = listOf(
    "weight_kg" to "Peso (kg)",
    "height_cm" to "Altura (cm)",
    "hr_avg" to "Pulso (lpm)",
    "glucose_mg_dl" to "Glucemia (mg/dL)",
    "temperature_c" to "Temperatura (°C)",
    "spo2" to "Saturación (%)",
)

private fun num(s: String): Double? = s.trim().replace(",", ".").toDoubleOrNull()

/** Carga rápida de un control: presión, peso, altura y el resto en un solo paso. */
@Composable
fun CheckupDialog(api: Api, pid: String, heightCm: Double, meta: Meta, onDismiss: () -> Unit, onDone: () -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val onAuthLost = LocalOnAuthLost.current
    var date by remember { mutableStateOf(today()) }
    val vals = remember { mutableStateMapOf<String, String>() }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val decimal = KeyboardOptions(keyboardType = KeyboardType.Decimal)

    val weight = num(vals["weight_kg"].orEmpty()) ?: 0.0
    val height = num(vals["height_cm"].orEmpty()) ?: heightCm
    val bmi = if (weight > 0 && height > 0) weight / ((height / 100) * (height / 100)) else 0.0

    fun save() {
        val values = mutableMapOf<String, Double>()
        for ((k, v) in vals) {
            if (v.isBlank()) continue
            val n = num(v)
            val t = meta.metricTypes.find { it.key == k }
            if (n == null || (t != null && t.max > 0 && (n < t.min || n > t.max))) {
                error = "${t?.label ?: k}: el valor tiene que estar entre ${fmtNum(t?.min ?: 0.0)} y ${fmtNum(t?.max ?: 0.0)} ${t?.unit.orEmpty()}"
                return
            }
            values[k] = n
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

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text("Cargar control") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Completá solo lo que mediste.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                OutlinedButton(onClick = {
                    val d = runCatching { LocalDate.parse(date) }.getOrDefault(LocalDate.now())
                    DatePickerDialog(ctx, { _, y, m, day -> date = LocalDate.of(y, m + 1, day).toString() }, d.year, d.monthValue - 1, d.dayOfMonth)
                        .apply { datePicker.maxDate = System.currentTimeMillis() }
                        .show()
                }, modifier = Modifier.fillMaxWidth()) { Text("Fecha: ${fmtDate(date)}") }
                Text("Presión arterial (mmHg)", style = MaterialTheme.typography.titleSmall)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(vals["bp_sys"].orEmpty(), { vals["bp_sys"] = it }, label = { Text("Máx.") }, placeholder = { Text("120") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
                    Text("/")
                    OutlinedTextField(vals["bp_dia"].orEmpty(), { vals["bp_dia"] = it }, label = { Text("Mín.") }, placeholder = { Text("80") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
                }
                FIELDS.forEach { (k, label) ->
                    OutlinedTextField(vals[k].orEmpty(), { vals[k] = it }, label = { Text(label) }, singleLine = true, keyboardOptions = decimal, modifier = Modifier.fillMaxWidth())
                }
                if (bmi > 0) Text(
                    "IMC con estos datos: ${fmtNum(bmi)}" + if (vals["height_cm"].isNullOrBlank()) " (altura de la ficha: ${fmtNum(heightCm, 0)} cm)" else "",
                    fontWeight = FontWeight.Medium,
                )
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = { TextButton(enabled = !busy, onClick = { save() }) { Text("Guardar control") } },
        dismissButton = { TextButton(enabled = !busy, onClick = onDismiss) { Text("Cancelar") } },
    )
}

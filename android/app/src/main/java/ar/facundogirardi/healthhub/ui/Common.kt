package ar.facundogirardi.healthhub.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import ar.facundogirardi.healthhub.data.ApiException
import java.text.NumberFormat
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.util.Locale

/** Se llama cuando la API responde 401: la app vuelve al login. */
val LocalOnAuthLost = compositionLocalOf<() -> Unit> { {} }

sealed interface Load<out T> {
    data object Loading : Load<Nothing>
    data class Ok<T>(val value: T) : Load<T>
    data class Err(val message: String) : Load<Nothing>
}

class Loaded<T>(val state: Load<T>, val reload: () -> Unit, val refreshing: Boolean)

/** Carga datos de la API y los vuelve a pedir con reload(). Un 401 lleva al login. */
@Composable
fun <T> rememberLoad(vararg keys: Any?, block: suspend () -> T): Loaded<T> {
    var tick by remember { mutableIntStateOf(0) }
    var state by remember(*keys) { mutableStateOf<Load<T>>(Load.Loading) }
    var refreshing by remember { mutableStateOf(false) }
    val onAuthLost = LocalOnAuthLost.current
    LaunchedEffect(*keys, tick) {
        refreshing = state is Load.Ok
        state = try {
            Load.Ok(block())
        } catch (e: ApiException) {
            if (e.code == 401) onAuthLost()
            if (state is Load.Ok && e.code == 0) state else Load.Err(e.message ?: "Error")
        }
        refreshing = false
    }
    return Loaded(state, { tick++ }, refreshing)
}

@Composable
fun <T> LoadView(l: Loaded<T>, content: @Composable (T) -> Unit) {
    when (val s = l.state) {
        is Load.Loading -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        is Load.Err -> ErrorView(s.message, l.reload)
        is Load.Ok -> content(s.value)
    }
}

@Composable
fun ErrorView(message: String, retry: () -> Unit) {
    Column(
        Modifier.fillMaxSize().padding(32.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text(message, textAlign = TextAlign.Center, style = MaterialTheme.typography.bodyLarge)
        Button(onClick = retry, modifier = Modifier.padding(top = 16.dp)) { Text("Reintentar") }
    }
}

@Composable
fun Empty(text: String) {
    Text(
        text,
        Modifier.fillMaxWidth().padding(32.dp),
        textAlign = TextAlign.Center,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

private val es = Locale.forLanguageTag("es-AR")
// Fechas siempre como DD/MM/AAAA.
private val dateFmt = DateTimeFormatter.ofPattern("dd/MM/yyyy", es)

fun fmtDate(iso: String): String = runCatching { LocalDate.parse(iso.take(10)).format(dateFmt) }.getOrDefault(iso)

fun fmtNum(v: Double, decimals: Int = 1): String =
    NumberFormat.getNumberInstance(es).apply { maximumFractionDigits = decimals; minimumFractionDigits = 0 }.format(v)

fun fmtBytes(n: Long): String = when {
    n < 1024 -> "$n B"
    n < 1024 * 1024 -> "${fmtNum(n / 1024.0, 0)} KB"
    else -> "${fmtNum(n / 1024.0 / 1024.0, 1)} MB"
}

fun today(): String = LocalDate.now().toString()
fun daysAgo(n: Long): String = LocalDate.now().minusDays(n).toString()

fun age(birth: String): Int? = runCatching {
    val b = LocalDate.parse(birth)
    java.time.Period.between(b, LocalDate.now()).years
}.getOrNull()

/** Cantidad de pastillas con mitades y cuartos: 0,5 → ½, 1,5 → 1½, 0,25 → ¼. */
fun fmtPills(v: Double): String {
    val whole = kotlin.math.floor(v + 1e-9).toInt()
    val frac = when (kotlin.math.round((v - whole) * 100).toInt()) {
        0 -> ""
        25 -> "¼"
        50 -> "½"
        75 -> "¾"
        else -> return fmtNum(v, 2)
    }
    return if (whole == 0 && frac.isNotEmpty()) frac else "$whole$frac"
}

/** Cambia las pastillas por día: si tiene horarios con cantidades distintas, se reparten en partes iguales. */
fun ar.facundogirardi.healthhub.data.Prescription.withPerDay(pd: Double) = when {
    schedule.isEmpty() -> copy(pillsPerDay = pd)
    kotlin.math.abs(schedule.sumOf { it.pills } - pd) < 1e-6 -> copy(pillsPerDay = pd)
    else -> copy(pillsPerDay = pd, schedule = schedule.map { it.copy(pills = pd / schedule.size) })
}

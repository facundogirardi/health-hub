package ar.facundogirardi.healthhub.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import kotlin.math.max
import kotlin.math.min

/**
 * Gráfico de una sola serie: barras para métricas que se suman (pasos), línea para promedios
 * (presión, peso). Línea de 2dp, barras con extremo redondeado de 4dp. Tocar un punto muestra
 * su valor; los extremos del eje van como texto debajo.
 */
@Composable
fun LineChart(points: List<Pair<String, Double>>, bars: Boolean, unit: String, modifier: Modifier = Modifier) {
    val color = seriesColor()
    val grid = MaterialTheme.colorScheme.outlineVariant
    val ink = MaterialTheme.colorScheme.onSurface
    var picked by remember(points) { mutableStateOf<Int?>(null) }
    val values = points.map { it.second }
    val lo = if (bars) 0.0 else values.min()
    val hi = values.max().let { if (it == lo) lo + 1 else it }
    Column(modifier.semantics { contentDescription = "Gráfico de ${points.size} días, mínimo ${fmtNum(values.min())}, máximo ${fmtNum(values.max())} $unit" }) {
            Canvas(
                Modifier.fillMaxWidth().weight(1f).pointerInput(points) {
                    detectTapGestures { o ->
                        val step = size.width.toFloat() / max(1, points.size - (if (bars) 0 else 1))
                        val i = if (bars) (o.x / step).toInt() else ((o.x + step / 2) / step).toInt()
                        picked = i.coerceIn(0, points.lastIndex)
                    }
                },
            ) {
                val h = size.height
                val w = size.width
                fun y(v: Double) = (h - ((v - lo) / (hi - lo)) * (h - 8f) - 4f).toFloat()
                // Líneas de referencia: base y máximo.
                drawLine(grid, Offset(0f, y(lo)), Offset(w, y(lo)), strokeWidth = 1f)
                drawLine(grid, Offset(0f, y(hi)), Offset(w, y(hi)), strokeWidth = 1f)
                if (bars) {
                    val step = w / points.size
                    val bw = min(24.dp.toPx(), step * 0.7f)
                    points.forEachIndexed { i, (_, v) ->
                        val top = y(v)
                        val x = i * step + (step - bw) / 2
                        val r = min(4.dp.toPx(), bw / 2)
                        drawRoundRect(color, Offset(x, top), Size(bw, y(lo) - top), CornerRadius(r, r), alpha = if (picked == null || picked == i) 1f else 0.45f)
                    }
                } else {
                    val step = w / max(1, points.size - 1)
                    val path = Path()
                    points.forEachIndexed { i, (_, v) -> if (i == 0) path.moveTo(0f, y(v)) else path.lineTo(i * step, y(v)) }
                    drawPath(path, color, style = Stroke(width = 2.dp.toPx()))
                    picked?.let { i -> drawCircle(color, 4.dp.toPx(), Offset(i * step, y(points[i].second))) }
                }
                picked?.let { i ->
                    val step = if (bars) w / points.size else w / max(1, points.size - 1)
                    val x = if (bars) i * step + step / 2 else i * step
                    drawLine(ink.copy(alpha = 0.4f), Offset(x, 0f), Offset(x, h), strokeWidth = 1f)
                }
            }
        Row(Modifier.fillMaxWidth()) {
            val sel = picked?.let { points[it] }
            Text(
                if (sel != null) "${fmtDate(sel.first)}: ${fmtNum(sel.second)} $unit" else "${fmtDate(points.first().first)} — ${fmtDate(points.last().first)}",
                Modifier.weight(1f),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text("mín ${fmtNum(values.min())} · máx ${fmtNum(values.max())}", style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

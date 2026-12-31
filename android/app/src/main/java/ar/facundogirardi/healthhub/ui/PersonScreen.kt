@file:OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)

package ar.facundogirardi.healthhub.ui

import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.PrimaryScrollableTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import ar.facundogirardi.healthhub.data.Api
import ar.facundogirardi.healthhub.data.ApiException
import ar.facundogirardi.healthhub.data.CATEGORY_LABELS
import ar.facundogirardi.healthhub.data.Doc
import ar.facundogirardi.healthhub.data.HealthRecord
import ar.facundogirardi.healthhub.data.Meta
import ar.facundogirardi.healthhub.data.MetricType
import ar.facundogirardi.healthhub.data.Overview
import ar.facundogirardi.healthhub.data.RECORD_LABELS
import ar.facundogirardi.healthhub.data.Stat
import kotlinx.coroutines.launch

private val TABS = listOf("Resumen", "Medicamentos", "Pastillas", "Documentos", "Métricas", "Historia")

@Composable
fun PersonScreen(api: Api, pid: String, name: String, meta: Meta, onBack: () -> Unit, onSettings: (() -> Unit)? = null) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val snack = remember { SnackbarHostState() }
    Scaffold(
        topBar = {
            // Con onSettings es la pantalla principal (usuario con una sola ficha): sin volver, con la cuenta.
            TopAppBar(
                title = { Text(name, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                navigationIcon = { if (onSettings == null) TextButton(onClick = onBack) { Text("‹") } },
                actions = { if (onSettings != null) TextButton(onClick = onSettings) { Text("Cuenta") } },
            )
        },
        snackbarHost = { SnackbarHost(snack) },
    ) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            PrimaryScrollableTabRow(selectedTabIndex = tab, edgePadding = 8.dp) {
                TABS.forEachIndexed { i, t -> Tab(selected = tab == i, onClick = { tab = i }, text = { Text(t, maxLines = 1) }) }
            }
            when (tab) {
                0 -> SummaryTab(api, pid, meta, snack)
                1 -> PrescriptionsTab(api, pid, meta, snack)
                2 -> PillsTab(api, pid, snack)
                3 -> DocumentsTab(api, pid, meta, snack)
                4 -> MetricsTab(api, pid, meta)
                else -> RecordsTab(api, pid, snack)
            }
        }
    }
}

@Composable
private fun Section(title: String, content: @Composable () -> Unit) {
    Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainerLow)) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(title, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary)
            content()
        }
    }
}

@Composable
private fun KV(k: String, v: String) {
    Row(Modifier.fillMaxWidth()) {
        Text(k, Modifier.weight(1f), color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(v, fontWeight = FontWeight.Medium)
    }
}

// ---------- Resumen ----------

@Composable
private fun SummaryTab(api: Api, pid: String, meta: Meta, snack: SnackbarHostState) {
    val ov = rememberLoad(pid) { api.overview(pid) }
    val doses = rememberTodayDoses(api, pid)
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var checkup by remember { mutableStateOf(false) }
    var checkupKind by remember { mutableStateOf<String?>(null) }
    LoadView(ov) { o ->
        if (checkup) CheckupDialog(api, pid, o.person.heightCm, meta, initial = checkupKind, onDismiss = { checkup = false }, onDone = {
            checkup = false
            ov.reload()
            scope.launch { snack.showSnackbar("Valores guardados") }
        })
        PullToRefreshBox(isRefreshing = ov.refreshing, onRefresh = { ov.reload(); doses.reload() }) {
            LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.fillMaxSize()) {
                item { TodayDoses(api, doses, snack, onChange = ov.reload) }
                item {
                    Section("¿Qué querés cargar?") { QuickAdd { checkupKind = it; checkup = true } }
                }
                item { Basics(o) }
                val p = o.person
                if (!p.allergies.isNullOrEmpty() || !p.conditions.isNullOrEmpty()) item {
                    Section("Alergias y condiciones") {
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            p.allergies.orEmpty().forEach { AssistChip(onClick = {}, label = { Text("⚠ $it") }) }
                            p.conditions.orEmpty().forEach { AssistChip(onClick = {}, label = { Text(it) }) }
                        }
                    }
                }
                val rxs = o.prescriptions.orEmpty()
                if (rxs.isNotEmpty()) item {
                    Section("Medicamentos") {
                        rxs.forEach { x ->
                            Text((if (x.isOtc) "🛒 " else "") + x.name + if (x.dose.isNotBlank()) " — ${x.dose}" else "", fontWeight = FontWeight.Medium)
                            val line = listOfNotNull(
                                if (x.alarms.isNotEmpty()) "⏰ " + x.alarms.joinToString(", ") else null,
                                if (x.isOtc) "venta libre" else "hasta " + fmtDate(x.validTo),
                                if (!x.isOtc && !x.pickedUp) "sin retirar" else null,
                            ).joinToString(" · ")
                            Text(line, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            if (x.stockDue) Text("💊 " + stockText(x), style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.error)
                            if (x.remindDue) Text("🔔 " + remindText(x), style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.tertiary)
                            if (!x.isOtc && x.chronic && x.pickedUp && x.needsRenewal) {
                                Text("⚠ Tratamiento crónico sin próxima receta (vence el ${fmtDate(x.validTo)})", style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.tertiary)
                            }
                        }
                    }
                }
                if (!p.medications.isNullOrEmpty()) item {
                    Section("Medicación") {
                        p.medications.orEmpty().forEach { m ->
                            Text(m.name + if (m.dose.isNotBlank()) " — ${m.dose}" else "", fontWeight = FontWeight.Medium)
                            if (m.notes.isNotBlank()) Text(m.notes, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
                if (!p.contacts.isNullOrEmpty()) item {
                    Section("Contactos de emergencia") {
                        p.contacts.orEmpty().forEach { c ->
                            Row(
                                Modifier.fillMaxWidth().clickable(enabled = c.phone.isNotBlank()) {
                                    ctx.startActivity(Intent(Intent.ACTION_DIAL, Uri.parse("tel:" + c.phone.filter { it.isDigit() || it == '+' })))
                                }.padding(vertical = 4.dp),
                            ) {
                                Column(Modifier.weight(1f)) {
                                    Text(c.name, fontWeight = FontWeight.Medium)
                                    if (c.relation.isNotBlank()) Text(c.relation, style = MaterialTheme.typography.bodySmall)
                                }
                                if (c.phone.isNotBlank()) Text("📞 ${c.phone}", color = MaterialTheme.colorScheme.primary)
                            }
                        }
                    }
                }
                val stats = o.metricStats.orEmpty().filter { it.count > 0 }
                if (stats.isNotEmpty()) {
                    item { Text("Últimos 90 días", style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 4.dp)) }
                    items(stats, key = { it.metric }) { s ->
                        val type = meta.metricTypes.find { it.key == s.metric } ?: MetricType(key = s.metric, label = s.metric)
                        val points = o.series90d.orEmpty().mapNotNull { d -> d.values[s.metric]?.let { d.date to it } }
                        MetricCard(type, s, points)
                    }
                }
                if (p.notes.isNotBlank()) item { Section("Notas") { Text(p.notes) } }
            }
        }
    }
}

@Composable
private fun Basics(o: Overview) {
    val p = o.person
    Section("Datos") {
        o.ageYears?.let { KV("Edad", "$it años") }
        if (p.birthDate.isNotBlank()) KV("Nacimiento", fmtDate(p.birthDate))
        if (p.bloodType.isNotBlank()) KV("Grupo sanguíneo", p.bloodType)
        if (p.heightCm > 0) KV("Altura", "${fmtNum(p.heightCm, 0)} cm")
        o.bmi?.let { KV("IMC", fmtNum(it)) }
        if (p.insurance.isNotBlank()) KV("Cobertura", p.insurance + if (p.insuranceId.isNotBlank()) " · ${p.insuranceId}" else "")
        if (p.documentId.isNotBlank()) KV("Documento", p.documentId)
        KV("Historia", "${o.recordCount} registros · ${o.documentCount} documentos")
    }
}

@Composable
private fun MetricCard(type: MetricType, s: Stat, points: List<Pair<String, Double>>) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(verticalAlignment = Alignment.Bottom) {
                Text(type.label, Modifier.weight(1f), style = MaterialTheme.typography.titleSmall)
                Text("${fmtNum(s.last)} ${type.unit}", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
            }
            Text(
                "Promedio 30 días: ${fmtNum(s.avg30d)} ${type.unit}" + if (s.trendPct != 0.0) " · ${if (s.trendPct > 0) "▲" else "▼"} ${fmtNum(kotlin.math.abs(s.trendPct), 0)}% vs. mes anterior" else "",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (points.size >= 2) LineChart(points, bars = type.agg == "sum", unit = type.unit, modifier = Modifier.fillMaxWidth().height(120.dp))
        }
    }
}

// ---------- Historia ----------

@Composable
private fun RecordsTab(api: Api, pid: String, snack: SnackbarHostState) {
    val data = rememberLoad(pid) { api.records(pid) to api.documents(pid) }
    var filter by rememberSaveable { mutableStateOf("") }
    LoadView(data) { (records, docs) ->
        val types = records.map { it.type }.distinct()
        val shown = records.filter { filter.isEmpty() || it.type == filter }
        PullToRefreshBox(isRefreshing = data.refreshing, onRefresh = data.reload) {
            LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp), modifier = Modifier.fillMaxSize()) {
                if (types.size > 1) item {
                    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        FilterChip(selected = filter.isEmpty(), onClick = { filter = "" }, label = { Text("Todo") })
                        types.forEach { t -> FilterChip(selected = filter == t, onClick = { filter = if (filter == t) "" else t }, label = { Text(RECORD_LABELS[t] ?: t) }) }
                    }
                }
                if (shown.isEmpty()) item { Empty("No hay registros en la historia clínica.") }
                var lastYear = ""
                shown.forEach { r ->
                    val year = r.date.take(4)
                    if (year != lastYear) {
                        lastYear = year
                        item(key = "y$year") { Text(year, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 6.dp)) }
                    }
                    item(key = r.id) { RecordCard(api, r, docs, snack) }
                }
            }
        }
    }
}

@Composable
private fun RecordCard(api: Api, r: HealthRecord, docs: List<Doc>, snack: SnackbarHostState) {
    var open by remember { mutableStateOf(false) }
    Card(Modifier.fillMaxWidth().clickable { open = !open }) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text("${fmtDate(r.date)} · ${RECORD_LABELS[r.type] ?: r.type}", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
            Text(r.title, style = MaterialTheme.typography.titleMedium)
            val who = listOf(r.professional, r.specialty, r.institution).filter { it.isNotBlank() }
            if (who.isNotEmpty()) Text(who.joinToString(" · "), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (r.diagnosis.isNotBlank()) Text("Diagnóstico: ${r.diagnosis}", style = MaterialTheme.typography.bodyMedium)
            if (r.notes.isNotBlank()) Text(r.notes, maxLines = if (open) Int.MAX_VALUE else 2, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
            val attached = docs.filter { it.id in r.documentIds.orEmpty() || it.recordId == r.id }
            attached.forEach { d -> DocRow(api, d, snack, compact = true) }
        }
    }
}

// ---------- Documentos ----------

@Composable
private fun DocumentsTab(api: Api, pid: String, meta: Meta, snack: SnackbarHostState) {
    val docs = rememberLoad(pid) { api.documents(pid) }
    var filter by rememberSaveable { mutableStateOf("") }
    var picked by remember { mutableStateOf<Uri?>(null) }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { picked = it }
    var photo by remember { mutableStateOf<Uri?>(null) }
    val camera = rememberCamera { photo = it }
    Box(Modifier.fillMaxSize()) {
        LoadView(docs) { list ->
            val cats = list.map { it.category }.distinct()
            val shown = list.filter { filter.isEmpty() || it.category == filter }
            PullToRefreshBox(isRefreshing = docs.refreshing, onRefresh = docs.reload) {
                LazyColumn(contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 16.dp, bottom = 96.dp), verticalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxSize()) {
                    if (cats.size > 1) item {
                        Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            FilterChip(selected = filter.isEmpty(), onClick = { filter = "" }, label = { Text("Todos") })
                            cats.forEach { c -> FilterChip(selected = filter == c, onClick = { filter = if (filter == c) "" else c }, label = { Text(CATEGORY_LABELS[c] ?: c) }) }
                        }
                    }
                    if (shown.isEmpty()) item { Empty("No hay documentos. Subí el primero con el botón de abajo: un PDF o una foto del estudio.") }
                    items(shown, key = { it.id }) { d -> Card(Modifier.fillMaxWidth()) { Box(Modifier.padding(horizontal = 12.dp, vertical = 4.dp)) { DocRow(api, d, snack) } } }
                }
            }
        }
        Row(Modifier.align(Alignment.BottomEnd).padding(20.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            ExtendedFloatingActionButton(
                onClick = { pick.launch("*/*") },
                containerColor = MaterialTheme.colorScheme.secondaryContainer,
            ) { Text("📎 Archivo") }
            ExtendedFloatingActionButton(onClick = camera) { Text("📷 Sacar foto") }
        }
    }
    picked?.let { uri ->
        UploadDialog(api, pid, uri, meta, onDismiss = { picked = null }, onDone = { picked = null; docs.reload() }, snack = snack)
    }
    photo?.let { uri ->
        UploadDialog(api, pid, uri, meta, onDismiss = { photo = null }, onDone = { photo = null; docs.reload() }, snack = snack, retake = camera)
    }
}

@Composable
private fun DocRow(api: Api, d: Doc, snack: SnackbarHostState, compact: Boolean = false) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    var busy by remember { mutableStateOf(false) }
    val onAuthLost = LocalOnAuthLost.current
    Column {
        Row(
            Modifier.fillMaxWidth().clickable(enabled = !busy) {
                busy = true
                scope.launch {
                    try {
                        val f = api.download(d)
                        val uri = FileProvider.getUriForFile(ctx, ctx.packageName + ".files", f)
                        val intent = Intent(Intent.ACTION_VIEW).setDataAndType(uri, d.contentType).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                        try {
                            ctx.startActivity(Intent.createChooser(intent, d.filename))
                        } catch (_: ActivityNotFoundException) {
                            snack.showSnackbar("No hay una app instalada para abrir ${d.contentType}")
                        }
                    } catch (e: ApiException) {
                        if (e.code == 401) onAuthLost() else snack.showSnackbar(e.message ?: "Error")
                    } finally {
                        busy = false
                    }
                }
            }.padding(vertical = if (compact) 4.dp else 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(if (d.contentType == "application/pdf") "📄" else "🖼", Modifier.padding(end = 10.dp))
            Column(Modifier.weight(1f)) {
                Text(d.filename, maxLines = 1, overflow = TextOverflow.Ellipsis, fontWeight = FontWeight.Medium)
                if (!compact) Text(
                    listOf(CATEGORY_LABELS[d.category] ?: d.category, fmtDate(d.date), fmtBytes(d.size)).filter { it.isNotBlank() }.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                if (!compact && d.description.isNotBlank()) Text(d.description, style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
        }
        if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
    }
}

@Composable
fun UploadDialog(
    api: Api, pid: String, uri: Uri, meta: Meta, onDismiss: () -> Unit, onDone: () -> Unit, snack: SnackbarHostState,
    initialCategory: String? = null, retake: (() -> Unit)? = null,
) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val cats = meta.documentCategories.ifEmpty { CATEGORY_LABELS.keys.toList() }
    var category by remember { mutableStateOf(initialCategory?.takeIf { it in cats } ?: if (retake != null && "estudio" in cats) "estudio" else cats.first()) }
    var date by remember { mutableStateOf(today()) }
    var description by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val filename = remember(uri) {
        ctx.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c -> if (c.moveToFirst()) c.getString(0) else null } ?: "documento"
    }
    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text(if (retake != null) "Subir foto" else "Subir documento") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                if (retake != null) {
                    val thumb = remember(uri) { photoPreview(ctx, uri) }
                    if (thumb != null) Image(thumb, contentDescription = "Foto", modifier = Modifier.fillMaxWidth().height(180.dp), contentScale = ContentScale.Fit)
                    TextButton(enabled = !busy, onClick = { onDismiss(); retake() }) { Text("📷 Sacar otra") }
                } else Text(filename, fontWeight = FontWeight.Medium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text("Categoría", style = MaterialTheme.typography.labelMedium)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    cats.forEach { c -> FilterChip(selected = category == c, onClick = { category = c }, label = { Text(CATEGORY_LABELS[c] ?: c) }) }
                }
                DateButton("Fecha del estudio", date, { date = it }, Modifier.fillMaxWidth())
                OutlinedTextField(description, { description = it }, label = { Text("Descripción (opcional)") })
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                HorizontalDivider()
                Text("Formatos: PDF, JPG, PNG o WEBP, hasta ${meta.maxUploadMb} MB.", style = MaterialTheme.typography.bodySmall)
            }
        },
        confirmButton = {
            TextButton(enabled = !busy, onClick = {
                busy = true
                error = null
                scope.launch {
                    try {
                        val raw = ctx.contentResolver.openInputStream(uri)?.use { it.readBytes() } ?: throw ApiException(0, "No se pudo leer el archivo")
                        val bytes = if (retake != null) shrinkPhoto(ctx, uri, raw) else raw
                        if (bytes.size > meta.maxUploadMb * 1024 * 1024) throw ApiException(413, "El archivo supera ${meta.maxUploadMb} MB")
                        val mime = if (retake != null) "image/jpeg" else ctx.contentResolver.getType(uri) ?: "application/octet-stream"
                        api.upload(pid, filename, mime, bytes, category, date, description)
                        snack.showSnackbar("Documento subido")
                        onDone()
                    } catch (e: ApiException) {
                        error = e.message
                    } finally {
                        busy = false
                    }
                }
            }) { Text("Subir") }
        },
        dismissButton = { TextButton(enabled = !busy, onClick = onDismiss) { Text("Cancelar") } },
    )
}

// ---------- Métricas ----------

private val RANGES = listOf(30L to "30 días", 90L to "90 días", 365L to "1 año")

@Composable
private fun MetricsTab(api: Api, pid: String, meta: Meta) {
    var days by rememberSaveable { mutableStateOf(90L) }
    val data = rememberLoad(pid, days) { api.metrics(pid, daysAgo(days), today()) }
    Column(Modifier.fillMaxSize()) {
        Row(Modifier.padding(horizontal = 16.dp, vertical = 10.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            RANGES.forEach { (d, label) -> FilterChip(selected = days == d, onClick = { days = d }, label = { Text(label) }) }
        }
        LoadView(data) { m ->
            val dayList = m.days.orEmpty()
            val stats = m.stats.orEmpty().associateBy { it.metric }
            val types = meta.metricTypes.filter { t -> dayList.any { t.key in it.values } }
            PullToRefreshBox(isRefreshing = data.refreshing, onRefresh = data.reload) {
                LazyColumn(contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 24.dp), verticalArrangement = Arrangement.spacedBy(12.dp), modifier = Modifier.fillMaxSize()) {
                    if (types.isEmpty()) item { Empty("No hay métricas en este período. Se cargan a mano o se importan de Google Fit (Takeout) desde la web.") }
                    items(types, key = { it.key }) { t ->
                        val pts = dayList.mapNotNull { d -> d.values[t.key]?.let { d.date to it } }
                        val s = stats[t.key] ?: Stat(metric = t.key, last = pts.lastOrNull()?.second ?: 0.0, avg30d = pts.map { it.second }.average(), count = pts.size)
                        MetricCard(t, s, pts)
                    }
                }
            }
        }
    }
}

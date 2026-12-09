@file:OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)

package ar.facundogirardi.healthhub.ui

import android.content.ClipData
import android.content.ClipboardManager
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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Card
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.PrimaryTabRow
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import ar.facundogirardi.healthhub.data.AdminOverview
import ar.facundogirardi.healthhub.data.Api
import ar.facundogirardi.healthhub.data.ApiException
import ar.facundogirardi.healthhub.data.User
import kotlinx.coroutines.launch
import java.security.SecureRandom
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

private val ADMIN_TABS = listOf("Usuarios", "Estado", "Auditoría")
private val dateTime = DateTimeFormatter.ofPattern("d MMM yyyy HH:mm", Locale.forLanguageTag("es-AR"))

private fun fmtTime(iso: String): String =
    runCatching { OffsetDateTime.parse(iso) }.getOrNull()?.takeIf { it.year > 1 }
        ?.atZoneSameInstant(ZoneId.systemDefault())?.format(dateTime) ?: "nunca"

/** Contraseña temporal aleatoria (sin caracteres que se confunden), como en la web. */
private fun genPassword(): String {
    val a = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
    val r = SecureRandom()
    return (1..14).map { a[r.nextInt(a.length)] }.joinToString("") + "7"
}

@Composable
fun AdminScreen(api: Api, me: User?, onBack: () -> Unit) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val snack = remember { SnackbarHostState() }
    Scaffold(
        topBar = { TopAppBar(title = { Text("Administración") }, navigationIcon = { TextButton(onClick = onBack) { Text("‹") } }) },
        snackbarHost = { SnackbarHost(snack) },
    ) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            PrimaryTabRow(selectedTabIndex = tab) {
                ADMIN_TABS.forEachIndexed { i, t -> Tab(selected = tab == i, onClick = { tab = i }, text = { Text(t, maxLines = 1) }) }
            }
            when (tab) {
                0 -> UsersTab(api, me, snack)
                else -> StatusTab(api, audit = tab == 2)
            }
        }
    }
}

// ---------- Usuarios ----------

@Composable
private fun UsersTab(api: Api, me: User?, snack: SnackbarHostState) {
    val users = rememberLoad { api.users() }
    val scope = rememberCoroutineScope()
    val onAuthLost = LocalOnAuthLost.current
    var creating by remember { mutableStateOf(false) }
    var resetting by remember { mutableStateOf<User?>(null) }
    var deleting by remember { mutableStateOf<User?>(null) }

    fun act(ok: String, block: suspend () -> Unit) {
        scope.launch {
            try {
                block()
                users.reload()
                snack.showSnackbar(ok)
            } catch (e: ApiException) {
                if (e.code == 401) onAuthLost() else snack.showSnackbar(e.message ?: "Error")
            }
        }
    }

    Box(Modifier.fillMaxSize()) {
        LoadView(users) { list ->
            PullToRefreshBox(isRefreshing = users.refreshing, onRefresh = users.reload) {
                LazyColumn(
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 16.dp, bottom = 96.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    item {
                        Text(
                            "No hay registro abierto: solo el administrador crea cuentas. Las contraseñas iniciales son temporales y se cambian en el primer ingreso.",
                            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    items(list, key = { it.id }) { u ->
                        val self = u.id == me?.id
                        Card(Modifier.fillMaxWidth()) {
                            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Column(Modifier.weight(1f)) {
                                        Text(u.displayName.ifBlank { u.username } + if (self) " (vos)" else "", style = MaterialTheme.typography.titleMedium)
                                        Text("@${u.username}", color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                    val (label, color) = when {
                                        u.disabled -> "Deshabilitado" to MaterialTheme.colorScheme.error
                                        u.mustChangePassword -> "Clave temporal" to MaterialTheme.colorScheme.tertiary
                                        else -> "Activo" to MaterialTheme.colorScheme.primary
                                    }
                                    Text(label, color = color, style = MaterialTheme.typography.labelLarge)
                                }
                                Text("Último ingreso: ${fmtTime(u.lastLogin)}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    FilterChip(
                                        selected = u.role == "member", enabled = !self, label = { Text("Miembro") },
                                        onClick = { if (u.role != "member") act("Rol actualizado") { api.updateUser(u.id, role = "member") } },
                                    )
                                    FilterChip(
                                        selected = u.role == "admin", enabled = !self, label = { Text("Administrador") },
                                        onClick = { if (u.role != "admin") act("Rol actualizado") { api.updateUser(u.id, role = "admin") } },
                                    )
                                }
                                if (!self) {
                                    HorizontalDivider()
                                    Row {
                                        TextButton(onClick = { resetting = u }) { Text("Resetear clave") }
                                        TextButton(onClick = {
                                            act(if (u.disabled) "Usuario habilitado" else "Usuario deshabilitado") { api.updateUser(u.id, disabled = !u.disabled) }
                                        }) { Text(if (u.disabled) "Habilitar" else "Deshabilitar") }
                                        TextButton(onClick = { deleting = u }) { Text("Borrar", color = MaterialTheme.colorScheme.error) }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
        ExtendedFloatingActionButton(onClick = { creating = true }, modifier = Modifier.align(Alignment.BottomEnd).padding(20.dp)) { Text("＋ Nuevo usuario") }
    }

    if (creating) UserDialog(api, null, onDismiss = { creating = false }, onDone = {
        creating = false
        users.reload()
        scope.launch { snack.showSnackbar("Usuario creado") }
    })
    resetting?.let { u ->
        UserDialog(api, u, onDismiss = { resetting = null }, onDone = {
            resetting = null
            users.reload()
            scope.launch { snack.showSnackbar("Contraseña reseteada") }
        })
    }
    deleting?.let { u ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text("¿Borrar a ${u.username}?") },
            text = { Text("Sus fichas pasan a tu cuenta.") },
            confirmButton = {
                TextButton(onClick = { deleting = null; act("Usuario borrado") { api.deleteUser(u.id) } }) {
                    Text("Borrar", color = MaterialTheme.colorScheme.error)
                }
            },
            dismissButton = { TextButton(onClick = { deleting = null }) { Text("Cancelar") } },
        )
    }
}

/** Alta de usuario o reseteo de clave (reset != null). */
@Composable
private fun UserDialog(api: Api, reset: User?, onDismiss: () -> Unit, onDone: () -> Unit) {
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val onAuthLost = LocalOnAuthLost.current
    var username by remember { mutableStateOf("") }
    var display by remember { mutableStateOf("") }
    var role by remember { mutableStateOf("member") }
    var password by remember { mutableStateOf(genPassword()) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val validUser = Regex("[a-z0-9][a-z0-9._-]{2,31}").matches(username)

    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text(if (reset != null) "Resetear la clave de ${reset.username}" else "Nuevo usuario") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (reset == null) {
                    OutlinedTextField(
                        username, { username = it.lowercase().trim() }, label = { Text("Usuario") }, singleLine = true,
                        isError = username.isNotEmpty() && !validUser,
                        supportingText = { Text("3 a 32: minúsculas, números, punto o guion") },
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii), modifier = Modifier.fillMaxWidth(),
                    )
                    OutlinedTextField(display, { display = it }, label = { Text("Nombre visible") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    Text("Rol", style = MaterialTheme.typography.labelMedium)
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        FilterChip(selected = role == "member", onClick = { role = "member" }, label = { Text("Miembro") })
                        FilterChip(selected = role == "admin", onClick = { role = "admin" }, label = { Text("Administrador") })
                    }
                }
                OutlinedTextField(
                    password, { password = it }, label = { Text("Contraseña temporal") }, singleLine = true,
                    textStyle = MaterialTheme.typography.bodyLarge.copy(fontFamily = FontFamily.Monospace), modifier = Modifier.fillMaxWidth(),
                )
                Row {
                    TextButton(onClick = { password = genPassword() }) { Text("↻ Generar otra") }
                    TextButton(onClick = {
                        ctx.getSystemService(ClipboardManager::class.java)?.setPrimaryClip(ClipData.newPlainText("Contraseña", password))
                    }) { Text("Copiar") }
                }
                Text("Pasásela por un canal seguro: la va a tener que cambiar al ingresar.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = {
            TextButton(enabled = !busy && (reset != null || validUser) && password.isNotBlank(), onClick = {
                busy = true
                error = null
                scope.launch {
                    try {
                        if (reset != null) api.updateUser(reset.id, password = password) else api.createUser(username, display.trim(), password, role)
                        onDone()
                    } catch (e: ApiException) {
                        if (e.code == 401) onAuthLost() else error = e.message
                    } finally {
                        busy = false
                    }
                }
            }) { Text(if (reset != null) "Resetear" else "Crear") }
        },
        dismissButton = { TextButton(enabled = !busy, onClick = onDismiss) { Text("Cancelar") } },
    )
}

// ---------- Estado y auditoría ----------

@Composable
private fun StatusTab(api: Api, audit: Boolean) {
    val data = rememberLoad { api.adminOverview() }
    LoadView(data) { o ->
        PullToRefreshBox(isRefreshing = data.refreshing, onRefresh = data.reload) {
            LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp), modifier = Modifier.fillMaxSize()) {
                if (audit) {
                    val list = o.audit.orEmpty()
                    if (list.isEmpty()) item { Empty("Sin acciones registradas.") }
                    items(list, key = { it.id }) { e ->
                        Card(Modifier.fillMaxWidth()) {
                            Column(Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                                Text(
                                    e.action, fontWeight = FontWeight.Medium,
                                    color = if (e.action.contains("fallido")) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface,
                                )
                                Text("${fmtTime(e.time)} · ${e.username.ifBlank { "—" }} · ${e.ip}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                if (e.target.isNotBlank()) Text(e.target, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }
                } else {
                    item { StatusCards(o) }
                }
            }
        }
    }
}

@Composable
private fun StatusCards(o: AdminOverview) {
    val a = o.app
    val pct = if (o.storageLimitBytes > 0) o.documentBytes * 100.0 / o.storageLimitBytes else 0.0
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        StatCard("Usuarios", "${o.users}", "${o.activeUsers30d} activos en 30 días")
        StatCard("Pedidos desde el inicio", fmtNum(a.requests.toDouble(), 0), "instancia activa hace ${a.uptime}")
        StatCard("Errores 5xx", fmtNum(a.errors.toDouble(), 0), if (a.requests > 0) "${fmtNum(a.errors * 100.0 / a.requests, 2)}% de los pedidos" else "")
        StatCard("Latencia p50 / p95", "${fmtNum(a.p50Ms, 0)} / ${fmtNum(a.p95Ms, 0)} ms", "")
        StatCard(
            "Logins ok / fallidos", "${a.events["login_ok"] ?: 0} / ${a.events["login_fail"] ?: 0}",
            "${a.events["login_blocked"] ?: 0} bloqueos por fuerza bruta",
        )
        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("Almacenamiento de documentos", style = MaterialTheme.typography.titleSmall)
                LinearProgressIndicator(progress = { (pct / 100).toFloat().coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth())
                Text(
                    "${fmtBytes(o.documentBytes)} de ${fmtBytes(o.storageLimitBytes)} (${fmtNum(pct, 1)}%) · ${o.documents} archivos",
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        Text("Servidor ${o.version}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun StatCard(title: String, value: String, detail: String) {
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp)) {
            Text(title, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(value, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
            if (detail.isNotBlank()) Text(detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

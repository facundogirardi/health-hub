@file:OptIn(ExperimentalMaterial3Api::class)

package ar.facundogirardi.healthhub.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import ar.facundogirardi.healthhub.BuildConfig
import ar.facundogirardi.healthhub.data.Api
import ar.facundogirardi.healthhub.data.ApiException
import ar.facundogirardi.healthhub.data.Meta
import ar.facundogirardi.healthhub.data.Person
import ar.facundogirardi.healthhub.data.User
import ar.facundogirardi.healthhub.reminders.Reminders
import kotlinx.coroutines.launch

sealed interface Screen {
    data object Start : Screen
    data object Login : Screen
    data object ChangePassword : Screen
    data object Home : Screen
    data object Settings : Screen
    data object Admin : Screen
    /** root: es la pantalla principal (usuario con una sola ficha), sin volver al listado. */
    data class PersonDetail(val id: String, val name: String, val root: Boolean = false) : Screen
}

@Composable
fun HealthHubApp(api: Api) {
    var stack by remember { mutableStateOf(listOf<Screen>(Screen.Start)) }
    var user by remember { mutableStateOf<User?>(null) }
    var meta by remember { mutableStateOf(Meta()) }
    val current = stack.last()
    fun go(s: Screen) { stack = stack + s }
    fun reset(s: Screen) { stack = listOf(s) }
    fun back() { if (stack.size > 1) stack = stack.dropLast(1) }

    BackHandler(enabled = stack.size > 1) { back() }

    // Metadatos (tipos de métricas y categorías) una vez que hay sesión.
    LaunchedEffect(user?.id) { if (user != null) runCatching { meta = api.meta() } }
    // Sincroniza alarmas y permisos en el teléfono incluso si el usuario tiene una sola ficha y entra directo.
    if (user != null && user?.mustChangePassword != true) {
        ReminderSync(api)
    }

    val onLoggedIn: (User) -> Unit = { u ->
        user = u
        reset(if (u.mustChangePassword) Screen.ChangePassword else Screen.Home)
    }

    CompositionLocalProvider(LocalOnAuthLost provides { user = null; api.clearSession(); reset(Screen.Login) }) {
        Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            when (val s = current) {
                Screen.Start -> StartScreen(api, onLoggedIn, onLogin = { reset(Screen.Login) }, onSettings = { go(Screen.Settings) })
                Screen.Login -> LoginScreen(api, onLoggedIn, onSettings = { go(Screen.Settings) })
                Screen.ChangePassword -> ChangePasswordScreen(api, user, forced = user?.mustChangePassword == true, onDone = { u -> user = u; reset(Screen.Home) })
                Screen.Home -> HomeScreen(
                    api, user, onOpen = { go(Screen.PersonDetail(it.id, it.name)) }, onSettings = { go(Screen.Settings) },
                    onSingle = { reset(Screen.PersonDetail(it.id, it.name, root = true)) },
                )
                Screen.Settings -> SettingsScreen(api, user, meta, onBack = { back() }, onLogout = { user = null; reset(Screen.Login) }, onChangePassword = { go(Screen.ChangePassword) }, onAdmin = { go(Screen.Admin) })
                Screen.Admin -> AdminScreen(api, user, onBack = { back() })
                is Screen.PersonDetail -> PersonScreen(api, s.id, s.name, meta, onBack = { back() }, onSettings = if (s.root) ({ go(Screen.Settings) }) else null)
            }
        }
    }
}

@Composable
private fun StartScreen(api: Api, onLoggedIn: (User) -> Unit, onLogin: () -> Unit, onSettings: () -> Unit) {
    var error by remember { mutableStateOf<String?>(null) }
    var attempt by remember { mutableStateOf(0) }
    LaunchedEffect(attempt) {
        error = null
        try {
            onLoggedIn(api.me())
        } catch (e: ApiException) {
            if (e.code == 401 || e.code == 403) onLogin() else error = e.message
        }
    }
    val err = error
    if (err == null) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
    } else {
        Column(Modifier.fillMaxSize()) {
            Box(Modifier.weight(1f)) { ErrorView(err) { attempt++ } }
            TextButton(onClick = onSettings, modifier = Modifier.align(Alignment.CenterHorizontally).padding(24.dp)) { Text("Cambiar servidor") }
        }
    }
}

@Composable
private fun LoginScreen(api: Api, onLoggedIn: (User) -> Unit, onSettings: () -> Unit) {
    var username by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    val submit = {
        if (!busy && username.isNotBlank() && password.isNotEmpty()) {
            busy = true
            error = null
            scope.launch {
                try {
                    onLoggedIn(api.login(username.trim().lowercase(), password))
                } catch (e: ApiException) {
                    error = e.message
                } finally {
                    busy = false
                }
            }
        }
    }
    Column(
        Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(28.dp),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Logo()
        Spacer(Modifier.height(12.dp))
        Text("Health Hub", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
        Text("Historia clínica familiar", color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(28.dp))
        Column(Modifier.widthIn(max = 420.dp).fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            OutlinedTextField(
                value = username, onValueChange = { username = it }, label = { Text("Usuario") }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii, imeAction = ImeAction.Next),
                modifier = Modifier.fillMaxWidth(),
            )
            OutlinedTextField(
                value = password, onValueChange = { password = it }, label = { Text("Contraseña") }, singleLine = true,
                visualTransformation = PasswordVisualTransformation(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
                modifier = Modifier.fillMaxWidth(),
            )
            error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            Button(onClick = { submit() }, enabled = !busy, modifier = Modifier.fillMaxWidth().height(48.dp)) {
                if (busy) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp) else Text("Ingresar")
            }
        }
        TextButton(onClick = onSettings, modifier = Modifier.padding(top = 16.dp)) {
            Text("Servidor: ${api.server.removePrefix("https://")}", style = MaterialTheme.typography.bodySmall)
        }
    }
}

@Composable
fun Logo() {
    Surface(shape = CircleShape, color = MaterialTheme.colorScheme.primary, modifier = Modifier.size(64.dp)) {
        Box(contentAlignment = Alignment.Center) { Text("♥", color = MaterialTheme.colorScheme.onPrimary, style = MaterialTheme.typography.headlineMedium) }
    }
}

@Composable
private fun ChangePasswordScreen(api: Api, user: User?, forced: Boolean, onDone: (User) -> Unit) {
    var current by remember { mutableStateOf("") }
    var new by remember { mutableStateOf("") }
    var repeat by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    Column(
        Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(28.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Spacer(Modifier.height(24.dp))
        Text("Elegí tu contraseña", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
        if (forced) Text("${user?.displayName ?: "Hola"}: tu contraseña es temporal. Elegí una nueva para continuar.")
        Text("Mínimo 10 caracteres, con letras y números, y que no contenga tu usuario.", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall)
        val pw = PasswordVisualTransformation()
        OutlinedTextField(current, { current = it }, label = { Text("Contraseña actual") }, singleLine = true, visualTransformation = pw, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(new, { new = it }, label = { Text("Nueva contraseña") }, singleLine = true, visualTransformation = pw, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(repeat, { repeat = it }, label = { Text("Repetir la nueva") }, singleLine = true, visualTransformation = pw, modifier = Modifier.fillMaxWidth())
        error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        Button(
            enabled = !busy,
            modifier = Modifier.fillMaxWidth().height(48.dp),
            onClick = {
                if (new != repeat) { error = "Las contraseñas nuevas no coinciden"; return@Button }
                busy = true
                error = null
                scope.launch {
                    try { onDone(api.changePassword(current, new)) } catch (e: ApiException) { error = e.message } finally { busy = false }
                }
            },
        ) { Text("Guardar") }
    }
}

@Composable
private fun HomeScreen(api: Api, user: User?, onOpen: (Person) -> Unit, onSettings: () -> Unit, onSingle: (Person) -> Unit) {
    val persons = rememberLoad { api.persons() }
    val doses = rememberTodayDoses(api, null)
    val snack = remember { SnackbarHostState() }
    val admin = user?.role == "admin"
    // Quien no es administrador y tiene una sola ficha entra directo a ella.
    val single = (persons.state as? Load.Ok)?.value?.singleOrNull()?.takeIf { !admin }
    LaunchedEffect(single?.id) { if (single != null) onSingle(single) }
    if (single != null) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        return
    }
    Scaffold(
        snackbarHost = { SnackbarHost(snack) },
        topBar = {
            TopAppBar(
                title = { Text("Health Hub") },
                actions = { TextButton(onClick = onSettings) { Text(user?.displayName?.ifBlank { null } ?: "Cuenta") } },
            )
        },
    ) { pad ->
        Box(Modifier.padding(pad)) {
            LoadView(persons) { list ->
                PullToRefreshBox(isRefreshing = persons.refreshing, onRefresh = { persons.reload(); doses.reload() }) {
                    LazyColumn(contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp), modifier = Modifier.fillMaxSize()) {
                        item { TodayDoses(api, doses, snack) }
                        if (list.isEmpty()) item { Empty(if (admin) "Todavía no hay fichas. Creá la primera desde la web." else "Todavía no tenés una ficha. Pedile al administrador que te la comparta.") }
                        items(list, key = { it.id }) { p -> PersonCard(p) { onOpen(p) } }
                    }
                }
            }
        }
    }
}

@Composable
private fun PersonCard(p: Person, onClick: () -> Unit) {
    Card(Modifier.fillMaxWidth().clickable(onClick = onClick)) {
        Row(Modifier.padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            Surface(shape = CircleShape, color = MaterialTheme.colorScheme.primaryContainer, modifier = Modifier.size(44.dp)) {
                Box(contentAlignment = Alignment.Center) {
                    Text(p.name.take(1).uppercase(), color = MaterialTheme.colorScheme.onPrimaryContainer, fontWeight = FontWeight.Bold)
                }
            }
            Column(Modifier.padding(start = 14.dp).weight(1f)) {
                Text(p.name, style = MaterialTheme.typography.titleMedium)
                val parts = listOfNotNull(
                    p.relation.ifBlank { null },
                    age(p.birthDate)?.let { "$it años" },
                    p.bloodType.ifBlank { null }?.let { "Grupo $it" },
                )
                if (parts.isNotEmpty()) Text(parts.joinToString(" · "), color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
                val allergies = p.allergies.orEmpty()
                if (allergies.isNotEmpty()) Text("Alergias: ${allergies.joinToString(", ")}", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
            }
            Text("›", style = MaterialTheme.typography.headlineSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun SettingsScreen(api: Api, user: User?, meta: Meta, onBack: () -> Unit, onLogout: () -> Unit, onChangePassword: () -> Unit, onAdmin: () -> Unit) {
    var server by remember { mutableStateOf(api.server) }
    var saved by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val ctx = LocalContext.current
    Scaffold(topBar = { TopAppBar(title = { Text("Ajustes") }, navigationIcon = { TextButton(onClick = onBack) { Text("‹ Volver") } }) }) { pad ->
        Column(Modifier.padding(pad).padding(20.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            if (user != null) {
                Text("${user.displayName} (@${user.username})", style = MaterialTheme.typography.titleMedium)
                if (user.role == "admin") Button(onClick = onAdmin, modifier = Modifier.fillMaxWidth()) { Text("⚙ Administración: usuarios y estado") }
                OutlinedButton(onClick = { Reminders.testNotification(ctx) }, modifier = Modifier.fillMaxWidth()) { Text("🔔 Probar alarma y sonido") }
                OutlinedButton(onClick = {
                    val intent = android.content.Intent(android.provider.Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                        .putExtra(android.provider.Settings.EXTRA_APP_PACKAGE, ctx.packageName)
                    runCatching { ctx.startActivity(intent) }
                }, modifier = Modifier.fillMaxWidth()) { Text("⚙ Ajustes de notificaciones") }
                OutlinedButton(onClick = onChangePassword, modifier = Modifier.fillMaxWidth()) { Text("Cambiar contraseña") }
                OutlinedButton(onClick = { scope.launch { api.logout(); Reminders.clear(ctx); onLogout() } }, modifier = Modifier.fillMaxWidth()) { Text("Cerrar sesión") }
            }
            Text("Servidor", style = MaterialTheme.typography.titleSmall)
            OutlinedTextField(server, { server = it; saved = false }, singleLine = true, modifier = Modifier.fillMaxWidth(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri))
            Text("Si desplegaste health-hub en tu propio proyecto, poné acá su URL (https).", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Button(
                enabled = server.startsWith("https://") && server.trimEnd('/') != api.server,
                onClick = { api.server = server; api.clearSession(); Reminders.clear(ctx); saved = true; onLogout() },
            ) { Text("Guardar servidor") }
            if (saved) Text("Guardado")
            Spacer(Modifier.height(16.dp))
            Text("App ${BuildConfig.VERSION_NAME}" + if (meta.version.isNotBlank()) " · servidor ${meta.version}" else "", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

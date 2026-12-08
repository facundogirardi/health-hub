package ar.facundogirardi.healthhub.ui

import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext

// Series de los gráficos: mismos colores que la web (paleta validada para daltonismo).
val Series1Light = Color(0xFF257DE0)
val Series1Dark = Color(0xFF338CED)

private val Light = lightColorScheme(primary = Color(0xFF0F766E), secondary = Color(0xFF257DE0), background = Color(0xFFF5F7F8))
private val Dark = darkColorScheme(primary = Color(0xFF2DD4BF), secondary = Color(0xFF338CED), background = Color(0xFF111416))

@Composable
fun HealthHubTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    val ctx = LocalContext.current
    val scheme = when {
        Build.VERSION.SDK_INT >= Build.VERSION_CODES.S -> if (dark) dynamicDarkColorScheme(ctx) else dynamicLightColorScheme(ctx)
        dark -> Dark
        else -> Light
    }
    MaterialTheme(colorScheme = scheme, content = content)
}

@Composable
fun seriesColor(): Color = if (isSystemInDarkTheme()) Series1Dark else Series1Light

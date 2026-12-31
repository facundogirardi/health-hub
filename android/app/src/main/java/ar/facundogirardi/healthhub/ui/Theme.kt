package ar.facundogirardi.healthhub.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp

// Series de los gráficos: mismos colores que la web (paleta validada para daltonismo).
val Series1Light = Color(0xFF257DE0)
val Series1Dark = Color(0xFF338CED)

private val Light = lightColorScheme(
    primary = Color(0xFF0D7A72),
    onPrimary = Color(0xFFFFFFFF),
    primaryContainer = Color(0xFFC9ECE6),
    onPrimaryContainer = Color(0xFF052E2A),
    secondary = Color(0xFF257DE0),
    onSecondary = Color(0xFFFFFFFF),
    secondaryContainer = Color(0xFFE3EFFB),
    onSecondaryContainer = Color(0xFF0A2A4F),
    tertiary = Color(0xFF9A6700),
    onTertiary = Color(0xFFFFFFFF),
    tertiaryContainer = Color(0xFFFFF4D6),
    onTertiaryContainer = Color(0xFF4A3100),
    error = Color(0xFFC62828),
    errorContainer = Color(0xFFFDECEC),
    onErrorContainer = Color(0xFF5C1111),
    background = Color(0xFFF3F7F7),
    onBackground = Color(0xFF13201E),
    surface = Color(0xFFFFFFFF),
    onSurface = Color(0xFF13201E),
    surfaceVariant = Color(0xFFE9F2F1),
    onSurfaceVariant = Color(0xFF4E615E),
    surfaceContainerLow = Color(0xFFF7FAFA),
    surfaceContainer = Color(0xFFEEF5F4),
    surfaceContainerHigh = Color(0xFFE3EEEC),
    surfaceContainerHighest = Color(0xFFD7E5E2),
    outlineVariant = Color(0xFFD8E4E2),
)

private val Dark = darkColorScheme(
    primary = Color(0xFF2DD4BF),
    onPrimary = Color(0xFF042A26),
    primaryContainer = Color(0xFF16443E),
    onPrimaryContainer = Color(0xFFC9ECE6),
    secondary = Color(0xFF60A5FA),
    onSecondary = Color(0xFF082447),
    secondaryContainer = Color(0xFF153459),
    onSecondaryContainer = Color(0xFFD7E8FF),
    tertiary = Color(0xFFFBBF24),
    onTertiary = Color(0xFF3E2600),
    tertiaryContainer = Color(0xFF4A350B),
    onTertiaryContainer = Color(0xFFFDE68A),
    error = Color(0xFFF87171),
    errorContainer = Color(0xFF4B1818),
    onErrorContainer = Color(0xFFFECACA),
    background = Color(0xFF0C1211),
    onBackground = Color(0xFFEBF2F1),
    surface = Color(0xFF161E1D),
    onSurface = Color(0xFFEBF2F1),
    surfaceVariant = Color(0xFF1F2A28),
    onSurfaceVariant = Color(0xFF9DB0AC),
    surfaceContainerLow = Color(0xFF141C1B),
    surfaceContainer = Color(0xFF1B2423),
    surfaceContainerHigh = Color(0xFF222D2B),
    surfaceContainerHighest = Color(0xFF2A3634),
    outlineVariant = Color(0xFF2B3836),
)

private val AppShapes = Shapes(
    small = RoundedCornerShape(10.dp),
    medium = RoundedCornerShape(16.dp),
    large = RoundedCornerShape(22.dp),
    extraLarge = RoundedCornerShape(28.dp),
)

@Composable
fun HealthHubTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    MaterialTheme(
        colorScheme = if (dark) Dark else Light,
        shapes = AppShapes,
        content = content,
    )
}

@Composable
fun seriesColor(): Color = if (isSystemInDarkTheme()) Series1Dark else Series1Light

package ar.facundogirardi.healthhub.ui

import android.content.ActivityNotFoundException
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.ImageDecoder
import android.net.Uri
import android.os.Build
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.FileProvider
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.io.File
import java.time.LocalDateTime
import java.time.format.DateTimeFormatter
import kotlin.math.max

/**
 * Saca una foto con la app de cámara del teléfono (no hace falta el permiso CAMERA:
 * la foto la toma la app de cámara y la guarda en un archivo nuestro).
 * Devuelve la función para abrir la cámara; [onPhoto] recibe la foto ya guardada.
 */
@Composable
fun rememberCamera(prefix: String = "foto", onPhoto: (Uri) -> Unit): () -> Unit {
    val ctx = LocalContext.current
    var pending by remember { mutableStateOf<Uri?>(null) }
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { ok ->
        val uri = pending
        pending = null
        if (ok && uri != null) onPhoto(uri)
    }
    return {
        val uri = newPhotoUri(ctx, prefix)
        pending = uri
        try {
            launcher.launch(uri)
        } catch (_: ActivityNotFoundException) {
            pending = null
            Toast.makeText(ctx, "No hay una app de cámara en el teléfono", Toast.LENGTH_LONG).show()
        }
    }
}

private fun newPhotoUri(ctx: Context, prefix: String): Uri {
    val dir = File(ctx.cacheDir, "photos").apply { mkdirs() }
    // Las fotos anteriores ya se subieron (o se descartaron): no se acumulan en el teléfono.
    dir.listFiles()?.filter { System.currentTimeMillis() - it.lastModified() > 24 * 3600 * 1000 }?.forEach { it.delete() }
    val name = "$prefix-" + LocalDateTime.now().format(DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss")) + ".jpg"
    return FileProvider.getUriForFile(ctx, ctx.packageName + ".files", File(dir, name))
}

/**
 * Las fotos de la cámara pesan varios MB: se achican a 2400 px de lado mayor (alcanza para leer
 * una receta o un informe) y JPEG 85. ImageDecoder respeta la orientación EXIF. Antes de Android 9
 * se sube tal cual.
 */
suspend fun shrinkPhoto(ctx: Context, uri: Uri, bytes: ByteArray): ByteArray = withContext(Dispatchers.Default) {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.P || bytes.size < 1_500_000) return@withContext bytes
    runCatching {
        val bmp = ImageDecoder.decodeBitmap(ImageDecoder.createSource(ctx.contentResolver, uri)) { dec, info, _ ->
            val w = info.size.width
            val h = info.size.height
            val scale = 2400.0 / max(w, h)
            if (scale < 1) dec.setTargetSize((w * scale).toInt(), (h * scale).toInt())
            dec.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
        }
        val out = ByteArrayOutputStream()
        bmp.compress(Bitmap.CompressFormat.JPEG, 85, out)
        bmp.recycle()
        out.toByteArray().takeIf { it.size < bytes.size } ?: bytes
    }.getOrDefault(bytes)
}

/** Miniatura para confirmar la foto antes de subirla. */
fun photoPreview(ctx: Context, uri: Uri): ImageBitmap? = runCatching {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
        ImageDecoder.decodeBitmap(ImageDecoder.createSource(ctx.contentResolver, uri)) { dec, info, _ ->
            val scale = 600.0 / max(info.size.width, info.size.height)
            if (scale < 1) dec.setTargetSize((info.size.width * scale).toInt(), (info.size.height * scale).toInt())
        }.asImageBitmap()
    } else {
        val opts = BitmapFactory.Options().apply { inSampleSize = 8 }
        ctx.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, opts) }?.asImageBitmap()
    }
}.getOrNull()

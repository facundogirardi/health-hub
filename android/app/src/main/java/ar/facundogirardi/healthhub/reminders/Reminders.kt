package ar.facundogirardi.healthhub.reminders

import android.Manifest
import android.annotation.SuppressLint
import android.app.AlarmManager
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.net.Uri
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.edit
import ar.facundogirardi.healthhub.MainActivity
import ar.facundogirardi.healthhub.R
import ar.facundogirardi.healthhub.data.Prescription
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/**
 * Alarmas de toma y avisos para pedir otra receta, programados en el teléfono con AlarmManager.
 *
 * Las recetas se guardan en las preferencias privadas de la app (allowBackup=false) para poder
 * reprogramar sin conexión: al reiniciar el teléfono, al cambiar la hora y cada vez que suena una
 * alarma (que programa la siguiente).
 */
object Reminders {
    // Nuevos IDs para que Android aplique sonido y vibración en teléfonos con la app ya instalada
    // (Android congela el sonido de un canal apenas se crea por primera vez).
    const val CHANNEL_DOSE = "tomas_alarma"
    const val CHANNEL_RENEW = "recetas_aviso"
    const val KIND_DOSE = "dose"
    const val KIND_RENEW = "renew"
    const val CHANNEL_STOCK = "stock_aviso"
    const val KIND_STOCK = "stock"
    private const val RENEW_HOUR = 9
    private val VIBRATION = longArrayOf(0, 500, 250, 500, 250, 500)

    private fun alarmSoundUri(): Uri =
        RingtoneManager.getDefaultUri(RingtoneManager.TYPE_ALARM)
            ?: RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)

    private fun notifSoundUri(): Uri = RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)

    /** Dispara una notificación de prueba inmediata para verificar sonido y vibración. */
    fun testNotification(ctx: Context) {
        ensureChannels(ctx)
        show(
            ctx,
            "test-sound-${System.currentTimeMillis()}",
            KIND_DOSE,
            "🔔 Prueba de alarma — Health Hub",
            "Si escuchás el sonido y sentís la vibración, las alarmas están configuradas correctamente.",
        )
    }

    private val json = Json { ignoreUnknownKeys = true; explicitNulls = false; coerceInputValues = true; encodeDefaults = true }
    private val listSer = ListSerializer(Prescription.serializer())
    private val dayFmt = DateTimeFormatter.ofPattern("dd/MM/yyyy", Locale.forLanguageTag("es-AR"))

    private fun prefs(ctx: Context) = ctx.getSharedPreferences("reminders", Context.MODE_PRIVATE)

    fun cached(ctx: Context): List<Prescription> =
        runCatching { json.decodeFromString(listSer, prefs(ctx).getString("list", null) ?: "[]") }.getOrDefault(emptyList())

    /** Guarda las recetas que llegaron del servidor y reprograma todo. */
    fun sync(ctx: Context, list: List<Prescription>) {
        prefs(ctx).edit { putString("list", json.encodeToString(listSer, list)) }
        reschedule(ctx)
    }

    /** Al cerrar sesión: no quedan alarmas ni datos de recetas en el teléfono. */
    fun clear(ctx: Context) {
        sync(ctx, emptyList())
        prefs(ctx).edit { remove("muted"); remove("notified") }
    }

    /** Silenciar una receta solo en este teléfono (por ejemplo, si otro familiar se ocupa). */
    fun isMuted(ctx: Context, id: String) = id in prefs(ctx).getStringSet("muted", emptySet()).orEmpty()

    fun setMuted(ctx: Context, id: String, muted: Boolean) {
        val s = prefs(ctx).getStringSet("muted", emptySet()).orEmpty().toMutableSet()
        if (muted) s += id else s -= id
        prefs(ctx).edit { putStringSet("muted", s) }
        reschedule(ctx)
    }

    fun hasAnyReminder(list: List<Prescription>) = list.any { it.isActive && (it.alarms.isNotEmpty() || it.remindDays > 0 || (it.stockAlertDays > 0 && it.pillsPerDay > 0)) }

    fun canNotify(ctx: Context): Boolean =
        (Build.VERSION.SDK_INT < 33 || ctx.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED) &&
            NotificationManagerCompat.from(ctx).areNotificationsEnabled()

    private class Planned(val at: Long, val kind: String, val title: String, val text: String)

    @Synchronized
    fun reschedule(ctx: Context) {
        ensureChannels(ctx)
        val am = ctx.getSystemService(AlarmManager::class.java) ?: return
        val p = prefs(ctx)
        val muted = p.getStringSet("muted", emptySet()).orEmpty()
        val notified = p.getStringSet("notified", emptySet()).orEmpty().toMutableSet()
        val now = LocalDateTime.now()
        val plan = mutableMapOf<String, Planned>()
        val dueNow = mutableListOf<Pair<String, Planned>>()

        for (x in cached(ctx)) {
            if (x.id in muted || x.suspended) continue
            val who = if (x.personName.isNotBlank()) "${x.personName}: " else ""
            for (t in x.alarms) {
                val at = nextDose(x, t, now) ?: continue
                val qty = x.schedule.firstOrNull { it.time == t }?.pills?.takeIf { it > 0 }?.let { "Tomar " + ar.facundogirardi.healthhub.ui.fmtPills(it) }
                val text = listOf(qty ?: x.dose, x.instructions).filter { it.isNotBlank() }.joinToString(" · ").ifBlank { "Hora de tomar ${x.name}" }
                plan["$KIND_DOSE|${x.id}|$t"] = Planned(millis(at), KIND_DOSE, "💊 $t · $who${x.name}", text)
            }
            // Aviso de stock: aparte del de pedir receta. La clave cambia al reponer (otra fecha de fin).
            stockAt(x, now)?.let { at ->
                val key = "$KIND_STOCK|${x.id}|${x.stockAlertOn}|${x.runsOutOn}"
                if (key !in notified) {
                    val text = if (x.isOtc) {
                        "${who}las pastillas se terminan el ${fmt(x.runsOutOn)}. Comprá más y tocá «Compré» en la app."
                    } else {
                        "${who}las pastillas se terminan el ${fmt(x.runsOutOn)}. Retirá más en la farmacia (o pedí la receta) y marcalo en la app."
                    }
                    val planned = Planned(millis(at), KIND_STOCK, if (x.isOtc) "🛒 Comprar ${x.name}" else "💊 Se termina ${x.name}", text)
                    if (at.isAfter(now)) plan[key] = planned else dueNow += key to planned
                }
            }
            val renewKey = "$KIND_RENEW|${x.id}|${x.remindOn}"
            val at = renewAt(x, now) ?: continue
            if (renewKey in notified) continue
            val text = if (x.remindRef == "desde") {
                "${who}la próxima receta empieza a valer el ${fmt(x.validFrom)}. Pedila al médico."
            } else {
                "${who}la receta vence el ${fmt(x.validTo)}. Pedí la próxima al médico."
            }
            val planned = Planned(millis(at), KIND_RENEW, "🔔 Pedir receta de ${x.name}", text)
            if (at.isAfter(now)) plan[renewKey] = planned else dueNow += renewKey to planned
        }

        // Cancelar lo programado antes que ya no corresponde (receta borrada, vencida o silenciada).
        val previous = p.getStringSet("scheduled", emptySet()).orEmpty()
        for (key in previous - plan.keys) am.cancel(pending(ctx, key, null))
        for ((key, pl) in plan) setAlarm(ctx, am, pl.at, pl.kind, pending(ctx, key, pl))
        // Se descartan las marcas de avisos de recetas que ya no existen.
        val live = cached(ctx).flatMap { listOf("$KIND_RENEW|${it.id}|${it.remindOn}", "$KIND_STOCK|${it.id}|${it.stockAlertOn}|${it.runsOutOn}") }.toSet()
        notified.retainAll(live)
        p.edit { putStringSet("scheduled", plan.keys); putStringSet("notified", notified) }

        // Avisos cuya fecha ya pasó y la receta sigue vigente: se muestran ahora, una sola vez.
        for ((key, pl) in dueNow) show(ctx, key, pl.kind, pl.title, pl.text)
    }

    /** Muestra la notificación. Los avisos de receta se marcan para no repetirlos. */
    @SuppressLint("MissingPermission")
    fun show(ctx: Context, key: String, kind: String, title: String, text: String) {
        if (kind == KIND_RENEW || kind == KIND_STOCK) {
            val p = prefs(ctx)
            p.edit { putStringSet("notified", p.getStringSet("notified", emptySet()).orEmpty() + key) }
        }
        if (!canNotify(ctx)) return
        ensureChannels(ctx)
        val open = PendingIntent.getActivity(
            ctx, 0,
            Intent(ctx, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val isDose = kind == KIND_DOSE
        val channel = when (kind) { KIND_DOSE -> CHANNEL_DOSE; KIND_STOCK -> CHANNEL_STOCK; else -> CHANNEL_RENEW }
        val sound = if (isDose) alarmSoundUri() else notifSoundUri()
        val n = NotificationCompat.Builder(ctx, channel)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(title)
            .setContentText(text)
            .setStyle(NotificationCompat.BigTextStyle().bigText(text))
            .setContentIntent(open)
            .setAutoCancel(true)
            .setSound(sound)
            .setVibrate(VIBRATION)
            .setDefaults(NotificationCompat.DEFAULT_LIGHTS)
            .setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setCategory(if (isDose) NotificationCompat.CATEGORY_ALARM else NotificationCompat.CATEGORY_REMINDER)
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .build()
        try {
            NotificationManagerCompat.from(ctx).notify(key.hashCode(), n)
        } catch (_: SecurityException) {
            // Sin permiso de notificaciones: no hay nada más que hacer.
        }
    }

    /**
     * Próxima toma en el horario t (HH:MM), dentro de la vigencia y en los días elegidos.
     * Los de venta libre pueden no tener fechas: sin «desde» empiezan hoy, sin «hasta» no terminan.
     */
    fun nextDose(x: Prescription, t: String, now: LocalDateTime): LocalDateTime? {
        val time = runCatching { LocalTime.parse(t) }.getOrNull() ?: return null
        val rxFrom = if (x.validFrom.isBlank()) null else runCatching { LocalDate.parse(x.validFrom) }.getOrNull() ?: return null
        val rxTo = if (x.validTo.isBlank()) null else runCatching { LocalDate.parse(x.validTo) }.getOrNull() ?: return null
        val txFrom = if (x.treatmentFrom.isBlank()) null else runCatching { LocalDate.parse(x.treatmentFrom) }.getOrNull()
        val txTo = if (x.treatmentTo.isBlank()) null else runCatching { LocalDate.parse(x.treatmentTo) }.getOrNull()
        val from = listOfNotNull(rxFrom, txFrom).maxOrNull()
        val to = listOfNotNull(rxTo, txTo).minOrNull()
        if (from == null && to == null && !x.isOtc) return null
        var d = if (from == null) now.toLocalDate() else maxOf(now.toLocalDate(), from)
        repeat(8) {
            if (to != null && d.isAfter(to)) return null
            val at = d.atTime(time)
            if (at.isAfter(now) && (x.weekdays.isEmpty() || d.dayOfWeek.value in x.weekdays)) return at
            d = d.plusDays(1)
        }
        return null
    }

    /** Momento del aviso para pedir otra receta (a las 9), o null si no corresponde. */
    fun renewAt(x: Prescription, now: LocalDateTime): LocalDateTime? {
        if (x.isOtc || x.suspended || x.remindDays <= 0 || x.remindOn.isBlank()) return null
        val on = runCatching { LocalDate.parse(x.remindOn) }.getOrNull() ?: return null
        val to = runCatching { LocalDate.parse(x.validTo) }.getOrNull() ?: return null
        if (now.toLocalDate().isAfter(to)) return null
        return on.atTime(RENEW_HOUR, 0)
    }

    /** Momento del aviso de stock (a las 9), o null si no corresponde. */
    fun stockAt(x: Prescription, now: LocalDateTime): LocalDateTime? {
        if (x.stockAlertDays <= 0 || x.stockAlertOn.isBlank() || !x.isActive) return null
        val on = runCatching { LocalDate.parse(x.stockAlertOn) }.getOrNull() ?: return null
        val out = runCatching { LocalDate.parse(x.runsOutOn) }.getOrNull() ?: return null
        if (now.toLocalDate().isAfter(out.plusDays(7))) return null
        return on.atTime(RENEW_HOUR, 0)
    }

    private fun fmt(iso: String) = runCatching { LocalDate.parse(iso).format(dayFmt) }.getOrDefault(iso)

    private fun millis(t: LocalDateTime) = t.atZone(ZoneId.systemDefault()).toInstant().toEpochMilli()

    private fun pending(ctx: Context, key: String, pl: Planned?): PendingIntent {
        // El URI distingue cada alarma (las extras no cuentan para identificar un PendingIntent).
        val intent = Intent(ctx, AlarmReceiver::class.java).setData(Uri.parse("healthhub-alarm://" + Uri.encode(key)))
        if (pl != null) {
            intent.putExtra("key", key).putExtra("kind", pl.kind).putExtra("title", pl.title).putExtra("text", pl.text)
        }
        return PendingIntent.getBroadcast(ctx, 0, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    private fun setAlarm(ctx: Context, am: AlarmManager, at: Long, kind: String, pi: PendingIntent) {
        try {
            if (Build.VERSION.SDK_INT < 31 || am.canScheduleExactAlarms()) {
                if (kind == KIND_DOSE) {
                    // setAlarmClock despierta el teléfono incluso en modo Doze profundo y muestra el icono de alarma.
                    val show = PendingIntent.getActivity(
                        ctx, 1,
                        Intent(ctx, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP),
                        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
                    )
                    am.setAlarmClock(AlarmManager.AlarmClockInfo(at, show), pi)
                } else {
                    am.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, pi)
                }
                return
            }
        } catch (_: SecurityException) {
            // Sin permiso de alarmas exactas: va la inexacta (puede demorar unos minutos).
        }
        am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, pi)
    }

    private fun ensureChannels(ctx: Context) {
        val nm = ctx.getSystemService(NotificationManager::class.java) ?: return
        // Eliminar canales viejos que pudieron quedar silenciados en Android.
        nm.deleteNotificationChannel("tomas")
        nm.deleteNotificationChannel("stock")
        nm.deleteNotificationChannel("recetas")

        val alarmAttrs = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_ALARM)
            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
            .build()
        val notifAttrs = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_NOTIFICATION)
            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
            .build()

        nm.createNotificationChannel(
            NotificationChannel(CHANNEL_DOSE, "Alarmas de medicación", NotificationManager.IMPORTANCE_HIGH).apply {
                description = "Alarmas con sonido en los horarios de cada medicamento"
                setSound(alarmSoundUri(), alarmAttrs)
                enableVibration(true)
                vibrationPattern = VIBRATION
                enableLights(true)
                lockscreenVisibility = Notification.VISIBILITY_PUBLIC
            },
        )
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL_STOCK, "Stock de medicación", NotificationManager.IMPORTANCE_HIGH).apply {
                description = "Aviso de los días antes de quedarse sin pastillas"
                setSound(notifSoundUri(), notifAttrs)
                enableVibration(true)
                lockscreenVisibility = Notification.VISIBILITY_PUBLIC
            },
        )
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL_RENEW, "Pedir recetas", NotificationManager.IMPORTANCE_HIGH).apply {
                description = "Aviso de los días antes de que venza o empiece una receta"
                setSound(notifSoundUri(), notifAttrs)
                enableVibration(true)
                lockscreenVisibility = Notification.VISIBILITY_PUBLIC
            },
        )
    }
}

/** Suena una alarma: muestra la notificación y programa la siguiente. */
class AlarmReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, intent: Intent) {
        val key = intent.getStringExtra("key") ?: return
        Reminders.show(
            ctx, key,
            intent.getStringExtra("kind") ?: Reminders.KIND_DOSE,
            intent.getStringExtra("title").orEmpty(),
            intent.getStringExtra("text").orEmpty(),
        )
        Reminders.reschedule(ctx)
    }
}

/** Reinicio, actualización de la app o cambio de hora: las alarmas se pierden y hay que reprogramarlas. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(ctx: Context, intent: Intent) {
        when (intent.action) {
            Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED, Intent.ACTION_TIME_CHANGED,
            Intent.ACTION_TIMEZONE_CHANGED, AlarmManager.ACTION_SCHEDULE_EXACT_ALARM_PERMISSION_STATE_CHANGED,
            -> Reminders.reschedule(ctx)
        }
    }
}

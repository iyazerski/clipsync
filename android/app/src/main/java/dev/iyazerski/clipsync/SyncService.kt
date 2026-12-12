package dev.iyazerski.clipsync

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.content.res.Configuration
import android.graphics.drawable.Icon
import android.net.ConnectivityManager
import android.net.Network
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.SystemClock
import org.json.JSONException
import java.io.IOException
import java.net.HttpURLConnection
import java.text.DateFormat
import java.util.Date
import java.util.concurrent.Executors
import kotlin.concurrent.thread

/**
 * Keeps an event stream to the relay open and puts each clip from the computers on the clipboard.
 *
 * A foreground service, so Android keeps it and its network access while the phone sleeps. It
 * reconnects when the stream drops, goes silent, or the phone switches networks. Writing the
 * clipboard works from the background; reading it doesn't (Android 10+), so sending goes through
 * [ClipboardActivity].
 */
class SyncService : Service() {
    private lateinit var settings: Settings
    private val main = Handler(Looper.getMainLooper())
    private var listener: Thread? = null
    @Volatile private var running = false
    @Volatile private var lastClipAt: Long? = null
    /** Coordinates [connection], backoff waits, [wake], and [reconnectNow]. */
    private val lock = Object()
    private var connection: HttpURLConnection? = null
    private var kicked = false
    private var waiting = false
    /** Kept across streams, so a reconnect can't bring a clip twice. Listener thread only. */
    private val opened = Seal.Opened()

    private val network = object : ConnectivityManager.NetworkCallback() {
        private var current: Network? = null

        override fun onAvailable(network: Network) {
            val previous = current
            current = network
            if (previous == null) {
                // If the service started offline (e.g. after reboot), cut the backoff wait without
                // dropping an initial connect that's already underway.
                wake()
            } else if (previous != network) {
                // A new network (Wi-Fi to mobile, or back) leaves the old socket dead: reconnect now.
                reconnectNow()
            }
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        settings = Settings(this)
        createChannel()
        updateState(SyncState.Connecting, notify = false)
        // The process may have died while devices were online.
        settings.devices = Devices.lostTouch(settings.devices, System.currentTimeMillis())
        startForeground(NOTIFICATION, notification(state), ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(network)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (!settings.paired) {
            stopSelf()
            return START_NOT_STICKY
        }
        if (listener == null) {
            running = true
            listener = thread(name = "clipsync-listen") { listen() }
        } else if (intent?.action == ACTION_RECONNECT) {
            lastClipAt = null
            updateState(SyncState.Connecting, notify = true)
            reconnectNow()
        }
        return START_STICKY
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        // The system language may have changed: redo the channel's and the notification's words.
        createChannel()
        getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification(state))
    }

    override fun onDestroy() {
        running = false
        getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(network)
        reconnectNow()
        val devices = settings.devices
        val offline = Devices.lostTouch(devices, System.currentTimeMillis())
        if (offline != devices) {
            settings.devices = offline
            onDevices?.invoke()
        }
        updateState(SyncState.Stopped, notify = false)
        super.onDestroy()
    }

    /** Cut an active backoff wait short without touching a live stream. */
    private fun wake() {
        synchronized(lock) {
            if (waiting) {
                kicked = true
                lock.notifyAll()
            }
        }
    }

    /** Drop the current stream or the backoff wait, so the listener reconnects at once. */
    private fun reconnectNow() {
        val active = synchronized(lock) {
            kicked = true
            lock.notifyAll()
            connection
        }
        if (active != null) disconnectExecutor.execute { active.disconnect() }
    }

    private fun listen() {
        var backoff = MIN_BACKOFF_MS
        while (running) {
            synchronized(lock) { kicked = false }
            val started = SystemClock.elapsedRealtime()
            try {
                stream()
                if (running) {
                    val deliberate = synchronized(lock) { kicked }
                    setState(if (deliberate) SyncState.Connecting else SyncState.Offline)
                }
            } catch (e: Relay.Refused) {
                if (running) setState(SyncState.Error(e.reason))
                backoff = MAX_BACKOFF_MS
            } catch (e: IOException) {
                val deliberate = synchronized(lock) { kicked }
                if (running) setState(if (deliberate) SyncState.Connecting else SyncState.Offline)
            } catch (e: Invalid) {
                if (running) setState(SyncState.Error(e.reason))
                backoff = MAX_BACKOFF_MS
            }
            if (SystemClock.elapsedRealtime() - started > STABLE_AFTER_MS) backoff = MIN_BACKOFF_MS
            var woke = false
            synchronized(lock) {
                if (!kicked && running) {
                    waiting = true
                    try {
                        lock.wait(backoff)
                    } finally {
                        waiting = false
                    }
                }
                woke = kicked
                kicked = false
            }
            backoff = if (woke) MIN_BACKOFF_MS else (backoff * 2).coerceAtMost(MAX_BACKOFF_MS)
        }
    }

    /** Follow the relay's event stream until it ends or fails. */
    private fun stream() {
        val pairing = settings.pairing ?: throw Failed(R.string.pair_first)
        val secret = pairing.secret
        val seal = Seal(secret)
        val conn = Relay.connect(pairing.relay, settings.device, seal, Relay.EVENTS_PATH).apply {
            // The relay sends a comment every 45 s on an idle stream.
            readTimeout = SILENCE_LIMIT_MS
            setRequestProperty("Accept", "text/event-stream")
            setRequestProperty("Last-Event-ID", settings.seen.toString())
            setRequestProperty(Devices.PROFILE_HEADER, seal.sealProfile(settings.device, Profile(phoneName(this@SyncService), "android")))
        }
        val abort = synchronized(lock) {
            if (kicked || !running) {
                true
            } else {
                connection = conn
                false
            }
        }
        try {
            if (abort) return
            Relay.check(conn)
            setState(SyncState.Connected(lastClipAt))
            conn.inputStream.bufferedReader(Charsets.UTF_8).use { reader ->
                var id: Long? = null
                var event: String? = null
                val data = StringBuilder()
                while (running) {
                    val line = reader.readLine() ?: return
                    when {
                        line.isEmpty() -> {
                            when {
                                data.isEmpty() -> {}
                                event == Devices.EVENT -> devicesNews(secret, seal, data.toString())
                                event == null -> received(secret, seal, id, data.toString())
                            }
                            id = null
                            event = null
                            data.setLength(0)
                        }
                        line.startsWith("event:") -> event = line.substring(6).trim()
                        line.startsWith("id:") -> id = line.substring(3).trim().toLongOrNull()
                        line.startsWith("data:") -> {
                            val part = line.substring(5).trim()
                            if (data.length + part.length > MAX_SEALED) throw IOException("relay event is too large")
                            data.append(part)
                        }
                    }
                }
            }
        } finally {
            synchronized(lock) {
                if (connection === conn) connection = null
            }
            conn.disconnect()
            if (!abort) changeDevices(secret) { Devices.lostTouch(it, System.currentTimeMillis()) }
        }
    }

    private fun devicesNews(secret: String, seal: Seal, data: String) {
        val news = try {
            Devices.parse(seal, settings.device, data, System.currentTimeMillis())
        } catch (e: JSONException) {
            return
        }
        changeDevices(secret) { Devices.merge(it, news, System.currentTimeMillis()) }
    }

    /**
     * Update the device list on the main thread, where the app pairs and unpairs, unless the pairing
     * changed since the stream with [secret] began.
     */
    private fun changeDevices(secret: String, update: (List<KnownDevice>) -> List<KnownDevice>) {
        main.post {
            if (!running || settings.secret != secret) return@post
            val previous = settings.devices
            val devices = update(previous)
            if (devices == previous) return@post
            settings.devices = devices
            onDevices?.invoke()
        }
    }

    private fun received(secret: String, seal: Seal, id: Long?, sealed: String) {
        var warning: Message? = null
        val text = try {
            seal.open(sealed, opened)
        } catch (e: Invalid) {
            warning = e.reason
            null
        }
        main.post {
            if (!running || settings.secret != secret) return@post
            if (id != null && id > settings.seen) settings.seen = id
            if (text != null) {
                getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("clipsync", text))
                lastClipAt = System.currentTimeMillis()
            }
            updateState(SyncState.Connected(lastClipAt, warning), notify = true)
        }
    }

    private fun setState(next: SyncState) {
        main.post {
            if (running) updateState(next, notify = true)
        }
    }

    private fun updateState(next: SyncState, notify: Boolean) {
        val previous = state
        if (previous == next) return
        state = next
        onState?.invoke(next)
        if (notify && previous.notificationText(this) != next.notificationText(this)) {
            getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification(next))
        }
    }

    /** Creating it again updates its name and description. */
    private fun createChannel() {
        val channel = NotificationChannel(CHANNEL, getString(R.string.channel_sync), NotificationManager.IMPORTANCE_MIN).apply {
            description = getString(R.string.channel_sync_detail)
            setShowBadge(false)
        }
        getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
    }

    private fun notification(current: SyncState): Notification {
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE,
        )
        val send = Notification.Action.Builder(
            Icon.createWithResource(this, R.drawable.ic_tile), getString(R.string.send_clipboard), ClipboardActivity.clipboardIntent(this),
        ).build()
        return Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_tile)
            .setContentTitle(getString(R.string.app_name))
            .setContentText(current.notificationText(this))
            .setContentIntent(open)
            .addAction(send)
            .setOngoing(true)
            .build()
    }

    companion object {
        private const val CHANNEL = "sync"
        private const val NOTIFICATION = 1
        private const val ACTION_RECONNECT = "dev.iyazerski.clipsync.RECONNECT"
        private const val MIN_BACKOFF_MS = 1_000L
        private const val MAX_BACKOFF_MS = 30_000L
        /** A stream that lasted this long worked, so the next reconnect starts fast again. */
        private const val STABLE_AFTER_MS = 60_000L
        /** Reconnect if nothing came from the relay for this long. */
        private const val SILENCE_LIMIT_MS = 100_000
        private const val MAX_SEALED = (Relay.MAX_TEXT + 64) * 4 / 3 + 4
        private val disconnectExecutor = Executors.newSingleThreadExecutor()

        /** The service's state, for the main screen. Main thread only. */
        var state: SyncState = SyncState.Connecting
            private set
        /** Called on the main thread when [state] changes. */
        var onState: ((SyncState) -> Unit)? = null
        /** Called on the main thread when [Settings.devices] changes. */
        var onDevices: (() -> Unit)? = null

        fun start(context: Context) {
            context.startForegroundService(Intent(context, SyncService::class.java))
        }

        fun reconnect(context: Context) {
            context.startForegroundService(Intent(context, SyncService::class.java).setAction(ACTION_RECONNECT))
        }

        fun stop(context: Context) {
            context.stopService(Intent(context, SyncService::class.java))
        }
    }
}

sealed interface SyncState {
    data object Connecting : SyncState
    data class Connected(val lastClipAt: Long? = null, val warning: Message? = null) : SyncState
    data object Offline : SyncState
    data object Stopped : SyncState
    data class Error(val reason: Message) : SyncState

    fun notificationText(context: Context): String = when (this) {
        Connecting -> context.getString(R.string.status_connecting)
        is Connected -> when {
            warning != null -> context.getString(R.string.notification_warning, warning.read(context))
            lastClipAt != null -> context.getString(R.string.notification_last_clip, formatClipTime(lastClipAt))
            else -> context.getString(R.string.status_connected)
        }
        Offline -> context.getString(R.string.notification_offline)
        Stopped -> context.getString(R.string.status_stopped)
        is Error -> reason.read(context)
    }
}

fun formatClipTime(epochMs: Long): String = DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(epochMs))

package io.github.krowlink.chargemonitor.service

import android.app.Notification
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.util.Log
import androidx.core.app.ServiceCompat
import com.goterl.lazysodium.LazySodiumAndroid
import com.goterl.lazysodium.SodiumAndroid
import io.github.krowlink.chargemonitor.R
import io.github.krowlink.chargemonitor.battery.BatteryMonitor
import io.github.krowlink.chargemonitor.battery.BatteryReading
import io.github.krowlink.chargemonitor.data.PublicKeyStatus
import io.github.krowlink.chargemonitor.data.Settings
import io.github.krowlink.chargemonitor.data.SettingsRepository
import io.github.krowlink.chargemonitor.data.TargetMode
import io.github.krowlink.chargemonitor.net.DatagramSocketFactory
import io.github.krowlink.chargemonitor.net.NetworkWatcher
import io.github.krowlink.chargemonitor.net.SendResult
import io.github.krowlink.chargemonitor.net.UdpSender
import io.github.krowlink.chargemonitor.net.WifiState
import io.github.krowlink.chargemonitor.net.wifiStateChanged
import io.github.krowlink.chargemonitor.protocol.LazysodiumSealer
import io.github.krowlink.chargemonitor.protocol.Packet
import io.github.krowlink.chargemonitor.protocol.PacketEncoder
import io.github.krowlink.chargemonitor.protocol.Sealer
import io.github.krowlink.chargemonitor.protocol.Validation
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking

/**
 * The foreground service of the sender (docs/android.md §5; docs/architecture.md D2).
 *
 * The service is independent of the Activity: a rotation of the screen or a swipe of the app
 * away does not stop it. It is started with `ContextCompat.startForegroundService()` and calls
 * `startForeground()` right away, so that the notification of the sender is always shown.
 *
 * The command of the service is taken from the action of the intent:
 * - a start intent starts the sender;
 * - [ACTION_STOP] stops it;
 * - a `null` intent means that the OS recreated the service after a kill: the service continues
 *   only when the stored `running` flag is still true.
 *
 * The service returns `START_STICKY`, so that the OS restarts it after a kill.
 *
 * The battery logic of the service (docs/android.md §5 item 5): the readings of the
 * [BatteryMonitor] are collected, the [SendDecider] decides when a packet is due, and the packet
 * is built and sent by the [UdpSender] (docs/android.md §5 items 8 and 9).
 */
class SenderService : Service() {

    /** The scope of the work of the service. */
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    /** The stored settings. */
    private lateinit var repository: SettingsRepository

    /** The status of the sender, shown in the status line of the screen. */
    private val holder = SenderStatusHolder.global

    /** The monitor of the battery. */
    private val batteryMonitor by lazy { BatteryMonitor(applicationContext) }

    /** The watcher of the Wi-Fi network. */
    private val networkWatcher by lazy { NetworkWatcher(applicationContext) }

    /** The job that collects the states of the Wi-Fi network. */
    private var networkJob: Job? = null

    /**
     * The latest state of the Wi-Fi network, or `null` when it is not known yet.
     *
     * The sender uses it to decide whether a packet can be sent at all: nothing is sent
     * without Wi-Fi (docs/protocol.md §4). The part of the sender that writes into the socket
     * uses it too, to bind the socket to the Wi-Fi network (docs/android.md §5 item 7).
     */
    private var wifiState: WifiState? = null

    /**
     * The latest state of the Wi-Fi network, or `null` when it is not known yet.
     */
    val latestWifiState: WifiState?
        get() = wifiState

    /** The decision logic of the sender. */
    private val decider = SendDecider()

    /** The job that collects the readings of the battery. */
    private var batteryJob: Job? = null

    /** The job that waits for the end of the minimum gap before a packet is sent. */
    private var delayedJob: Job? = null

    /** The settings of the running sender; they are used for the `uid` and the `name`. */
    private var currentSettings: Settings? = null

    /** The builder of the packets of the running sender. */
    private var packetFactory: PacketFactory? = null

    /**
     * The sender of the datagrams (docs/android.md §5 items 8 and 9).
     *
     * The sender is created when the service starts to run and closed when it stops.
     */
    private var sender: UdpSender? = null

    /**
     * The sealer of the messages (docs/android.md §5 item 9; docs/protocol.md §6).
     *
     * The native library is loaded only when a message is really sealed, so that a sender without
     * a public key does not load it at all.
     */
    private val sealer: Sealer = object : Sealer {
        private val delegate: Sealer by lazy {
            LazysodiumSealer(LazySodiumAndroid(SodiumAndroid()))
        }

        override fun seal(publicKey: ByteArray, message: ByteArray): ByteArray =
            delegate.seal(publicKey, message)
    }

    /** The target of the packets of the last run of the service. */
    private var lastTarget: String? = null

    /**
     * The scheduler of the heartbeat alarm (docs/android.md §5 item 6).
     *
     * The alarm is the only timer of the sender: it fires while the device sleeps, unlike a
     * handler delay or a coroutine delay.
     */
    private var heartbeatScheduler: HeartbeatScheduler? = null

    /** True while the notification of the sender is shown. */
    private var foreground = false

    override fun onCreate() {
        super.onCreate()
        repository = SettingsRepository.create(applicationContext)
        Notifications.createChannel(this)
        // The service is alive from now on, even before the settings are read: the screen must
        // show the Stop button and keep the fields read only while the service exists.
        holder.setServiceAlive(true)
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when {
            intent == null -> onRestartRequested()
            intent.action == ACTION_STOP -> onStopRequested()
            intent.action == ACTION_HEARTBEAT -> onHeartbeatRequested()
            else -> onStartRequested()
        }
        return START_STICKY
    }

    override fun onBind(intent: Intent?): IBinder? = null

    /**
     * The service is destroyed.
     *
     * The `running` flag is cleared and the status is stopped, so that the app does not show a
     * sender that is not there any more. An error that was reported because of a failed start
     * stays visible in the status line.
     *
     * The flag is written before the scope is cancelled, so that the write is not lost when the
     * process is killed right after.
     */
    override fun onDestroy() {
        holder.setServiceAlive(false)
        holder.setStatus(statusAfterDestroy(holder.status.value))
        runBlocking { repository.setRunning(false) }
        cancelHeartbeatAlarm()
        batteryJob?.cancel()
        batteryJob = null
        networkJob?.cancel()
        networkJob = null
        delayedJob?.cancel()
        delayedJob = null
        sender?.close()
        sender = null
        scope.cancel()
        super.onDestroy()
    }

    /**
     * The user pressed Start.
     *
     * The notification is posted before the settings are read, because the notification of a
     * foreground service must be shown within five seconds. The notification is replaced as
     * soon as the target of the packets is known.
     */
    private fun onStartRequested() {
        startForegroundWith(buildNotification())
        scope.launch {
            val settings = repository.currentSettings()
            when (val result = PreStartCheck.check(settings)) {
                is PreStartCheck.Result.Ok -> continueRunning(settings)
                is PreStartCheck.Result.Invalid -> failStart(result.reason)
            }
        }
    }

    /**
     * The OS recreated the service after a kill: the intent is `null`.
     *
     * The service continues only when the stored `running` flag is still true; otherwise it
     * stops itself (docs/android.md §5 item 3).
     */
    private fun onRestartRequested() {
        startForegroundWith(buildNotification())
        scope.launch {
            val settings = repository.currentSettings()
            if (!settings.running) {
                Log.d(TAG, "The sender was stopped before the kill: the service stops itself")
                stopService()
                return@launch
            }
            when (val result = PreStartCheck.check(settings)) {
                is PreStartCheck.Result.Ok -> continueRunning(settings)
                is PreStartCheck.Result.Invalid -> failStart(result.reason)
            }
        }
    }

    /**
     * The heartbeat of the alarm (docs/android.md §5 items 3 and 6).
     *
     * The service is alive, or it was started again by the watchdog. In both cases the
     * current state of the battery goes to the PC, and the alarm is armed again, so that the
     * heartbeat repeats until the sender is stopped.
     */
    private fun onHeartbeatRequested() {
        if (!foreground) {
            // The service was started again by the watchdog: a service that was started as a
            // foreground service must call startForeground() within five seconds.
            startForegroundWith(buildNotification())
        }
        scope.launch {
            val settings = repository.currentSettings()
            if (!settings.running) {
                Log.d(TAG, "The sender was stopped before the heartbeat: the service stops itself")
                stopService()
                return@launch
            }
            if (sender == null) {
                // The watchdog started the service again: the sender starts as usual.
                continueRunning(settings)
                return@launch
            }
            holder.setServiceAlive(true)
            sendHeartbeat()
        }
    }

    /**
     * Sends the current state of the battery to the PC.
     *
     * The heartbeat always sends, no matter how recent the last packet was
     * (docs/protocol.md §4): the receiver must learn that the device is alive.
     */
    private suspend fun sendHeartbeat() {
        when (decider.onHeartbeat()) {
            is SendAction.SendNow -> {
                val reading = decider.latest ?: decider.pending
                if (reading == null) {
                    Log.d(TAG, "No battery reading yet: the heartbeat has nothing to send")
                } else {
                    sendPacket(reading)
                }
            }
            else -> Unit
        }
    }

    /**
     * Arms the first alarm of the heartbeat (docs/android.md §5 item 6).
     *
     * The alarm is armed when the sender starts, and it is re-armed after every firing.
     */
    private fun armHeartbeatAlarm() {
        val scheduler = heartbeatScheduler ?: HeartbeatScheduler(
            AlarmManagerBackend(applicationContext)
        ).also { heartbeatScheduler = it }
        scheduler.scheduleNext()
    }

    /** Cancels the alarm of the heartbeat; the sender is stopped. */
    private fun cancelHeartbeatAlarm() {
        heartbeatScheduler?.cancel()
    }

    /**
     * The Stop action of the notification, or the Stop button of the screen.
     *
     * The service shows its notification first, because the stop command may start the service
     * when it is not running any more, and a service that was started as a foreground service
     * must call `startForeground()` within five seconds.
     */
    private fun onStopRequested() {
        if (!foreground) {
            startForegroundWith(buildNotification())
        }
        scope.launch { stopService() }
    }

    /**
     * Stops the sender.
     *
     * The `running` flag is cleared, the status becomes [SenderStatus.Stopped] and the service
     * stops itself.
     */
    private suspend fun stopService() {
        holder.setServiceAlive(false)
        holder.setStopped()
        writeRunningFlag(false)
        cancelHeartbeatAlarm()
        batteryJob?.cancel()
        batteryJob = null
        networkJob?.cancel()
        networkJob = null
        cancelDelayedSend()
        sender?.close()
        sender = null
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        foreground = false
        stopSelf()
    }

    /**
     * The sender runs with the given settings.
     *
     * The `running` flag is written, the status becomes [SenderStatus.Running] and the service
     * reports itself as alive, so that the screen keeps the fields read only.
     *
     * The collection of the battery readings starts here: the receiver must learn the current
     * state of the battery as soon as the service starts (docs/protocol.md §4).
     */
    private suspend fun continueRunning(settings: Settings) {
        val target = Notifications.targetDescription(this, settings)
        lastTarget = target
        currentSettings = settings
        val factory = packetFactory
        if (factory == null) {
            packetFactory = PacketFactory(settings.uid, settings.name, HEARTBEAT_SECONDS)
        } else {
            // The service was started again by the watchdog: the sequence number of the
            // packets keeps counting, so that the receiver sees no restart of the device.
            packetFactory = PacketFactory(settings.uid, settings.name, HEARTBEAT_SECONDS, factory.nextSeq)
        }
        sender = UdpSender(
            socketFactory = DatagramSocketFactory(),
            sealer = sealer,
            settingsProvider = { currentSettings ?: settings },
            wifiStateProvider = { wifiState },
        )
        startForegroundWith(buildNotification())
        writeRunningFlag(true)
        holder.setServiceAlive(true)
        holder.setRunning(null, null, null)
        armHeartbeatAlarm()
        startBatteryCollection()
        startNetworkCollection()
    }

    /**
     * Collects the states of the Wi-Fi network and reacts to them
     * (docs/android.md §5 item 7; docs/protocol.md §4).
     *
     * Without Wi-Fi the status becomes [SenderStatus.WaitingForWifi] and nothing is sent. When
     * the Wi-Fi comes back, or when its address configuration changes, a packet goes out at
     * once: the receiver must learn that the device is back as soon as possible.
     */
    private fun startNetworkCollection() {
        networkJob?.cancel()
        networkJob = scope.launch {
            networkWatcher.states().collect { state ->
                onWifiState(state)
            }
        }
    }

    /**
     * Handles a new state of the Wi-Fi network.
     *
     * @param state the new state.
     */
    private suspend fun onWifiState(state: WifiState) {
        val previous = wifiState
        wifiState = state
        when (state) {
            is WifiState.Unavailable -> {
                Log.d(TAG, "There is no Wi-Fi: the sender waits")
                holder.setWaitingForWifi()
            }
            is WifiState.Available -> {
                Log.d(
                    TAG,
                    "The Wi-Fi is available: " +
                        state.ipv4.joinToString(".") + "/" + state.prefixLength
                )
                if (wifiStateChanged(previous, state)) {
                    // The network is new or its address changed: the packet goes out at once.
                    decider.forceSend()
                    cancelDelayedSend()
                    val reading = decider.pending ?: decider.latest
                    if (reading != null) {
                        sendPacket(reading)
                    } else {
                        Log.d(TAG, "No battery reading yet: the packet waits for it")
                    }
                }
            }
        }
    }

    /**
     * Collects the readings of the battery and sends the packets that are due.
     *
     * The readings come from the [BatteryMonitor], which registers its receiver while the
     * collection runs and unregisters it when the collection stops. The scope of the service is
     * cancelled when the service is destroyed, so the receiver is unregistered there too.
     */
    private fun startBatteryCollection() {
        batteryJob?.cancel()
        batteryJob = scope.launch {
            batteryMonitor.readings().collect { reading ->
                when (val action = decider.onReading(reading)) {
                    is SendAction.SendNow -> {
                        cancelDelayedSend()
                        sendPacket(reading)
                    }
                    is SendAction.SendAt -> scheduleSend(action.timeMillis)
                    // Nothing is logged here: an unchanged reading must not produce a log
                    // line, because the log would then be denser than one line per second.
                    is SendAction.Nothing -> cancelDelayedSend()
                }
            }
        }
    }

    /**
     * Waits for the end of the minimum gap and sends the packet then.
     *
     * The task sends the latest values, not the ones that were pending when the task was
     * started: the latest state wins (docs/protocol.md §4).
     */
    private fun scheduleSend(timeMillis: Long) {
        delayedJob?.cancel()
        delayedJob = scope.launch {
            val wait = timeMillis - System.currentTimeMillis()
            if (wait > 0) {
                delay(wait)
            }
            val reading = decider.pending ?: return@launch
            sendPacket(reading)
        }
    }

    /** Cancels the task that waits for the end of the minimum gap. */
    private fun cancelDelayedSend() {
        delayedJob?.cancel()
        delayedJob = null
    }

    /**
     * Builds the packet of the given reading and sends it (docs/android.md §5 items 8 and 9).
     *
     * Nothing is sent without Wi-Fi (docs/protocol.md §4): the packet waits until the network
     * is back, and then goes out at once. The sending happens on the background dispatcher of
     * the [UdpSender], never on the main thread.
     *
     * A failure never crashes the service: the reason is logged and shown in the status line,
     * and the next event or heartbeat tries again.
     *
     * @param reading the values of the packet.
     */
    private suspend fun sendPacket(reading: BatteryReading) {
        val factory = packetFactory ?: return
        val sender = sender ?: return
        if (wifiState !is WifiState.Available) {
            Log.d(TAG, "There is no Wi-Fi: the packet is not sent")
            return
        }
        val packet = factory.next(reading)
        val json = PacketEncoder.encodeToString(packet)
        Log.d(TAG, "Packet: " + json)
        val result = sender.send(json.toByteArray(Charsets.UTF_8))
        when (result) {
            is SendResult.Sent -> {
                decider.onSent(reading)
                holder.setRunning(System.currentTimeMillis(), reading.level, reading.state)
            }
            is SendResult.Failed -> {
                // The sender keeps running: the error is shown in the status line and the next
                // event or heartbeat tries again.
                Log.w(TAG, "The packet was not sent: ${result.reason}")
                holder.setError(result.reason)
            }
        }
    }

    /**
     * The sender cannot start.
     *
     * The reason is shown in the status line, the `running` flag stays false and the service
     * stops itself.
     */
    private suspend fun failStart(reason: String) {
        Log.w(TAG, "The sender does not start: $reason")
        holder.setError(reason)
        holder.setServiceAlive(false)
        writeRunningFlag(false)
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        foreground = false
        stopSelf()
    }

    /**
     * Shows the notification of the sender and puts the service in the foreground.
     *
     * The type of the foreground service is `specialUse` on Android 14+; on Android 10..13 the
     * type of the manifest is used, because the platform does not know `specialUse` yet
     * (docs/android.md §4).
     */
    private fun startForegroundWith(notification: Notification) {
        val type = when {
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE ->
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q ->
                ServiceInfo.FOREGROUND_SERVICE_TYPE_MANIFEST
            else -> 0
        }
        ServiceCompat.startForeground(this, Notifications.NOTIFICATION_ID, notification, type)
        foreground = true
    }

    /**
     * Builds the notification of the sender.
     *
     * Before the settings are read, the target of the packets is unknown, and the notification
     * shows the broadcast target.
     */
    private fun buildNotification(): Notification {
        val target = lastTarget ?: getString(R.string.notification_target_broadcast)
        return Notifications.build(this, target)
    }

    /**
     * Writes the `running` flag.
     *
     * The write is a suspending call, so that the flag is on the disk before the service
     * continues. The writes happen one after the other, so that the flag never shows a state
     * that was already left behind.
     */
    private suspend fun writeRunningFlag(running: Boolean) {
        repository.setRunning(running)
    }

    companion object {

        /** The action of the intent that stops the sender. */
        const val ACTION_STOP = "io.github.krowlink.chargemonitor.action.STOP"

        /** The action of the intent that carries the heartbeat to the service. */
        const val ACTION_HEARTBEAT = "io.github.krowlink.chargemonitor.action.HEARTBEAT"

        /** The tag of the log messages of the app (docs/android.md §7). */
        const val TAG = "ChargeMonitor"

        /**
         * The seconds between the heartbeats, as sent in the `interval` field of the packet
         * (docs/architecture.md §4).
         */
        const val HEARTBEAT_SECONDS = 300
    }
}

/**
 * The status of the sender after the service was destroyed.
 *
 * An error that was reported because of a failed start stays visible in the status line: the
 * user must see why the sender did not start. Every other status becomes [SenderStatus.Stopped],
 * because the service is not there any more.
 *
 * The function is pure, so that it can be unit tested without an Android device.
 */
fun statusAfterDestroy(status: SenderStatus): SenderStatus =
    if (status is SenderStatus.Error) status else SenderStatus.Stopped

/**
 * Builds the packets of the sender (docs/protocol.md §3).
 *
 * The factory holds the sequence number of the packets: `seq` starts at 0 when the sender
 * starts and increases by 1 per packet. The `uid` and the `name` come from the settings of the
 * device and never change while the sender runs.
 *
 * The class is pure, so that the shape of the packets can be unit tested without an Android
 * device.
 *
 * @param uid the canonical lowercase UUID of the device.
 * @param name the device name, 1..32 characters after trimming.
 * @param interval the seconds between the heartbeats, sent in the `interval` field.
 * @param firstSeq the sequence number of the first packet; the tests use it to check the
 *   counting.
 */
class PacketFactory(
    private val uid: String,
    private val name: String,
    private val interval: Int = SenderService.HEARTBEAT_SECONDS,
    firstSeq: Int = 0
) {

    /** The sequence number of the next packet. */
    var nextSeq: Int = firstSeq
        private set

    /**
     * Builds the next packet of the given reading.
     *
     * @param reading the battery values that the packet carries.
     * @return the packet, with the next sequence number.
     */
    fun next(reading: BatteryReading): Packet {
        val packet = Packet(
            uid = uid,
            name = name,
            level = reading.level,
            state = reading.state,
            seq = nextSeq,
            interval = interval
        )
        nextSeq++
        return packet
    }
}

/**
 * The checks that the stored settings must pass before the sender starts
 * (docs/android.md §5 item 2; docs/architecture.md D20).
 *
 * The check is pure, so that it can be unit tested without an Android device. A public key that
 * is stored but invalid always stops the start: the sender never falls back to plaintext.
 */
object PreStartCheck {

    /** The result of the check. */
    sealed interface Result {

        /** The stored settings are good enough to start the sender. */
        data object Ok : Result

        /**
         * The stored settings are not good enough.
         *
         * @param reason a short English reason, shown after `Error:` in the status line.
         */
        data class Invalid(val reason: String) : Result
    }

    /** The reason of an invalid stored public key. */
    const val REASON_INVALID_PUBLIC_KEY = "Invalid public key"

    /** The reason of an invalid stored manual IP address. */
    const val REASON_INVALID_IP = "Invalid IP address"

    /** The reason of an invalid stored port. */
    const val REASON_INVALID_PORT = "Invalid port"

    /**
     * Checks the stored settings.
     *
     * The public key is checked first, so that an invalid key is never ignored in favour of
     * the other checks.
     */
    fun check(settings: Settings): Result {
        if (settings.publicKeyStatus == PublicKeyStatus.INVALID) {
            return Result.Invalid(REASON_INVALID_PUBLIC_KEY)
        }
        if (settings.targetMode == TargetMode.MANUAL &&
            !Validation.validateIpv4(settings.manualIp).isValid
        ) {
            return Result.Invalid(REASON_INVALID_IP)
        }
        if (!Validation.validatePort(settings.udpPort).isValid) {
            return Result.Invalid(REASON_INVALID_PORT)
        }
        return Result.Ok
    }
}

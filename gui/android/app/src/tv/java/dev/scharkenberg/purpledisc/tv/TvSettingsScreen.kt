package dev.scharkenberg.purpledisc.tv

import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import dev.scharkenberg.purpledisc.BuildConfig
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.engine.Account
import dev.scharkenberg.purpledisc.engine.ConnectDevice
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.WebRemoteInfo
import dev.scharkenberg.purpledisc.ui.components.deviceTypeLabel
import dev.scharkenberg.purpledisc.ui.screens.PairDialog
import dev.scharkenberg.purpledisc.ui.screens.PairingHostDialog
import dev.scharkenberg.purpledisc.ui.screens.SOURCE_URL
import dev.scharkenberg.purpledisc.ui.theme.DeezerPurple
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import android.widget.Toast
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.toggleableState
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.LayoutDirection

/**
 * TV settings: audio, Purple Disc Connect (make this device reachable + phone
 * remote + play-on other devices), update check and account. Everything is
 * D-pad focusable; toggles flip on the center button.
 */
@Composable
fun TvSettingsScreen(account: Account?, onLogout: () -> Unit, onMore: () -> Unit, onSwitchProfile: suspend (String) -> Boolean = { false }) {
    // A Family plan's members, when there are any: who listens here (the phone's picker).
    val profiles by androidx.compose.runtime.produceState(emptyList<dev.scharkenberg.purpledisc.engine.Engine.FamilyProfile>(), account?.userId) { value = dev.scharkenberg.purpledisc.engine.Engine.profiles() }
    var picking by remember { mutableStateOf(false) }
    if (picking) dev.scharkenberg.purpledisc.ui.screens.ProfilePicker(profiles, onSwitchProfile, onDismiss = { picking = false })
    val context = LocalContext.current
    val prefs = remember(context) { Prefs(context) }
    val scope = rememberCoroutineScope()

    var quality by remember { mutableStateOf(Engine.quality()) }
    var replayGain by remember { mutableStateOf(Engine.replayGain()) }
    var gapless by remember { mutableStateOf(Engine.gapless()) }
    var afterSearch by remember { mutableStateOf(Engine.afterSearch()) }
    // media.json is read off the main thread, not in composition.
    var mediaCacheMb by remember { mutableStateOf(0) }
    LaunchedEffect(Unit) { mediaCacheMb = withContext(Dispatchers.IO) { Engine.mediaCacheMB() } }
    var sleepSel by remember {
        mutableStateOf(
            // The engine's rule for the running timer's choice (0 none, -1 the track's end, else
            // minutes), as a pill: Off, the minutes, then the track's end.
            when (val m = Engine.sleepChoice()) {
                0 -> 0
                -1 -> SLEEP_MINUTES.size + 1
                else -> SLEEP_MINUTES.indexOf(m).let { if (it < 0) SLEEP_MINUTES.size else it + 1 }
            },
        )
    }
    // EQ state lives engine-side (persisted there, shared with every client);
    // read once on entry, mirror edits locally.
    val eqInit = remember { Engine.eqState() }
    var eqEnabled by remember { mutableStateOf(eqInit?.enabled ?: false) }
    var eqMono by remember { mutableStateOf(eqInit?.mono ?: false) }
    var eqPreset by remember { mutableStateOf(eqInit?.preset ?: "flat") }
    val eqGains = remember { mutableStateListOf<Double>().apply { addAll(eqInit?.gainsDb ?: List(10) { 0.0 }) } }
    var connectHost by remember { mutableStateOf(Engine.connectHostInfo()?.enabled ?: false) }
    var connectAddr by remember { mutableStateOf(Engine.connectHostInfo()?.addr.orEmpty()) }
    var phoneRemote by remember { mutableStateOf(Engine.webRemoteInfo()?.enabled ?: false) }
    var remoteInfo by remember { mutableStateOf<WebRemoteInfo?>(null) }
    var remoteQr by remember { mutableStateOf<ByteArray?>(null) }
    var devices by remember { mutableStateOf<List<ConnectDevice>?>(null) }
    var scanning by remember { mutableStateOf(false) }
    var connected by remember { mutableStateOf(Engine.connectedDevice()) }
    var updateText by remember { mutableStateOf("") }
    var pairing by remember { mutableStateOf<ConnectDevice?>(null) }
    var requirePairing by remember { mutableStateOf(false) }
    var pairingHost by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) { requirePairing = Engine.requirePairing() }

    fun connect(d: ConnectDevice) {
        scope.launch {
            if (Engine.connectDevice(d.addr)) connected = Engine.connectedDevice()
            else if (Engine.connectNeedsPairing()) pairing = d
            else Toast.makeText(context, context.getString(R.string.connect_failed), Toast.LENGTH_SHORT).show()
        }
    }

    fun rescanDevices() {
        if (scanning) return
        scanning = true
        scope.launch {
            try {
                devices = Engine.discoverDevices(700L)
                connected = Engine.connectedDevice()
            } finally {
                scanning = false
            }
        }
    }

    // Read on entry; the switch reads them again once the engine has turned the remote on or off.
    suspend fun readRemote(on: Boolean) {
        remoteInfo = if (on) Engine.webRemoteInfo() else null
        remoteQr = if (on) Engine.webRemoteQRPng() else null
    }
    LaunchedEffect(Unit) { readRemote(phoneRemote) }
    if (pairingHost) PairingHostDialog { pairingHost = false }
    pairing?.let { d -> PairDialog(d, onDismiss = { pairing = null }) { pairing = null; connect(d) } }

    LazyColumn(
        Modifier.fillMaxSize().padding(horizontal = TvSpace.page),
        contentPadding = PaddingValues(top = TvSpace.pageV, bottom = TvSpace.pageV),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        item { Text(stringResource(R.string.settings_title), style = MaterialTheme.typography.headlineMedium, color = TvPalette.Text) }

        // The settings this page leaves out (crossfade, explicit content, offline mode, downloads…).
        item { TvActionRow(stringResource(R.string.tv_more_settings), stringResource(R.string.tv_more_settings_sub), onMore) }

        // ---- Audio ----
        item { SettingsGroup(stringResource(R.string.tv_section_audio)) }
        item {
            SettingsCard {
                Text(stringResource(R.string.tv_quality), color = TvPalette.Text, style = MaterialTheme.typography.titleMedium)
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    listOf(stringResource(R.string.quality_normal), stringResource(R.string.quality_high), "HiFi").forEachIndexed { i, label ->
                        val allowed = when (i) {
                            2 -> account?.canHifi ?: true
                            1 -> account?.canHq ?: true
                            else -> true
                        }
                        TvChoicePill(label, selected = quality == i, enabled = allowed) {
                            quality = i; Engine.setQuality(i)
                        }
                    }
                }
                if (account != null && !account.canHifi) {
                    Text(
                        if (account.canHq) stringResource(R.string.tv_hifi_needs_plan) else stringResource(R.string.tv_high_hifi_needs_plan),
                        color = TvPalette.TextDim,
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
            }
        }
        item {
            TvToggleRow("ReplayGain", remember { Engine.text("setReplayGainLine") }, replayGain) {
                replayGain = it; Engine.setReplayGain(it)
            }
        }
        item {
            TvToggleRow(stringResource(R.string.setting_gapless_title), stringResource(R.string.setting_gapless_sub), gapless) {
                gapless = it; Engine.setGapless(it)
            }
        }
        item {
            SettingsCard {
                Text(stringResource(R.string.setting_after_search_title), color = TvPalette.Text, style = MaterialTheme.typography.titleMedium)
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    AFTER_SEARCH_LABELS.forEach { (mode, label) ->
                        TvChoicePill(stringResource(label), selected = afterSearch == mode, enabled = true) {
                            afterSearch = mode; Engine.setAfterSearch(mode)
                        }
                    }
                }
                Text(stringResource(R.string.setting_after_search_sub), color = TvPalette.TextDim, style = MaterialTheme.typography.bodySmall)
            }
        }
        item {
            var autoplay by remember { mutableStateOf(Engine.autoplay()) }
            TvToggleRow(stringResource(R.string.setting_autoplay_title), stringResource(R.string.setting_autoplay_sub), autoplay) {
                autoplay = it; Engine.setAutoplay(it)
            }
        }
        item {
            // Raw-stream disk cache budget (MB); the engine applies it at once and keeps it.
            SettingsCard {
                Text(stringResource(R.string.settings_stream_cache), color = TvPalette.Text, style = MaterialTheme.typography.titleMedium)
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                    TvChoicePill("−128", selected = false, enabled = mediaCacheMb > 0) {
                        val v = (mediaCacheMb - 128).coerceAtLeast(0)
                        mediaCacheMb = v; scope.launch { Engine.setMediaCacheMB(v) }
                    }
                    Text(
                        if (mediaCacheMb <= 0) stringResource(R.string.common_off) else stringResource(R.string.stream_cache_mb, mediaCacheMb),
                        color = Color.White,
                        style = MaterialTheme.typography.titleMedium,
                    )
                    TvChoicePill("+128", selected = false, enabled = mediaCacheMb < 4096) {
                        val v = (mediaCacheMb + 128).coerceAtMost(4096)
                        mediaCacheMb = v; scope.launch { Engine.setMediaCacheMB(v) }
                    }
                }
            }
        }
        item {
            val labels = listOf(stringResource(R.string.common_off)) + SLEEP_MINUTES.map { it.toString() } + stringResource(R.string.sleep_end)
            SettingsCard {
                Text(stringResource(R.string.settings_sleep_timer), color = TvPalette.Text, style = MaterialTheme.typography.titleMedium)
                // The pills wrap at a large text size instead of running out of the card.
                androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    labels.forEachIndexed { i, label ->
                        TvChoicePill(label, selected = sleepSel == i, enabled = true) {
                            sleepSel = i
                            when (i) {
                                0 -> Engine.cancelSleepTimer()
                                labels.lastIndex -> Engine.setSleepTimer(0, endOfTrack = true)
                                else -> Engine.setSleepTimer(label.toInt(), endOfTrack = false)
                            }
                        }
                    }
                }
                Text(
                    when (sleepSel) {
                        0 -> stringResource(R.string.sleep_desc_off)
                        labels.lastIndex -> stringResource(R.string.sleep_desc_end)
                        else -> {
                            val minutes = labels[sleepSel].toIntOrNull() ?: 0
                            pluralStringResource(R.plurals.pauses_in_minutes, minutes, minutes)
                        }
                    },
                    color = TvPalette.TextDim,
                    style = MaterialTheme.typography.bodySmall,
                )
            }
        }

        // ---- Equalizer ----
        item { SettingsGroup(stringResource(R.string.equalizer_title)) }
        item {
            TvToggleRow(stringResource(R.string.common_enable), stringResource(R.string.eq_enable_sub), eqEnabled) {
                eqEnabled = it
                Engine.setEqEnabled(it)
            }
        }
        item {
            TvToggleRow(stringResource(R.string.eq_mono_title), stringResource(R.string.eq_mono_sub), eqMono) {
                eqMono = it
                Engine.setEqMono(it)
            }
        }
        eqInit?.takeIf { it.presets.isNotEmpty() }?.let { eq ->
            item {
                SettingsCard {
                    Text(stringResource(R.string.eq_preset), color = TvPalette.Text, style = MaterialTheme.typography.titleMedium)
                    eq.presets.chunked(5).forEach { row ->
                        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            row.forEach { name ->
                                TvChoicePill(eqPresetLabel(name), selected = eqPreset == name, enabled = true) {
                                    Engine.setEqPreset(name)
                                    // Re-read: the preset rewrites all bands.
                                    Engine.eqState()?.let { st ->
                                        eqPreset = st.preset
                                        eqGains.clear()
                                        eqGains.addAll(st.gainsDb)
                                    }
                                }
                            }
                        }
                    }
                    Text(
                        if (eqPreset == "custom") stringResource(R.string.eq_custom_edited) else stringResource(R.string.eq_adjust_hint),
                        color = TvPalette.TextDim,
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
            }
            item {
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    eq.bands.forEachIndexed { i, hz ->
                        TvEqBandRow(
                            label = if (hz >= 1000) "${(hz / 1000).toInt()} kHz" else "${hz.toInt()} Hz",
                            gainDb = eqGains.getOrElse(i) { 0.0 },
                        ) { delta ->
                            val v = (eqGains.getOrElse(i) { 0.0 } + delta).coerceIn(-12.0, 12.0)
                            eqGains[i] = v
                            // The engine flips to "custom" on band edits; mirror it.
                            eqPreset = "custom"
                            Engine.setEqBand(i, v)
                        }
                    }
                }
            }
        }

        // ---- Purple Disc Connect ----
        item { SettingsGroup(stringResource(R.string.settings_connect)) }
        item {
            TvToggleRow(
                stringResource(R.string.connect_reachable_title),
                if (connectHost && connectAddr.isNotBlank()) stringResource(R.string.reachable_at, connectAddr) else stringResource(R.string.tv_connect_reachable_sub),
                connectHost,
            ) {
                connectHost = it
                prefs.connectHostEnabled = it
                scope.launch {
                    Engine.setConnectHostEnabled(it)
                    connectAddr = Engine.connectHostInfo()?.addr.orEmpty()
                }
            }
        }
        item {
            TvToggleRow(
                stringResource(R.string.tv_phone_remote),
                stringResource(R.string.tv_phone_remote_sub),
                phoneRemote,
            ) {
                phoneRemote = it
                prefs.phoneRemoteEnabled = it
                scope.launch {
                    Engine.setWebRemoteEnabled(it)
                    readRemote(it)
                    // A server that did not start leaves the switch off, and says so.
                    if (it && remoteInfo?.enabled != true) {
                        phoneRemote = false
                        prefs.phoneRemoteEnabled = false
                        Toast.makeText(context, context.getString(R.string.phone_remote_failed), Toast.LENGTH_LONG).show()
                    }
                }
            }
        }
        if (phoneRemote) {
            item {
                val info = remoteInfo
                if (info == null) {
                    CircularProgressIndicator(color = DeezerPurple)
                } else {
                    Row(horizontalArrangement = Arrangement.spacedBy(20.dp), verticalAlignment = Alignment.CenterVertically) {
                        val bmp = remember(remoteQr) {
                            remoteQr?.let { b -> BitmapFactory.decodeByteArray(b, 0, b.size)?.asImageBitmap() }
                        }
                        if (bmp != null) {
                            Box(Modifier.size(160.dp).clip(TvShape.panel).background(Color.White).padding(8.dp)) {
                                Image(bitmap = bmp, contentDescription = stringResource(R.string.cd_remote_qr), modifier = Modifier.fillMaxSize())
                            }
                        }
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(stringResource(R.string.tv_remote_scan), color = TvPalette.TextDim)
                            Text(info.code, color = TvPalette.Text, style = MaterialTheme.typography.headlineSmall)
                            Text(info.url, color = TvPalette.TextDim, style = MaterialTheme.typography.bodyMedium)
                        }
                    }
                }
            }
        }
        item {
            TvToggleRow(remember { Engine.text("setPairing") }, remember { Engine.text("setPairingLine") }, requirePairing) { on ->
                scope.launch { requirePairing = Engine.setRequirePairing(on) }
            }
        }
        item { TvActionRow(remember { Engine.text("pairDevice") }, "") { pairingHost = true } }
        item {
            TvActionRow(
                stringResource(R.string.tv_play_on_device),
                when {
                    scanning -> stringResource(R.string.tv_searching_network)
                    connected.isNotBlank() -> stringResource(R.string.connected_to, connected)
                    else -> stringResource(R.string.tv_playing_here)
                },
            ) { rescanDevices() }
        }
        if (scanning && devices == null) {
            item { Box(Modifier.padding(start = 12.dp)) { CircularProgressIndicator(color = DeezerPurple) } }
        }
        devices?.let { list ->
            item {
                Column(Modifier.padding(start = 12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    TvDeviceRow(stringResource(R.string.connect_this_device), stringResource(R.string.device_self_tv), connected.isBlank()) {
                        scope.launch { Engine.disconnectDevice(); connected = "" }
                    }
                    if (list.isEmpty()) {
                        Text(stringResource(R.string.tv_no_other_devices), color = TvPalette.TextDim, modifier = Modifier.padding(8.dp))
                    } else list.forEach { d ->
                        TvDeviceRow(d.name.ifBlank { d.addr }, listOfNotNull(deviceTypeLabel(d), d.version.ifBlank { null }?.let { "v$it" }).joinToString(" · "), connected == d.addr) { connect(d) }
                    }
                    TvDeviceRow(if (scanning) stringResource(R.string.tv_searching) else stringResource(R.string.tv_rescan), stringResource(R.string.tv_rescan_sub), selected = false) { rescanDevices() }
                }
            }
        }

        // ---- Account ----
        if (account != null) {
            item { SettingsGroup(stringResource(R.string.settings_account)) }
            item {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(account.name, color = TvPalette.Text, style = MaterialTheme.typography.titleLarge)
                    Text(
                        stringResource(R.string.plan_label, account.offer.ifBlank { "—" }) +
                            (if (account.canHifi) " · HiFi" else if (account.canHq) " · HQ" else ""),
                        color = TvPalette.TextDim,
                    )
                }
            }
            if (profiles.size > 1) {
                item { TvButton(stringResource(R.string.profile_who) + "  ·  " + (profiles.firstOrNull { it.current }?.name ?: account.name), onClick = { picking = true }) }
            }
            item { TvButton(stringResource(R.string.action_sign_out), onClick = onLogout) }
        }

        // ---- About ----
        item { SettingsGroup(stringResource(R.string.settings_about)) }
        item {
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(stringResource(R.string.app_full_name) + " " + BuildConfig.VERSION_NAME, color = TvPalette.Text, style = MaterialTheme.typography.titleLarge)
                Text(stringResource(R.string.about_credits), color = TvPalette.TextDim)
                Text(stringResource(R.string.faad2_notice), color = TvPalette.TextDim)
                Text(SOURCE_URL.removePrefix("https://"), color = TvPalette.TextDim)
            }
        }
        if (BuildConfig.ENABLE_UPSTREAM_UPDATES) {
            item {
                TvActionRow(stringResource(R.string.update_check_title), updateText.ifBlank { stringResource(R.string.update_check_sub) }) {
                    updateText = context.getString(R.string.update_checking)
                    scope.launch {
                        val info = Engine.checkUpdate()
                        updateText = when {
                            info == null -> context.getString(R.string.tv_update_failed)
                            info.hasUpdate -> context.getString(R.string.tv_update_available, info.latest)
                            else -> context.getString(R.string.tv_up_to_date, info.current)
                        }
                    }
                }
            }
        }
        item { Spacer(Modifier.height(20.dp)) }
    }
}

private val SLEEP_MINUTES get() = Engine.choices("sleep").filter { it > 0 }.map { it.toInt() } // the engine's, as on the phone

// The after-search choices, in the engine's order.
private val AFTER_SEARCH_LABELS = listOf("results" to R.string.after_search_results, "none" to R.string.after_search_nothing, "radio" to R.string.after_search_radio)

/** A group's heading, above its cards. */
@Composable
private fun SettingsGroup(text: String) {
    Text(text, style = MaterialTheme.typography.titleMedium, color = TvPalette.Text, modifier = Modifier.padding(top = 20.dp, bottom = 4.dp))
}

/** A setting's card, as on Windows: its name over its choices. */
@Composable
private fun SettingsCard(content: @Composable () -> Unit) {
    Column(
        Modifier.fillMaxWidth().clip(TvShape.panel).background(TvPalette.Surface).padding(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) { content() }
}

@Composable
private fun TvToggleRow(
    title: String,
    subtitle: String,
    checked: Boolean,
    onToggle: (Boolean) -> Unit,
) {
    TvFocusRow(onClick = { onToggle(!checked) }, describe = {
        toggleableState = androidx.compose.ui.state.ToggleableState(checked)
        role = Role.Switch
    }) { focused ->
        Column(Modifier.weight(1f)) {
            Text(title, color = if (focused) Color.White else TvPalette.Text, style = MaterialTheme.typography.titleMedium)
            Text(subtitle, color = TvPalette.TextDim, style = MaterialTheme.typography.bodyMedium)
        }
        // The row takes OK; the switch only shows the state.
        Switch(
            checked = checked,
            onCheckedChange = null,
            modifier = Modifier.focusProperties { canFocus = false },
            colors = SwitchDefaults.colors(checkedTrackColor = DeezerPurple, checkedThumbColor = Color.White, checkedBorderColor = DeezerPurple),
        )
    }
}

@Composable
private fun TvActionRow(title: String, subtitle: String, onClick: () -> Unit) {
    TvFocusRow(onClick = onClick) { focused ->
        Column(Modifier.weight(1f)) {
            Text(title, color = if (focused) Color.White else TvPalette.Text, style = MaterialTheme.typography.titleMedium)
            Text(subtitle, color = TvPalette.TextDim, style = MaterialTheme.typography.bodyMedium)
        }
        Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = TvPalette.TextDim)
    }
}

@Composable
private fun TvDeviceRow(title: String, subtitle: String, selected: Boolean, onClick: () -> Unit) {
    TvFocusRow(onClick = onClick, describe = { this.selected = selected; role = Role.RadioButton }) { focused ->
        Column(Modifier.weight(1f)) {
            Text(title, color = if (focused || selected) Color.White else TvPalette.Text, style = MaterialTheme.typography.titleMedium)
            if (subtitle.isNotBlank()) Text(subtitle, color = TvPalette.TextDim, style = MaterialTheme.typography.bodyMedium)
        }
        if (selected) Icon(Icons.Filled.Check, contentDescription = null, tint = DeezerPurple)
    }
}

// "bass-boost" -> "Bass Boost".
private fun eqPresetLabel(name: String): String = Engine.presetLabel(name)

/**
 * One EQ band: a focusable row whose D-pad LEFT/RIGHT adjusts the gain by
 * 1 dB (consumed, so focus stays put; up/down still moves between rows).
 */
@Composable
private fun TvEqBandRow(label: String, gainDb: Double, onAdjust: (Double) -> Unit) {
    var focused by remember { mutableStateOf(false) }
    // The bar grows toward the reading end: in Arabic and Hebrew Left raises it.
    val grow = if (LocalLayoutDirection.current == LayoutDirection.Rtl) -1.0 else 1.0
    Row(
        Modifier
            .fillMaxWidth()
            .onFocusChanged { focused = it.isFocused }
            // TalkBack reads the band and its gain as a slider and can set it.
            .semantics(mergeDescendants = true) {
                contentDescription = label
                progressBarRangeInfo = androidx.compose.ui.semantics.ProgressBarRangeInfo(gainDb.toFloat(), -12f..12f, 24)
                setProgress { v -> onAdjust(Math.round(v - gainDb).toDouble()); true }
            }
            .onKeyEvent { ev ->
                if (ev.type != KeyEventType.KeyDown) return@onKeyEvent false
                when (ev.key) {
                    Key.DirectionLeft -> {
                        onAdjust(-grow); true
                    }
                    Key.DirectionRight -> {
                        onAdjust(grow); true
                    }
                    else -> false
                }
            }
            .clip(TvShape.panel)
            .background(if (focused) TvPalette.Highest else TvPalette.Surface)
            .clickable(onClick = {}) // focus target only; left/right adjusts
            .padding(horizontal = 16.dp, vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Text(
            label,
            color = if (focused) Color.White else TvPalette.Text,
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.width(72.dp),
        )
        Box(
            Modifier
                .weight(1f)
                .height(10.dp)
                .clip(TvShape.small)
                .background(Color.White.copy(alpha = 0.10f)),
        ) {
            val frac = ((gainDb + 12.0) / 24.0).toFloat().coerceIn(0f, 1f)
            Box(
                Modifier
                    .fillMaxWidth(frac)
                    .fillMaxHeight()
                    .clip(TvShape.small)
                    .background(if (focused) DeezerPurple else DeezerPurple.copy(alpha = 0.5f)),
            )
        }
        Text(
            "%+.0f dB".format(gainDb),
            color = if (focused) Color.White else TvPalette.Text,
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.width(64.dp),
        )
    }
}

/** A focusable settings card: lighter while focused. */
@Composable
private fun TvFocusRow(
    onClick: () -> Unit,
    // What TalkBack says of the row besides its text: a switch's state, a choice's selection.
    describe: androidx.compose.ui.semantics.SemanticsPropertyReceiver.() -> Unit = {},
    content: @Composable androidx.compose.foundation.layout.RowScope.(focused: Boolean) -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    Row(
        Modifier
            .fillMaxWidth()
            .semantics(mergeDescendants = true) { describe() }
            .onFocusChanged { focused = it.isFocused }
            .clip(TvShape.panel)
            .background(if (focused) TvPalette.Highest else TvPalette.Surface)
            .clickable(interactionSource = null, indication = null, onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        content(focused)
    }
}

/** A choice among several (a quality, a timer, a preset). */
@Composable
private fun TvChoicePill(label: String, selected: Boolean, enabled: Boolean, onClick: () -> Unit) =
    TvChip(label, selected = selected, onClick = onClick, enabled = enabled)
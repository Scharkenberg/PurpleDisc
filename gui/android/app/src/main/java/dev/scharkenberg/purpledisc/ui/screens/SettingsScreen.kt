package dev.scharkenberg.purpledisc.ui.screens

import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.clickable
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.background
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.foundation.layout.Box
import dev.scharkenberg.purpledisc.ui.components.listEnd
import dev.scharkenberg.purpledisc.ui.components.FramedButton
import dev.scharkenberg.purpledisc.ui.components.SectionHeader
import android.content.ActivityNotFoundException
import android.content.Intent
import android.graphics.BitmapFactory
import android.net.Uri
import android.text.format.Formatter
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import dev.scharkenberg.purpledisc.ui.components.AppChip
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Remove
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import dev.scharkenberg.purpledisc.ui.components.AppIconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderState
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.TextButton
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.scharkenberg.purpledisc.engine.Scrobbling
import dev.scharkenberg.purpledisc.player.NetworkWatch
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.ui.res.pluralStringResource
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import dev.scharkenberg.purpledisc.BuildConfig
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.ui.readableWidth
import dev.scharkenberg.purpledisc.data.Prefs
import dev.scharkenberg.purpledisc.engine.Account
import dev.scharkenberg.purpledisc.engine.CacheStats
import dev.scharkenberg.purpledisc.engine.ConnectHostInfo
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.Explicit
import dev.scharkenberg.purpledisc.engine.UpdateInfo
import dev.scharkenberg.purpledisc.engine.WebRemoteInfo
import dev.scharkenberg.purpledisc.ui.theme.LocalMaterialYou
import dev.scharkenberg.purpledisc.ui.theme.Size
import dev.scharkenberg.purpledisc.ui.theme.Space
import dev.scharkenberg.purpledisc.ui.theme.materialYouSupported
import kotlin.math.roundToInt
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withLock
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.type
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.platform.LocalFocusManager

// Stream-cache stepper (MB): 128 MB steps up to 4 GB.
private const val MEDIA_CACHE_STEP = 128
private const val MEDIA_CACHE_MAX = 4096
internal const val SOURCE_URL = "https://github.com/Scharkenberg/PurpleDisc"

@Composable
fun SettingsScreen(
    account: Account?,
    offlineMode: Boolean,
    onOfflineMode: (Boolean) -> Unit,
    onBack: () -> Unit,
    onEqualizer: () -> Unit,
    onLogout: () -> Unit,
    onSwitchAccount: suspend (String) -> Boolean = { false },
    onSwitchProfile: suspend (String) -> Boolean = { false },
) {
    val context = LocalContext.current
    val prefs = remember(context) { Prefs(context) }
    val scope = rememberCoroutineScope()
    var quality by remember { mutableIntStateOf(Engine.quality()) }
    var replayGain by remember { mutableStateOf(Engine.replayGain()) }
    var gapless by remember { mutableStateOf(Engine.gapless()) }
    var lyricsOther by remember { mutableStateOf(Engine.lyricsOther()) }
    var afterSearch by remember { mutableStateOf(Engine.afterSearch()) }
    var crossfadeMs by remember { mutableIntStateOf(Engine.crossfadeMs()) }
    // media.json is read off the main thread; the setters below write off it too.
    var mediaCacheMb by remember { mutableIntStateOf(0) }
    var cacheAge by remember { mutableIntStateOf(0) }
    LaunchedEffect(Unit) {
        mediaCacheMb = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { Engine.mediaCacheMB() }
        cacheAge = Engine.mediaCacheMaxAgeDays()
    }
    fun io(block: () -> Unit) { scope.launch(kotlinx.coroutines.Dispatchers.IO) { block() } }
    var control by remember { mutableStateOf<Engine.ControlConfig?>(null) }
    LaunchedEffect(Unit) { control = Engine.controlConfig() }
    var singleDevice by remember { mutableStateOf(Engine.singleDevice()) }
    var cacheRead by remember { mutableIntStateOf(0) }
    val cache by produceState<CacheStats?>(null, cacheRead) { value = Engine.cacheStats() }
    var explicit by remember { mutableStateOf<Explicit?>(null) }
    val downloadDir by produceState("") { value = Engine.downloadDir() }
    var adsDisabled by remember { mutableStateOf(false) }
    var webRemoteEnabled by remember { mutableStateOf(Engine.webRemoteInfo()?.enabled ?: false) }
    var remoteInfo by remember { mutableStateOf<WebRemoteInfo?>(null) }
    var remoteQR by remember { mutableStateOf<ByteArray?>(null) }
    var connectHostEnabled by remember { mutableStateOf(Engine.connectHostInfo()?.enabled ?: false) }
    var connectHostInfo by remember { mutableStateOf<ConnectHostInfo?>(null) }
    var checkingUpdate by remember { mutableStateOf(false) }
    var updateResult by remember { mutableStateOf<UpdateCheckResult?>(null) }

    var aiFilter by remember { mutableStateOf<Boolean?>(null) }
    var aiJob by remember { mutableStateOf<kotlinx.coroutines.Job?>(null) }
    val aiLock = remember { kotlinx.coroutines.sync.Mutex() }
    LaunchedEffect(offlineMode) { if (!offlineMode) { explicit = Engine.explicit(); aiFilter = Engine.aiFilter() } }
    LaunchedEffect(account?.premium) { if (account?.premium == false) adsDisabled = Engine.adsDisabled() }
    // Read on entry; a switch reads them again once the engine has turned the service on or off.
    suspend fun readConnectHost(on: Boolean) { connectHostInfo = if (on) Engine.connectHostInfo() else null }
    suspend fun readRemote(on: Boolean) {
        remoteInfo = if (on) Engine.webRemoteInfo() else null
        remoteQR = if (on) Engine.webRemoteQRPng() else null
    }
    LaunchedEffect(Unit) { readConnectHost(connectHostEnabled); readRemote(webRemoteEnabled) }

    Scaffold(topBar = { PageBar(stringResource(R.string.settings_title), onBack) }) { padding ->
        Column(Modifier.fillMaxSize().padding(padding).readableWidth().verticalScroll(rememberScrollState()).padding(listEnd())) {
            Group(R.string.settings_group_playback)
            val qualities = listOf(
                Triple(R.string.quality_normal, R.string.quality_desc_normal, true),
                Triple(R.string.quality_high, R.string.quality_desc_high, account?.canHq ?: true),
                Triple(R.string.quality_hifi, R.string.quality_desc_flac, account?.canHifi ?: true),
            )
            qualities.forEachIndexed { i, (label, desc, allowed) ->
                Setting(
                    stringResource(label),
                    // A quality the plan lacks says so.
                    stringResource(if (allowed) desc else if (i == 2) R.string.tv_hifi_needs_plan else R.string.tv_high_hifi_needs_plan),
                    enabled = allowed,
                    onClick = {
                        quality = i
                        io { Engine.setQuality(i) }
                    },
                ) { RadioButton(selected = quality == i, onClick = null, enabled = allowed) }
            }
            SwitchRow("ReplayGain", remember { Engine.text("setReplayGainLine") }, replayGain) {
                replayGain = it
                io { Engine.setReplayGain(it) }
            }
            SwitchRow(stringResource(R.string.setting_gapless_title), stringResource(R.string.setting_gapless_sub), gapless) {
                gapless = it
                io { Engine.setGapless(it) }
            }
            // Other lyrics source (LRCLIB): its title and line are the engine's.
            SwitchRow(remember { Engine.text("lyricsOther") }, remember { Engine.text("lyricsOtherLine") }, lyricsOther) {
                lyricsOther = it
                io { Engine.setLyricsOther(it) }
            }
            // The engine's crossfade steps, as every app offers them.
            Setting(stringResource(R.string.settings_crossfade), null)
            Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = Space.l), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                Engine.choices("crossfade").map { it.toInt() }.forEach { ms ->
                    AppChip(selected = crossfadeMs == ms, onClick = { crossfadeMs = ms; io { Engine.setCrossfadeMs(ms) } }, label = {
                        Text(if (ms == 0) stringResource(R.string.common_off) else stringResource(R.string.crossfade_seconds, ms / 1000), maxLines = 1, softWrap = false)
                    })
                }
            }
            Setting(stringResource(R.string.setting_after_search_title), stringResource(R.string.setting_after_search_sub))
            listOf("results" to R.string.after_search_results, "none" to R.string.after_search_nothing, "radio" to R.string.after_search_radio).forEach { (mode, label) ->
                Setting(stringResource(label), onClick = {
                    afterSearch = mode
                    io { Engine.setAfterSearch(mode) }
                }) { RadioButton(selected = afterSearch == mode, onClick = null) }
            }
            var autoplay by remember { mutableStateOf(Engine.autoplay()) }
            SwitchRow(stringResource(R.string.setting_autoplay_title), stringResource(R.string.setting_autoplay_sub), autoplay) {
                autoplay = it
                io { Engine.setAutoplay(it) }
            }
            Setting(stringResource(R.string.equalizer_title), stringResource(R.string.settings_eq_sub), onClick = onEqualizer) {
                Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null)
            }
            SwitchRow(
                stringResource(R.string.settings_single_device),
                remember { Engine.text("setSingleLine") },
                singleDevice,
            ) {
                singleDevice = it
                io { Engine.setSingleDevice(it) }
            }
            // The account's setting: chosen here among the levels Deezer allows it.
            explicit?.let { e ->
                Setting(stringResource(R.string.settings_explicit), if (e.canEdit) null else explicitLabel(e.level))
                if (e.canEdit) e.available.forEach { level ->
                    Setting(explicitLabel(level), onClick = {
                        val before = e
                        explicit = e.copy(level = level)
                        scope.launch { if (!Engine.setExplicitLevel(level)) explicit = before }
                    }) { RadioButton(selected = e.level == level, onClick = null) }
                }
            }
            // Deezer's "Manage AI content": AI-generated music hidden from search results.
            aiFilter?.let { on ->
                SwitchRow(stringResource(R.string.ai_filter), stringResource(R.string.ai_filter_text), on) { want ->
                    aiFilter = want
                    // Sent in order: a newer toggle drops one still waiting, never overtakes one under way.
                    aiJob?.cancel()
                    aiJob = scope.launch { aiLock.withLock { if (!Engine.setAIFilter(want)) aiFilter = !want } }
                }
            }
            if (account?.premium == false) {
                SwitchRow(stringResource(R.string.setting_disable_ads_title), remember { Engine.text("setReportOffLine") }, adsDisabled) {
                    adsDisabled = it
                    scope.launch { Engine.setAdsDisabled(it) }
                }
            }

            Group(R.string.settings_group_listening)
            val private by Engine.privateSession.collectAsStateWithLifecycle()
            SwitchRow(stringResource(R.string.private_title), remember { Engine.text("setPrivateLine") }, private) { Engine.setPrivate(it) }
            // The alarm rings on phones and tablets only (the TV has no alarm clock).
            if (BuildConfig.FLAVOR != "tv") AlarmSetting()
            var smart by remember { mutableIntStateOf(Engine.smartDownloads()) }
            var wifiOnly by remember { mutableStateOf(Engine.smartWifiOnly()) }
            fun setSmart(count: Int, wifi: Boolean) {
                smart = count
                wifiOnly = wifi
                scope.launch {
                    Engine.setSmartDownloads(count, wifi)
                    NetworkWatch.follow(context)
                }
            }
            // While the pin fetches, its line reads n of N (the offline progress the engine keeps):
            // read each second while Smart downloads is on and the screen is started, not otherwise.
            val progress = remember(smart) {
                if (smart <= 0) flowOf<Pair<Int, Int>?>(null) else flow<Pair<Int, Int>?> {
                    while (true) {
                        emit(Engine.smartProgress())
                        delay(1000)
                    }
                }
            }
            val fetching by progress.collectAsStateWithLifecycle(null)
            Setting(stringResource(R.string.smart_title), fetching?.let { (done, total) -> stringResource(R.string.smart_progress, done, total) } ?: remember { Engine.text("setSmartLine") })
            // One line of chips that scrolls sideways when the language or the text size makes it
            // wider than the screen; a label never wraps.
            Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = Space.l), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                Engine.choices("smart").map { it.toInt() }.forEach { n ->
                    AppChip(selected = smart == n, onClick = { setSmart(n, wifiOnly) }, label = {
                        Text(if (n == 0) stringResource(R.string.common_off) else pluralStringResource(R.plurals.n_tracks, n, n), maxLines = 1, softWrap = false)
                    })
                }
            }
            if (smart > 0) SwitchRow(stringResource(R.string.smart_wifi_only), stringResource(R.string.smart_wifi_only_sub), wifiOnly) { setSmart(smart, it) }
            ScrobbleSettings(prefs)

            Group(R.string.settings_group_storage)
            SwitchRow(stringResource(R.string.offline_mode), remember { Engine.text("setOfflineLine") }, offlineMode, onChange = onOfflineMode)
            Setting(
                stringResource(R.string.settings_stream_cache),
                if (mediaCacheMb <= 0) stringResource(R.string.common_off) else stringResource(R.string.stream_cache_mb, mediaCacheMb),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    AppIconButton(enabled = mediaCacheMb > 0, onClick = { setCache(mediaCacheMb - MEDIA_CACHE_STEP, scope) { mediaCacheMb = it } }) {
                        Icon(Icons.Filled.Remove, contentDescription = stringResource(R.string.cd_decrease))
                    }
                    AppIconButton(enabled = mediaCacheMb < MEDIA_CACHE_MAX, onClick = { setCache(mediaCacheMb + MEDIA_CACHE_STEP, scope) { mediaCacheMb = it } }) {
                        Icon(Icons.Filled.Add, contentDescription = stringResource(R.string.cd_increase))
                    }
                }
            }
            Setting(stringResource(R.string.cache_age_title), null)
            Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = Space.l), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                listOf(0, 7, 30, 90).forEach { d ->
                    AppChip(selected = cacheAge == d, onClick = { val before = cacheAge; cacheAge = d; scope.launch { if (!Engine.setMediaCacheMaxAgeDays(d)) cacheAge = before } }, label = {
                        Text(if (d == 0) stringResource(R.string.cache_age_any) else pluralStringResource(R.plurals.n_days, d, d), maxLines = 1, softWrap = false)
                    })
                }
            }
            cache?.let { c ->
                val used = Formatter.formatShortFileSize(context, c.bytes)
                val line = if (c.pinnedBytes > 0) {
                    stringResource(R.string.cache_used_offline, used, Formatter.formatShortFileSize(context, c.pinnedBytes))
                } else {
                    stringResource(R.string.cache_used, used)
                }
                Setting(stringResource(R.string.settings_clear_cache), line, onClick = { scope.launch { Engine.clearCache(); cacheRead++ } })
            }
            // The phone's own app folder, or a memory card's (Android lets an app write there only).
            var folder by remember { mutableStateOf<String?>(null) }
            val shownDir = folder ?: downloadDir
            Setting(stringResource(R.string.download_folder_title), shownDir.ifBlank { stringResource(R.string.download_folder_default) })
            val places = remember { context.getExternalFilesDirs(android.os.Environment.DIRECTORY_MUSIC).filterNotNull() }
            if (places.size > 1) places.forEachIndexed { i, dir ->
                // The phone's choice is the engine's folder, or the app's own where Android refused that.
                val refused = remember { context.getSharedPreferences("downloads", android.content.Context.MODE_PRIVATE).getBoolean("defaultRefused", false) }
                val path = if (i == 0 && !refused) "" else dir.absolutePath
                Setting(stringResource(if (i == 0) R.string.download_folder_phone else R.string.download_folder_card), if (i == 0) null else path, onClick = {
                    scope.launch { if (Engine.setDownloadDir(path)) folder = Engine.downloadDir() }
                }) { RadioButton(selected = if (i == 0) places.drop(1).none { shownDir.startsWith(it.absolutePath) } else shownDir.startsWith(path), onClick = null) }
            }

            Group(R.string.settings_group_app)
            // The TV app has neither: its theme is fixed, and it shows no launch mark.
            val tv = BuildConfig.FLAVOR == "tv"
            if (materialYouSupported && !tv) {
                val materialYou = LocalMaterialYou.current
                SwitchRow(stringResource(R.string.settings_material_you), stringResource(R.string.settings_material_you_hint), materialYou.enabled) { materialYou.set(it) }
            }
            if (!tv) {
                val look = LocalMaterialYou.current
                Setting(stringResource(R.string.settings_theme), null)
                Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = Space.l), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                    run {
                        listOf(R.string.theme_system, R.string.theme_light, R.string.theme_dark).forEachIndexed { i, label ->
                            AppChip(selected = look.theme == i, onClick = { look.setTheme(i) }, label = { Text(stringResource(label)) })
                        }
                    }
                }
            }
            // The app's language, set as the system's per-app language (Android 13 and later; before,
            // the app follows the system's): the screens and the engine's texts change with it.
            if (android.os.Build.VERSION.SDK_INT >= 33) {
                val locales = remember { context.getSystemService(android.app.LocaleManager::class.java) }
                var chosen by remember { mutableStateOf(locales.applicationLocales.toLanguageTags()) }
                Setting(stringResource(R.string.settings_language), null)
                Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = Space.l), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                    (listOf("") + APP_LANGUAGES).forEach { tag ->
                        val name = if (tag.isEmpty()) stringResource(R.string.theme_system)
                            else java.util.Locale.forLanguageTag(tag).let { l -> l.getDisplayName(l).replaceFirstChar { it.titlecase(l) } }
                        AppChip(selected = chosen == tag, onClick = {
                            chosen = tag
                            locales.applicationLocales = android.os.LocaleList.forLanguageTags(tag)
                        }, label = { Text(name, maxLines = 1, softWrap = false) })
                    }
                }
            }
            var launchMark by remember { mutableStateOf(prefs.launchMark) }
            if (!tv) SwitchRow(stringResource(R.string.settings_launch_mark), stringResource(R.string.settings_launch_mark_hint), launchMark) {
                launchMark = it
                prefs.launchMark = it
            }
            SwitchRow(stringResource(R.string.connect_reachable_title), stringResource(R.string.connect_reachable_sub), connectHostEnabled) {
                connectHostEnabled = it
                prefs.connectHostEnabled = it
                scope.launch { Engine.setConnectHostEnabled(it); readConnectHost(it) }
            }
            connectHostInfo?.takeIf { it.enabled && it.addr.isNotBlank() }?.let { info ->
                Setting(stringResource(R.string.settings_connect), stringResource(R.string.reachable_at, info.addr) + (info.name.takeIf { it.isNotBlank() }?.let { " · $it" } ?: ""))
            }
            var remoteFailed by remember { mutableStateOf(false) }
            SwitchRow(stringResource(R.string.settings_phone_remote), stringResource(R.string.phone_remote_sub), webRemoteEnabled) {
                webRemoteEnabled = it
                prefs.phoneRemoteEnabled = it
                scope.launch {
                    Engine.setWebRemoteEnabled(it)
                    readRemote(it)
                    // A server that did not start leaves the switch off, and says so.
                    remoteFailed = it && remoteInfo?.enabled != true
                    if (remoteFailed) {
                        webRemoteEnabled = false
                        prefs.phoneRemoteEnabled = false
                    }
                }
            }
            if (remoteFailed) Setting(stringResource(R.string.phone_remote_failed), null)
            if (webRemoteEnabled) RemotePairing(remoteInfo, remoteQR)
            var requirePairing by remember { mutableStateOf(false) }
            LaunchedEffect(Unit) { requirePairing = Engine.requirePairing() }
            SwitchRow(remember { Engine.text("setPairing") }, remember { Engine.text("setPairingLine") }, requirePairing) { on ->
                scope.launch { requirePairing = Engine.setRequirePairing(on) }
            }
            var pairingHost by remember { mutableStateOf(false) }
            Setting(remember { Engine.text("pairDevice") }, null, onClick = { pairingHost = true })
            if (pairingHost) PairingHostDialog { pairingHost = false }
            control?.let { c ->
                SwitchRow(stringResource(R.string.control_api_title), if (c.enabled && c.addr.isNotBlank()) stringResource(R.string.reachable_at, c.addr) else stringResource(R.string.control_api_sub), c.enabled) { on ->
                    val next = c.copy(enabled = on)
                    control = next
                    scope.launch { Engine.setControlConfig(next); control = Engine.controlConfig() }
                }
            }
            if (BuildConfig.ENABLE_UPSTREAM_UPDATES) {
                Setting(
                    stringResource(R.string.update_check_title),
                    stringResource(if (checkingUpdate) R.string.update_checking else R.string.update_check_sub),
                    enabled = !checkingUpdate,
                    onClick = {
                        checkingUpdate = true
                        scope.launch {
                            val info = Engine.checkUpdate()
                            checkingUpdate = false
                            updateResult = when {
                                info == null -> UpdateCheckResult.Failed
                                info.hasUpdate -> UpdateCheckResult.Available(info)
                                else -> UpdateCheckResult.UpToDate(info.current)
                            }
                        }
                    },
                ) { if (checkingUpdate) CircularProgressIndicator(Modifier.size(Space.l + Space.xs), strokeWidth = 2.dp) }
            }

            Group(R.string.settings_account)
            if (account != null) {
                val plan = stringResource(R.string.plan_label, account.offer.ifBlank { "—" }) +
                    (if (account.canHifi) " · HiFi" else if (account.canHq) " · HQ" else "")
                Setting(account.name, if (account.premium) plan else plan + "\n" + stringResource(R.string.account_free_hint))
            }
            // A Family plan's members, when there are any: who listens here.
            val profiles by produceState(emptyList<Engine.FamilyProfile>(), account?.userId) { value = Engine.profiles() }
            var picking by remember { mutableStateOf(false) }
            if (account != null && profiles.size > 1) {
                Setting(stringResource(R.string.profile_who), profiles.firstOrNull { it.current }?.name ?: account.name, onClick = { picking = true })
            }
            if (picking) ProfilePicker(profiles, onSwitchProfile, onDismiss = { picking = false })
            var switching by remember { mutableStateOf(false) }
            if (account != null) Setting(stringResource(R.string.switch_account), stringResource(R.string.switch_account_line), onClick = { switching = true })
            if (switching) SwitchAccountDialog(onSwitch = onSwitchAccount, onDismiss = { switching = false })
            FramedButton(onClick = onLogout, modifier = Modifier.fillMaxWidth().padding(horizontal = Space.l)) {
                Text(stringResource(R.string.action_sign_out))
            }

            Group(R.string.settings_about)
            Setting(stringResource(R.string.app_full_name) + " " + BuildConfig.VERSION_NAME, stringResource(R.string.about_credits) + "\n" + stringResource(R.string.faad2_notice))
            Setting(SOURCE_URL.removePrefix("https://"), onClick = {
                try { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(SOURCE_URL))) } catch (_: ActivityNotFoundException) { /* no browser (a TV) */ }
            })
        }
    }

    if (BuildConfig.ENABLE_UPSTREAM_UPDATES) UpdateDialog(updateResult, onDismiss = { updateResult = null }) { url ->
        try { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) } catch (e: ActivityNotFoundException) { /* no browser on this device */ }
    }
}

/**
 * Scrobbling: ListenBrainz's row as the engine reports it, taking the user token; connected, it
 * names the account, with Disconnect; the service's refusal shows under it. The session goes to
 * the secure store as the ARL does. Then Last.fm's line: Deezer's own connection scrobbles what
 * plays here, set up on the account page (its address shown where no browser is, a TV).
 */
@Composable
private fun ScrobbleSettings(prefs: Prefs) {
    val context = LocalContext.current
    val focusManager = LocalFocusManager.current
    val scope = rememberCoroutineScope()
    var read by remember { mutableIntStateOf(0) }
    val s by produceState(Scrobbling(), read) { value = Engine.scrobble() }
    var text by remember(s.name) { mutableStateOf("") }
    var noBrowser by remember { mutableStateOf("") }
    val connected = s.name.isNotEmpty()
    fun act() = scope.launch {
        val error = if (connected) Engine.scrobbleDisconnect() else Engine.scrobbleConnect(text)
        prefs.scrobbleSession = Engine.scrobbleSession()
        // "token": the engine's code for a user token the service refused.
        val shown = if (error == "token") context.getString(R.string.scrobble_bad_token) else error
        if (shown.isNotEmpty()) android.widget.Toast.makeText(context, shown, android.widget.Toast.LENGTH_LONG).show()
        read++
    }
    Group(R.string.scrobble_title)
    val line = listOfNotNull(
        if (connected) stringResource(R.string.scrobble_connected_as, s.name) else null,
        s.error.ifEmpty { null },
    ).joinToString("\n").ifEmpty { null }
    Setting("ListenBrainz", line) {
        TextButton(onClick = { act() }, enabled = connected || text.isNotBlank()) {
            Text(stringResource(if (connected) R.string.scrobble_disconnect else R.string.scrobble_connect))
        }
    }
    if (!connected) OutlinedTextField(
        value = text,
        onValueChange = { text = it },
        singleLine = true,
        label = { Text(stringResource(R.string.scrobble_token_field)) },
        // A token: hidden, and nothing learned by the keyboard.
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, autoCorrectEnabled = false),
        visualTransformation = PasswordVisualTransformation(),
        // A text field keeps Up and Down: on a TV remote they leave it, as on the TV's own pages.
        modifier = Modifier.fillMaxWidth().padding(horizontal = Space.l).onPreviewKeyEvent { e ->
            if (e.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
            when (e.key) {
                Key.DirectionDown -> focusManager.moveFocus(FocusDirection.Down)
                Key.DirectionUp -> focusManager.moveFocus(FocusDirection.Up)
                else -> false
            }
        },
    )
    val lastfmLine = remember { Engine.text("setLastfmLine") } +
        if (noBrowser.isNotEmpty()) "\n" + noBrowser else ""
    // The action under the line, not beside it: a long label would squeeze the text.
    Setting("Last.fm", lastfmLine)
    TextButton(onClick = {
        try {
            context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(s.lastfm)))
        } catch (_: ActivityNotFoundException) {
            noBrowser = s.lastfm
        }
    }, enabled = s.lastfm.isNotEmpty(), modifier = Modifier.padding(start = Space.s)) { Text(stringResource(R.string.scrobble_open_deezer)) }
}
// The engine applies it at once and keeps it.
private fun setCache(mb: Int, scope: kotlinx.coroutines.CoroutineScope, set: (Int) -> Unit) {
    val v = mb.coerceIn(0, MEDIA_CACHE_MAX)
    set(v)
    scope.launch { Engine.setMediaCacheMB(v) }
}

@Composable
private fun explicitLabel(level: String) = stringResource(
    when (level) {
        "explicit_hide" -> R.string.explicit_hide
        "explicit_no_recommendation" -> R.string.explicit_no_recommendation
        else -> R.string.explicit_display
    },
)

@Composable
private fun Group(label: Int) {
    SectionHeader(stringResource(label))
}

/** The Family plan's members, each with its picture; the one listening now is ticked. */
@Composable
internal fun ProfilePicker(profiles: List<Engine.FamilyProfile>, onSwitch: suspend (String) -> Boolean, onDismiss: () -> Unit) {
    var busy by remember { mutableStateOf(false) }
    var failed by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text(stringResource(R.string.profile_who)) },
        text = {
            Column {
                profiles.forEach { p ->
                    Row(
                        Modifier.fillMaxWidth().clip(MaterialTheme.shapes.medium)
                            .clickable(enabled = !busy && !p.current) {
                                busy = true
                                failed = false
                                scope.launch {
                                    val ok = onSwitch(p.userId)
                                    busy = false
                                    if (ok) onDismiss() else failed = true
                                }
                            }
                            .padding(vertical = Space.s, horizontal = Space.xs),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        if (p.picture.isNotBlank()) {
                            dev.scharkenberg.purpledisc.ui.components.Artwork(p.picture, Modifier.size(48.dp), CircleShape, shown = 48.dp)
                        } else {
                            Box(Modifier.size(48.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primaryContainer), contentAlignment = Alignment.Center) {
                                Text(p.name.take(1).uppercase(), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onPrimaryContainer)
                            }
                        }
                        Text(p.name, Modifier.weight(1f).padding(start = Space.m), style = MaterialTheme.typography.titleMedium)
                        if (p.current) Icon(Icons.Filled.Check, contentDescription = stringResource(R.string.profile_current))
                    }
                }
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth().padding(top = Space.s))
                if (failed) Text(stringResource(R.string.profile_failed), color = MaterialTheme.colorScheme.error)
            }
        },
        confirmButton = { TextButton(enabled = !busy, onClick = onDismiss) { Text(stringResource(android.R.string.cancel)) } },
    )
}

/** Another account's ARL, masked; a refused one keeps the account signed in now and says so. */
@Composable
private fun SwitchAccountDialog(onSwitch: suspend (String) -> Boolean, onDismiss: () -> Unit) {
    var arl by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var refused by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    AlertDialog(
        onDismissRequest = { if (!busy) onDismiss() },
        title = { Text(stringResource(R.string.switch_account)) },
        text = {
            Column {
                OutlinedTextField(
                    value = arl,
                    onValueChange = { arl = it; refused = false },
                    label = { Text("ARL") },
                    singleLine = true,
                    enabled = !busy,
                    visualTransformation = PasswordVisualTransformation(),
                )
                if (refused) Text(stringResource(R.string.switch_account_refused), color = MaterialTheme.colorScheme.error)
            }
        },
        confirmButton = {
            TextButton(enabled = arl.isNotBlank() && !busy, onClick = {
                busy = true
                scope.launch {
                    val ok = onSwitch(arl)
                    busy = false
                    if (ok) onDismiss() else refused = true
                }
            }) { Text(stringResource(R.string.switch_account_action)) }
        },
        dismissButton = { TextButton(enabled = !busy, onClick = onDismiss) { Text(stringResource(android.R.string.cancel)) } },
    )
}

// The languages the app ships (res/xml/locales_config.xml).
private val APP_LANGUAGES = listOf("en", "ar", "de", "es", "fr", "he", "hi", "ru", "sq", "zh-CN")

@Composable
internal fun Setting(
    title: String,
    supporting: String? = null,
    enabled: Boolean = true,
    onClick: (() -> Unit)? = null,
    trailing: @Composable (() -> Unit)? = null,
) {
    val sub: (@Composable () -> Unit)? = supporting?.let { { Text(it) } }
    if (onClick != null) {
        ListItem(onClick = onClick, enabled = enabled, supportingContent = sub, trailingContent = trailing) { Text(title) }
    } else {
        ListItem(supportingContent = sub, trailingContent = trailing) { Text(title) }
    }
}

@Composable
internal fun SwitchRow(title: String, supporting: String, checked: Boolean, onChange: (Boolean) -> Unit) {
    // The row takes the tap and says the state: the switch only shows it (one stop for the D-pad,
    // one reading for TalkBack).
    Setting(title, supporting, onClick = { onChange(!checked) }) {
        Switch(checked = checked, onCheckedChange = null, modifier = Modifier.focusProperties { canFocus = false })
    }
}

// The pairing code, its QR and the link for the phone remote.
@Composable
private fun RemotePairing(info: WebRemoteInfo?, qr: ByteArray?) {
    Column(Modifier.fillMaxWidth().padding(Space.l), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(Space.m)) {
        if (info == null) {
            CircularProgressIndicator()
            return@Column
        }
        Text(stringResource(R.string.phone_remote_scan), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
        val image = remember(qr) { qr?.let { BitmapFactory.decodeByteArray(it, 0, it.size)?.asImageBitmap() } }
        if (image != null) Image(bitmap = image, contentDescription = stringResource(R.string.cd_qr_code), modifier = Modifier.size(Size.hero))
        Text(info.code, style = MaterialTheme.typography.displaySmall, textAlign = TextAlign.Center)
        Text(info.url, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, textAlign = TextAlign.Center)
    }
}

private sealed interface UpdateCheckResult {
    data class UpToDate(val current: String) : UpdateCheckResult
    data class Available(val info: UpdateInfo) : UpdateCheckResult
    data object Failed : UpdateCheckResult
}

@Composable
private fun UpdateDialog(result: UpdateCheckResult?, onDismiss: () -> Unit, onOpen: (String) -> Unit) {
    when (result) {
        is UpdateCheckResult.UpToDate -> AlertDialog(
            onDismissRequest = onDismiss,
            confirmButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_ok)) } },
            title = { Text(stringResource(R.string.update_uptodate_title)) },
            text = {
                Text(if (result.current.isBlank()) stringResource(R.string.update_latest_generic) else stringResource(R.string.update_latest_named, result.current))
            },
        )
        is UpdateCheckResult.Available -> AlertDialog(
            onDismissRequest = onDismiss,
            confirmButton = {
                TextButton(onClick = { onDismiss(); onOpen(result.info.url) }) { Text(stringResource(R.string.action_download)) }
            },
            dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_close)) } },
            title = { Text(stringResource(R.string.update_available_title, result.info.latest)) },
            text = { Text(result.info.notes.ifBlank { stringResource(R.string.update_available_generic) }, modifier = Modifier.verticalScroll(rememberScrollState())) },
        )
        UpdateCheckResult.Failed -> AlertDialog(
            onDismissRequest = onDismiss,
            confirmButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_ok)) } },
            title = { Text(stringResource(R.string.update_failed_title)) },
            text = { Text(stringResource(R.string.update_failed_body)) },
        )
        null -> Unit
    }
}

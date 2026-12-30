package dev.scharkenberg.purpledisc.ui.screens

import android.text.format.DateFormat
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TimePicker
import androidx.compose.material3.rememberTimePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.player.Alarm
import dev.scharkenberg.purpledisc.ui.components.AppChip
import dev.scharkenberg.purpledisc.ui.theme.Space
import java.text.DateFormatSymbols
import java.util.Calendar

/** Settings' alarm row: off, or its time and weekdays; it opens the alarm's dialog. */
@Composable
fun AlarmSetting() {
    val context = LocalContext.current
    var alarm by remember { mutableStateOf(Alarm.read(context)) }
    var editing by remember { mutableStateOf(false) }
    Setting(stringResource(R.string.alarm_title), if (alarm.on) alarmLine(alarm) else stringResource(R.string.alarm_sub), onClick = { editing = true })
    if (editing) AlarmDialog(alarm, onDismiss = { editing = false }) {
        Alarm.save(context, it)
        alarm = it
        editing = false
    }
}

@Composable
private fun alarmLine(a: Alarm.Setting): String {
    val context = LocalContext.current
    val time = DateFormat.getTimeFormat(context).format(Calendar.getInstance().apply { set(Calendar.HOUR_OF_DAY, a.hour); set(Calendar.MINUTE, a.minute) }.time)
    val days = if (a.days.size == 7) stringResource(R.string.alarm_every_day) else weekdays().filter { it.first in a.days }.joinToString(", ") { it.second }
    val source = a.playlistName.ifEmpty { "Flow" }
    return "$time · $days · $source"
}

// The weekdays in the locale's order, from its first day, with their short names.
private fun weekdays(): List<Pair<Int, String>> {
    val names = DateFormatSymbols.getInstance().shortWeekdays
    val first = Calendar.getInstance().firstDayOfWeek
    return (0 until 7).map { i -> ((first - 1 + i) % 7 + 1).let { d -> d to names[d] } }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun AlarmDialog(start: Alarm.Setting, onDismiss: () -> Unit, onSave: (Alarm.Setting) -> Unit) {
    val context = LocalContext.current
    val time = rememberTimePickerState(start.hour, start.minute, DateFormat.is24HourFormat(context))
    var days by remember { mutableStateOf(start.days) }
    var source by remember { mutableStateOf(start.playlistId to start.playlistName) }
    val playlists by produceState(emptyList<Pair<String, String>>()) { value = Engine.playlistsOrNull().orEmpty().map { it.id to it.name } }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.alarm_title)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(Space.m)) {
                TimePicker(time)
                Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(Space.xs)) {
                    weekdays().forEach { (d, name) ->
                        AppChip(selected = d in days, onClick = { days = if (d in days) days - d else days + d }, label = { Text(name) })
                    }
                }
                Text(stringResource(R.string.alarm_wake_to), style = MaterialTheme.typography.titleSmall)
                Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(Space.s)) {
                    AppChip(selected = source.first.isEmpty(), onClick = { source = "" to "" }, label = { Text("Flow") })
                    playlists.forEach { p -> AppChip(selected = source.first == p.first, onClick = { source = p }, label = { Text(p.second, maxLines = 1) }) }
                }
            }
        },
        confirmButton = {
            TextButton(enabled = days.isNotEmpty(), onClick = {
                onSave(Alarm.Setting(true, time.hour, time.minute, days, source.first, source.second))
            }) { Text(stringResource(R.string.alarm_set)) }
        },
        dismissButton = {
            if (start.on) TextButton(onClick = { onSave(start.copy(on = false)) }) { Text(stringResource(R.string.alarm_turn_off)) }
            else TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) }
        },
    )
}

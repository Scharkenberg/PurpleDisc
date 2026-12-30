package dev.scharkenberg.purpledisc.ui.screens

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.CleanupReport
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.engine.ImportReport
import dev.scharkenberg.purpledisc.engine.Playlist
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Import playlist: a CSV export from another service or a spreadsheet becomes a playlist of
 * what Deezer has of it, named after the file. The returned function opens the file picker;
 * the import shows its progress, then what matched and what did not.
 */
@Composable
fun rememberPlaylistImport(scope: CoroutineScope, onImported: () -> Unit): () -> Unit {
    val context = LocalContext.current
    var importing by remember { mutableStateOf(false) }
    var result by remember { mutableStateOf<ImportReport?>(null) }
    var failed by remember { mutableStateOf(false) }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        importing = true
        scope.launch {
            val (text, name) = withContext(Dispatchers.IO) { readText(context, uri) }
            val report = Engine.importPlaylistCsv(text, name)
            importing = false
            if (report == null) failed = true else { result = report; onImported() }
        }
    }
    if (importing) {
        AlertDialog(
            onDismissRequest = {},
            confirmButton = {},
            text = {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Space.l)) {
                    CircularProgressIndicator()
                    Text(stringResource(R.string.playlist_importing))
                }
            },
        )
    }
    result?.let { r ->
        AlertDialog(
            onDismissRequest = { result = null },
            title = { Text(pluralStringResource(R.plurals.playlist_imported, r.matched, r.matched)) },
            text = if (r.unmatched.isEmpty()) null else {
                {
                    Column(Modifier.heightIn(max = 320.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(Space.xs)) {
                        Text(stringResource(R.string.playlist_import_missing), style = MaterialTheme.typography.titleSmall)
                        r.unmatched.forEach { Text(it, style = MaterialTheme.typography.bodyMedium) }
                    }
                }
            },
            confirmButton = { TextButton(onClick = { result = null }) { Text(stringResource(R.string.action_ok)) } },
        )
    }
    if (failed) {
        AlertDialog(
            onDismissRequest = { failed = false },
            text = { Text(stringResource(R.string.playlist_import_failed)) },
            confirmButton = { TextButton(onClick = { failed = false }) { Text(stringResource(R.string.action_ok)) } },
        )
    }
    return { pick.launch(arrayOf("text/csv", "text/comma-separated-values", "text/plain", "application/csv")) }
}

// The file's text and its name without the extension.
private fun readText(context: Context, uri: Uri): Pair<String, String> {
    val text = context.contentResolver.openInputStream(uri)?.use { it.readBytes().decodeToString() }.orEmpty()
    val name = context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
        if (c.moveToFirst()) c.getString(0) else null
    }.orEmpty().substringBeforeLast('.')
    return text to name.ifBlank { context.getString(R.string.playlist_import) }
}

/**
 * Clean up: the playlist's later copies of a listed track and its tracks Deezer no longer
 * streams, each group ticked, removed in one go.
 */
@Composable
fun PlaylistCleanupDialog(p: Playlist, scope: CoroutineScope, onDismiss: () -> Unit, onDone: (removed: Int) -> Unit) {
    val found by produceState<CleanupReport?>(null, p.id) { value = Engine.playlistCleanup(p.id) ?: CleanupReport(emptyList(), emptyList()) }
    var dups by remember { mutableStateOf(true) }
    var gone by remember { mutableStateOf(true) }
    val r = found
    val chosen = if (r == null) emptyList() else (if (dups) r.duplicates else emptyList()) + (if (gone) r.unavailable else emptyList())
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.playlist_cleanup)) },
        text = {
            when {
                r == null -> CircularProgressIndicator()
                r.duplicates.isEmpty() && r.unavailable.isEmpty() -> Text(stringResource(R.string.playlist_cleanup_nothing))
                else -> Column {
                    if (r.duplicates.isNotEmpty()) CheckRow(pluralStringResource(R.plurals.playlist_cleanup_duplicates, r.duplicates.size, r.duplicates.size), dups) { dups = it }
                    if (r.unavailable.isNotEmpty()) CheckRow(pluralStringResource(R.plurals.playlist_cleanup_unavailable, r.unavailable.size, r.unavailable.size), gone) { gone = it }
                }
            }
        },
        confirmButton = {
            if (chosen.isNotEmpty()) {
                TextButton(onClick = {
                    onDismiss()
                    scope.launch { if (Engine.removeFromPlaylistAll(p.id, chosen.map { it.id })) onDone(chosen.size) else onDone(0) }
                }) { Text(stringResource(R.string.action_remove)) }
            } else {
                TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_ok)) }
            }
        },
        dismissButton = if (chosen.isNotEmpty()) { { TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) } } } else null,
    )
}

@Composable
private fun CheckRow(label: String, checked: Boolean, onChange: (Boolean) -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Checkbox(checked, onChange)
        Text(label)
    }
}

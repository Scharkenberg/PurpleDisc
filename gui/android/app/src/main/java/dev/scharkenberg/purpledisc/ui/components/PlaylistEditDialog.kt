package dev.scharkenberg.purpledisc.ui.components

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.data.Library
import dev.scharkenberg.purpledisc.engine.Engine
import dev.scharkenberg.purpledisc.ui.screens.SwitchRow
import dev.scharkenberg.purpledisc.ui.theme.Space
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

/**
 * An own playlist's title, description, and whether it is private or collaborative (one
 * excludes the other, as on Deezer). [scope] outlives the dialog, which closes before the
 * change lands.
 */
@Composable
fun PlaylistEditDialog(id: String, scope: CoroutineScope, onDismiss: () -> Unit) {
    val context = LocalContext.current
    var loaded by remember { mutableStateOf(false) }
    var title by remember { mutableStateOf("") }
    var description by remember { mutableStateOf("") }
    var private by remember { mutableStateOf(false) }
    var collaborative by remember { mutableStateOf(false) }
    LaunchedEffect(id) {
        val d = Engine.playlistDetails(id)
        if (d == null) {
            Toast.makeText(context, context.getString(R.string.load_failed), Toast.LENGTH_SHORT).show()
            onDismiss()
            return@LaunchedEffect
        }
        title = d.title
        description = d.description
        private = d.isPrivate
        collaborative = d.isCollaborative
        loaded = true
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.playlist_edit)) },
        text = {
            if (!loaded) {
                CircularProgressIndicator()
            } else {
                Column(verticalArrangement = Arrangement.spacedBy(Space.s)) {
                    OutlinedTextField(title, { title = it }, label = { Text(stringResource(R.string.playlist_title_label)) }, singleLine = true)
                    OutlinedTextField(description, { description = it }, label = { Text(stringResource(R.string.playlist_description)) }, minLines = 2)
                    SwitchRow(stringResource(R.string.playlist_private), stringResource(R.string.playlist_private_sub), private) {
                        private = it
                        if (it) collaborative = false
                    }
                    SwitchRow(stringResource(R.string.playlist_collaborative), stringResource(R.string.playlist_collaborative_sub), collaborative) {
                        collaborative = it
                        if (it) private = false
                    }
                }
            }
        },
        confirmButton = {
            TextButton(enabled = loaded && title.isNotBlank(), onClick = {
                onDismiss()
                val t = title.trim()
                val d = description.trim()
                val p = private
                val c = collaborative
                scope.launch {
                    if (Engine.updatePlaylist(id, t, d, p, c)) {
                        Library.drop("playlists")
                        Library.drop("ownPlaylists")
                        Library.drop("playlist:$id")
                    } else {
                        Toast.makeText(context, context.getString(R.string.load_failed), Toast.LENGTH_SHORT).show()
                    }
                }
            }) { Text(stringResource(R.string.action_save)) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_cancel)) } },
    )
}

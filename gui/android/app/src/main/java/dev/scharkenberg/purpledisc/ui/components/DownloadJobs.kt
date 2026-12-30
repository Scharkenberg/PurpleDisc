package dev.scharkenberg.purpledisc.ui.components

import android.content.Context
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Download
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import dev.scharkenberg.purpledisc.R
import dev.scharkenberg.purpledisc.engine.DownloadJob
import dev.scharkenberg.purpledisc.ui.theme.Space

/** What a download job's row says under its title: its progress, or how it ended. */
fun downloadLine(context: Context, j: DownloadJob): String = when (j.state) {
    "queued" -> context.getString(R.string.download_waiting)
    "running" -> if (j.total > 1) context.getString(R.string.offline_progress, j.done, j.total) else context.getString(R.string.download_started, j.title)
    "canceled" -> context.getString(R.string.download_canceled, j.title)
    "failed" -> if (j.error.isBlank()) context.getString(R.string.download_failed_generic) else context.getString(R.string.download_failed, j.error)
    else -> when {
        j.kind == "track" -> context.getString(R.string.download_saved_generic, j.title)
        j.failed > 0 -> context.getString(R.string.download_batch_partial, j.saved, j.failed)
        else -> context.resources.getQuantityString(R.plurals.download_batch_saved, j.saved, j.saved)
    }
}

/** The download jobs under a header, each with its progress and, while it runs, Cancel. */
@Composable
fun DownloadJobs(jobs: List<DownloadJob>, onCancel: (Long) -> Unit) {
    if (jobs.isEmpty()) return
    val context = LocalContext.current
    Column {
        SectionHeader(stringResource(R.string.downloads_title))
        jobs.forEach { j ->
            ListItem(
                leadingContent = { Icon(Icons.Filled.Download, contentDescription = null) },
                supportingContent = {
                    Column {
                        Text(downloadLine(context, j))
                        if (j.state == "running" && j.total > 1) {
                            LinearProgressIndicator(
                                progress = { j.done.toFloat() / j.total },
                                modifier = Modifier.fillMaxWidth().padding(top = Space.xs),
                            )
                        }
                    }
                },
                trailingContent = if (j.active) {
                    {
                        AppIconButton(onClick = { onCancel(j.id) }) {
                            Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.action_cancel))
                        }
                    }
                } else null,
                headlineContent = { Text(j.title.ifBlank { stringResource(R.string.downloads_title) }) },
            )
        }
    }
}

package com.litemedia.tv.ui.library

import android.view.KeyEvent
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import coil.compose.AsyncImage
import com.litemedia.tv.R
import com.litemedia.tv.domain.MediaItem
import com.litemedia.tv.domain.formatBytes
import com.litemedia.tv.domain.formatDuration
import com.litemedia.tv.ui.theme.LiteColors
import com.litemedia.tv.ui.theme.YtMenuRow
import kotlinx.coroutines.delay

/**
 * True modal Android TV Dialog (traps D-pad focus so it never leaks behind the backdrop)
 * with an input-arming guard that swallows lingering repeated KeyDown & KeyUp events from
 * the Long-Press OK gesture that opened the menu!
 */
@Composable
fun MediaContextDialog(
    item: MediaItem,
    thumbUrl: String,
    onResume: () -> Unit,
    onPlayFromStart: () -> Unit,
    onToggleFavorite: () -> Unit,
    onToggleWatched: () -> Unit,
    onDelete: () -> Unit,
    onDismiss: () -> Unit,
) {
    val firstFocus = remember { FocusRequester() }
    val cancelDeleteFocus = remember { FocusRequester() }
    var confirmingDelete by remember { mutableStateOf(false) }

    // Gate OK/Enter until a FRESH KeyDown (repeatCount == 0) happens inside this dialog
    var sawFreshPressInsideDialog by remember { mutableStateOf(false) }

    LaunchedEffect(confirmingDelete) {
        delay(50)
        runCatching {
            if (confirmingDelete) cancelDeleteFocus.requestFocus() else firstFocus.requestFocus()
        }
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            dismissOnBackPress = true,
            dismissOnClickOutside = true,
            usePlatformDefaultWidth = false,
        ),
    ) {
        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier
                .fillMaxSize()
                .background(Color(0xB8000000))
                .padding(32.dp)
                .onPreviewKeyEvent { ev ->
                    val code = ev.nativeKeyEvent.keyCode
                    if (code == KeyEvent.KEYCODE_DPAD_CENTER || code == KeyEvent.KEYCODE_ENTER) {
                        when (ev.type) {
                            KeyEventType.KeyDown -> {
                                if (ev.nativeKeyEvent.repeatCount > 0) {
                                    // Still holding OK from the long-press trigger -> swallow!
                                    true
                                } else {
                                    sawFreshPressInsideDialog = true
                                    false
                                }
                            }
                            KeyEventType.KeyUp -> {
                                if (!sawFreshPressInsideDialog) {
                                    // Releasing OK from the long-press trigger -> swallow so item isn't clicked!
                                    true
                                } else {
                                    sawFreshPressInsideDialog = false
                                    false
                                }
                            }
                            else -> false
                        }
                    } else {
                        false
                    }
                },
        ) {
            Column(
                modifier = Modifier
                    .widthIn(max = 480.dp)
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(LiteColors.Surface)
                    .padding(22.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    AsyncImage(
                        model = thumbUrl,
                        contentDescription = item.name,
                        contentScale = ContentScale.Crop,
                        modifier = Modifier
                            .size(width = 136.dp, height = 76.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .background(Color.Black),
                    )
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(
                            text = item.name,
                            color = Color.White,
                            fontSize = 15.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                        val tech = buildList {
                            if (item.resolutionBadge.isNotEmpty()) add(item.resolutionBadge)
                            if (item.meta.videoCodec.isNotEmpty()) add(item.meta.videoCodec.uppercase())
                            if (item.meta.audioCodec.isNotEmpty()) add(item.meta.audioCodec.uppercase())
                            if (item.meta.durationSec > 0) add(formatDuration(item.meta.durationSec))
                            add(formatBytes(item.size))
                        }.joinToString(" · ")
                        Text(text = tech, color = LiteColors.TextSecondary, fontSize = 12.sp)
                        if (item.folder.isNotEmpty()) {
                            Text(
                                text = item.folder,
                                color = LiteColors.TextMuted,
                                fontSize = 11.5.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }

                HorizontalDivider(color = LiteColors.Divider)

                val hasResume = !item.watched && item.positionSec > 5.0
                if (confirmingDelete) {
                    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Text(
                            text = stringResource(R.string.delete_title),
                            color = Color.White,
                            fontSize = 16.sp,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Text(
                            text = stringResource(R.string.delete_desc),
                            color = LiteColors.TextSecondary,
                            fontSize = 13.sp,
                            lineHeight = 18.sp,
                        )
                        YtMenuRow(
                            text = stringResource(R.string.delete_cancel),
                            icon = Icons.Default.Close,
                            onClick = { confirmingDelete = false },
                            modifier = Modifier.focusRequester(cancelDeleteFocus),
                        )
                        YtMenuRow(
                            text = stringResource(R.string.delete_confirm),
                            icon = Icons.Default.DeleteForever,
                            iconTint = LiteColors.Red,
                            onClick = onDelete,
                        )
                    }
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        if (hasResume) {
                            YtMenuRow(
                                text = stringResource(R.string.ctx_resume, formatDuration(item.positionSec)),
                                icon = Icons.Default.PlayArrow,
                                onClick = onResume,
                                modifier = Modifier.focusRequester(firstFocus),
                            )
                        }
                        YtMenuRow(
                            text = stringResource(if (hasResume) R.string.ctx_play_restart else R.string.ctx_play),
                            icon = Icons.Default.Replay,
                            onClick = onPlayFromStart,
                            modifier = if (!hasResume) Modifier.focusRequester(firstFocus) else Modifier,
                        )
                        YtMenuRow(
                            text = stringResource(if (item.favorite) R.string.ctx_fav_remove else R.string.ctx_fav_add),
                            icon = if (item.favorite) Icons.Default.Star else Icons.Default.StarBorder,
                            iconTint = if (item.favorite) LiteColors.Gold else null,
                            onClick = onToggleFavorite,
                        )
                        YtMenuRow(
                            text = stringResource(if (item.watched) R.string.ctx_watched_unmark else R.string.ctx_watched_mark),
                            icon = Icons.Default.Check,
                            iconTint = if (item.watched) LiteColors.Green else null,
                            onClick = onToggleWatched,
                        )
                        YtMenuRow(
                            text = stringResource(R.string.ctx_delete),
                            icon = Icons.Default.Delete,
                            iconTint = LiteColors.Red,
                            onClick = { confirmingDelete = true },
                        )
                        YtMenuRow(
                            text = stringResource(R.string.ctx_close),
                            icon = Icons.Default.Close,
                            onClick = onDismiss,
                        )
                    }
                }
            }
        }
    }
}

@Composable
fun DeleteConfirmDialog(
    title: String,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    val cancelFocus = remember { FocusRequester() }
    LaunchedEffect(Unit) {
        delay(50)
        runCatching { cancelFocus.requestFocus() }
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(
            dismissOnBackPress = true,
            dismissOnClickOutside = true,
            usePlatformDefaultWidth = false,
        ),
    ) {
        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier
                .fillMaxSize()
                .background(Color(0xC8000000))
                .padding(32.dp),
        ) {
            Column(
                modifier = Modifier
                    .widthIn(max = 460.dp)
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(LiteColors.Surface)
                    .padding(22.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    text = stringResource(R.string.delete_title),
                    color = Color.White,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = title,
                    color = Color.White,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = stringResource(R.string.delete_desc),
                    color = LiteColors.TextSecondary,
                    fontSize = 13.sp,
                    lineHeight = 18.sp,
                )
                HorizontalDivider(color = LiteColors.Divider)
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    YtMenuRow(
                        text = stringResource(R.string.delete_cancel),
                        icon = Icons.Default.Close,
                        onClick = onDismiss,
                        modifier = Modifier.focusRequester(cancelFocus),
                    )
                    YtMenuRow(
                        text = stringResource(R.string.delete_confirm),
                        icon = Icons.Default.DeleteForever,
                        iconTint = LiteColors.Red,
                        onClick = onConfirm,
                    )
                }
            }
        }
    }
}

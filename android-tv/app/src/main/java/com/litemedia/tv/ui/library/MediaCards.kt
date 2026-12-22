package com.litemedia.tv.ui.library

import android.view.KeyEvent
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.onFocusChanged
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
import coil.compose.AsyncImage
import com.litemedia.tv.R
import com.litemedia.tv.domain.FolderItem
import com.litemedia.tv.domain.MediaItem
import com.litemedia.tv.domain.formatBytes
import com.litemedia.tv.domain.formatDuration
import com.litemedia.tv.ui.theme.LiteColors
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun FolderCard(
    folder: FolderItem,
    coverUrl: String?,
    onClick: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(if (focused) 1.04f else 1f, label = "folderScale")

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        modifier = Modifier
            .width(244.dp)
            .scale(scale)
            .clip(RoundedCornerShape(12.dp))
            .background(if (focused) LiteColors.SurfaceHover else LiteColors.Surface)
            .then(
                if (focused) Modifier.border(BorderStroke(2.dp, Color.White), RoundedCornerShape(12.dp))
                else Modifier,
            )
            .onFocusChanged { focused = it.isFocused || it.hasFocus }
            .clickable(onClick = onClick)
            .padding(10.dp),
    ) {
        Box(
            modifier = Modifier
                .size(width = 72.dp, height = 46.dp)
                .clip(RoundedCornerShape(7.dp))
                .background(Color(0xFF101010)),
            contentAlignment = Alignment.Center,
        ) {
            if (coverUrl != null) {
                AsyncImage(
                    model = coverUrl,
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier.fillMaxSize(),
                    alpha = 0.65f,
                )
            }
            Icon(
                imageVector = Icons.Default.Folder,
                contentDescription = null,
                tint = Color.White,
                modifier = Modifier.size(20.dp),
            )
        }
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = folder.name,
                color = if (focused) Color.White else LiteColors.Text,
                fontSize = 13.5.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(2.dp))
            Text(
                text = stringResource(R.string.library_video_count, folder.videoCount, formatBytes(folder.totalSize)),
                color = LiteColors.TextSecondary,
                fontSize = 11.5.sp,
                maxLines = 1,
            )
        }
    }
}

/**
 * YouTube TV frameless poster card with reliable physical-remote D-pad Long-Press detection
 * (450ms OK hold or MENU key opens context menu without accidentally triggering click).
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
fun MediaPosterCard(
    item: MediaItem,
    thumbUrl: String,
    showResume: Boolean,
    onClick: () -> Unit,
    onLongClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var focused by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(if (focused) 1.04f else 1f, label = "posterScale")
    val dur = item.meta.durationSec
    val pct = if (dur > 0 && item.positionSec > 0) (item.positionSec / dur).toFloat().coerceIn(0f, 1f) else 0f

    val scope = rememberCoroutineScope()
    var longPressJob by remember { mutableStateOf<Job?>(null) }
    var longPressFired by remember { mutableStateOf(false) }

    DisposableEffect(Unit) {
        onDispose { longPressJob?.cancel() }
    }

    Column(
        verticalArrangement = Arrangement.spacedBy(8.dp),
        modifier = modifier
            .onFocusChanged {
                focused = it.isFocused || it.hasFocus
                if (!focused) {
                    longPressJob?.cancel()
                    longPressJob = null
                    longPressFired = false
                }
            }
            .onPreviewKeyEvent { ev ->
                val code = ev.nativeKeyEvent.keyCode
                when {
                    ev.type == KeyEventType.KeyDown && (code == KeyEvent.KEYCODE_MENU || code == KeyEvent.KEYCODE_INFO) -> {
                        onLongClick()
                        true
                    }
                    code == KeyEvent.KEYCODE_DPAD_CENTER || code == KeyEvent.KEYCODE_ENTER -> {
                        if (ev.type == KeyEventType.KeyDown) {
                            if (ev.nativeKeyEvent.repeatCount == 0) {
                                longPressFired = false
                                longPressJob?.cancel()
                                longPressJob = scope.launch {
                                    delay(450)
                                    longPressFired = true
                                    onLongClick()
                                }
                            } else if (ev.nativeKeyEvent.isLongPress && !longPressFired) {
                                longPressJob?.cancel()
                                longPressFired = true
                                onLongClick()
                            }
                            true
                        } else if (ev.type == KeyEventType.KeyUp) {
                            longPressJob?.cancel()
                            longPressJob = null
                            if (!longPressFired) {
                                onClick()
                            }
                            longPressFired = false
                            true
                        } else {
                            false
                        }
                    }
                    else -> false
                }
            }
            .combinedClickable(
                onClick = onClick,
                onLongClick = onLongClick,
            ),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .aspectRatio(16f / 9f)
                .scale(scale)
                .clip(RoundedCornerShape(11.dp))
                .background(LiteColors.Surface)
                .then(
                    if (focused) Modifier.border(BorderStroke(2.5.dp, Color.White), RoundedCornerShape(11.dp))
                    else Modifier,
                ),
        ) {
            AsyncImage(
                model = thumbUrl,
                contentDescription = item.name,
                contentScale = ContentScale.Crop,
                modifier = Modifier.fillMaxSize(),
            )

            if (item.favorite || item.watched) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .padding(7.dp)
                        .clip(RoundedCornerShape(4.dp))
                        .background(Color(0xB8000000))
                        .padding(horizontal = 5.dp, vertical = 2.dp),
                ) {
                    if (item.favorite) Text("★", color = LiteColors.Gold, fontSize = 11.sp)
                    if (item.watched) Text("✓", color = LiteColors.Green, fontSize = 11.sp, fontWeight = FontWeight.Bold)
                }
            }

            if (dur > 0) {
                Text(
                    text = formatDuration(dur),
                    color = Color.White,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .padding(7.dp)
                        .clip(RoundedCornerShape(4.dp))
                        .background(Color(0xCC000000))
                        .padding(horizontal = 6.dp, vertical = 2.dp),
                )
            }

            if (pct > 0.01f && !item.watched) {
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomStart)
                        .fillMaxWidth()
                        .height(3.dp)
                        .background(Color.White.copy(alpha = 0.25f)),
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth(pct)
                            .fillMaxHeight()
                            .background(LiteColors.Red),
                    )
                }
            }
        }

        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                text = item.name,
                color = if (focused) Color.White else Color(0xFFE0E0E0),
                fontSize = 13.5.sp,
                fontWeight = if (focused) FontWeight.SemiBold else FontWeight.Medium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                lineHeight = 17.sp,
            )
            val sub = buildList {
                if (showResume && item.positionSec > 5) add(stringResource(R.string.library_resume_at, formatDuration(item.positionSec)))
                if (item.resolutionBadge.isNotEmpty()) add(item.resolutionBadge)
                add(formatBytes(item.size))
            }.joinToString(" · ")
            Text(
                text = sub,
                color = LiteColors.TextSecondary,
                fontSize = 11.5.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

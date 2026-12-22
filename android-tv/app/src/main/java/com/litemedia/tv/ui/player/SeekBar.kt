package com.litemedia.tv.ui.player

import android.view.KeyEvent
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.litemedia.tv.domain.TrickplayInfo
import com.litemedia.tv.domain.formatDuration
import com.litemedia.tv.ui.theme.LiteColors

/**
 * Pure YouTube TV razor-thin SeekBar with floating Trickplay storyboard thumbnail preview
 * that appears strictly while scrubbing and vanishes immediately on seek commit.
 */
@Composable
fun YouTubeSeekBar(
    displayedPosMs: Long,
    durationMs: Long,
    isScrubbing: Boolean,
    trickplayInfo: TrickplayInfo?,
    trickplayBitmap: ImageBitmap?,
    focusRequester: FocusRequester,
    onStepScrub: (Int) -> Unit,
    onCommitOrTogglePlay: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    val progress = if (durationMs > 0L) (displayedPosMs.toFloat() / durationMs.toFloat()).coerceIn(0f, 1f) else 0f

    Column(verticalArrangement = Arrangement.spacedBy(10.dp), modifier = Modifier.fillMaxWidth()) {
        if (isScrubbing) {
            BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
                if (trickplayInfo != null && trickplayBitmap != null && trickplayInfo.count > 0 && trickplayInfo.intervalSec > 0) {
                    val tileIdx = ((displayedPosMs / 1000.0) / trickplayInfo.intervalSec)
                        .toInt()
                        .coerceIn(0, trickplayInfo.count - 1)
                    val col = tileIdx % trickplayInfo.columns
                    val row = tileIdx / trickplayInfo.columns
                    val cardW = 216.dp
                    val cardH = 122.dp
                    val x = (maxWidth * progress - cardW / 2)
                        .coerceIn(0.dp, (maxWidth - cardW).coerceAtLeast(0.dp))

                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                        modifier = Modifier.offset(x = x),
                    ) {
                        Box(
                            modifier = Modifier
                                .size(width = cardW, height = cardH)
                                .clip(RoundedCornerShape(8.dp))
                                .background(Color.Black)
                                .border(1.5.dp, Color.White, RoundedCornerShape(8.dp)),
                        ) {
                            Canvas(modifier = Modifier.fillMaxSize()) {
                                drawImage(
                                    image = trickplayBitmap,
                                    srcOffset = IntOffset(col * trickplayInfo.tileWidth, row * trickplayInfo.tileHeight),
                                    srcSize = IntSize(trickplayInfo.tileWidth, trickplayInfo.tileHeight),
                                    dstSize = IntSize(size.width.toInt(), size.height.toInt()),
                                )
                            }
                        }
                        Text(
                            text = formatDuration(displayedPosMs / 1000.0).ifEmpty { "0:00" },
                            color = Color.White,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier
                                .clip(RoundedCornerShape(4.dp))
                                .background(Color(0xCC0F0F0F))
                                .padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                } else {
                    val pillW = 76.dp
                    val x = (maxWidth * progress - pillW / 2)
                        .coerceIn(0.dp, (maxWidth - pillW).coerceAtLeast(0.dp))
                    Text(
                        text = formatDuration(displayedPosMs / 1000.0).ifEmpty { "0:00" },
                        color = Color.White,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier
                            .offset(x = x)
                            .clip(RoundedCornerShape(6.dp))
                            .background(Color(0xDD181818))
                            .padding(horizontal = 10.dp, vertical = 4.dp),
                    )
                }
            }
        }

        val trackHeight by animateDpAsState(if (focused || isScrubbing) 5.dp else 3.dp, label = "trackH")
        BoxWithConstraints(
            contentAlignment = Alignment.CenterStart,
            modifier = Modifier
                .fillMaxWidth()
                .height(22.dp)
                .focusRequester(focusRequester)
                .onFocusChanged { focused = it.isFocused || it.hasFocus }
                .focusable()
                .onPreviewKeyEvent { ev ->
                    if (ev.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false
                    when (ev.nativeKeyEvent.keyCode) {
                        KeyEvent.KEYCODE_DPAD_RIGHT -> {
                            onStepScrub(+1)
                            true
                        }
                        KeyEvent.KEYCODE_DPAD_LEFT -> {
                            onStepScrub(-1)
                            true
                        }
                        KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_ENTER -> {
                            onCommitOrTogglePlay()
                            true
                        }
                        else -> false
                    }
                },
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(trackHeight)
                    .clip(CircleShape)
                    .background(Color.White.copy(alpha = 0.28f)),
            ) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth(progress)
                        .fillMaxHeight()
                        .background(LiteColors.Red),
                )
            }

            if (focused || isScrubbing) {
                val haloSize = 24.dp
                val centerOffset = (maxWidth - haloSize) * progress
                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .offset(x = centerOffset)
                        .size(haloSize)
                        .clip(CircleShape)
                        .background(LiteColors.Red.copy(alpha = 0.30f)),
                ) {
                    Box(
                        modifier = Modifier
                            .size(14.dp)
                            .clip(CircleShape)
                            .background(LiteColors.Red),
                    )
                }
            }
        }
    }
}

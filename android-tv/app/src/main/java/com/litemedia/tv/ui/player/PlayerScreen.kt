package com.litemedia.tv.ui.player

import android.view.KeyEvent
import androidx.activity.compose.BackHandler
import androidx.annotation.OptIn
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.media3.common.util.UnstableApi
import androidx.media3.ui.PlayerView
import com.litemedia.tv.R
import com.litemedia.tv.domain.MediaItem
import com.litemedia.tv.domain.MediaRepository
import com.litemedia.tv.domain.formatBytes
import com.litemedia.tv.domain.formatDuration
import com.litemedia.tv.player.PlayerController
import com.litemedia.tv.ui.library.DeleteConfirmDialog
import com.litemedia.tv.ui.theme.LiteColors
import com.litemedia.tv.ui.theme.YtIconButton
import com.litemedia.tv.ui.theme.YtPillButton
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import okhttp3.OkHttpClient

@OptIn(UnstableApi::class)
@Composable
fun PlayerScreen(
    initialMediaId: String,
    startFromZero: Boolean = false,
    httpClient: OkHttpClient,
    mediaRepo: MediaRepository,
    persistScope: CoroutineScope,
    onDeleteMedia: (MediaItem) -> Unit,
    onClose: (lastMediaId: String) -> Unit,
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current

    val controller = remember {
        PlayerController(
            context = context,
            httpClient = httpClient,
            mediaRepo = mediaRepo,
            persistScope = persistScope,
        )
    }
    val state by controller.state.collectAsState()

    var showOverlay by remember { mutableStateOf(true) }
    var showDeleteConfirm by remember { mutableStateOf(false) }
    var overlayNonce by remember { mutableIntStateOf(0) }
    var focusTargetOnShow by remember { mutableStateOf("seekbar") }
    // Tracks key consumed at root while OSD was hidden so its matching KeyUp cannot double-fire a newly focused button!
    var swallowedKeyDownCode by remember { mutableStateOf<Int?>(null) }

    val rootFocus = remember { FocusRequester() }
    val seekBarFocus = remember { FocusRequester() }
    val playPauseFocus = remember { FocusRequester() }

    BackHandler {
        onClose(state.mediaId.ifBlank { initialMediaId })
    }

    LaunchedEffect(initialMediaId, startFromZero) {
        controller.load(initialMediaId, startFromZero)
    }

    // Pause cleanly & save progress when TV Home button puts app into background
    DisposableEffect(lifecycleOwner, controller) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_STOP) {
                controller.pauseForBackground()
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
            controller.release()
        }
    }

    // Show OSD when an error occurs or playback finishes
    val errPrefix = stringResource(R.string.player_error_prefix)
    LaunchedEffect(state.statusBanner) {
        if (state.statusBanner?.startsWith(errPrefix) == true) {
            focusTargetOnShow = "play"
            showOverlay = true
        }
    }

    LaunchedEffect(showOverlay) {
        delay(40)
        if (showOverlay) {
            val target = if (focusTargetOnShow == "seekbar") seekBarFocus else playPauseFocus
            runCatching { target.requestFocus() }
        } else {
            runCatching { rootFocus.requestFocus() }
        }
    }

    LaunchedEffect(showOverlay, overlayNonce, state.isPlaying, state.isScrubbing, showDeleteConfirm) {
        if (showOverlay && state.isPlaying && !state.isScrubbing && !showDeleteConfirm) {
            delay(3000)
            showOverlay = false
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black)
            .focusRequester(rootFocus)
            .focusable()
            .onPreviewKeyEvent { event ->
                val code = event.nativeKeyEvent.keyCode

                // Swallow matching KeyUp of any key consumed while waking OSD (fixes Play/Pause double-toggle!)
                if (event.type == KeyEventType.KeyUp) {
                    if (swallowedKeyDownCode == code) {
                        swallowedKeyDownCode = null
                        return@onPreviewKeyEvent true
                    }
                    return@onPreviewKeyEvent false
                }
                if (event.type != KeyEventType.KeyDown) return@onPreviewKeyEvent false

                when (code) {
                    KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE -> {
                        controller.togglePlayPause()
                        focusTargetOnShow = "play"
                        showOverlay = true
                        overlayNonce++
                        swallowedKeyDownCode = code
                        return@onPreviewKeyEvent true
                    }
                    KeyEvent.KEYCODE_MEDIA_FAST_FORWARD -> {
                        focusTargetOnShow = "seekbar"
                        showOverlay = true
                        overlayNonce++
                        controller.stepScrub(+1)
                        return@onPreviewKeyEvent true
                    }
                    KeyEvent.KEYCODE_MEDIA_REWIND -> {
                        focusTargetOnShow = "seekbar"
                        showOverlay = true
                        overlayNonce++
                        controller.stepScrub(-1)
                        return@onPreviewKeyEvent true
                    }
                }

                if (!showOverlay) {
                    when (code) {
                        KeyEvent.KEYCODE_DPAD_RIGHT -> {
                            focusTargetOnShow = "seekbar"
                            showOverlay = true
                            overlayNonce++
                            controller.stepScrub(+1)
                            return@onPreviewKeyEvent true
                        }
                        KeyEvent.KEYCODE_DPAD_LEFT -> {
                            focusTargetOnShow = "seekbar"
                            showOverlay = true
                            overlayNonce++
                            controller.stepScrub(-1)
                            return@onPreviewKeyEvent true
                        }
                        KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_ENTER -> {
                            controller.togglePlayPause()
                            focusTargetOnShow = "play"
                            showOverlay = true
                            overlayNonce++
                            swallowedKeyDownCode = code
                            return@onPreviewKeyEvent true
                        }
                        KeyEvent.KEYCODE_DPAD_UP, KeyEvent.KEYCODE_DPAD_DOWN -> {
                            focusTargetOnShow = "seekbar"
                            showOverlay = true
                            overlayNonce++
                            swallowedKeyDownCode = code
                            return@onPreviewKeyEvent true
                        }
                    }
                } else {
                    overlayNonce++
                }
                false
            },
    ) {
        AndroidView(
            factory = { ctx ->
                PlayerView(ctx).apply {
                    player = controller.exoPlayer
                    useController = false
                    keepScreenOn = true
                }
            },
            modifier = Modifier.fillMaxSize(),
        )

        if (!state.statusBanner.isNullOrBlank()) {
            Box(
                modifier = Modifier
                    .align(Alignment.Center)
                    .clip(CircleShape)
                    .background(Color(0xCC0F0F0F))
                    .padding(horizontal = 20.dp, vertical = 10.dp),
            ) {
                Text(state.statusBanner!!, color = LiteColors.Text, fontSize = 14.sp, fontWeight = FontWeight.Medium)
            }
        }

        // Live Russian Subtitle Overlay (clean YouTube TV caption style, zero video restarts!)
        if (state.subtitlesEnabled) {
            val captionText = when {
                state.activeSubtitleText.isNotBlank() -> state.activeSubtitleText
                state.subtitlesGenerating && state.subtitleCues.isEmpty() -> stringResource(R.string.player_subs_generating)
                else -> ""
            }
            if (captionText.isNotBlank()) {
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .padding(
                            start = 64.dp,
                            end = 64.dp,
                            bottom = if (showOverlay) 128.dp else 44.dp,
                        )
                        .clip(RoundedCornerShape(8.dp))
                        .background(Color(0xCC0A0A0A))
                        .padding(horizontal = 18.dp, vertical = 8.dp),
                ) {
                    Text(
                        text = captionText,
                        color = if (state.activeSubtitleText.isNotBlank()) Color.White else LiteColors.TextSecondary,
                        fontSize = if (state.activeSubtitleText.isNotBlank()) 21.sp else 14.sp,
                        fontWeight = FontWeight.Medium,
                        textAlign = TextAlign.Center,
                        lineHeight = 27.sp,
                    )
                }
            }
        }

        AnimatedVisibility(
            visible = showOverlay,
            enter = fadeIn(),
            exit = fadeOut(),
            modifier = Modifier.fillMaxSize(),
        ) {
            Box(modifier = Modifier.fillMaxSize()) {
                // Top soft vignette with clean title + metadata
                Column(
                    modifier = Modifier
                        .align(Alignment.TopStart)
                        .fillMaxWidth()
                        .background(Brush.verticalGradient(listOf(Color(0xCC000000), Color.Transparent)))
                        .padding(horizontal = 40.dp, vertical = 28.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(
                        text = state.detail?.item?.name ?: "",
                        color = Color.White,
                        fontSize = 22.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    state.detail?.let { d ->
                        val meta = buildList {
                            if (d.resolution.isNotEmpty()) add(d.resolution)
                            if (d.item.meta.videoCodec.isNotEmpty()) add(d.item.meta.videoCodec.uppercase())
                            if (d.item.meta.audioCodec.isNotEmpty()) add(d.item.meta.audioCodec.uppercase())
                            add(formatBytes(d.item.size))
                        }.joinToString(" · ")
                        Text(meta, color = LiteColors.TextSecondary, fontSize = 13.sp)
                    }
                }

                // Bottom soft vignette: YouTubeSeekBar + minimal transport bar
                Column(
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .fillMaxWidth()
                        .background(Brush.verticalGradient(listOf(Color.Transparent, Color(0xE8000000))))
                        .padding(start = 40.dp, end = 40.dp, top = 24.dp, bottom = 28.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    val displayedPosMs = if (state.isScrubbing) state.scrubTargetMs else state.positionMs

                    YouTubeSeekBar(
                        displayedPosMs = displayedPosMs,
                        durationMs = state.durationMs,
                        isScrubbing = state.isScrubbing,
                        trickplayInfo = state.trickplayInfo,
                        trickplayBitmap = state.trickplayBitmap,
                        focusRequester = seekBarFocus,
                        onStepScrub = { dir ->
                            overlayNonce++
                            controller.stepScrub(dir)
                        },
                        onCommitOrTogglePlay = {
                            overlayNonce++
                            if (state.isScrubbing) controller.commitScrubImmediately()
                            else controller.togglePlayPause()
                        },
                    )

                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        state.detail?.prevId?.takeIf { it.isNotBlank() }?.let { prev ->
                            YtIconButton(
                                icon = Icons.Default.SkipPrevious,
                                contentDescription = stringResource(R.string.player_prev),
                                onClick = {
                                    controller.persistProgress(false)
                                    controller.load(prev, startFromZero = false)
                                },
                            )
                        }

                        YtIconButton(
                            icon = if (state.isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow,
                            contentDescription = stringResource(if (state.isPlaying) R.string.player_pause else R.string.player_play),
                            size = 46.dp,
                            iconSize = 26.dp,
                            onClick = {
                                overlayNonce++
                                controller.togglePlayPause()
                            },
                            modifier = Modifier.focusRequester(playPauseFocus),
                        )

                        state.detail?.nextId?.takeIf { it.isNotBlank() }?.let { next ->
                            YtIconButton(
                                icon = Icons.Default.SkipNext,
                                contentDescription = stringResource(R.string.player_next),
                                onClick = {
                                    controller.persistProgress(false)
                                    controller.load(next, startFromZero = false)
                                },
                            )
                        }

                        Text(
                            text = "${formatDuration(displayedPosMs / 1000.0).ifEmpty { "0:00" }} / ${formatDuration(state.durationMs / 1000.0)}",
                            color = LiteColors.Text,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier.padding(start = 6.dp),
                        )

                        Spacer(Modifier.weight(1f))

                        YtIconButton(
                            icon = Icons.Default.ClosedCaption,
                            contentDescription = stringResource(R.string.player_subs_ru),
                            tintWhenIdle = if (state.subtitlesEnabled) LiteColors.Red else LiteColors.Text,
                            idleBg = if (state.subtitlesEnabled) Color(0x33FFFFFF) else Color(0x1EFFFFFF),
                            onClick = {
                                overlayNonce++
                                controller.toggleSubtitles()
                            },
                        )

                        state.detail?.let { d ->
                            YtIconButton(
                                icon = if (d.item.favorite) Icons.Default.Star else Icons.Default.StarBorder,
                                contentDescription = stringResource(R.string.player_favorite),
                                tintWhenIdle = if (d.item.favorite) LiteColors.Gold else LiteColors.Text,
                                onClick = {
                                    overlayNonce++
                                    controller.toggleFavorite()
                                },
                            )
                            YtIconButton(
                                icon = Icons.Default.Check,
                                contentDescription = stringResource(R.string.player_watched),
                                tintWhenIdle = if (d.item.watched) LiteColors.Green else LiteColors.Text,
                                onClick = {
                                    overlayNonce++
                                    controller.toggleWatched()
                                },
                            )
                            YtPillButton(
                                text = when (state.mode) {
                                    "remux" -> "Remux"
                                    "hls" -> "HLS"
                                    else -> "Direct"
                                },
                                onClick = {
                                    overlayNonce++
                                    controller.cyclePlaybackMode()
                                },
                            )
                            YtIconButton(
                                icon = Icons.Default.Delete,
                                contentDescription = stringResource(R.string.player_delete),
                                tintWhenIdle = LiteColors.Red,
                                onClick = {
                                    overlayNonce++
                                    controller.exoPlayer.pause()
                                    showDeleteConfirm = true
                                },
                            )
                        }
                    }
                }
            }
        }

        if (showDeleteConfirm) {
            state.detail?.item?.let { currentItem ->
                DeleteConfirmDialog(
                    title = currentItem.name,
                    onConfirm = {
                        showDeleteConfirm = false
                        onDeleteMedia(currentItem)
                    },
                    onDismiss = {
                        showDeleteConfirm = false
                        overlayNonce++
                    },
                )
            }
        }
    }
}

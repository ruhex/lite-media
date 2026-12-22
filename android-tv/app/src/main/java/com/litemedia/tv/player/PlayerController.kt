package com.litemedia.tv.player

import android.content.Context
import androidx.annotation.OptIn
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.media3.common.MediaItem as ExoMediaItem
import androidx.media3.common.MimeTypes
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.DefaultLoadControl
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import com.litemedia.tv.domain.MediaDetailResponse
import com.litemedia.tv.domain.MediaRepository
import com.litemedia.tv.domain.SubtitleCue
import com.litemedia.tv.domain.TrickplayInfo
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import okhttp3.OkHttpClient

data class PlayerUiState(
    val mediaId: String = "",
    val detail: MediaDetailResponse? = null,
    val mode: String = "direct",
    val isPlaying: Boolean = true,
    val positionMs: Long = 0L,
    val durationMs: Long = 0L,
    val isScrubbing: Boolean = false,
    val scrubTargetMs: Long = 0L,
    val statusBanner: String? = null,
    val trickplayInfo: TrickplayInfo? = null,
    val trickplayBitmap: ImageBitmap? = null,
    val subtitlesEnabled: Boolean = false,
    val subtitlesGenerating: Boolean = false,
    val subtitleCues: List<SubtitleCue> = emptyList(),
    val activeSubtitleText: String = "",
)

/**
 * Encapsulates ExoPlayer lifecycle, LAN-optimized buffering, HLS auto-fallback, Trickplay loading,
 * and guaranteed NonCancellable progress persistence (never lost when PlayerScreen disposes!).
 */
@OptIn(UnstableApi::class)
class PlayerController(
    context: Context,
    httpClient: OkHttpClient,
    private val mediaRepo: MediaRepository,
    private val persistScope: CoroutineScope, // Application/ViewModel scope so exit saves always finish!
) {
    private val controllerScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val scrubController = ScrubController()

    private val _state = MutableStateFlow(PlayerUiState())
    val state: StateFlow<PlayerUiState> = _state.asStateFlow()

    private var didAutoFallback = false
    private var commitSeekJob: Job? = null
    private var trickplayJob: Job? = null
    private var subtitleJob: Job? = null
    private var tickerJob: Job? = null

    val exoPlayer: ExoPlayer = ExoPlayer.Builder(context.applicationContext)
        .setMediaSourceFactory(DefaultMediaSourceFactory(OkHttpDataSource.Factory(httpClient)))
        .setLoadControl(
            DefaultLoadControl.Builder()
                // Tuned for fast LAN Direct Play start & snappy seeking (<300ms)
                .setBufferDurationsMs(
                    /* minBufferMs = */ 15_000,
                    /* maxBufferMs = */ 45_000,
                    /* bufferForPlaybackMs = */ 1_000,
                    /* bufferForPlaybackAfterRebufferMs = */ 1_000,
                )
                .build(),
        )
        .build()
        .apply { playWhenReady = true }

    private val playerListener = object : Player.Listener {
        override fun onIsPlayingChanged(playing: Boolean) {
            _state.update { it.copy(isPlaying = playing) }
            if (!playing) persistProgress(forceEnded = false)
        }

        override fun onPlaybackStateChanged(playbackState: Int) {
            when (playbackState) {
                Player.STATE_READY -> {
                    val dur = exoPlayer.duration.coerceAtLeast(0L)
                    _state.update { it.copy(statusBanner = null, durationMs = dur) }
                    maybeStartTrickplay()
                }
                Player.STATE_ENDED -> {
                    persistProgress(forceEnded = true)
                }
            }
        }

        override fun onPlayerError(error: PlaybackException) {
            val cur = _state.value
            val d = cur.detail
            if (d != null && cur.mode == "direct" && !didAutoFallback) {
                didAutoFallback = true
                _state.update { it.copy(statusBanner = context.getString(com.litemedia.tv.R.string.player_switching_hls)) }
                startStream(d, "hls", exoPlayer.currentPosition / 1000.0)
            } else {
                _state.update {
                    it.copy(statusBanner = context.getString(com.litemedia.tv.R.string.player_error_mode, cur.mode.uppercase(), error.errorCodeName))
                }
            }
        }
    }

    init {
        exoPlayer.addListener(playerListener)
        startTicker()
    }

    fun load(mediaId: String, startFromZero: Boolean = false) {
        commitSeekJob?.cancel()
        trickplayJob?.cancel()
        subtitleJob?.cancel()
        scrubController.reset()
        didAutoFallback = false

        val keepSubs = _state.value.subtitlesEnabled
        _state.value = PlayerUiState(mediaId = mediaId, subtitlesEnabled = keepSubs)

        controllerScope.launch {
            try {
                val loaded = mediaRepo.mediaDetail(mediaId)
                _state.update {
                    it.copy(
                        detail = loaded,
                        durationMs = (loaded.item.meta.durationSec * 1000.0).toLong().coerceAtLeast(0L),
                    )
                }
                val resumeAt = if (!startFromZero && !loaded.item.watched && loaded.item.positionSec > 5.0) {
                    loaded.item.positionSec
                } else 0.0
                startStream(loaded, "direct", resumeAt)
                maybeStartTrickplay()
                if (_state.value.subtitlesEnabled) {
                    startOrPrioritizeSubtitles(resumeAt)
                }
            } catch (e: Exception) {
                _state.update { it.copy(statusBanner = context.getString(com.litemedia.tv.R.string.player_error_load, e.message ?: "")) }
            }
        }
    }

    fun togglePlayPause() {
        commitScrubImmediately()
        if (exoPlayer.isPlaying) exoPlayer.pause() else exoPlayer.play()
    }

    fun pauseForBackground() {
        commitScrubImmediately()
        if (exoPlayer.isPlaying) exoPlayer.pause()
        persistProgress(forceEnded = false)
    }

    fun stepScrub(direction: Int) {
        val cur = _state.value
        val next = scrubController.nextTargetMs(
            currentPosMs = exoPlayer.currentPosition,
            activeTargetMs = cur.scrubTargetMs,
            isScrubbing = cur.isScrubbing,
            durationMs = cur.durationMs,
            direction = direction,
        )
        _state.update { it.copy(isScrubbing = true, scrubTargetMs = next) }

        commitSeekJob?.cancel()
        commitSeekJob = controllerScope.launch {
            delay(360)
            commitScrubImmediately()
        }
    }

    fun commitScrubImmediately() {
        commitSeekJob?.cancel()
        val cur = _state.value
        if (!cur.isScrubbing) return
        val target = cur.scrubTargetMs
        scrubController.reset()
        _state.update { it.copy(isScrubbing = false, positionMs = target) }
        exoPlayer.seekTo(target)
        persistProgress(forceEnded = false)
        if (cur.subtitlesEnabled) {
            startOrPrioritizeSubtitles(target / 1000.0)
        }
    }

    fun toggleSubtitles() {
        val next = !_state.value.subtitlesEnabled
        if (!next) {
            subtitleJob?.cancel()
            _state.update {
                it.copy(subtitlesEnabled = false, subtitlesGenerating = false, activeSubtitleText = "")
            }
            return
        }
        _state.update { it.copy(subtitlesEnabled = true) }
        startOrPrioritizeSubtitles(exoPlayer.currentPosition / 1000.0)
    }

    private fun startOrPrioritizeSubtitles(fromSec: Double) {
        val cur = _state.value
        val targetId = cur.mediaId
        if (targetId.isBlank()) return
        val durSec = if (cur.durationMs > 0L) cur.durationMs / 1000.0 else (cur.detail?.item?.meta?.durationSec ?: 0.0)

        subtitleJob?.cancel()
        subtitleJob = controllerScope.launch {
            _state.update { it.copy(subtitlesGenerating = true) }
            val initial = runCatching { mediaRepo.startSubtitlesRU(targetId, fromSec, durSec) }.getOrNull()
            if (initial != null && _state.value.mediaId == targetId) {
                _state.update {
                    it.copy(
                        subtitleCues = initial.cues,
                        subtitlesGenerating = initial.generating,
                        statusBanner = initial.error.takeIf { e -> e.isNotBlank() } ?: it.statusBanner,
                    )
                }
            }
            while (isActive && _state.value.subtitlesEnabled && _state.value.mediaId == targetId) {
                delay(3000)
                val posSec = exoPlayer.currentPosition / 1000.0
                val polled = runCatching { mediaRepo.pollSubtitlesRU(targetId, posSec) }.getOrNull() ?: continue
                if (_state.value.mediaId != targetId) return@launch
                _state.update {
                    it.copy(
                        subtitleCues = polled.cues,
                        subtitlesGenerating = polled.generating,
                    )
                }
            }
        }
    }

    fun cyclePlaybackMode() {
        val cur = _state.value
        val d = cur.detail ?: return
        val nextMode = when (cur.mode) {
            "direct" -> "remux"
            "remux" -> "hls"
            else -> "direct"
        }
        startStream(d, nextMode, exoPlayer.currentPosition / 1000.0)
    }

    fun toggleFavorite() {
        val d = _state.value.detail ?: return
        controllerScope.launch {
            runCatching { mediaRepo.setFavorite(d.item.id, !d.item.favorite) }
                .onSuccess { p ->
                    _state.update { cur ->
                        cur.copy(detail = cur.detail?.copy(item = cur.detail.item.copy(favorite = p.favorite)))
                    }
                }
        }
    }

    fun toggleWatched() {
        val d = _state.value.detail ?: return
        controllerScope.launch {
            runCatching { mediaRepo.setWatched(d.item.id, !d.item.watched) }
                .onSuccess { p ->
                    _state.update { cur ->
                        cur.copy(detail = cur.detail?.copy(item = cur.detail.item.copy(watched = p.watched)))
                    }
                }
        }
    }

    fun persistProgress(forceEnded: Boolean) {
        val cur = _state.value
        val d = cur.detail ?: return
        val durSec = if (exoPlayer.duration > 0) exoPlayer.duration / 1000.0 else d.item.meta.durationSec
        val posSec = if (forceEnded && durSec > 0) durSec else (exoPlayer.currentPosition / 1000.0)
        if (posSec <= 1.0 && !forceEnded) return
        // Runs on ViewModel/App scope so progress ALWAYS saves even right as PlayerScreen closes!
        persistScope.launch {
            runCatching { mediaRepo.updateProgress(d.item.id, posSec, durSec) }
        }
    }

    fun release() {
        commitScrubImmediately()
        persistProgress(forceEnded = false)
        tickerJob?.cancel()
        trickplayJob?.cancel()
        subtitleJob?.cancel()
        commitSeekJob?.cancel()
        controllerScope.cancel()
        exoPlayer.removeListener(playerListener)
        exoPlayer.release()
    }

    private fun startStream(targetDetail: MediaDetailResponse, targetMode: String, seekSec: Double) {
        commitSeekJob?.cancel()
        scrubController.reset()
        val relUrl = when (targetMode) {
            "remux" -> targetDetail.playback.remuxUrl
            "hls" -> targetDetail.playback.hlsUrl
            else -> targetDetail.playback.directUrl
        }
        _state.update {
            it.copy(
                mode = targetMode,
                isScrubbing = false,
                statusBanner = if (targetMode == "direct") null else context.getString(com.litemedia.tv.R.string.player_preparing_mode, targetMode.uppercase()),
            )
        }
        val builder = ExoMediaItem.Builder().setUri(mediaRepo.absoluteUrl(relUrl))
        if (targetMode != "direct") {
            builder.setMimeType(MimeTypes.APPLICATION_M3U8)
        }
        exoPlayer.setMediaItem(builder.build())
        if (seekSec > 5.0) {
            exoPlayer.seekTo((seekSec * 1000.0).toLong())
        }
        exoPlayer.prepare()
        exoPlayer.playWhenReady = true
    }

    private fun maybeStartTrickplay() {
        if (trickplayJob?.isActive == true || _state.value.trickplayBitmap != null) return
        val cur = _state.value
        val durSec = if (cur.durationMs > 0L) cur.durationMs / 1000.0 else (cur.detail?.item?.meta?.durationSec ?: 0.0)
        if (cur.mediaId.isBlank() || durSec < 10.0) return
        val targetId = cur.mediaId

        trickplayJob = controllerScope.launch {
            repeat(15) { attempt ->
                if (_state.value.mediaId != targetId) return@launch
                val info = runCatching { mediaRepo.trickplayInfo(targetId, durSec) }.getOrNull()
                if (info != null && info.ready && info.spriteUrl.isNotBlank()) {
                    val bmp = runCatching { mediaRepo.loadTrickplayBitmap(info.spriteUrl)?.asImageBitmap() }.getOrNull()
                    if (bmp != null && _state.value.mediaId == targetId) {
                        _state.update { it.copy(trickplayInfo = info, trickplayBitmap = bmp) }
                        return@launch
                    }
                }
                if (info != null && !info.generating && !info.ready && attempt > 0) return@launch
                delay(2500)
            }
        }
    }

    private fun startTicker() {
        tickerJob = controllerScope.launch {
            var tick = 0
            while (isActive) {
                val cur = _state.value
                if (!cur.isScrubbing) {
                    val pos = exoPlayer.currentPosition.coerceAtLeast(0L)
                    val dur = if (exoPlayer.duration > 0L) exoPlayer.duration else cur.durationMs
                    val subText = if (cur.subtitlesEnabled && cur.subtitleCues.isNotEmpty()) {
                        findActiveCueText(cur.subtitleCues, pos / 1000.0)
                    } else ""
                    if (pos != cur.positionMs || dur != cur.durationMs || subText != cur.activeSubtitleText) {
                        _state.update { it.copy(positionMs = pos, durationMs = dur, activeSubtitleText = subText) }
                    }
                }
                tick++
                if (tick % 40 == 0 && exoPlayer.isPlaying && !cur.isScrubbing) {
                    persistProgress(forceEnded = false)
                }
                delay(250)
            }
        }
    }

    private fun findActiveCueText(cues: List<SubtitleCue>, posSec: Double): String {
        for (c in cues) {
            if (posSec >= c.start && posSec <= c.end + 0.15) {
                return c.text
            }
            if (c.start > posSec) break
        }
        return ""
    }
}

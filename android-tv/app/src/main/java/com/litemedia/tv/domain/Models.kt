package com.litemedia.tv.domain

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class ServerInfo(
    val name: String = "LiteMedia",
    val version: String = "",
    @SerialName("api_version") val apiVersion: Int = 1,
    @SerialName("auth_required") val authRequired: Boolean = true,
)

@Serializable
data class LoginResponse(
    val authenticated: Boolean = false,
    val username: String = "",
    val token: String = "",
)

@Serializable
data class AuthMeResponse(
    val authenticated: Boolean = false,
    @SerialName("auth_required") val authRequired: Boolean = true,
    val username: String = "",
)

@Serializable
data class PairStartResponse(
    val code: String = "",
    val secret: String = "",
    @SerialName("expires_in") val expiresIn: Int = 300,
    @SerialName("device_name") val deviceName: String = "",
)

@Serializable
data class PairStatusResponse(
    val status: String = "expired",
    @SerialName("expires_in") val expiresIn: Int = 0,
    val token: String = "",
    val username: String = "",
)

@Serializable
data class MediaMeta(
    @SerialName("duration_sec") val durationSec: Double = 0.0,
    val width: Int = 0,
    val height: Int = 0,
    @SerialName("video_codec") val videoCodec: String = "",
    @SerialName("audio_codec") val audioCodec: String = "",
    val bitrate: Long = 0L,
    val probed: Boolean = false,
)

@Serializable
data class MediaItem(
    val id: String,
    val name: String,
    @SerialName("rel_path") val relPath: String = "",
    val folder: String = "",
    val ext: String = "",
    val size: Long = 0L,
    @SerialName("mod_time") val modTime: Long = 0L,
    val meta: MediaMeta = MediaMeta(),
    @SerialName("thumb_ready") val thumbReady: Boolean = false,
    @SerialName("position_sec") val positionSec: Double = 0.0,
    val watched: Boolean = false,
    val favorite: Boolean = false,
    @SerialName("last_played") val lastPlayed: Long = 0L,
    @SerialName("recommended_mode") val recommendedMode: String = "direct",
) {
    val resolutionBadge: String
        get() = when {
            meta.height >= 2100 -> "4K"
            meta.height >= 1400 -> "1440p"
            meta.height >= 1000 -> "1080p"
            meta.height >= 700 -> "720p"
            meta.height >= 460 -> "480p"
            else -> ""
        }
}

@Serializable
data class FolderItem(
    val name: String,
    val path: String,
    @SerialName("video_count") val videoCount: Int = 0,
    @SerialName("total_size") val totalSize: Long = 0L,
    @SerialName("cover_id") val coverId: String = "",
)

@Serializable
data class BrowseResult(
    val folder: String = "",
    val folders: List<FolderItem> = emptyList(),
    val items: List<MediaItem> = emptyList(),
    @SerialName("total_items") val totalItems: Int = 0,
    val offset: Int = 0,
    @SerialName("has_more") val hasMore: Boolean = false,
    @SerialName("total_videos") val totalVideos: Int = 0,
    @SerialName("total_size") val totalSize: Long = 0L,
    val scanning: Boolean = false,
    @SerialName("last_scan") val lastScan: Long = 0L,
)

@Serializable
data class ContinueResponse(
    val items: List<MediaItem> = emptyList(),
)

@Serializable
data class PlaybackManifest(
    @SerialName("direct_url") val directUrl: String,
    @SerialName("remux_url") val remuxUrl: String,
    @SerialName("hls_url") val hlsUrl: String,
    @SerialName("thumb_url") val thumbUrl: String,
    @SerialName("recommended_mode") val recommendedMode: String = "direct",
)

@Serializable
data class MediaDetailResponse(
    val item: MediaItem,
    val resolution: String = "",
    @SerialName("prev_id") val prevId: String = "",
    @SerialName("next_id") val nextId: String = "",
    val playback: PlaybackManifest,
)

@Serializable
data class WatchProgress(
    @SerialName("position_sec") val positionSec: Double = 0.0,
    @SerialName("duration_sec") val durationSec: Double = 0.0,
    val watched: Boolean = false,
    val favorite: Boolean = false,
    @SerialName("updated_at") val updatedAt: Long = 0L,
)

@Serializable
data class TrickplayInfo(
    val ready: Boolean = false,
    val generating: Boolean = false,
    @SerialName("interval_sec") val intervalSec: Int = 10,
    @SerialName("tile_width") val tileWidth: Int = 160,
    @SerialName("tile_height") val tileHeight: Int = 90,
    val columns: Int = 10,
    val rows: Int = 1,
    val count: Int = 0,
    @SerialName("sprite_url") val spriteUrl: String = "",
)

@Serializable
data class SubtitleCue(
    val start: Double = 0.0,
    val end: Double = 0.0,
    val text: String = "",
)

@Serializable
data class SubtitleResponse(
    val ready: Boolean = false,
    val generating: Boolean = false,
    val language: String = "",
    val source: String = "",
    val error: String = "",
    val cues: List<SubtitleCue> = emptyList(),
)

@Serializable
data class ApiErrorBody(
    val error: String = "",
)

@Serializable
data class DeleteMediaResponse(
    val ok: Boolean = false,
    val id: String = "",
    @SerialName("file_deleted") val fileDeleted: Boolean = false,
    @SerialName("torrent_action") val torrentAction: String = "none",
    @SerialName("torrent_id") val torrentId: String = "",
    @SerialName("torrent_name") val torrentName: String = "",
)

data class SessionConfig(
    val serverUrl: String,
    val username: String,
    val token: String,
) {
    val normalizedBaseUrl: String
        get() = serverUrl.trim().trimEnd('/')
}

fun formatDuration(sec: Double): String {
    if (sec <= 0.0 || sec.isNaN() || sec.isInfinite()) return ""
    val total = sec.toLong()
    val h = total / 3600
    val m = (total % 3600) / 60
    val s = total % 60
    return if (h > 0) "%d:%02d:%02d".format(h, m, s) else "%d:%02d".format(m, s)
}

fun formatBytes(bytes: Long): String {
    if (bytes <= 0L) return "0 B"
    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    var idx = 0
    var value = bytes.toDouble()
    while (value >= 1024.0 && idx < units.lastIndex) {
        value /= 1024.0
        idx++
    }
    return if (value >= 100 || idx == 0) "%.0f %s".format(value, units[idx])
    else "%.1f %s".format(value, units[idx])
}

package com.litemedia.tv.domain

import android.graphics.Bitmap

interface SessionRepository {
    fun load(): SessionConfig
    fun save(config: SessionConfig)
    fun clearToken()
}

interface AuthRepository {
    suspend fun serverInfo(baseUrl: String): ServerInfo
    suspend fun authMe(): AuthMeResponse
    suspend fun login(baseUrl: String, username: String, password: String): LoginResponse
    suspend fun pairStart(baseUrl: String, deviceName: String): PairStartResponse
    suspend fun pairStatus(baseUrl: String, secret: String): PairStatusResponse
    suspend fun logout()
}

interface LibraryRepository {
    suspend fun browse(
        folder: String,
        query: String,
        filter: String,
        sort: String,
        flat: Boolean,
        offset: Int,
        limit: Int,
    ): BrowseResult

    suspend fun continueWatching(limit: Int): List<MediaItem>
    suspend fun rescan()
    suspend fun setFavorite(id: String, value: Boolean): WatchProgress
    suspend fun setWatched(id: String, value: Boolean): WatchProgress
    suspend fun deleteMedia(id: String): DeleteMediaResponse
    suspend fun mediaDetail(id: String): MediaDetailResponse
    fun thumbUrl(id: String): String
}

interface MediaRepository {
    suspend fun mediaDetail(id: String): MediaDetailResponse
    suspend fun updateProgress(id: String, positionSec: Double, durationSec: Double): WatchProgress
    suspend fun setFavorite(id: String, value: Boolean): WatchProgress
    suspend fun setWatched(id: String, value: Boolean): WatchProgress
    suspend fun trickplayInfo(id: String, durationSec: Double): TrickplayInfo
    suspend fun loadTrickplayBitmap(spriteUrl: String): Bitmap?
    suspend fun startSubtitlesRU(id: String, fromSec: Double, durationSec: Double): SubtitleResponse
    suspend fun pollSubtitlesRU(id: String, posSec: Double): SubtitleResponse
    fun absoluteUrl(relativePath: String): String
}

package com.litemedia.tv.data

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import com.litemedia.tv.domain.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

class RemoteAuthRepository(private val api: LiteMediaApi) : AuthRepository {
    override suspend fun serverInfo(baseUrl: String) = api.serverInfo(baseUrl)
    override suspend fun authMe() = api.authMe()
    override suspend fun login(baseUrl: String, username: String, password: String) =
        api.login(baseUrl, username, password)
    override suspend fun pairStart(baseUrl: String, deviceName: String) =
        api.pairStart(baseUrl, deviceName)
    override suspend fun pairStatus(baseUrl: String, secret: String) =
        api.pairStatus(baseUrl, secret)
    override suspend fun logout() {
        api.logout()
    }
}

class RemoteLibraryRepository(private val api: LiteMediaApi) : LibraryRepository {
    override suspend fun browse(
        folder: String,
        query: String,
        filter: String,
        sort: String,
        flat: Boolean,
        offset: Int,
        limit: Int,
    ) = api.browse(folder, query, filter, sort, flat, offset, limit)

    override suspend fun continueWatching(limit: Int) = api.continueWatching(limit)
    override suspend fun rescan() {
        api.rescan()
    }
    override suspend fun setFavorite(id: String, value: Boolean) = api.setFavorite(id, value)
    override suspend fun setWatched(id: String, value: Boolean) = api.setWatched(id, value)
    override suspend fun deleteMedia(id: String) = api.deleteMedia(id)
    override suspend fun mediaDetail(id: String) = api.mediaDetail(id)
    override fun thumbUrl(id: String) = api.thumbUrl(id)
}

class RemoteMediaRepository(private val api: LiteMediaApi) : MediaRepository {
    override suspend fun mediaDetail(id: String) = api.mediaDetail(id)
    override suspend fun updateProgress(id: String, positionSec: Double, durationSec: Double) =
        api.updateProgress(id, positionSec, durationSec)
    override suspend fun setFavorite(id: String, value: Boolean) = api.setFavorite(id, value)
    override suspend fun setWatched(id: String, value: Boolean) = api.setWatched(id, value)
    override suspend fun trickplayInfo(id: String, durationSec: Double) =
        api.trickplayInfo(id, durationSec)

    override suspend fun startSubtitlesRU(id: String, fromSec: Double, durationSec: Double) =
        api.startSubtitlesRU(id, fromSec, durationSec)

    override suspend fun pollSubtitlesRU(id: String, posSec: Double) =
        api.pollSubtitlesRU(id, posSec)

    override suspend fun loadTrickplayBitmap(spriteUrl: String): Bitmap? {
        val bytes = api.fetchBytes(spriteUrl)
        if (bytes.isEmpty()) return null
        return withContext(Dispatchers.Default) {
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
        }
    }

    override fun absoluteUrl(relativePath: String) = api.absoluteUrl(relativePath)
}

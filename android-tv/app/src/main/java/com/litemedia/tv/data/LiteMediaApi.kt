package com.litemedia.tv.data

import com.litemedia.tv.domain.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.util.concurrent.TimeUnit

class ApiException(val code: Int, message: String) : IOException(message)

class LiteMediaApi(
    private val sessionProvider: () -> SessionConfig,
) {
    val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
        coerceInputValues = true
    }

    val httpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(8, TimeUnit.SECONDS)
        .readTimeout(25, TimeUnit.SECONDS)
        .writeTimeout(15, TimeUnit.SECONDS)
        .addInterceptor { chain ->
            val tok = sessionProvider().token
            val req = if (tok.isNotBlank()) {
                chain.request().newBuilder()
                    .header("Authorization", "Bearer $tok")
                    .build()
            } else {
                chain.request()
            }
            chain.proceed(req)
        }
        .build()

    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()

    private fun baseUrl(): String = sessionProvider().normalizedBaseUrl

    fun absoluteUrl(relativePath: String): String {
        val base = baseUrl()
        return if (relativePath.startsWith("http://") || relativePath.startsWith("https://")) {
            relativePath
        } else {
            "$base/${relativePath.trimStart('/')}"
        }
    }

    fun thumbUrl(id: String): String = "${baseUrl()}/api/v1/thumb/$id"

    suspend fun serverInfo(explicitBaseUrl: String): ServerInfo = withContext(Dispatchers.IO) {
        val url = "${explicitBaseUrl.trim().trimEnd('/')}/api/v1/server/info"
        executeGet(url)
    }

    suspend fun login(explicitBaseUrl: String, username: String, password: String): LoginResponse =
        withContext(Dispatchers.IO) {
            @Serializable
            data class Body(val username: String, val password: String)
            val url = "${explicitBaseUrl.trim().trimEnd('/')}/api/v1/auth/login"
            executePost(url, json.encodeToString(Body(username, password)))
        }

    suspend fun pairStart(explicitBaseUrl: String, deviceName: String): PairStartResponse =
        withContext(Dispatchers.IO) {
            @Serializable
            data class Body(@kotlinx.serialization.SerialName("device_name") val deviceName: String)
            val url = "${explicitBaseUrl.trim().trimEnd('/')}/api/v1/auth/pair/start"
            executePost(url, json.encodeToString(Body(deviceName)))
        }

    suspend fun pairStatus(explicitBaseUrl: String, secret: String): PairStatusResponse =
        withContext(Dispatchers.IO) {
            val base = explicitBaseUrl.trim().trimEnd('/')
            val url = "$base/api/v1/auth/pair/status".toHttpUrlOrNull()
                ?.newBuilder()
                ?.addQueryParameter("secret", secret)
                ?.build()
                ?.toString()
                ?: throw ApiException(0, "Invalid server URL")
            executeGet(url)
        }

    suspend fun authMe(): AuthMeResponse = withContext(Dispatchers.IO) {
        executeGet("${baseUrl()}/api/v1/auth/me")
    }

    suspend fun logout() = withContext(Dispatchers.IO) {
        runCatching {
            executePostRaw("${baseUrl()}/api/v1/auth/logout", "{}")
        }
    }

    suspend fun browse(
        folder: String = "",
        query: String = "",
        filter: String = "all",
        sort: String = "recent",
        flat: Boolean = false,
        offset: Int = 0,
        limit: Int = 60,
    ): BrowseResult = withContext(Dispatchers.IO) {
        val parsed = "${baseUrl()}/api/v1/library".toHttpUrlOrNull()
            ?: throw ApiException(0, "Invalid server URL")
        val builder = parsed.newBuilder()
            .addQueryParameter("sort", sort)
            .addQueryParameter("offset", offset.toString())
            .addQueryParameter("limit", limit.toString())
        if (folder.isNotBlank()) builder.addQueryParameter("folder", folder)
        if (query.isNotBlank()) builder.addQueryParameter("q", query)
        if (filter.isNotBlank() && filter != "all") builder.addQueryParameter("filter", filter)
        if (flat) builder.addQueryParameter("flat", "1")
        executeGet(builder.build().toString())
    }

    suspend fun continueWatching(limit: Int = 20): List<MediaItem> = withContext(Dispatchers.IO) {
        val resp: ContinueResponse = executeGet("${baseUrl()}/api/v1/continue?limit=$limit")
        resp.items
    }

    suspend fun rescan() = withContext(Dispatchers.IO) {
        executePostRaw("${baseUrl()}/api/v1/library/rescan", "{}")
    }

    suspend fun mediaDetail(id: String): MediaDetailResponse = withContext(Dispatchers.IO) {
        executeGet("${baseUrl()}/api/v1/media/$id")
    }

    suspend fun updateProgress(id: String, positionSec: Double, durationSec: Double): WatchProgress =
        withContext(Dispatchers.IO) {
            @Serializable
            data class Body(
                @kotlinx.serialization.SerialName("position_sec") val positionSec: Double,
                @kotlinx.serialization.SerialName("duration_sec") val durationSec: Double,
            )
            executePost(
                "${baseUrl()}/api/v1/media/$id/progress",
                json.encodeToString(Body(positionSec, durationSec)),
            )
        }

    suspend fun setFavorite(id: String, value: Boolean): WatchProgress = withContext(Dispatchers.IO) {
        @Serializable
        data class Body(val value: Boolean)
        executePost("${baseUrl()}/api/v1/media/$id/favorite", json.encodeToString(Body(value)))
    }

    suspend fun setWatched(id: String, value: Boolean): WatchProgress = withContext(Dispatchers.IO) {
        @Serializable
        data class Body(val value: Boolean)
        executePost("${baseUrl()}/api/v1/media/$id/watched", json.encodeToString(Body(value)))
    }

    suspend fun deleteMedia(id: String): DeleteMediaResponse = withContext(Dispatchers.IO) {
        executeDelete("${baseUrl()}/api/v1/media/$id")
    }

    suspend fun trickplayInfo(id: String, durationSec: Double = 0.0): TrickplayInfo = withContext(Dispatchers.IO) {
        val suffix = if (durationSec > 0) "?duration=${durationSec.toInt()}" else ""
        executeGet("${baseUrl()}/api/v1/trickplay/$id$suffix")
    }

    suspend fun startSubtitlesRU(id: String, fromSec: Double, durationSec: Double): SubtitleResponse =
        withContext(Dispatchers.IO) {
            val from = fromSec.coerceAtLeast(0.0).toInt()
            val dur = durationSec.coerceAtLeast(0.0).toInt()
            executePost("${baseUrl()}/api/v1/subtitles/$id/ru/start?from=$from&duration=$dur", "{}")
        }

    suspend fun pollSubtitlesRU(id: String, posSec: Double): SubtitleResponse =
        withContext(Dispatchers.IO) {
            val pos = posSec.coerceAtLeast(0.0).toInt()
            executeGet("${baseUrl()}/api/v1/subtitles/$id/ru?pos=$pos")
        }

    suspend fun fetchBytes(relativeOrAbsoluteUrl: String): ByteArray = withContext(Dispatchers.IO) {
        val req = Request.Builder().url(absoluteUrl(relativeOrAbsoluteUrl)).get().build()
        httpClient.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throw ApiException(resp.code, "HTTP ${resp.code}")
            resp.body?.bytes() ?: ByteArray(0)
        }
    }

    private inline fun <reified T> executeGet(url: String): T {
        val req = Request.Builder().url(url).get().build()
        httpClient.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) throw toApiError(resp.code, raw)
            return json.decodeFromString(raw)
        }
    }

    private inline fun <reified T> executePost(url: String, bodyJson: String): T {
        val raw = executePostRaw(url, bodyJson)
        return json.decodeFromString(raw)
    }

    private fun executePostRaw(url: String, bodyJson: String): String {
        val req = Request.Builder()
            .url(url)
            .post(bodyJson.toRequestBody(jsonMediaType))
            .build()
        httpClient.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) throw toApiError(resp.code, raw)
            return raw
        }
    }

    private inline fun <reified T> executeDelete(url: String): T {
        val req = Request.Builder().url(url).delete().build()
        httpClient.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) throw toApiError(resp.code, raw)
            return json.decodeFromString(raw)
        }
    }

    private fun toApiError(code: Int, raw: String): ApiException {
        val parsed = runCatching { json.decodeFromString<ApiErrorBody>(raw).error }.getOrNull()
        val msg = parsed?.takeIf { it.isNotBlank() } ?: "HTTP $code"
        return ApiException(code, msg)
    }
}

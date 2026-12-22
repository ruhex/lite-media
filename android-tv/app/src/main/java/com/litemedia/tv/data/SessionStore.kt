package com.litemedia.tv.data

import android.content.Context
import com.litemedia.tv.domain.SessionConfig
import com.litemedia.tv.domain.SessionRepository

class SessionStore(context: Context) : SessionRepository {
    private val prefs = context.getSharedPreferences("litemedia_tv_session", Context.MODE_PRIVATE)

    override fun load(): SessionConfig {
        return SessionConfig(
            serverUrl = prefs.getString(KEY_SERVER, DEFAULT_SERVER) ?: DEFAULT_SERVER,
            username = prefs.getString(KEY_USER, "admin") ?: "admin",
            token = prefs.getString(KEY_TOKEN, "") ?: "",
        )
    }

    override fun save(config: SessionConfig) {
        prefs.edit()
            .putString(KEY_SERVER, config.normalizedBaseUrl)
            .putString(KEY_USER, config.username.trim())
            .putString(KEY_TOKEN, config.token)
            .apply()
    }

    override fun clearToken() {
        prefs.edit().remove(KEY_TOKEN).apply()
    }

    companion object {
        const val DEFAULT_SERVER = "http://localhost:8096"
        private const val KEY_SERVER = "server_url"
        private const val KEY_USER = "username"
        private const val KEY_TOKEN = "bearer_token"
    }
}

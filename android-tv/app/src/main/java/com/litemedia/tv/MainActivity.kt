package com.litemedia.tv

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.viewModels
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.viewModelScope
import coil.Coil
import coil.ImageLoader
import com.litemedia.tv.ui.connect.ConnectScreen
import com.litemedia.tv.ui.library.LibraryScreen
import com.litemedia.tv.ui.player.PlayerScreen
import com.litemedia.tv.ui.state.AppRoute
import com.litemedia.tv.ui.state.AppViewModel
import com.litemedia.tv.ui.theme.LiteColors
import com.litemedia.tv.ui.theme.LiteMediaTheme

class MainActivity : ComponentActivity() {
    private val vm: AppViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        Coil.setImageLoader(
            ImageLoader.Builder(applicationContext)
                .okHttpClient { vm.httpClient }
                .crossfade(true)
                .build(),
        )

        setContent {
            LiteMediaTheme {
                val route by vm.route.collectAsState()
                val connectState by vm.connect.collectAsState()
                val libraryState by vm.library.collectAsState()
                val libraryGridState = rememberLazyGridState()

                // Apply explicit scroll resets or folder-back scroll restorations driven by ViewModel
                LaunchedEffect(libraryState.scrollTarget.nonce) {
                    if (libraryState.scrollTarget.nonce > 0) {
                        libraryGridState.scrollToItem(
                            libraryState.scrollTarget.index,
                            libraryState.scrollTarget.offset,
                        )
                    }
                }

                when (val r = route) {
                    AppRoute.Loading -> {
                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(LiteColors.Bg),
                            contentAlignment = Alignment.Center,
                        ) {
                            CircularProgressIndicator(color = LiteColors.Text, strokeWidth = 2.5.dp)
                        }
                    }

                    AppRoute.Connect -> {
                        ConnectScreen(
                            state = connectState,
                            onServerChange = vm::updateServerUrl,
                            onUserChange = vm::updateUsername,
                            onPasswordChange = vm::updatePassword,
                            onConnect = vm::signIn,
                            onRefreshPairCode = vm::startQuickConnect,
                            onTogglePasswordMode = vm::setPasswordMode,
                        )
                    }

                    AppRoute.Library -> {
                        BackHandler(enabled = libraryState.folder.isNotEmpty() || libraryState.query.isNotEmpty()) {
                            vm.navigateUpFolder()
                        }
                        LibraryScreen(
                            state = libraryState,
                            gridState = libraryGridState,
                            thumbUrlFor = vm.libraryRepo::thumbUrl,
                            onSelectHome = vm::selectHome,
                            onSelectAllVideos = vm::selectAllVideos,
                            onSelectFilter = vm::setFilter,
                            onOpenFolder = vm::openFolder,
                            onNavigateUp = { vm.navigateUpFolder() },
                            onCycleSort = vm::cycleSort,
                            onSearchSubmit = vm::setSearch,
                            onRescan = vm::triggerRescan,
                            onLogout = vm::logout,
                            onPlayMedia = vm::openPlayer,
                            onToggleFavorite = vm::toggleFavoriteInLibrary,
                            onToggleWatched = vm::toggleWatchedInLibrary,
                            onDeleteMedia = { vm.deleteMedia(it, closePlayer = false) },
                            onRequestFocusRestore = vm::requestCardFocusRestore,
                            onLoadMore = vm::loadMore,
                            onClearToast = vm::clearToast,
                        )
                    }

                    is AppRoute.Player -> {
                        PlayerScreen(
                            initialMediaId = r.mediaId,
                            startFromZero = r.startFromZero,
                            httpClient = vm.httpClient,
                            mediaRepo = vm.mediaRepo,
                            persistScope = vm.viewModelScope,
                            onDeleteMedia = { vm.deleteMedia(it, closePlayer = true) },
                            onClose = { lastId -> vm.closePlayer(lastId) },
                        )
                    }
                }
            }
        }
    }
}

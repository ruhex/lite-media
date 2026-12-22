package com.litemedia.tv.ui.library

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.*
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.SwapVert
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.litemedia.tv.R
import com.litemedia.tv.domain.MediaItem
import com.litemedia.tv.domain.formatBytes
import com.litemedia.tv.ui.state.LibraryUiState
import com.litemedia.tv.ui.theme.LiteColors
import com.litemedia.tv.ui.theme.YtIconButton
import com.litemedia.tv.ui.theme.YtPillButton
import kotlinx.coroutines.delay

@Composable
fun LibraryScreen(
    state: LibraryUiState,
    gridState: LazyGridState,
    thumbUrlFor: (String) -> String,
    onSelectHome: () -> Unit,
    onSelectAllVideos: () -> Unit,
    onSelectFilter: (String) -> Unit,
    onOpenFolder: (String, Int, Int) -> Unit,
    onNavigateUp: () -> Unit,
    onCycleSort: () -> Unit,
    onSearchSubmit: (String) -> Unit,
    onRescan: () -> Unit,
    onLogout: () -> Unit,
    onPlayMedia: (String, Boolean) -> Unit,
    onToggleFavorite: (MediaItem) -> Unit,
    onToggleWatched: (MediaItem) -> Unit,
    onDeleteMedia: (MediaItem) -> Unit,
    onRequestFocusRestore: (String) -> Unit,
    onLoadMore: () -> Unit,
    onClearToast: () -> Unit,
) {
    var showSearch by remember { mutableStateOf(false) }
    var searchDraft by remember(state.query) { mutableStateOf(state.query) }
    var contextMenuMediaId by remember { mutableStateOf<String?>(null) }
    val restoreFocusRequester = remember { FocusRequester() }

    val contextMenuItem = remember(contextMenuMediaId, state.items, state.continueItems) {
        val id = contextMenuMediaId ?: return@remember null
        state.items.firstOrNull { it.id == id } ?: state.continueItems.firstOrNull { it.id == id }
    }

    LaunchedEffect(state.restoreFocusTick) {
        if (state.restoreFocusTick > 0 && !state.lastFocusedMediaId.isNullOrBlank()) {
            delay(80)
            runCatching { restoreFocusRequester.requestFocus() }
        }
    }

    val shouldLoadMore by remember(state.items.size, state.hasMore) {
        derivedStateOf {
            val lastVisible = gridState.layoutInfo.visibleItemsInfo.lastOrNull()?.index ?: 0
            val total = gridState.layoutInfo.totalItemsCount
            state.hasMore && total > 0 && lastVisible >= total - 12
        }
    }
    LaunchedEffect(shouldLoadMore) {
        if (shouldLoadMore) onLoadMore()
    }

    LaunchedEffect(state.toast) {
        if (state.toast != null) {
            delay(2500)
            onClearToast()
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(LiteColors.Bg),
    ) {
        Row(modifier = Modifier.fillMaxSize()) {
            LibraryNavigationRail(
                state = state,
                showSearch = showSearch,
                onToggleSearch = { showSearch = !showSearch },
                onSelectHome = {
                    showSearch = false
                    onSelectHome()
                },
                onSelectAllVideos = onSelectAllVideos,
                onSelectFilter = onSelectFilter,
                onRescan = onRescan,
                onLogout = onLogout,
            )

            Column(modifier = Modifier.weight(1f).fillMaxHeight()) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 28.dp, end = 28.dp, top = 20.dp, bottom = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    if (state.folder.isNotEmpty() || state.query.isNotEmpty()) {
                        YtIconButton(
                            icon = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = stringResource(R.string.nav_back),
                            size = 38.dp,
                            iconSize = 20.dp,
                            onClick = onNavigateUp,
                        )
                    }

                    val titleText = when {
                        state.query.isNotEmpty() -> stringResource(R.string.library_search_title, state.query)
                        state.folder.isNotEmpty() -> state.folder.substringAfterLast('/')
                        state.filter == "favorites" -> stringResource(R.string.nav_favorites)
                        state.filter == "unwatched" -> stringResource(R.string.nav_unwatched)
                        state.flat -> stringResource(R.string.nav_all_videos)
                        else -> stringResource(R.string.nav_home)
                    }
                    Text(
                        text = titleText,
                        fontSize = 22.sp,
                        fontWeight = FontWeight.Bold,
                        color = LiteColors.Text,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )

                    Text(
                        text = if (state.folder.isNotEmpty()) state.folder else stringResource(R.string.library_video_count, state.totalVideos, formatBytes(state.totalSize)),
                        fontSize = 13.sp,
                        color = LiteColors.TextMuted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f).padding(start = 4.dp),
                    )

                    YtPillButton(
                        text = sortLabel(state.sort),
                        onClick = onCycleSort,
                        leading = { Icon(Icons.Default.SwapVert, null, Modifier.size(16.dp)) },
                    )
                }

                if (showSearch) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 28.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        OutlinedTextField(
                            value = searchDraft,
                            onValueChange = { searchDraft = it },
                            placeholder = { Text(stringResource(R.string.library_search_placeholder)) },
                            singleLine = true,
                            shape = RoundedCornerShape(10.dp),
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                            keyboardActions = KeyboardActions(onSearch = { onSearchSubmit(searchDraft.trim()) }),
                            modifier = Modifier.weight(1f),
                        )
                        YtPillButton(
                            text = stringResource(R.string.library_find),
                            active = true,
                            onClick = { onSearchSubmit(searchDraft.trim()) },
                        )
                        if (state.query.isNotEmpty() || searchDraft.isNotEmpty()) {
                            YtPillButton(
                                text = stringResource(R.string.library_reset),
                                onClick = {
                                    searchDraft = ""
                                    showSearch = false
                                    onSearchSubmit("")
                                },
                            )
                        }
                    }
                }

                if (state.loading && state.items.isEmpty() && state.folders.isEmpty()) {
                    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(color = Color.White, strokeWidth = 2.5.dp)
                    }
                } else {
                    LazyVerticalGrid(
                        columns = GridCells.Adaptive(minSize = 218.dp),
                        state = gridState,
                        contentPadding = PaddingValues(start = 28.dp, end = 28.dp, top = 8.dp, bottom = 36.dp),
                        verticalArrangement = Arrangement.spacedBy(22.dp),
                        horizontalArrangement = Arrangement.spacedBy(18.dp),
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        if (!state.error.isNullOrBlank()) {
                            item(span = { GridItemSpan(maxLineSpan) }) {
                                Text(
                                    text = state.error,
                                    color = Color(0xFFFFB4AB),
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(LiteColors.ErrorBg)
                                        .padding(14.dp),
                                )
                            }
                        }

                        if (state.continueItems.isNotEmpty()) {
                            item(span = { GridItemSpan(maxLineSpan) }) {
                                SectionHeader(stringResource(R.string.library_continue))
                            }
                            item(span = { GridItemSpan(maxLineSpan) }) {
                                LazyRow(
                                    horizontalArrangement = Arrangement.spacedBy(18.dp),
                                    contentPadding = PaddingValues(vertical = 2.dp),
                                ) {
                                    items(state.continueItems, key = { "cw_${it.id}" }) { media ->
                                        MediaPosterCard(
                                            item = media,
                                            thumbUrl = thumbUrlFor(media.id),
                                            showResume = true,
                                            onClick = { onPlayMedia(media.id, false) },
                                            onLongClick = { contextMenuMediaId = media.id },
                                            modifier = Modifier.width(248.dp),
                                        )
                                    }
                                }
                            }
                        }

                        if (state.folders.isNotEmpty()) {
                            item(span = { GridItemSpan(maxLineSpan) }) {
                                SectionHeader(stringResource(R.string.library_folders), "${state.folders.size}")
                            }
                            item(span = { GridItemSpan(maxLineSpan) }) {
                                LazyRow(
                                    horizontalArrangement = Arrangement.spacedBy(14.dp),
                                    contentPadding = PaddingValues(vertical = 2.dp),
                                ) {
                                    items(state.folders, key = { "fld_${it.path}" }) { folder ->
                                        FolderCard(
                                            folder = folder,
                                            coverUrl = folder.coverId.takeIf { it.isNotBlank() }?.let(thumbUrlFor),
                                            onClick = {
                                                onOpenFolder(
                                                    folder.path,
                                                    gridState.firstVisibleItemIndex,
                                                    gridState.firstVisibleItemScrollOffset,
                                                )
                                            },
                                        )
                                    }
                                }
                            }
                        }

                        if (state.items.isNotEmpty()) {
                            item(span = { GridItemSpan(maxLineSpan) }) {
                                SectionHeader(stringResource(R.string.library_videos), "${state.totalItems}")
                            }
                            items(state.items, key = { it.id }) { media ->
                                val isRestoreTarget = media.id == state.lastFocusedMediaId
                                MediaPosterCard(
                                    item = media,
                                    thumbUrl = thumbUrlFor(media.id),
                                    showResume = false,
                                    onClick = { onPlayMedia(media.id, false) },
                                    onLongClick = { contextMenuMediaId = media.id },
                                    modifier = if (isRestoreTarget) Modifier.focusRequester(restoreFocusRequester) else Modifier,
                                )
                            }
                        } else if (state.folders.isEmpty() && !state.loading) {
                            item(span = { GridItemSpan(maxLineSpan) }) {
                                Box(
                                    modifier = Modifier.fillMaxWidth().padding(vertical = 72.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(stringResource(R.string.library_empty), color = LiteColors.TextMuted, fontSize = 15.sp)
                                }
                            }
                        }

                        if (state.loadingMore) {
                            item(span = { GridItemSpan(maxLineSpan) }) {
                                Box(
                                    modifier = Modifier.fillMaxWidth().padding(16.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    CircularProgressIndicator(
                                        color = Color.White,
                                        strokeWidth = 2.dp,
                                        modifier = Modifier.size(24.dp),
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }

        if (contextMenuItem != null) {
            MediaContextDialog(
                item = contextMenuItem,
                thumbUrl = thumbUrlFor(contextMenuItem.id),
                onResume = {
                    val id = contextMenuItem.id
                    contextMenuMediaId = null
                    onPlayMedia(id, false)
                },
                onPlayFromStart = {
                    val id = contextMenuItem.id
                    contextMenuMediaId = null
                    onPlayMedia(id, true)
                },
                onToggleFavorite = { onToggleFavorite(contextMenuItem) },
                onToggleWatched = { onToggleWatched(contextMenuItem) },
                onDelete = {
                    val target = contextMenuItem
                    contextMenuMediaId = null
                    onDeleteMedia(target)
                },
                onDismiss = {
                    val id = contextMenuItem.id
                    contextMenuMediaId = null
                    onRequestFocusRestore(id)
                },
            )
        }

        if (!state.toast.isNullOrBlank()) {
            Box(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .padding(24.dp)
                    .clip(CircleShape)
                    .background(Color(0xEE222222))
                    .padding(horizontal = 20.dp, vertical = 10.dp),
            ) {
                Text(state.toast, color = Color.White, fontSize = 13.5.sp)
            }
        }
    }
}

@Composable
private fun SectionHeader(title: String, meta: String = "") {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(text = title, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, color = LiteColors.Text)
        if (meta.isNotEmpty()) {
            Text(text = meta, fontSize = 13.sp, color = LiteColors.TextMuted)
        }
    }
}

@Composable
private fun sortLabel(sort: String): String = when (sort) {
    "name" -> stringResource(R.string.sort_name)
    "size" -> stringResource(R.string.sort_size)
    "duration" -> stringResource(R.string.sort_duration)
    else -> stringResource(R.string.sort_recent)
}

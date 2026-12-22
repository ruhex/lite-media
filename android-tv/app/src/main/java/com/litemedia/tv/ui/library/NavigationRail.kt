package com.litemedia.tv.ui.library

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.Icon
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.dp
import androidx.compose.ui.res.stringResource
import com.litemedia.tv.R
import com.litemedia.tv.ui.state.LibraryUiState
import com.litemedia.tv.ui.theme.LiteColors
import com.litemedia.tv.ui.theme.LiteMediaLogo

@Composable
fun LibraryNavigationRail(
    state: LibraryUiState,
    showSearch: Boolean,
    onToggleSearch: () -> Unit,
    onSelectHome: () -> Unit,
    onSelectAllVideos: () -> Unit,
    onSelectFilter: (String) -> Unit,
    onRescan: () -> Unit,
    onLogout: () -> Unit,
) {
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier
            .width(72.dp)
            .fillMaxHeight()
            .background(Color(0xFF0B0B0B))
            .padding(vertical = 22.dp),
    ) {
        LiteMediaLogo(size = 40.dp)

        Spacer(Modifier.height(26.dp))

        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            RailIconButton(
                icon = Icons.Default.Search,
                contentDescription = stringResource(R.string.nav_search),
                active = showSearch || state.query.isNotEmpty(),
                onClick = onToggleSearch,
            )
            RailIconButton(
                icon = Icons.Default.Home,
                contentDescription = stringResource(R.string.nav_home),
                active = state.filter == "all" && !state.flat && state.folder.isEmpty() && state.query.isEmpty(),
                onClick = onSelectHome,
            )
            RailIconButton(
                icon = Icons.Default.VideoLibrary,
                contentDescription = stringResource(R.string.nav_all_videos),
                active = state.flat && state.filter == "all",
                onClick = onSelectAllVideos,
            )
            RailIconButton(
                icon = Icons.Default.Star,
                contentDescription = stringResource(R.string.nav_favorites),
                active = state.filter == "favorites",
                onClick = { onSelectFilter("favorites") },
            )
            RailIconButton(
                icon = Icons.Default.VisibilityOff,
                contentDescription = stringResource(R.string.nav_unwatched),
                active = state.filter == "unwatched",
                onClick = { onSelectFilter("unwatched") },
            )
        }

        Spacer(Modifier.weight(1f))

        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            RailIconButton(
                icon = Icons.Default.Refresh,
                contentDescription = stringResource(R.string.nav_rescan),
                active = false,
                onClick = onRescan,
            )
            RailIconButton(
                icon = Icons.AutoMirrored.Filled.Logout,
                contentDescription = stringResource(R.string.nav_logout),
                active = false,
                onClick = onLogout,
            )
        }
    }
}

@Composable
private fun RailIconButton(
    icon: ImageVector,
    contentDescription: String,
    active: Boolean,
    onClick: () -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(if (focused) 1.12f else 1f, label = "railScale")

    Box(
        contentAlignment = Alignment.Center,
        modifier = Modifier
            .size(44.dp)
            .scale(scale)
            .clip(CircleShape)
            .background(
                when {
                    focused -> LiteColors.FocusBg
                    active -> Color(0x22FFFFFF)
                    else -> Color.Transparent
                },
            )
            .onFocusChanged { focused = it.isFocused || it.hasFocus }
            .clickable(onClick = onClick),
    ) {
        Icon(
            imageVector = icon,
            contentDescription = contentDescription,
            tint = when {
                focused -> LiteColors.FocusFg
                active -> Color.White
                else -> LiteColors.TextSecondary
            },
            modifier = Modifier.size(21.dp),
        )
    }
}

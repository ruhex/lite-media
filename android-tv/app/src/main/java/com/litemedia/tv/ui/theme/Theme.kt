package com.litemedia.tv.ui.theme

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.litemedia.tv.R

object LiteColors {
    val Bg = Color(0xFF0F0F0F)
    val Surface = Color(0xFF1A1A1A)
    val SurfaceHover = Color(0xFF282828)
    val Divider = Color(0x14FFFFFF)

    val Text = Color(0xFFF1F1F1)
    val TextSecondary = Color(0xFFAAAAAA)
    val TextMuted = Color(0xFF717171)

    val FocusBg = Color(0xFFFFFFFF)
    val FocusFg = Color(0xFF0F0F0F)

    val Red = Color(0xFFFF0033)
    val Gold = Color(0xFFFBBF24)
    val Green = Color(0xFF22C55E)
    val ErrorBg = Color(0x2EFF3B30)
}

private val LiteDarkScheme = darkColorScheme(
    primary = LiteColors.FocusBg,
    onPrimary = LiteColors.FocusFg,
    background = LiteColors.Bg,
    onBackground = LiteColors.Text,
    surface = LiteColors.Surface,
    onSurface = LiteColors.Text,
    surfaceVariant = LiteColors.SurfaceHover,
    onSurfaceVariant = LiteColors.TextSecondary,
    error = LiteColors.Red,
)

@Composable
fun LiteMediaTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = LiteDarkScheme, content = content)
}

@Composable
fun LiteMediaLogo(size: Dp = 38.dp, modifier: Modifier = Modifier) {
    Image(
        painter = painterResource(id = R.drawable.ic_launcher_foreground),
        contentDescription = "LiteMedia",
        modifier = modifier
            .size(size)
            .clip(RoundedCornerShape(10.dp)),
    )
}

@Composable
fun YtIconButton(
    icon: ImageVector,
    contentDescription: String?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    size: Dp = 42.dp,
    iconSize: Dp = 22.dp,
    tintWhenIdle: Color = LiteColors.Text,
    idleBg: Color = Color(0x1EFFFFFF),
) {
    var focused by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(if (focused) 1.12f else 1f, label = "ytBtnScale")

    Box(
        contentAlignment = Alignment.Center,
        modifier = modifier
            .size(size)
            .scale(scale)
            .clip(CircleShape)
            .background(if (focused) LiteColors.FocusBg else idleBg)
            .onFocusChanged { focused = it.isFocused || it.hasFocus }
            .clickable(onClick = onClick),
    ) {
        Icon(
            imageVector = icon,
            contentDescription = contentDescription,
            tint = if (focused) LiteColors.FocusFg else tintWhenIdle,
            modifier = Modifier.size(iconSize),
        )
    }
}

@Composable
fun YtPillButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    active: Boolean = false,
    leading: (@Composable () -> Unit)? = null,
) {
    var focused by remember { mutableStateOf(false) }
    val scale by animateFloatAsState(if (focused) 1.05f else 1f, label = "ytPillScale")
    val bg = when {
        focused -> LiteColors.FocusBg
        active -> Color(0x33FFFFFF)
        else -> Color(0x16FFFFFF)
    }
    val fg = when {
        focused -> LiteColors.FocusFg
        active -> Color.White
        else -> LiteColors.Text
    }

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        modifier = modifier
            .scale(scale)
            .clip(CircleShape)
            .background(bg)
            .onFocusChanged { focused = it.isFocused || it.hasFocus }
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 9.dp),
    ) {
        if (leading != null) {
            CompositionLocalProvider(LocalContentColor provides fg) {
                leading()
            }
        }
        Text(
            text = text,
            color = fg,
            fontSize = 13.5.sp,
            fontWeight = if (focused || active) FontWeight.SemiBold else FontWeight.Medium,
            maxLines = 1,
        )
    }
}

@Composable
fun YtMenuRow(
    text: String,
    icon: ImageVector,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    iconTint: Color? = null,
) {
    var focused by remember { mutableStateOf(false) }
    val bg = if (focused) LiteColors.FocusBg else Color(0x10FFFFFF)
    val fg = if (focused) LiteColors.FocusFg else LiteColors.Text

    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(bg)
            .onFocusChanged { focused = it.isFocused || it.hasFocus }
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 12.dp),
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (focused) LiteColors.FocusFg else (iconTint ?: LiteColors.TextSecondary),
            modifier = Modifier.size(20.dp),
        )
        Text(
            text = text,
            color = fg,
            fontSize = 14.5.sp,
            fontWeight = if (focused) FontWeight.SemiBold else FontWeight.Medium,
            maxLines = 1,
        )
    }
}

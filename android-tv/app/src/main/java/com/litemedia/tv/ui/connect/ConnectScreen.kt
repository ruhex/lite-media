package com.litemedia.tv.ui.connect

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.res.stringResource
import com.litemedia.tv.R
import com.litemedia.tv.ui.state.ConnectUiState
import com.litemedia.tv.ui.theme.LiteColors
import com.litemedia.tv.ui.theme.LiteMediaLogo
import com.litemedia.tv.ui.theme.YtPillButton

@Composable
fun ConnectScreen(
    state: ConnectUiState,
    onServerChange: (String) -> Unit,
    onUserChange: (String) -> Unit,
    onPasswordChange: (String) -> Unit,
    onConnect: () -> Unit,
    onRefreshPairCode: () -> Unit,
    onTogglePasswordMode: (Boolean) -> Unit,
) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(LiteColors.Bg)
            .padding(28.dp),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            modifier = Modifier
                .widthIn(max = 500.dp)
                .fillMaxWidth()
                .clip(RoundedCornerShape(18.dp))
                .background(LiteColors.Surface)
                .padding(28.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    LiteMediaLogo(size = 42.dp)
                    Text(
                        text = "LiteMedia",
                        fontSize = 22.sp,
                        fontWeight = FontWeight.Bold,
                        color = Color.White,
                    )
                }

                YtPillButton(
                    text = stringResource(if (state.passwordMode) R.string.connect_by_code else R.string.connect_by_password),
                    onClick = { onTogglePasswordMode(!state.passwordMode) },
                )
            }

            if (!state.passwordMode) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .background(LiteColors.Bg)
                        .padding(24.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    if (state.busy && state.pairCode.isEmpty()) {
                        CircularProgressIndicator(
                            color = Color.White,
                            strokeWidth = 2.5.dp,
                            modifier = Modifier.padding(vertical = 18.dp),
                        )
                    } else if (state.pairCode.length == 6) {
                        val formatted = "${state.pairCode.substring(0, 3)} ${state.pairCode.substring(3)}"
                        Text(
                            text = formatted,
                            fontSize = 48.sp,
                            fontWeight = FontWeight.Bold,
                            fontFamily = FontFamily.Monospace,
                            letterSpacing = 6.sp,
                            color = Color.White,
                            textAlign = TextAlign.Center,
                        )
                        val mins = state.pairExpiresSec / 60
                        val secs = state.pairExpiresSec % 60
                        Text(
                            text = "%d:%02d".format(mins, secs),
                            fontSize = 13.sp,
                            color = LiteColors.TextMuted,
                        )
                    } else {
                        Text(
                            text = stringResource(R.string.connect_code_unavailable),
                            fontSize = 15.sp,
                            color = LiteColors.TextSecondary,
                            modifier = Modifier.padding(vertical = 12.dp),
                        )
                    }
                }

                Text(
                    text = stringResource(R.string.connect_pair_hint, state.serverUrl),
                    fontSize = 13.5.sp,
                    color = LiteColors.TextSecondary,
                )

                if (!state.error.isNullOrBlank()) {
                    Text(
                        text = state.error,
                        color = Color(0xFFFFB4AB),
                        fontSize = 13.sp,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(LiteColors.ErrorBg)
                            .padding(10.dp),
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedTextField(
                        value = state.serverUrl,
                        onValueChange = onServerChange,
                        label = { Text(stringResource(R.string.connect_server)) },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Done),
                        keyboardActions = KeyboardActions(onDone = { onRefreshPairCode() }),
                        modifier = Modifier.weight(1f),
                    )
                    YtPillButton(
                        text = stringResource(R.string.connect_new_code),
                        active = true,
                        onClick = onRefreshPairCode,
                        leading = { Icon(Icons.Default.Refresh, null, Modifier.size(16.dp)) },
                    )
                }
            } else {
                OutlinedTextField(
                    value = state.serverUrl,
                    onValueChange = onServerChange,
                    label = { Text(stringResource(R.string.connect_server_address)) },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Next),
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = state.username,
                    onValueChange = onUserChange,
                    label = { Text(stringResource(R.string.connect_username)) },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = state.password,
                    onValueChange = onPasswordChange,
                    label = { Text(stringResource(R.string.connect_password)) },
                    singleLine = true,
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { onConnect() }),
                    modifier = Modifier.fillMaxWidth(),
                )

                if (!state.error.isNullOrBlank()) {
                    Text(
                        text = state.error,
                        color = Color(0xFFFFB4AB),
                        fontSize = 13.sp,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(LiteColors.ErrorBg)
                            .padding(10.dp),
                    )
                }

                YtPillButton(
                    text = stringResource(if (state.busy) R.string.connect_connecting else R.string.connect_sign_in),
                    active = true,
                    onClick = { if (!state.busy) onConnect() },
                    modifier = Modifier.align(Alignment.End),
                )
            }
        }
    }
}

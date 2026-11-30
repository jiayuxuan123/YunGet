package com.yunget.app.ui.screens

import android.webkit.CookieManager
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import com.yunget.app.data.community.CommunityApi
import com.yunget.app.data.community.NativeCommunityClient
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive

@Composable
internal fun rememberCommunityUnread(active: Boolean, refreshKey: Int = 0): Int {
    if (LocalInspectionMode.current) return 0
    val context = LocalContext.current
    val nativeClient = remember(context) { NativeCommunityClient(context) }
    var unread by remember { mutableIntStateOf(0) }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(lifecycle, active, refreshKey) {
        if (!active) return@LaunchedEffect
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            while (isActive) {
                val cookie = nativeClient.currentToken()?.let { "__Host-yunget-community=$it" }
                    ?: CookieManager.getInstance().getCookie(CommunityApi.BASE_URL)
                unread = CommunityApi.unread(cookie)
                delay(60_000)
            }
        }
    }
    return unread
}

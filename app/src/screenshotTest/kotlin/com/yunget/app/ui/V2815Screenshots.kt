package com.yunget.app.ui

import android.content.res.Configuration
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.BottomSheetDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.android.tools.screenshot.PreviewTest
import com.yunget.app.ui.components.MigrationPrepScreen
import com.yunget.app.ui.components.YunWhatsNewSheetBody
import com.yunget.app.ui.components.buildV2815WhatsNewItems
import com.yunget.app.ui.navigation.MainTab
import com.yunget.app.ui.screens.AboutScreen
import com.yunget.app.ui.screens.DownloadPreviewContent
import com.yunget.app.ui.screens.DrivePreviewContent
import com.yunget.app.ui.screens.OnboardingScreen
import com.yunget.app.ui.screens.ResolveLandingPreviewContent
import com.yunget.app.ui.screens.SettingsPreviewContent
import com.yunget.app.ui.screens.SupportBuiltinPreviewContent
import com.yunget.app.ui.theme.AppUiStyle
import com.yunget.app.ui.theme.ComposeEmptyActivityTheme

@Composable
private fun V2815Shell(tab: MainTab, dark: Boolean = false, content: @Composable () -> Unit) {
    ComposeEmptyActivityTheme(darkTheme = dark, dynamicColor = false, uiStyleOverride = AppUiStyle.MODERN) {
        Surface(color = MaterialTheme.colorScheme.background) {
            Column(Modifier.fillMaxSize()) {
                MainAppBar(tab)
                Box(Modifier.weight(1f)) { content() }
                MainBottomBar(tab) {}
            }
        }
    }
}

@Composable
private fun V2815Full(dark: Boolean = false, content: @Composable () -> Unit) {
    ComposeEmptyActivityTheme(darkTheme = dark, dynamicColor = false, uiStyleOverride = AppUiStyle.MODERN) {
        Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) { content() }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun V2815WhatsNewFrame(dark: Boolean) {
    V2815Full(dark = dark) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(if (dark) Color(0xCC0A0E16) else Color(0x66101828)),
            contentAlignment = Alignment.BottomCenter,
        ) {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp),
                color = MaterialTheme.colorScheme.surfaceContainerLow,
            ) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    BottomSheetDefaults.DragHandle()
                    YunWhatsNewSheetBody(
                        versionName = "2.8.15",
                        versionCode = 125,
                        items = buildV2815WhatsNewItems(
                            onDismiss = {},
                            onOpenSupport = {},
                            onOpenAbout = {},
                            onOpenMigrationCenter = {},
                        ),
                        onDismiss = {},
                    )
                }
            }
        }
    }
}

@PreviewTest
@Preview(name = "v2815-onboarding-welcome", widthDp = 412, heightDp = 892)
@Composable
fun V2815OnboardingWelcome() = V2815Full(dark = false) {
    OnboardingScreen(onFinish = {}, initialPage = 0, previewVersionName = "2.8.15")
}

@PreviewTest
@Preview(name = "v2815-onboarding-drives", widthDp = 412, heightDp = 892)
@Composable
fun V2815OnboardingDrives() = V2815Full(dark = false) {
    OnboardingScreen(onFinish = {}, initialPage = 1, previewVersionName = "2.8.15")
}

@PreviewTest
@Preview(name = "v2815-onboarding-engine", widthDp = 412, heightDp = 892)
@Composable
fun V2815OnboardingEngine() = V2815Full(dark = false) {
    OnboardingScreen(onFinish = {}, initialPage = 2, previewVersionName = "2.8.15")
}

@PreviewTest
@Preview(name = "v2815-onboarding-ecosystem", widthDp = 412, heightDp = 892)
@Composable
fun V2815OnboardingEcosystem() = V2815Full(dark = false) {
    OnboardingScreen(onFinish = {}, initialPage = 3, previewVersionName = "2.8.15")
}

@PreviewTest
@Preview(name = "v2815-resolve-light", widthDp = 412, heightDp = 892)
@Composable
fun V2815ResolveLight() = V2815Shell(MainTab.Resolve, dark = false) { ResolveLandingPreviewContent() }

@PreviewTest
@Preview(name = "v2815-resolve-dark", widthDp = 412, heightDp = 892, uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
fun V2815ResolveDark() = V2815Shell(MainTab.Resolve, dark = true) { ResolveLandingPreviewContent() }

@PreviewTest
@Preview(name = "v2815-drive-light", widthDp = 412, heightDp = 892)
@Composable
fun V2815DriveLight() = V2815Shell(MainTab.Drive, dark = false) { DrivePreviewContent() }

@PreviewTest
@Preview(name = "v2815-whats-new-light", widthDp = 412, heightDp = 960)
@Composable
fun V2815WhatsNewLight() = V2815WhatsNewFrame(dark = false)

@PreviewTest
@Preview(name = "v2815-whats-new-dark", widthDp = 412, heightDp = 960, uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
fun V2815WhatsNewDark() = V2815WhatsNewFrame(dark = true)

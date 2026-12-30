package com.yunget.app.ui

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.android.tools.screenshot.PreviewTest
import com.yunget.app.ui.screens.extensionhub.ExtensionDetailCardContent
import com.yunget.app.ui.screens.extensionhub.ExtensionDetailUiModel
import com.yunget.app.ui.screens.extensionhub.InstallPreviewCard
import com.yunget.app.ui.screens.extensionhub.MyProfileFilterBar
import com.yunget.app.ui.screens.extensionhub.ZeroNoiseExtensionRow
import com.yunget.app.ui.screens.extensionhub.humanizeCapability
import com.yunget.app.ui.screens.extensionhub.inspectInstallPreview
import com.yunget.app.ui.screens.extensionhub.toZeroNoiseRowModel
import com.yunget.app.ui.theme.AppUiStyle
import com.yunget.app.ui.theme.ComposeEmptyActivityTheme

@Composable
private fun ExtensionHubPreviewFrame(dark: Boolean) {
    ComposeEmptyActivityTheme(darkTheme = dark, dynamicColor = false, uiStyleOverride = AppUiStyle.MODERN) {
        Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            Column(
                modifier = Modifier.fillMaxSize().padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text(
                    text = "扩展中心",
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.Bold,
                )
                MyProfileFilterBar(selected = "", onSelect = {})
                ZeroNoiseExtensionRow(
                    model = toZeroNoiseRowModel("provider.quark", "夸克网盘", "2.1.0", "modpack", "official", true),
                    onOpenDetail = {},
                    onToggle = {},
                )
                ZeroNoiseExtensionRow(
                    model = toZeroNoiseRowModel("provider.lanzou", "蓝奏云", "2.0.3", "modpack", "official", true),
                    onOpenDetail = {},
                    onToggle = {},
                )
                ZeroNoiseExtensionRow(
                    model = toZeroNoiseRowModel("wasm.filename-sanitizer", "文件名清洗与分卷识别", "1.0.0", "official", "official", true),
                    onOpenDetail = {},
                    onToggle = {},
                )
                ZeroNoiseExtensionRow(
                    model = toZeroNoiseRowModel("provider.baidu", "百度网盘", "2.0.1", "official", "official", false),
                    onOpenDetail = {},
                    onToggle = {},
                )
                InstallPreviewCard(
                    preview = inspectInstallPreview("official-starter.ygpack"),
                    onConfirm = {},
                    onCancel = {},
                )
            }
        }
    }
}

@Composable
private fun ExtensionDetailPreviewFrame(dark: Boolean) {
    ComposeEmptyActivityTheme(darkTheme = dark, dynamicColor = false, uiStyleOverride = AppUiStyle.MODERN) {
        Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            val row = toZeroNoiseRowModel("provider.quark", "夸克网盘", "2.1.0", "modpack", "official", true)
            ExtensionDetailCardContent(
                detail = ExtensionDetailUiModel(
                    row = row,
                    technicalId = "provider.quark",
                    sha256 = "abcdef1234567890abcdef1234567890abcdef12",
                    capabilities = listOf(humanizeCapability("http"), humanizeCapability("account")),
                    canRollback = true,
                ),
                onToggleCap = {},
                onRollback = {},
                onUninstall = {},
            )
        }
    }
}

@PreviewTest
@Preview(name = "P3ExtensionHubLight", widthDp = 412, heightDp = 915, showBackground = true)
@Composable
fun P3ExtensionHubLight() = ExtensionHubPreviewFrame(dark = false)

@PreviewTest
@Preview(name = "P3ExtensionHubDark", widthDp = 412, heightDp = 915, uiMode = Configuration.UI_MODE_NIGHT_YES, showBackground = true)
@Composable
fun P3ExtensionHubDark() = ExtensionHubPreviewFrame(dark = true)

@PreviewTest
@Preview(name = "P3ExtensionDetailLight", widthDp = 412, heightDp = 640, showBackground = true)
@Composable
fun P3ExtensionDetailLight() = ExtensionDetailPreviewFrame(dark = false)

package com.yunget.app.ui

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * 打包速度与产物体积边界契约测试：
 * 防止 35 MB 的 material-icons-extended、80 语种资源表或超大未压缩 PNG 无声回流。
 */
class BuildAssetContractTest {

    private fun appDir(): File {
        val direct = File("build.gradle.kts")
        if (direct.isFile) return File(".")
        val sub = File("app/build.gradle.kts")
        if (sub.isFile) return File("app")
        error("Unable to locate app module directory from ${File(".").absolutePath}")
    }

    @Test
    fun buildGradleDoesNotReintroduceFullMaterialIconsExtended() {
        val gradleText = File(appDir(), "build.gradle.kts").readText()
        assertFalse(
            "禁止重新引入 35 MB / 11,123 类的 material-icons-extended，请按需补充本地 Extended*Icons.kt",
            gradleText.contains("material-icons-extended"),
        )
        assertTrue(
            "build.gradle.kts 必须保留 localeFilters / resourceConfigurations 语种裁剪以控制 resources.arsc 体积",
            gradleText.contains("localeFilters") || gradleText.contains("resourceConfigurations"),
        )
    }

    @Test
    fun noOversizedDrawableImagesRegression() {
        val resDir = File(appDir(), "src/main/res")
        val maxBytes = 100 * 1024L
        val oversized = resDir.walkTopDown()
            .filter { it.isFile && it.parentFile?.name?.startsWith("drawable") == true }
            .filter { it.extension.lowercase() in setOf("png", "webp", "jpg", "jpeg") }
            .filter { it.length() > maxBytes }
            .map { "${it.parentFile.name}/${it.name} (${it.length() / 1024} KB)" }
            .toList()
        assertTrue(
            "发现超过 100 KB 的 drawable 图片资源（请转为合理尺寸 WebP）：$oversized",
            oversized.isEmpty(),
        )
    }
}

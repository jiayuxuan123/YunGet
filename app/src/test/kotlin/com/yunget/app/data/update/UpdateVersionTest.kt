package com.yunget.app.data.update

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 版本比较与"检查更新"选版逻辑的回归测试。
 *
 * ## 为什么要有这些测试
 *
 * 用户实测踩到的真实故障：装了 **2.6.9** 却提示"已是最新"。
 * 根因是用了 GitHub 的 `/releases/latest` 接口 —— 它**按设计跳过预发布版**，
 * 而本项目的测试版正是预发布。于是线上"最新"返回的是旧的 2.6.7。
 *
 * 修复改成"拉列表 + 自己按版本号取最大"。这套逻辑里，
 * **版本比较**是最容易出错的一环（后缀、位数不齐、前缀 v），故重点覆盖。
 *
 * 注意：本模块用 JUnit 4，`assertTrue(message, condition)` 的**消息在前**，
 * 与 kotlin.test 相反。
 */
class UpdateVersionTest {
    @Test
    fun staleMirrorCannotHideNewRelease() {
        val old = UpdateChecker.Release("v2.8.18", "", emptyList(), "")
        val new = old.copy(tagName = "v2.8.19")
        assertEquals(new, UpdateChecker.newestRelease(old, new))
        assertEquals(new, UpdateChecker.newestRelease(new, old))
        assertEquals(new, UpdateChecker.newestRelease(new, new.copy(body = "GitHub")))
        assertEquals(new, UpdateChecker.newestRelease(new, null))
        assertEquals(new, UpdateChecker.newestRelease(null, new))
        assertNull(UpdateChecker.newestRelease(null, null))
    }


    private fun cmp(a: String, b: String) = UpdateChecker.compareVersions(a, b)

    // ---------------------------------------------------------------- 基础

    @Test
    fun majorAndMinorOrdering() {
        assertTrue("2.6.9 应大于 2.6.7", cmp("2.6.9", "2.6.7") > 0)
        assertTrue("2.6.7 应小于 2.6.9", cmp("2.6.7", "2.6.9") < 0)
        assertTrue("2.7.0 应大于 2.6.9", cmp("2.7.0", "2.6.9") > 0)
        assertTrue("3.0.0 应大于 2.99.99", cmp("3.0.0", "2.99.99") > 0)
        assertEquals("相同版本应相等", 0, cmp("2.6.9", "2.6.9"))
    }

    @Test
    fun leadingVIsOptional() {
        assertEquals("tag 带 v 前缀不应影响比较", 0, cmp("v2.6.9", "2.6.9"))
        assertTrue("v2.6.9 应大于 v2.6.7", cmp("v2.6.9", "v2.6.7") > 0)
        assertEquals("大小写 V 都应支持", 0, cmp("V2.6.9", "v2.6.9"))
    }

    @Test
    fun unevenSegmentCountsAreZeroPadded() {
        assertEquals("2.6 与 2.6.0 应相等", 0, cmp("2.6", "2.6.0"))
        assertTrue("2.6.1 应大于 2.6", cmp("2.6.1", "2.6") > 0)
        assertEquals("2 与 2.0.0 应相等", 0, cmp("2", "2.0.0"))
    }

    // ---------------------------------------------------------------- 预发布后缀
    // 本项目的高频场景：测试版叫 2.6.9-dev12 / 2.6.9-rc1

    @Test
    fun prereleaseSuffixRanksBelowPlainRelease() {
        assertTrue(
            "正式版应大于同号测试版（否则'从 dev 升正式'检测不到）",
            cmp("2.6.9", "2.6.9-dev12") > 0,
        )
        assertTrue("rc 版应小于同号正式版", cmp("2.6.9-rc1", "2.6.9") < 0)
        assertTrue("dev 与 rc 不同后缀时按字典序：dev < rc", cmp("2.6.9-dev12", "2.6.9-rc1") < 0)
    }

    @Test
    fun prereleaseCountersCompareNumerically() {
        // 字典序会把 dev9 排在 dev12 之后（"9" > "1"），必须按数值比
        assertTrue("dev12 应大于 dev9（按数值，而非字典序）", cmp("2.6.9-dev12", "2.6.9-dev9") > 0)
        assertTrue("rc10 应大于 rc2", cmp("2.6.9-rc10", "2.6.9-rc2") > 0)
        assertEquals("同号同后缀应相等", 0, cmp("2.6.9-dev12", "2.6.9-dev12"))
    }

    @Test
    fun baseNumberDominatesSuffix() {
        assertTrue("主版本更高的测试版，仍高于低版本的正式版", cmp("2.7.0-dev1", "2.6.9") > 0)
    }

    @Test
    fun calVerAndFourSegmentOrdering() {
        assertTrue("CalVer 26.12.28 应大于 2.8.22", cmp("26.12.28", "2.8.22") > 0)
        assertTrue("v26.12.28 应大于 2.8.22", cmp("v26.12.28", "2.8.22") > 0)
        assertTrue("四段 27.01.15.1 应大于 27.01.15", cmp("27.01.15.1", "27.01.15") > 0)
        assertTrue("27.01.15 应大于 27.01.15-beta.1", cmp("27.01.15", "27.01.15-beta.1") > 0)
        assertTrue("27.01.15-beta.10 应大于 27.01.15-beta.2", cmp("27.01.15-beta.10", "27.01.15-beta.2") > 0)
        assertTrue("27.01.15-beta.2 应大于 27.01.15-beta.1", cmp("27.01.15-beta.2", "27.01.15-beta.1") > 0)
        assertEquals("前导零 27.01.15 应等于 27.1.15", 0, cmp("27.01.15", "27.1.15"))
        assertEquals("build 元数据应被忽略", 0, cmp("27.01.15+build.1", "27.01.15"))
        assertEquals("预发布后的 build 元数据应被忽略", 0, cmp("27.01.15-beta.1+build.2", "27.01.15-beta.1"))
        val best = listOf("v2.8.22", "v27.01.15-beta.1", "v27.01.15.1", "v26.12.28", "v27.01.15")
            .maxWithOrNull { a, b -> cmp(a, b) }
        assertEquals("v27.01.15.1", best)
    }

    // ---------------------------------------------------------------- 选版逻辑
    // 直接验证"从一批 release 里挑出该提示用户的那一个"

    @Test
    fun picksHighestVersionRegardlessOfOrder() {
        // 模拟 GitHub 列表接口的真实返回（按发布时间倒序）
        val tags = listOf("v2.6.9", "v2.6.7", "v2.6.6", "v2.6.5")
        val best = tags.maxWithOrNull { a, b -> cmp(a, b) }
        assertEquals("应挑出版本号最大的", "v2.6.9", best)
    }

    @Test
    fun prereleaseIsPickedWhenHighest() {
        // 这正是修复前看不到 2.6.9 的场景
        val tags = listOf("v2.6.9", "v2.6.7", "v2.6.6")
        val best = tags.maxWithOrNull { a, b -> cmp(a, b) }
        assertEquals("预发布版是最高版本时应被选中（修复点）", "v2.6.9", best)
    }

    @Test
    fun outOfOrderPublicationDoesNotConfuseSelection() {
        // 补发旧版本的情形：时间顺序与版本顺序不一致，必须按版本号选
        val tags = listOf("v2.6.5", "v2.6.9", "v2.6.7")
        val best = tags.maxWithOrNull { a, b -> cmp(a, b) }
        assertEquals("应按版本号而非发布时间取最大", "v2.6.9", best)
    }

    @Test
    fun alreadyNewestYieldsNoPrompt() {
        val current = "2.6.9"
        val tags = listOf("v2.6.9", "v2.6.7")
        val best = tags.maxWithOrNull { a, b -> cmp(a, b) }!!
        assertTrue("已是最新时不应提示更新", cmp(best, current) <= 0)
    }

    @Test
    fun newerReleaseYieldsPrompt() {
        val current = "2.6.7"
        val tags = listOf("v2.6.9", "v2.6.7")
        val best = tags.maxWithOrNull { a, b -> cmp(a, b) }!!
        assertTrue("存在更高版本时应提示更新", cmp(best, current) > 0)
    }

    @Test
    fun upgradingFromDevBuildToPlainReleaseIsDetected() {
        // 从 2.6.9-dev12 升到 2.6.9 正式版
        val current = "2.6.9-dev12"
        assertTrue(
            "dev 版应能检测到同号正式版（修复前此处会判为相等而漏更新）",
            cmp("2.6.9", current) > 0,
        )
    }

    @Test
    fun upgradingFromTestBuildToPlainReleaseIsDetected() {
        // 本地测试包使用 2.7.39-test.1；后续正式包 2.7.39 必须能覆盖安装并提示更新。
        val current = "2.7.39-test.1"
        assertTrue(
            "测试包应能把同号正式版识别为更高版本",
            cmp("2.7.39", current) > 0,
        )
    }

    private fun asset(name: String) = UpdateChecker.Asset(
        name = name,
        downloadUrl = "https://example.test/$name",
    )

    private fun release(vararg names: String) = UpdateChecker.Release(
        tagName = "v2.7.24",
        body = "",
        assets = names.map(::asset),
        publishedAt = "",
    )

    @Test
    fun hotfixMustMatchDeviceAndInstalledVersion() {
        val fix = RemoteHotfix(baseVersion = "27.01.01", targetVersion = "27.01.02")
        with(RemoteConfigClient) {
            assertEquals(fix, fix.forDevice("v27.01.01"))
            assertNull(fix.forDevice("26.12.31"))
            assertNull(fix.forDevice("27.01.02"))
            assertNull(fix.copy(platform = "windows").forDevice("27.01.01"))
        }
    }

    @Test
    fun shortAbiNamesNeverMatchLongerVariants() {
        for ((short, long) in listOf("x86" to "x86_64", "armeabi" to "armeabi-v7a")) {
            val incompatible = "app-$long-release.apk"
            val exact = "app-$short-release.apk"
            val universal = "app-universal-release.apk"
            val device = listOf(short)
            assertNull(UpdateChecker.selectApk(release(incompatible), device))
            assertEquals(exact, UpdateChecker.selectApk(release(incompatible, exact), device)?.name)
            assertEquals(universal, UpdateChecker.selectApk(release(incompatible, universal), device)?.name)
        }
    }

    @Test
    fun updaterNeverSelectsOptionalKernelApk() {
        val release = release(
            "YunGet-aria2-kernel-arm64-v8a.apk",
            "YunGet-2.7.25-universal.apk",
            "YunGet-2.7.25-arm64-v8a.apk",
        )
        assertEquals("YunGet-2.7.25-arm64-v8a.apk",
            UpdateChecker.selectApk(release, listOf("arm64-v8a"))?.name)
        assertNull(UpdateChecker.selectApk(
            release("YunGet-aria2-kernel-arm64-v8a.apk"), listOf("arm64-v8a")))
    }

    @Test
    fun deviceChoosesExactAbiBeforeUniversalPackage() {
        val release = release(
            "YunGet-2.7.24-universal.apk",
            "YunGet-2.7.24-arm64-v8a.apk",
            "YunGet-2.7.24-armeabi-v7a.apk",
            "YunGet-2.7.24-x86_64.apk",
        )
        assertEquals(
            "YunGet-2.7.24-arm64-v8a.apk",
            UpdateChecker.selectApk(release, listOf("arm64-v8a"))?.name,
        )
        assertEquals(
            "YunGet-2.7.24-armeabi-v7a.apk",
            UpdateChecker.selectApk(release, listOf("armeabi-v7a"))?.name,
        )
        assertEquals(
            "YunGet-2.7.24-x86_64.apk",
            UpdateChecker.selectApk(release, listOf("x86_64"))?.name,
        )
    }

    @Test
    fun arm64DeviceCanUse32BitFallbackButNeverX8664() {
        val release = release(
            "YunGet-2.7.24-x86_64.apk",
            "YunGet-2.7.24-armeabi-v7a.apk",
        )
        assertEquals(
            "YunGet-2.7.24-armeabi-v7a.apk",
            UpdateChecker.selectApk(release, listOf("arm64-v8a"))?.name,
        )
    }

    @Test
    fun universalBridgeIsUsedWhenNoAbiMatches() {
        val release = release(
            "YunGet-2.7.24-arm64-v8a.apk",
            "YunGet-2.7.24-universal.apk",
        )
        assertEquals(
            "YunGet-2.7.24-universal.apk",
            UpdateChecker.selectApk(release, listOf("mips"))?.name,
        )
    }

    @Test
    fun singleLegacyApkRemainsSelectable() {
        val release = release("app-release.apk")
        assertEquals(
            "app-release.apk",
            UpdateChecker.selectApk(release, listOf("arm64-v8a"))?.name,
        )
    }

    @Test
    fun noPickableAssetReturnsNull() {
        val release = release("notes.txt", "checksums.txt")
        assertNull(UpdateChecker.selectApk(release, listOf("arm64-v8a")))
    }

    @Test
    fun singleMismatchedAbiApkIsRejected() {
        assertNull(
            UpdateChecker.selectApk(
                release("YunGet-2.7.55-x86_64.apk"),
                listOf("arm64-v8a", "armeabi-v7a"),
            ),
        )
        assertNull(
            UpdateChecker.selectApk(
                release("YunGet-2.7.55-arm64-v8a.apk"),
                listOf("armeabi-v7a"),
            ),
        )
        assertEquals(
            "YunGet-2.7.55-universal.apk",
            UpdateChecker.selectApk(release("YunGet-2.7.55-universal.apk"), listOf("x86_64"))?.name,
        )
    }

    @Test
    fun parseReleasesManifestHonorsPrereleaseAndExtractsSha256() {
        val validSha = "349546b350fbf5e25c4f439bb55eaefe3d5f4b4e510573dceb12907ef6a665c8"
        val json = """
            {
              "repo": "jiayuxuan123/YunGet",
              "releases": [
                {
                  "tag": "v2.7.56-rc1",
                  "name": "YunGet v2.7.56-rc1",
                  "published": "2026-12-01T09:00:00Z",
                  "prerelease": true,
                  "url": "https://github.com/jiayuxuan123/YunGet/releases/tag/v2.7.56-rc1",
                  "summary": "rc notes",
                  "assets": [
                    {
                      "name": "app-arm64-v8a-release.apk",
                      "size": 1024,
                      "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.56-rc1/app-arm64-v8a-release.apk",
                      "sha256": null
                    }
                  ]
                },
                {
                  "tag": "v2.7.55",
                  "name": "YunGet v2.7.55",
                  "published": "2026-12-01T08:14:21Z",
                  "prerelease": false,
                  "url": "https://github.com/jiayuxuan123/YunGet/releases/tag/v2.7.55",
                  "summary": "stable notes",
                  "assets": [
                    {
                      "name": "app-arm64-v8a-release.apk",
                      "size": 14871726,
                      "url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/app-arm64-v8a-release.apk",
                      "sha256": "$validSha"
                    }
                  ]
                }
              ]
            }
        """.trimIndent()

        val stableOnly = UpdateChecker.parseReleasesManifest(json, includePrerelease = false)!!
        assertEquals("v2.7.55", stableOnly.tagName)
        assertEquals("stable notes", stableOnly.body)
        assertEquals(validSha, stableOnly.assets.single().sha256)

        val withPre = UpdateChecker.parseReleasesManifest(json, includePrerelease = true)!!
        assertEquals("v2.7.56-rc1", withPre.tagName)
        assertNull(withPre.assets.single().sha256)
    }

    @Test
    fun parseGitHubReleasesHonorsPrereleaseAndExtractsDigest() {
        val validSha = "1d51194383e7d9934e20ffe580fafea51f147112b940240d5cee1f98ae909185"
        val json = """
            [
              {
                "tag_name": "v2.7.56-rc1",
                "draft": false,
                "prerelease": true,
                "published_at": "2026-12-01T09:00:00Z",
                "html_url": "https://github.com/jiayuxuan123/YunGet/releases/tag/v2.7.56-rc1",
                "body": "rc",
                "assets": []
              },
              {
                "tag_name": "v2.7.55",
                "draft": false,
                "prerelease": false,
                "published_at": "2026-12-01T08:14:21Z",
                "html_url": "https://github.com/jiayuxuan123/YunGet/releases/tag/v2.7.55",
                "body": "stable",
                "assets": [
                  {
                    "name": "app-arm64-v8a-release.apk",
                    "size": 14871726,
                    "browser_download_url": "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/app-arm64-v8a-release.apk",
                    "digest": "sha256:$validSha"
                  }
                ]
              }
            ]
        """.trimIndent()

        val stable = UpdateChecker.parseGitHubReleases(json, includePrerelease = false)!!
        assertEquals("v2.7.55", stable.tagName)
        assertEquals(validSha, stable.assets.single().sha256)

        val pre = UpdateChecker.parseGitHubReleases(json, includePrerelease = true)!!
        assertEquals("v2.7.56-rc1", pre.tagName)
    }

    @Test
    fun buildDownloadPlanPrioritizesEdgeMirrorWithGhProxyAndGitHubFallbacks() {
        val validSha = "349546b350fbf5e25c4f439bb55eaefe3d5f4b4e510573dceb12907ef6a665c8"
        val asset = UpdateChecker.Asset(
            name = "app-arm64-v8a-release.apk",
            downloadUrl = "https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/app-arm64-v8a-release.apk",
            sha256 = validSha,
        )
        val rel = UpdateChecker.Release(
            tagName = "v2.7.55",
            body = "",
            assets = listOf(asset),
            publishedAt = "",
        )
        val plan = UpdateChecker.buildDownloadPlan(rel, asset, preferGhProxy = false)
        assertEquals(
            "https://dl.yunl.us.ci/yunget/releases/download/v2.7.55/app-arm64-v8a-release.apk",
            plan.primaryUrl,
        )
        assertEquals(
            "https://cdn.gh-proxy.org/https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/app-arm64-v8a-release.apk",
            plan.fallbackUrl,
        )
        assertEquals(
            listOf("https://github.com/jiayuxuan123/YunGet/releases/download/v2.7.55/app-arm64-v8a-release.apk"),
            plan.altSources.map { it.url },
        )
        assertEquals(validSha, plan.expectedSha256)
    }
}

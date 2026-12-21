package com.yunget.app.data.download

import com.yunget.app.BuildConfig

/** Engine facts shown in the UI, dynamically synced from TurboDL/build.gradle.kts at build time. */
object EngineBuildInfo {
    val TURBO_DL_VERSION: String
        get() = BuildConfig.TURBO_DL_VERSION
    val ANDROID_RUNTIME_LABEL: String
        get() = if (NativePreview.hasPackagedCore()) "C++ 原生核心" else "JVM 兼容核心"

    val compiledNativeProtocols: List<String> get() = NativePreview.compiledProtocols()
}

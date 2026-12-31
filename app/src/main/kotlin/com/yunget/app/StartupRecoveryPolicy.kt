package com.yunget.app

/**
 * Temporary recovery candidate for 27.01.01, after two launch-crash reports.
 * Isolate the new automatic startup paths without rewriting preferences, files,
 * download state or plugin records. Re-enable individual paths only after a
 * cold-launch comparison of the signed release APK.
 */
object StartupRecoveryPolicy {
    const val ISOLATE_SEASONAL_THEME = true
    const val ISOLATE_REMOTE_CONFIG = true
    const val ISOLATE_PLUGIN_AUTOSTART = true
    const val ISOLATE_AUTOMATIC_WHATS_NEW = true
}

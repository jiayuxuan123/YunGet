package com.yunget.app

/**
 * Recovery feature gates retained for 27.01.01 troubleshooting.
 * 138 enabled these gates and was confirmed to launch on an Android 16 phone.
 * 139 restores the Android features without R8 optimization; physical launch testing remains required.
 */
object StartupRecoveryPolicy {
    const val ISOLATE_SEASONAL_THEME = false
    const val ISOLATE_REMOTE_CONFIG = false
    const val ISOLATE_PLUGIN_AUTOSTART = false
    const val ISOLATE_AUTOMATIC_WHATS_NEW = false
}

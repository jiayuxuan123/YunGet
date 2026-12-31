# Add project specific ProGuard rules here.
# You can control the set of applied configuration files using the
# proguardFiles setting in build.gradle.
#
# For more details, see
#   http://developer.android.com/guide/developing/tools/proguard.html

# If your project uses WebView with JS, uncomment the following
# and specify the fully qualified class name to the JavaScript interface
# class:
#-keepclassmembers class fqcn.of.javascript.interface.for.webview {
#   public *;
#}

# 迅雷应用内验证 WebView：保留所有 @JavascriptInterface 方法（防止 release 混淆后页面调不到桥）
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}
-keepnames class com.yunget.app.ui.login.XunleiVerifyWebViewScreen*
-keepnames class com.yunget.app.ui.login.XunleiLoginScreen*

# Room 靠反射读字段名与表结构，实体与 DAO 需保留（release 已开启 R8 混淆与资源裁剪）
-keep class * extends androidx.room.RoomDatabase
-keep @androidx.room.Entity class *
-keep @androidx.room.Dao interface *
-keepclassmembers class * {
    @androidx.room.* <methods>;
    @androidx.room.* <fields>;
}
-keepclassmembers @androidx.room.Entity class * {
    <fields>;
}

# Gopeed（gomobile 桥接）：libgojni.so 内部用 FindClass 按「类名 + 方法名」反查这些类
# （go/Seq、go/Universe$proxyerror、com/gopeed/libgopeed/*），R8 改名或裁剪会让 .so
# dlopen 之后找不到类而崩溃。规则与 AAR 自带 proguard.txt 一致。
-keep class go.** { *; }
-keep class com.gopeed.** { *; }

# TurboDL C++20 原生引擎 JNI 桥接（jni.cpp 通过 FindClass/GetMethodID 反查 NativeSnapshot 与 NativeBridge）
-keep class dev.turbodl.nativebridge.** { *; }

# QuickJS Android JNI 桥接与 TurboDL JS/解析插件扩展点
-keep class com.dokar.quickjs.** { *; }
-keep class dev.turbodl.plugin.** { *; }
-keep class dev.turbodl.core.BackendContext { *; }
-keep class dev.turbodl.core.BackendResult { *; }
-keep class dev.turbodl.core.DownloadBackend { *; }
-keep class dev.turbodl.core.DownloadRequest { *; }
-keep class dev.turbodl.core.TurboConfig { *; }

# 保留诊断堆栈可读性（Markdown 渲染库与 Room 其余工具类交由 R8 正常裁剪）
-keepattributes Signature,InnerClasses,EnclosingMethod,SourceFile,LineNumberTable,RuntimeVisibleAnnotations
-dontwarn okhttp3.**
-dontwarn okio.**
-dontwarn org.conscrypt.**
-dontwarn org.bouncycastle.**
-dontwarn org.openjsse.**
-dontwarn javax.annotation.**
-dontwarn org.codehaus.mojo.animal_sniffer.**

# Android 16 startup verifier regression (27.01.01, build 137): the optimized
# MainScreen composable contained or-int with a boxed Long reference. Build 139
# also replaced both boxed timestamp states with primitive MutableLongState.
# Exclude only this Kotlin file facade and its generated lambdas from optimization;
# allow dead-code removal, keep diagnostic names, and leave all other R8 work on.
# Remove only after a signed, optimized build has passed cold launches on Android 16.
-keep,allowshrinking class com.yunget.app.ui.MainScreenKt { *; }
-keep,allowshrinking class com.yunget.app.ui.MainScreenKt$** { *; }

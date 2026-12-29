pluginManagement {
    repositories {
        if (!System.getenv("CI").equals("true", ignoreCase = true)) {
            // 阿里云镜像：国内可直连，优先使用，避免去连被墙的 Gradle Plugin Portal
            maven { url = uri("https://maven.aliyun.com/repository/gradle-plugin") } // 镜像 Gradle Plugin Portal（KSP 插件标记在这里）
            maven { url = uri("https://maven.aliyun.com/repository/google") }         // 镜像 Google Maven
            maven { url = uri("https://maven.aliyun.com/repository/public") }          // 镜像 Maven Central 等公共仓
        }
        // 官方源（CI 海外机房直连，国内本地作为镜像回退）
        gradlePluginPortal()
        google()
        mavenCentral()
    }
}

dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        // TurboDL SDK 以 dev.turbodl:* 发布在本地 Maven（~/.m2），优先解析
        mavenLocal()
        if (!System.getenv("CI").equals("true", ignoreCase = true)) {
            maven { url = uri("https://maven.aliyun.com/repository/google") }
            maven { url = uri("https://maven.aliyun.com/repository/public") }
        }
        google()
        mavenCentral()
    }
}

rootProject.name = "YunGet"

include(":app")

// 纯 JVM 的共享内核（网盘解析/模型/任务模型）。
include(":core")

// 手机端的插件只有 JS（L1）一种形态，因此没有独立的插件打包模块 —— 原生（L2）插件的
// 打包模块 :l2-providers 与整套 dex 加载机制已随「原生插件在手机端暂时禁用」一并移除
// （后续在 Windows 端启用原生插件）。

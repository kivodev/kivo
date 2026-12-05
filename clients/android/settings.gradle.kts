// The Android app: :app shows :tv's screens on a TV and :mobile's on a phone,
// both over :platform; :benchmark measures :app on a device. Shared KMP code
// and theme generation come from ../core.
rootProject.name = "android"

dependencyResolutionManagement {
    repositories {
        google()
        mavenCentral()
    }
}

pluginManagement {
    repositories {
        gradlePluginPortal()
        google()
        mavenCentral()
    }
}

includeBuild("../core")

include(":app", ":tv", ":mobile", ":platform", ":benchmark")

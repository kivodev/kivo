// The shared Kotlin Multiplatform core for the native apps. The root project
// is KivoCore itself; :openapi is the Kotlin client generated from
// server/internal/api/openapi.yaml by `make generate` in server/; :tokens
// writes the Compose and SwiftUI themes from shared/tokens.json.
rootProject.name = "core"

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

include(":openapi", ":tokens")

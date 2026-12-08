import org.jetbrains.kotlin.gradle.plugin.mpp.apple.XCFramework
import org.jetbrains.kotlin.gradle.dsl.abi.ExperimentalAbiValidation

// KivoCore, the Kotlin Multiplatform core the native apps share: one package
// per area over :openapi. The platforms implement its small interfaces (Device,
// PlayerEngine, CastLink, BookAudio, CapabilityProbe, SecureStore, DownloadTransport). The
// download store is SQLDelight's, its schema in src/commonMain/sqldelight.
// The Apple apps get it as KivoCore.xcframework, :openapi exported with it,
// through SKIE (`./gradlew :assembleKivoCoreDebugXCFramework`, or
// Release; clients/apple/scripts/build-core.sh runs it for Xcode).
plugins {
    kotlin("multiplatform") version "2.4.0"
    kotlin("plugin.serialization") version "2.4.0"
    id("com.android.kotlin.multiplatform.library") version "9.4.1"
    id("co.touchlab.skie") version "0.10.15"
    id("app.cash.sqldelight") version "2.4.1"
    // The libraries the iPhone app links through KivoCore, with their licenses, for its Open source
    // licenses page: build/aboutlibraries/ios.json, which clients/apple/scripts/build-core.sh exports.
    id("com.mikepenz.aboutlibraries.plugin") version "15.3.0"
}

allprojects {
    group = "watch.kivo.player"
}

aboutLibraries {
    collect {
        includeTargets = true
    }
    export {
        outputFile = layout.buildDirectory.file("aboutlibraries/ios.json").get().asFile
        excludeFields.addAll("developers", "funding", "scm", "description", "organization", "website")
    }
    library {
        duplicationMode = com.mikepenz.aboutlibraries.plugin.DuplicateMode.MERGE
    }
}

val ktorVersion = "3.5.1"
val sqldelightVersion = "2.4.1"
val skieVersion = "0.10.15"

/**
 * Writes the shared display tables (shared/display: en.json, media.json, and
 * languages/: the language names and the tag aliases) into a Kotlin object
 * as JSON text, which display parses, so the tables have one source and need
 * no resource loading on any target.
 */
abstract class DisplayTables : DefaultTask() {
    @get:InputDirectory
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val tables: DirectoryProperty

    @get:OutputDirectory
    abstract val output: DirectoryProperty

    @TaskAction
    fun write() {
        fun literal(path: String) = "\"" + tables.get().file(path).asFile.readText()
            .replace("\\", "\\\\")
            .replace("\"", "\\\"")
            .replace("\$", "\\\$")
            .replace("\n", "\\n") + "\""
        val out = output.get().file("watch/kivo/player/core/display/DisplayJson.kt").asFile
        out.parentFile.mkdirs()
        out.writeText(
            buildString {
                appendLine("// Generated from shared/display by :core's displayTables task. Don't edit.")
                appendLine("package watch.kivo.player.core.display")
                appendLine()
                appendLine("internal object DisplayJson {")
                appendLine("    const val WORDS: String = ${literal("en.json")}")
                appendLine("    const val MEDIA: String = ${literal("media.json")}")
                appendLine("    const val LANGUAGES: String = ${literal("languages/en.json")}")
                appendLine("    const val LANGUAGE_ALIASES: String = ${literal("languages/aliases.json")}")
                appendLine("}")
            },
        )
    }
}

val displayTables = tasks.register<DisplayTables>("displayTables") {
    tables.set(rootDir.resolve("../../shared/display"))
    output.set(layout.buildDirectory.dir("generated/display"))
}

kotlin {
    jvmToolchain(21)
    // The public API the apps see, dumped to api/ (the JVM's and the
    // klibs', which is what reaches Swift) and checked by `check`:
    // `./gradlew :updateKotlinAbi` rewrites the dump when a change to
    // the API is meant.
    @OptIn(ExperimentalAbiValidation::class)
    abiValidation()
    jvm()
    android {
        namespace = "watch.kivo.player.core"
        compileSdk = 37
        minSdk = 26
    }
    val kivoCore = XCFramework("KivoCore")
    listOf(iosArm64(), iosSimulatorArm64(), tvosArm64(), tvosSimulatorArm64()).forEach { target ->
        target.binaries.framework {
            baseName = "KivoCore"
            // Linked into the app, so there's no framework to embed and sign.
            isStatic = true
            export(project(":openapi"))
            binaryOption("bundleId", "watch.kivo.player.core")
            kivoCore.add(this)
        }
    }

    sourceSets {
        commonMain {
            kotlin.srcDir(displayTables)
            dependencies {
                api(project(":openapi"))
                api("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.11.0")
                implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.11.0")
                implementation("io.ktor:ktor-client-websockets:$ktorVersion")
                api("androidx.datastore:datastore-preferences-core:1.2.1")
                implementation("app.cash.sqldelight:coroutines-extensions:$sqldelightVersion")
                // Marks the few functions whose default arguments Swift gets too.
                implementation("co.touchlab.skie:configuration-annotations:$skieVersion")
            }
        }
        androidMain.dependencies {
            implementation("io.ktor:ktor-client-okhttp:$ktorVersion")
        }
        appleMain.dependencies {
            implementation("io.ktor:ktor-client-darwin:$ktorVersion")
            implementation("app.cash.sqldelight:native-driver:$sqldelightVersion")
        }
        commonTest.dependencies {
            implementation(kotlin("test"))
            implementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.11.0")
            implementation("io.ktor:ktor-client-mock:$ktorVersion")
        }
        // The tests drive virtual time with runCurrent and advanceTimeBy.
        matching { it.name.endsWith("Test") }.configureEach {
            languageSettings.optIn("kotlinx.coroutines.ExperimentalCoroutinesApi")
        }
        jvmTest.dependencies {
            implementation("app.cash.sqldelight:sqlite-driver:$sqldelightVersion")
            implementation("io.ktor:ktor-client-okhttp:$ktorVersion")
            implementation("io.ktor:ktor-server-cio:$ktorVersion")
            implementation("io.ktor:ktor-server-websockets:$ktorVersion")
        }
    }
}

skie {
    analytics {
        enabled.set(false)
    }
}

sqldelight {
    databases {
        create("DownloadDatabase") {
            packageName.set("watch.kivo.player.core.downloads.db")
            // For ALTER TABLE … DROP COLUMN in a migration (SQLite 3.35: iOS 15).
            dialect("app.cash.sqldelight:sqlite-3-35-dialect:$sqldelightVersion")
        }
    }
}

// The download store is the core's own: its generated database, queries and
// rows are made internal, so they stay out of the apps' API.
tasks.withType<app.cash.sqldelight.gradle.SqlDelightTask>().configureEach {
    val generated = outputDirectory
    doLast {
        generated.get().asFileTree.matching { include("**/*.kt") }.forEach { file ->
            file.writeText(file.readText().replace(Regex("(?m)^public "), "internal "))
        }
    }
}

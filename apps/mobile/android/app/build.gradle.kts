import java.util.Properties
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    id("com.android.application")
    id("kotlin-android")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
    id("com.google.gms.google-services")
    // Observability foundation: crash symbolication + native performance metrics.
    id("com.google.firebase.crashlytics")
    id("com.google.firebase.firebase-perf")
}

// Google Maps API key is supplied at build time via local.properties (untracked):
//   MAPS_API_KEY=AIza...
// A placeholder fallback keeps the manifest merge valid for CI; the map
// surfaces fail at runtime until a real key is configured locally.
val localProperties = Properties()
val localPropertiesFile = rootProject.file("local.properties")
if (localPropertiesFile.exists()) {
    localPropertiesFile.inputStream().use { localProperties.load(it) }
}
val mapsApiKey: String = localProperties.getProperty("MAPS_API_KEY") ?: "YOUR_MAPS_API_KEY_HERE"

android {
    namespace = "com.hishumi.app"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_11
        targetCompatibility = JavaVersion.VERSION_11
        isCoreLibraryDesugaringEnabled = true
    }

    // Signing config using the debug keystore in project
    signingConfigs {
        create("hishumiDebug") {
            storeFile = file("debug.keystore")
            storePassword = "android"
            keyAlias = "androiddebugkey"
            keyPassword = "android"
        }
    }

    defaultConfig {
        applicationId = "com.hishumi.app"
        minSdk = flutter.minSdkVersion
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName

        manifestPlaceholders["MAPS_API_KEY"] = mapsApiKey
    }

    buildTypes {
        debug {
            // Side-by-side with staging/production: debug installs as
            // com.hishumi.app.dev so it never overwrites com.hishumi.app.
            // Staging (profile) and production (release) keep the base ID.
            applicationIdSuffix = ".dev"
            signingConfig = signingConfigs.getByName("hishumiDebug")
        }
        release {
            // Signing with the debug keys for now
            signingConfig = signingConfigs.getByName("hishumiDebug")
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = JvmTarget.JVM_11
    }
}

flutter {
    source = "../.."
}

dependencies {
    // Core library desugaring for flutter_local_notifications
    coreLibraryDesugaring("com.android.tools:desugar_jdk_libs:2.1.4")
}

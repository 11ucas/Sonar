plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

val alphaKeystore = providers.environmentVariable("SONAR_ANDROID_KEYSTORE")
android {
    namespace = "io.github.sonarapp"
    compileSdk = 36
    ndkVersion = "28.2.13676358"

    defaultConfig {
        applicationId = "io.github.sonarapp"
        minSdk = 33
        targetSdk = 36
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
        versionCode = providers.environmentVariable("SONAR_ANDROID_VERSION_CODE").orNull?.toInt() ?: 1
        versionName = providers.environmentVariable("SONAR_ANDROID_VERSION").orNull ?: "0.4.0-dev"
        ndk { abiFilters += listOf("arm64-v8a", "x86_64") }
    }

    signingConfigs {
        if (alphaKeystore.isPresent) {
            create("alpha") {
                storeFile = file(alphaKeystore.get())
                storePassword = providers.environmentVariable("SONAR_ANDROID_STORE_PASSWORD").get()
                keyAlias = providers.environmentVariable("SONAR_ANDROID_KEY_ALIAS").get()
                keyPassword = providers.environmentVariable("SONAR_ANDROID_KEY_PASSWORD").get()
            }
        }
    }
    buildTypes {
        release {
            signingConfig = signingConfigs.findByName("alpha")
        }
    }
    buildFeatures { compose = true }
    packaging {
        jniLibs {
            // Compress native libraries in the APK so the dual-ABI Alpha stays
            // below GitHub's 100 MB file limit; they are extracted on install.
            useLegacyPackaging = true
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}
kotlin { jvmToolchain(17) }

val sonarCore = rootProject.layout.buildDirectory.file("core/sonar.aar")
val buildSonarCore by tasks.registering(Exec::class) {
    val repo = rootProject.projectDir.parentFile
    workingDir(repo)
    inputs.files(fileTree(repo) {
        include("cmd/mobile/**", "internal/**", "plugins/**", "go.mod", "go.sum", "android/build-core.sh")
    })
    outputs.file(sonarCore)
    commandLine("bash", rootProject.file("build-core.sh"), sonarCore.get().asFile)
}
val coreFiles = files(sonarCore).builtBy(buildSonarCore)

dependencies {
    implementation(coreFiles)
    implementation(platform("androidx.compose:compose-bom:2025.10.01"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.activity:activity-compose:1.11.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-ktx:2.9.4")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.9.4")
    implementation("androidx.core:core-ktx:1.17.0")
    implementation("androidx.camera:camera-core:1.7.0")
    implementation("androidx.camera:camera-camera2:1.7.0")
    implementation("androidx.camera:camera-lifecycle:1.7.0")
    implementation("androidx.camera:camera-view:1.7.0")
    implementation("com.google.mlkit:barcode-scanning:17.3.0")
    implementation("com.google.zxing:core:3.5.4")
    testImplementation("junit:junit:4.13.2")
    androidTestImplementation("androidx.test:runner:1.7.0")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
}

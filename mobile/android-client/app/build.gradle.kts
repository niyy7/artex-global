plugins {
    id("com.android.application")
}

android {
    namespace = "com.niyy7.artexglobal"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.niyy7.artexglobal"
        minSdk = 24
        targetSdk = 35
        versionCode = 1
        versionName = "0.3.15"
    }

    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
            versionNameSuffix = "-debug"
        }
        release {
            isMinifyEnabled = false
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

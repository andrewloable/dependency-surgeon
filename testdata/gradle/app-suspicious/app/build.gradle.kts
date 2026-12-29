plugins {
    application
}

repositories {
    mavenCentral()
}

dependencyLocking {
    lockAllConfigurations()
}

dependencies {
    implementation("com.example:fmtlib:1.0.0")
}

application {
    mainClass.set("com.example.app.Main")
}

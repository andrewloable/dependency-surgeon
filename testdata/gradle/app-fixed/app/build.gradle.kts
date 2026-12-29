plugins {
    application
}

repositories {
    mavenCentral()
}

dependencyLocking {
    lockAllConfigurations()
}

application {
    mainClass.set("com.example.app.Main")
}

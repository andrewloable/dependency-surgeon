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
    compileOnly("com.example:genkit:1.0.0")
    annotationProcessor("com.example:genkit:1.0.0")
}

application {
    mainClass.set("com.example.app.Main")
}

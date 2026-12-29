# Keep line numbers for stack traces.
-keepattributes SourceFile,LineNumberTable

# Joda-Time refers to annotations of a library that is not in the app.
-dontwarn org.joda.convert.**

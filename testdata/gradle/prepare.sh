#!/usr/bin/env bash
# Builds the libraries of a copied fixture into a local folder repository, points the app to it,
# and writes the lock files anew. Works with any Gradle that finds a Java it can run on.
# Usage: prepare.sh FIXTURE_FOLDER
set -eu

if [ $# -ne 1 ] || [ ! -d "$1/app" ]; then
  echo "usage: prepare.sh FIXTURE_FOLDER" >&2
  exit 2
fi
cd "$1"
top=$(git rev-parse --show-toplevel 2>/dev/null || true)
if [ -n "$top" ] && [ -d "$top/testdata/gradle" ]; then
  echo "run prepare only on a copy outside the repository" >&2
  exit 2
fi

fixture=$PWD
bin=${JAVA_HOME:+$JAVA_HOME/bin/}
cached=gradle-home/caches/modules-2/files-2.1/com.example
repo=$fixture/repo/com/example
mkdir -p "$repo"
if [ -d "$cached" ]; then
  # Without the folders that are named after checksums.
  (cd "$cached" && find . -type f) | while read -r file; do
    version=$(dirname "$(dirname "$file")")
    mkdir -p "$repo/$version"
    cp "$cached/$file" "$repo/$version/"
  done
fi

# In the order of the names: a library comes after the one it needs.
classpath=
for folder in lib/*/*; do
  version=$(basename "$folder")
  name=$(basename "$(dirname "$folder")")
  classes=$fixture/classes/$name-$version
  mkdir -p "$classes/META-INF" "$repo/$name/$version"
  (cd "$folder" && find . -name '*.java') >sources.txt
  (cd "$folder" && "${bin}javac" -proc:none -cp "$classpath" -d "$classes" @"$fixture/sources.txt")
  cp "$folder/LICENSE" "$classes/META-INF/"
  if [ -d "$folder/META-INF" ]; then cp -r "$folder/META-INF/." "$classes/META-INF/"; fi
  "${bin}jar" cf "$repo/$name/$version/$name-$version.jar" -C "$classes" .
  "${bin}jar" cf "$repo/$name/$version/$name-$version-sources.jar" -C "$folder" .
  pom=$repo/$name/$version/$name-$version.pom
  if [ ! -f "$pom" ] && [ ! -f "${pom%.pom}.module" ]; then # app-fixed: nothing in its cache
    printf '<project><modelVersion>4.0.0</modelVersion><groupId>com.example</groupId><artifactId>%s</artifactId><version>%s</version></project>\n' "$name" "$version" >"$pom"
  fi
  classpath=$classpath${classpath:+:}$classes
done

cd app
for file in build.gradle build.gradle.kts; do
  if [ -f "$file" ]; then
    sed 's|mavenCentral()|maven { url = uri("../repo") }|' "$file" >build.tmp
    mv build.tmp "$file"
  fi
done
gradle --offline -q dependencies --write-locks

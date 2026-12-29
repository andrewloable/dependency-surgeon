#!/usr/bin/env bash
# Compiles the app of a copied fixture with the sources in its Pods folder, without pod install, and
# writes it to FIXTURE_FOLDER/build/app. Works with any Xcode or command line tools on macOS.
# Usage: build.sh FIXTURE_FOLDER
set -eu

if [ $# -ne 1 ] || [ ! -d "$1/app" ]; then
  echo "usage: build.sh FIXTURE_FOLDER" >&2
  exit 2
fi
cd "$1"
top=$(git rev-parse --show-toplevel 2>/dev/null || true)
if [ -n "$top" ] && [ -d "$top/testdata/cocoapods" ]; then
  echo "run build only on a copy outside the repository" >&2
  exit 2
fi

fixture=$PWD
objects=$fixture/build/objects
include=$fixture/build/include
modules=$fixture/build/modules
cache=$fixture/build/cache
rm -rf build
mkdir -p "$objects" "$include" "$modules" "$cache"
objc=(-fobjc-arc -fmodules "-fmodules-cache-path=$cache" -I "$include")
swift=(-module-cache-path "$cache" -I "$modules" -Xcc -I -Xcc "$include")

# compile NAME MODULE FOLDER SWIFT_OPTION...: compiles the Swift and Objective-C files in the folder.
compile() {
  local name=$1 module=$2 folder=$3 file list=()
  shift 3
  while IFS= read -r file; do
    xcrun clang "${objc[@]}" -c "$file" -o "$objects/$name-$(basename "$file").o"
  done < <(find "$folder" -name '*.m' | sort)
  while IFS= read -r file; do list+=("$file"); done < <(find "$folder" -name '*.swift' | sort)
  if [ ${#list[@]} -gt 0 ]; then
    xcrun swiftc "${swift[@]}" "$@" -module-name "$module" -wmo -c "${list[@]}" -o "$objects/$name.o"
  fi
}

# In the order of the names: a pod comes after the one it needs.
for map in "app/Pods/Target Support Files"/*/*.modulemap; do
  [ -f "$map" ] || continue
  name=$(basename "$map" .modulemap)
  # The module can have another name than the pod.
  module=$(sed -n 's/^framework module \([^ ]*\) .*/\1/p' "$map")
  headers=$(find "app/Pods/$name" -name '*.h' | sort)
  if [ -n "$headers" ]; then
    mkdir "$include/$module"
    while IFS= read -r file; do cp "$file" "$include/$module/"; done <<<"$headers"
    printf 'module %s {\n  umbrella "."\n  export *\n}\n' "$module" >"$include/$module/module.modulemap"
  fi
  compile "$name" "$module" "app/Pods/$name" -parse-as-library -emit-module -emit-module-path "$modules/$module.swiftmodule"
done

rm -rf build/source
mkdir build/source
cp -r app/App build/source/
if [ -d app/ThirdParty ]; then cp -r app/ThirdParty build/source/; fi
bridge=()
if [ -f app/App/App-Bridging-Header.h ]; then bridge=(-import-objc-header app/App/App-Bridging-Header.h); fi
compile App App build/source ${bridge[@]+"${bridge[@]}"}
xcrun swiftc "$objects"/*.o -framework Foundation -o build/app

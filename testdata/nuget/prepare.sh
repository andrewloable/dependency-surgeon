#!/usr/bin/env bash
# Packs the libraries of a copied fixture into a local feed, then restores and builds the app.
# Usage: prepare.sh FIXTURE_FOLDER
set -eu

if [ $# -ne 1 ] || [ ! -d "$1/app" ]; then
  echo "usage: prepare.sh FIXTURE_FOLDER" >&2
  exit 2
fi
cd "$1"
top=$(git rev-parse --show-toplevel 2>/dev/null || true)
if [ -n "$top" ] && [ -d "$top/testdata/nuget" ]; then
  echo "run prepare only on a copy outside the repository" >&2
  exit 2
fi

# Build for the SDK in use: the files for another framework would have to be downloaded.
sdk=$(dotnet --version)
for project in app/*.csproj lib*/*/*.csproj; do
  sed "s|<TargetFramework>net8.0<|<TargetFramework>net${sdk%%.*}.0<|" "$project" >project.tmp
  mv project.tmp "$project"
done

# The libraries are restored from the feed too, never from the network.
mkdir -p feed
sed -e 's|"../feed"|"feed"|' -e 's|"packages" />|"app/packages" />|' app/nuget.config >nuget.config
# In the order of the names: a library comes after the one it needs.
for project in lib*/*/*.csproj; do
  dotnet pack "$project" -o feed -v q --nologo
done
dotnet restore app --force-evaluate -v q --nologo
dotnet build app --no-restore -v q --nologo

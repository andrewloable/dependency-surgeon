# Packs the libraries of a copied fixture into a local feed, then restores and builds the app.
# Usage: prepare.ps1 FIXTURE_FOLDER
param([string]$Fixture)
$ErrorActionPreference = 'Stop'

if (-not $Fixture -or -not (Test-Path -LiteralPath (Join-Path $Fixture 'app') -PathType Container)) {
    [Console]::Error.WriteLine('usage: prepare.ps1 FIXTURE_FOLDER')
    exit 2
}

function Invoke-Dotnet {
    dotnet @args
    if ($LASTEXITCODE -ne 0) { throw "dotnet $($args[0]) failed" }
}

Push-Location -LiteralPath $Fixture
try {
    $top = git rev-parse --show-toplevel 2>$null
    if ($top -and (Test-Path -LiteralPath (Join-Path $top 'testdata/nuget'))) {
        [Console]::Error.WriteLine('run prepare only on a copy outside the repository')
        exit 2
    }

    # The libraries are restored from the feed too, never from the network.
    New-Item -ItemType Directory -Force feed | Out-Null
    (Get-Content -Raw app/nuget.config).Replace('"../feed"', '"feed"').Replace('"packages" />', '"app/packages" />') |
        Set-Content -NoNewline nuget.config
    # In the order of the names: a library comes after the one it needs.
    Get-ChildItem -Path 'lib*/*/*.csproj' | Sort-Object FullName | ForEach-Object {
        Invoke-Dotnet pack $_.FullName -o feed -v q --nologo
    }
    Invoke-Dotnet restore app --force-evaluate -v q --nologo
    Invoke-Dotnet build app --no-restore -v q --nologo
}
finally {
    Pop-Location
}

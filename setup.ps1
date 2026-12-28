<#
.SYNOPSIS
dependency-surgeon installer for Windows, PowerShell 7 (macOS and Linux: setup.sh).

.DESCRIPTION
Copies the skill into the skills folders of the agents, for the current user or for the git
project in the current folder. It never commits, and uses the network only with -Upgrade and
-Helper download. Run it again after an upgrade: the installs are copies.
Exit codes: 0 done, 2 wrong usage, 3 a target exists that is not ours, 4 no helper installed.

.PARAMETER Project
Install into the git project in the current folder, instead of for the current user.

.PARAMETER Hosts
Comma list of claude, codex, gemini, cursor, opencode, other.

.PARAMETER Upgrade
Run git pull --ff-only in the clone, then install again.

.PARAMETER Name
Install under another folder name (default: dependency-surgeon).

.PARAMETER Force
Replace a target that is not a dependency-surgeon install.

.PARAMETER Helper
The helper program "surgeon", put into bin/ of the clone: none (default), build (needs go), or
download (the released program; checks its checksum and, when gh is installed, where it was
built). The environment variable DEPENDENCY_SURGEON_RELEASE_BASE replaces the address of the
released files, by another address or by a folder. It is for testing and mirrors.

.PARAMETER Help
Show this text.

.EXAMPLE
pwsh -File setup.ps1
Installs for the current user.

.EXAMPLE
pwsh -File setup.ps1 -Project
Installs into the git project in the current folder.
#>
[CmdletBinding()] # without this, unknown options are ignored silently
param(
    [switch]$Project,
    [string]$Hosts = "claude,codex,gemini,cursor,opencode",
    [switch]$Upgrade,
    [string]$Name = "dependency-surgeon",
    [switch]$Force,
    [string]$Helper = "none",
    [switch]$Help
)
$ErrorActionPreference = "Stop"

function Stop-Setup([string]$Message, [int]$Code = 2) {
    [Console]::Error.WriteLine("setup.ps1: $Message")
    exit $Code
}

# The item at a path, also when it is a broken link; nothing when there is none.
function Get-Entry([string]$Path) { Get-Item -LiteralPath $Path -Force -ErrorAction Ignore }

# The path with every link in it followed.
function Get-RealPath([string]$Path) {
    $real = [IO.Path]::GetPathRoot($Path)
    foreach ($part in $Path.Substring($real.Length).Split([IO.Path]::DirectorySeparatorChar)) {
        $real = Join-Path $real $part
        $item = Get-Entry $real
        if ($item.LinkType -in "SymbolicLink", "Junction") {
            $real = Get-RealPath $item.ResolveLinkTarget($true).FullName
        }
    }
    $real
}

# True when the target may be written: it does not exist, or it is an earlier install.
function Test-Ours([string]$Target) {
    if (-not (Get-Entry $Target)) { return $true }
    $file = Join-Path $Target "SKILL.md"
    (Test-Path -LiteralPath $file -PathType Leaf) -and
        [bool](@(Get-Content -LiteralPath $file) -cmatch '^name: dependency-surgeon\s*$')
}

# Deletes a target. Of a link only the link goes, not what it points at.
function Remove-Target([string]$Target) {
    $item = Get-Entry $Target
    if (-not $item) { return }
    if ($item.LinkType -in "SymbolicLink", "Junction") { $item.Delete() }
    else { Remove-Item -LiteralPath $Target -Recurse -Force }
}

$repository = "andrewloable/dependency-surgeon"
$workflow = "$repository/.github/workflows/release.yml"

# Builds or downloads the helper into bin/ of the clone. Nothing unchecked stays on disk.
function Install-Helper([string]$Mode, [string]$Version) {
    function Stop-Helper([string]$Why) { Stop-Setup "${Why}: the helper was not installed" 4 }
    $os = $IsWindows ? "windows" : $IsMacOS ? "darwin" : "linux"
    $arch = @{ X64 = "amd64"; Arm64 = "arm64" }["$([Runtime.InteropServices.RuntimeInformation]::OSArchitecture)"]
    if (-not $arch) { Stop-Setup "there is no released helper for this processor" }
    $end = $IsWindows ? ".exe" : ""
    $file = "surgeon-$os-$arch$end"
    $tmp = (New-Item -ItemType Directory (Join-Path ([IO.Path]::GetTempPath()) "surgeon-$([guid]::NewGuid())")).FullName
    $new = Join-Path $tmp $file
    $names = "CGO_ENABLED", "GOENV", "GOWORK", "GOFLAGS", "GOAMD64", "GOARM64", "GOEXPERIMENT", "GOFIPS140", "GOOS", "GOARCH"
    $save = @{}
    try {
        if ($Mode -eq "build") {
            if (-not (Get-Command go -ErrorAction Ignore)) { Stop-Setup "-Helper build needs go, see https://go.dev/dl/" }
            # The same settings as in tools/build-helper.sh.
            foreach ($n in $names) { $save[$n] = [Environment]::GetEnvironmentVariable($n); Set-Item "env:$n" $null }
            $env:CGO_ENABLED = "0"; $env:GOENV = "off"; $env:GOWORK = "off"; $env:GOFLAGS = "-mod=readonly"
            Push-Location (Join-Path $source "scripts/go")
            try { go build -trimpath -buildvcs=false -ldflags "-s -w -buildid= -X main.version=$Version" -o $new . }
            finally { Pop-Location }
            if ($LASTEXITCODE) { Stop-Helper "the build failed" }
        } else {
            $from = $env:DEPENDENCY_SURGEON_RELEASE_BASE
            if (-not $from) { $from = "https://github.com/$repository/releases/download/v$Version" }
            if (-not (Test-Path -LiteralPath $from -PathType Container) -and $from -notlike "https://*") { Stop-Helper "$from is no folder and no https address" }
            "  getting $file from $from"
            foreach ($f in $file, "SHA256SUMS") {
                try {
                    if (Test-Path -LiteralPath $from -PathType Container) { Copy-Item -LiteralPath (Join-Path $from $f) (Join-Path $tmp $f) }
                    else { Invoke-WebRequest "$from/$f" -OutFile (Join-Path $tmp $f) }
                } catch { Stop-Helper "$f could not be fetched from $from" }
            }
            $want = @(Get-Content -LiteralPath (Join-Path $tmp "SHA256SUMS") | Where-Object { ($_ -split " +")[1] -ceq $file } | ForEach-Object { ($_ -split " +")[0] })
            if ($want.Count -ne 1 -or (Get-FileHash -LiteralPath $new -Algorithm SHA256).Hash -ne $want[0]) { Stop-Helper "checksum mismatch" }
            "  checksum: correct. It proves an intact download, not who made the file"
            if (Get-Command gh -ErrorAction Ignore) {
                $null = gh attestation verify $new --repo $repository --signer-workflow $workflow
                if ($LASTEXITCODE) { Stop-Helper "gh could not confirm where the file was built (it needs a login: gh auth login)" }
                "  origin: built by the release workflow of $repository"
            } else {
                "  origin: not checked. With the program gh: gh attestation verify $PSScriptRoot/bin/surgeon$end --repo $repository --signer-workflow $workflow"
            }
        }
        if (-not $IsWindows) { chmod +x $new }
        $got = try { "$(& $new version)".Trim() } catch { "none" }
        if ($got -cne $Version) { Stop-Helper "it reports version '$got', not $Version" }
        $bin = Join-Path $PSScriptRoot "bin"
        $null = New-Item -ItemType Directory -Force $bin
        Move-Item -LiteralPath $new (Join-Path $bin "surgeon$end") -Force
        "  helper: $(Join-Path $bin "surgeon$end")"
        if ($PSScriptRoot -ne (Join-Path $HOME ".dependency-surgeon")) {
            "  the clone is not in ~/.dependency-surgeon, so set DEPENDENCY_SURGEON_HELPER to that path"
        }
    } finally {
        foreach ($n in $save.Keys) { Set-Item "env:$n" $save[$n] }
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction Ignore
    }
}

if ($Help) { Get-Help $PSCommandPath -Detailed; exit 0 }

if ($Helper -cnotin "none", "build", "download") { Stop-Setup "unknown helper mode '$Helper': use none, build or download" }

# The name becomes a folder that is deleted and created again: one plain path segment only.
# A dot at the end is refused because Windows drops it and would use another folder.
if ($Name -notmatch '^[A-Za-z0-9_-][A-Za-z0-9._-]*\z' -or $Name.EndsWith(".")) {
    Stop-Setup "invalid name '$Name': use letters, digits, dot, dash and underscore, no dot at the start or end"
}
# Typed at a prompt, a,b is a list, which PowerShell joins with spaces.
$hostList = $Hosts -split '[, ]'
foreach ($h in $hostList) {
    if ($h -cnotin "claude", "codex", "gemini", "cursor", "opencode", "other") { Stop-Setup "unknown host: '$h'" }
}
$source = Join-Path $PSScriptRoot "dependency-surgeon"
if (-not (Test-Path -LiteralPath (Join-Path $source "SKILL.md") -PathType Leaf)) {
    Stop-Setup "the skill folder is incomplete: dependency-surgeon/SKILL.md is missing"
}
$version = Join-Path $source "VERSION"

if ($Project) {
    $base = (Get-Location).ProviderPath
    if (-not (Get-Entry (Join-Path $base ".git"))) { Stop-Setup "-Project must be run in the root of a git project" }
    $folders = @(".agents/skills")
    if ("claude" -in $hostList) { $folders += ".claude/skills" }
} else {
    $base = $HOME
    if (-not $base -or -not (Test-Path -LiteralPath $base -PathType Container)) { Stop-Setup "the home folder does not exist" }
    $folders = @()
    if ("claude" -in $hostList) { $folders += ".claude/skills" }
    # The other four agents all read this folder.
    if ($hostList -match '^(codex|gemini|cursor|opencode)$') { $folders += ".agents/skills" }
}
$targets = @(foreach ($f in $folders) { [IO.Path]::GetFullPath("$base/$f/$Name") })

if ($Upgrade) {
    "installed version: $(Get-Content -LiteralPath $version)"
    git -C $PSScriptRoot pull --ff-only
    if ($LASTEXITCODE) { exit $LASTEXITCODE }
    "new version: $(Get-Content -LiteralPath $version)"
}

# Check all targets before the first write.
$realSource = Get-RealPath $source
$foreign = $false
foreach ($target in $targets) {
    $inside = (Get-RealPath $target) + [IO.Path]::DirectorySeparatorChar
    if ($realSource.StartsWith($inside, [StringComparison]::OrdinalIgnoreCase)) {
        Stop-Setup "$target holds the source of this install; clone it somewhere else" 3
    }
    if (-not $Force -and -not (Test-Ours $target)) {
        [Console]::Error.WriteLine("$target exists and is not a dependency-surgeon install")
        $foreign = $true
    }
}
if ($foreign) { Stop-Setup "nothing was written; use -Force to replace it" 3 }

"dependency-surgeon $(Get-Content -LiteralPath $version -ErrorAction Ignore), $($Project ? 'project' : 'global') install:"
$done = @()
foreach ($target in $targets) {
    # A linked parent folder can make the target the source, or a copy made just now.
    $real = Get-RealPath $target
    # The copy that a project commits must not be a link.
    $linked = $Project -and -not $done -and (Get-Entry $target).LinkType
    if (-not $linked -and ($real -eq $realSource -or $real -in $done)) { "  $target (already in place)"; continue }
    Remove-Target $target
    $null = New-Item -ItemType Directory -Force (Split-Path $target)
    Copy-Item -LiteralPath $source -Destination $target -Recurse -Force
    Remove-Target (Join-Path $target ".git")
    $done += Get-RealPath $target
    "  $target"
}

if ($Project) {
    if ("other" -in $hostList) {
        $line = "When asked to remove, reduce or vendor dependencies, or to check vendored code for security fixes, read .agents/skills/$Name/SKILL.md and follow it exactly."
        $agentsFile = Join-Path $base "AGENTS.md"
        $text = (Test-Path -LiteralPath $agentsFile) ? [IO.File]::ReadAllText($agentsFile) : ""
        if (-not $text.Contains($line)) { [IO.File]::AppendAllText($agentsFile, "`n## dependency-surgeon`n`n$line`n") }
        "  AGENTS.md has the pointer"
    }
    $written = @($folders -replace "/.*") + @("AGENTS.md" | Where-Object { "other" -in $hostList })
    "Nothing was committed. next: git add $written"
} else {
    if ("other" -in $hostList) { "  other: agents without skill support need -Project -Hosts other" }
}
if ($Helper -eq "none") {
    "The helper program was not touched. To get it: -Helper build (needs go) or -Helper download"
} else {
    Install-Helper $Helper (Get-Content -LiteralPath $version -Raw).Trim()
}
"To start, ask your agent: `"Use dependency-surgeon to audit this project's dependencies`""
exit 0

# Tests of setup.ps1. They use temp folders only and never the real home folder.
# Run: pwsh -NoProfile -File tests/test-setup.ps1
$ErrorActionPreference = "Stop"

$here = Split-Path $PSScriptRoot
$tmp = Join-Path ([IO.Path]::GetTempPath()) "setup-test-$PID"
$name = "dependency-surgeon"
$script:failed = 0
$script:count = 0

# Runs a script with the fake home folder and returns its output; the exit code is in $LASTEXITCODE.
function Invoke-Child([string]$File, [string[]]$Options) {
    $save = $env:HOME, $env:USERPROFILE, $env:HOMEDRIVE, $env:HOMEPATH
    try {
        $env:HOME = $env:USERPROFILE = $script:userHome
        if ($IsWindows) { $env:HOMEDRIVE = $script:userHome.Substring(0, 2); $env:HOMEPATH = $script:userHome.Substring(2) }
        pwsh -NoProfile -File $File @Options 2>&1 | Out-String
    } finally {
        $env:HOME, $env:USERPROFILE, $env:HOMEDRIVE, $env:HOMEPATH = $save
    }
}

# Starts from a fresh fake repository, home and project folder, then runs the test.
function Test-Case([string]$Case, [scriptblock]$Body, [string]$HomeName = "home") {
    $script:count++
    $script:problem = ""
    $root = Join-Path $tmp $script:count
    $script:userHome = Join-Path $root $HomeName
    $script:repo = Join-Path $root "repo"
    $script:skills = Join-Path $script:userHome ".claude/skills"
    $project = Join-Path $root "project"
    $null = New-Item -ItemType Directory -Force $script:userHome, "$project/.git", "$($script:repo)/$name"
    Copy-Item "$here/setup.ps1" $script:repo
    Set-Content "$($script:repo)/$name/VERSION" "0.1.0"
    Set-Content "$($script:repo)/$name/SKILL.md" "---`nname: dependency-surgeon`n---"
    Set-Location $project
    try { & $Body } catch { $script:problem += "; $_" }
    if ($script:problem) { "not ok $Case$($script:problem)"; $script:failed = 1 } else { "ok $Case" }
}
function Setup([int]$Want, [string[]]$Options) {
    $script:out = Invoke-Child "$repo/setup.ps1" $Options
    if ($LASTEXITCODE -ne $Want) { $script:problem += "; exit code $LASTEXITCODE, want ${Want}: $($script:out)" }
}
function Yes($Value, [string]$What) { if (-not $Value) { $script:problem += "; failed: $What" } }
function Has([string]$Path) { Yes (Test-Path $Path) "exists $Path" }
function Lacks([string]$Path) { Yes (-not (Test-Path $Path)) "does not exist $Path" }
function Put([string]$Path, [string]$Text) {
    $null = New-Item -ItemType Directory -Force (Split-Path $Path)
    Set-Content $Path $Text
}

try {
    # The installer deletes folders below the home folder, so prove first that it sees the fake one.
    $script:userHome = Join-Path $tmp "home"
    $null = New-Item -ItemType Directory -Force $script:userHome
    Set-Content "$tmp/home.ps1" '$HOME'
    $seen = (Invoke-Child "$tmp/home.ps1").Trim()
    if ($seen -ne $script:userHome) { throw "the child process sees a home folder outside the temp folder; no test was run" }
    "ok home-is-fake"

    # --- names ---
    $bad = [ordered]@{
        "name-empty" = ""; "name-dot" = "."; "name-dotdot" = ".."; "name-parent-path" = "../skills"
        "name-slash" = "a/b"; "name-space" = "my skill"; "name-leading-dot" = ".hidden"; "name-trailing-dot" = "other-skill."
    }
    foreach ($case in $bad.Keys) {
        Test-Case $case {
            Put "$skills/other-skill/file.txt" "keep"
            Setup 2 "-Force", "-Name", $bad[$case]
            Has "$skills/other-skill/file.txt"
            Lacks "$userHome/.agents"
        }
    }
    Test-Case "name-plain-ok" {
        Setup 0 "-Name", "my-skill_2.0", "-Hosts", "claude"
        Has "$skills/my-skill_2.0/SKILL.md"
    }

    # --- global install ---
    $globalAll = {
        Setup 0
        foreach ($d in ".claude", ".agents") { Has "$userHome/$d/skills/$name/SKILL.md" }
        foreach ($d in ".codex", ".gemini", ".config", ".cursor") { Lacks "$userHome/$d" }
    }
    Test-Case "global-all" $globalAll
    Test-Case "home-with-space" $globalAll "my home"
    Test-Case "home-with-brackets" { Setup 0; Yes (Test-Path -LiteralPath "$skills/$name/SKILL.md") "installed" } "my[1]home"
    Test-Case "global-shared-alone" {
        foreach ($h in "codex", "gemini", "cursor", "opencode") {
            if (Test-Path "$userHome/.agents") { Remove-Item "$userHome/.agents" -Recurse -Force }
            Setup 0 "-Hosts", $h
            Has "$userHome/.agents/skills/$name/SKILL.md"
            foreach ($d in ".claude", ".codex", ".gemini", ".config", ".cursor") { Lacks "$userHome/$d" }
        }
    }
    Test-Case "global-host-subset" {
        Setup 0 "-Hosts", "claude"
        Has "$skills/$name/SKILL.md"
        foreach ($d in ".agents", ".codex") { Lacks "$userHome/$d" }
    }
    Test-Case "global-idempotent" {
        $null = New-Item -ItemType Directory "$repo/$name/.git"
        Setup 0
        Setup 0
        Yes ("$(Get-ChildItem "$skills/$name" -Force -Name)" -eq "SKILL.md VERSION") "same files, no .git, no nested copy"
        Yes ((Get-FileHash "$skills/$name/SKILL.md").Hash -eq (Get-FileHash "$repo/$name/SKILL.md").Hash) "same content"
    }

    # --- targets that exist ---
    Test-Case "foreign-refused" {
        Put "$skills/$name/mine.txt" "mine"
        Setup 3
        Yes $out.Contains("exists and is not a dependency-surgeon install") "message"
        Has "$skills/$name/mine.txt"
        Lacks "$userHome/.agents/skills"
    }
    Test-Case "foreign-forced" {
        Put "$skills/$name/mine.txt" "mine"
        Setup 0 "-Force"
        Has "$skills/$name/SKILL.md"
        Lacks "$skills/$name/mine.txt"
    }
    Test-Case "own-replaced" {
        Put "$skills/$name/old.txt" "old"
        Copy-Item "$repo/$name/SKILL.md" "$skills/$name"
        Setup 0
        Has "$skills/$name/SKILL.md"
        Lacks "$skills/$name/old.txt"
    }
    Test-Case "target-is-file" {
        Put "$skills/$name" "mine"
        Setup 3
        Yes (Test-Path "$skills/$name" -PathType Leaf) "file kept"
    }
    # A junction needs no special rights on Windows.
    $link = $IsWindows ? "Junction" : "SymbolicLink"
    Test-Case "target-is-link-elsewhere" {
        Put "$userHome/precious/file.txt" "keep"
        $null = New-Item -ItemType Directory -Force $skills
        $null = New-Item -ItemType $link -Path "$skills/$name" -Target "$userHome/precious"
        Setup 3
        Has "$userHome/precious/file.txt"
        Setup 0 "-Force"
        Has "$skills/$name/SKILL.md"
        Has "$userHome/precious/file.txt"
        Lacks "$userHome/precious/SKILL.md"
    }
    Test-Case "target-is-link-to-source" {
        $null = New-Item -ItemType Directory -Force $skills
        $null = New-Item -ItemType $link -Path "$skills/$name" -Target "$repo/$name"
        Setup 0
        Yes $out.Contains("already in place") "message"
        Has "$repo/$name/SKILL.md"
    }
    Test-Case "project-link-to-source" {
        $null = New-Item -ItemType Directory -Force ".agents/skills"
        $null = New-Item -ItemType $link -Path ".agents/skills/$name" -Target "$repo/$name"
        Setup 0 "-Project", "-Hosts", "codex"
        Yes (-not (Get-Item ".agents/skills/$name").LinkType) "a real copy"
        Has ".agents/skills/$name/SKILL.md"
        Has "$repo/$name/SKILL.md"
    }
    Test-Case "project-linked-folders" {
        $null = New-Item -ItemType Directory -Force ".agents/skills", ".claude"
        $null = New-Item -ItemType $link -Path ".claude/skills" -Target "$PWD/.agents/skills"
        Setup 0 "-Project", "-Hosts", "claude"
        Setup 0 "-Project", "-Hosts", "claude"
        Has ".agents/skills/$name/SKILL.md"
        Lacks ".agents/skills/$name/$name"
    }
    Test-Case "source-inside-target" {
        $null = New-Item -ItemType Directory -Force $skills
        Move-Item $repo "$skills/$name"
        $script:repo = "$skills/$name"
        Setup 3 "-Force"
        Has "$repo/$name/SKILL.md"
    }

    # --- project install ---
    $projectAll = {
        Setup 0 "-Project"
        Has ".agents/skills/$name/SKILL.md"
        Has ".claude/skills/$name/SKILL.md"
        foreach ($f in ".cursor", ".opencode", "AGENTS.md") { Lacks $f }
    }
    Test-Case "project-all" {
        . $projectAll
        . $projectAll
        Yes $out.Contains("git add .agents .claude") "git add line"
    }
    $sentence = "read .agents/skills/$name/SKILL.md and follow it exactly"
    Test-Case "project-other-once" {
        Setup 0 "-Project", "-Hosts", "other"
        Setup 0 "-Project", "-Hosts", "other"
        Yes (@(Select-String $sentence AGENTS.md -SimpleMatch).Count -eq 1) "pointer once"
    }
    Test-Case "project-other-keeps-content" {
        Set-Content AGENTS.md "keep me"
        Setup 0 "-Project", "-Hosts", "other"
        $lines = Get-Content AGENTS.md
        Yes ($lines[0] -eq "keep me") "old line"
        Yes ($lines -match $sentence) "pointer"
    }
    Test-Case "project-foreign-refused" {
        Put ".claude/skills/$name/mine.txt" "mine"
        Setup 3 "-Project"
        Has ".claude/skills/$name/mine.txt"
        Lacks ".agents"
    }
    Test-Case "project-not-git" {
        Remove-Item .git -Force
        Setup 2 "-Project"
        Yes (-not (Get-ChildItem -Force)) "nothing written"
    }
    Test-Case "project-no-commit" {
        Remove-Item .git -Force
        git init -q .
        . $projectAll
        git rev-parse -q --verify HEAD
        Yes ($LASTEXITCODE -ne 0) "no commit"
        Yes (-not (git diff --cached --name-only)) "nothing staged"
    }

    # --- the helper program ---
    # A fake gh comes first on the PATH, so that no test uses the network. GH_RESULT is its answer.
    $savedPath = $env:PATH
    $null = New-Item -ItemType Directory -Force "$tmp/fake", "$tmp/stub"
    if ($IsWindows) { Set-Content "$tmp/fake/gh.cmd" "@exit /b %GH_RESULT%" }
    else { Set-Content "$tmp/fake/gh" "#!/bin/sh`nexit `$GH_RESULT"; chmod +x "$tmp/fake/gh" }
    $env:PATH = "$tmp/fake" + [IO.Path]::PathSeparator + $env:PATH
    $env:GH_RESULT = "0"

    Test-Case "helper-none-default" { Setup 0; Yes ($out -match "-Helper download") "says how"; Lacks "$repo/bin" }
    Test-Case "helper-unknown-mode" { Setup 2 "-Helper", "fast"; Lacks "$userHome/.claude" }
    Test-Case "helper-no-network-by-default" {
        Yes (@(Select-String -Path "$here/setup.ps1" "Invoke-WebRequest|Invoke-RestMethod|curl").Count -eq 1) "one place"
    }
    if (Get-Command go -ErrorAction Ignore) {
        # The stand-in for a released helper prints the version it was built with.
        $exe = $IsWindows ? ".exe" : ""
        $file = "surgeon-$(go env GOHOSTOS)-$(go env GOHOSTARCH)$exe"
        Set-Content "$tmp/stub/go.mod" "module stub`n`ngo 1.22"
        Set-Content "$tmp/stub/main.go" "package main`n`nimport `"fmt`"`n`nvar version string`n`nfunc main() { fmt.Println(version) }"
        Push-Location "$tmp/stub"
        foreach ($v in "0.1.0", "0.0.0") { go build -ldflags "-X main.version=$v" -o "../helper-$v$exe" . }
        Pop-Location
        # A case with a release folder that holds the stand-in; $Change breaks something in it.
        function Download([string]$Case, [int]$Want, [string]$Says, [scriptblock]$Change = {}, [string]$Version = "0.1.0") {
            Test-Case $Case {
                $release = Join-Path (Split-Path $repo) "release"
                $null = New-Item -ItemType Directory $release
                Copy-Item "$tmp/helper-$Version$exe" "$release/$file"
                Set-Content "$release/SHA256SUMS" "$((Get-FileHash "$release/$file").Hash.ToLower())  $file"
                . $Change
                $env:DEPENDENCY_SURGEON_RELEASE_BASE = $release
                $before = @(Get-ChildItem ([IO.Path]::GetTempPath()) -Filter "surgeon-*").Count
                Setup $Want "-Helper", "download"
                Yes ($out -match $Says) "says '$Says'"
                Yes (@(Get-ChildItem ([IO.Path]::GetTempPath()) -Filter "surgeon-*").Count -eq $before) "temp folder is gone"
                if ($Want) { Lacks "$repo/bin" } else { Yes ((& "$repo/bin/surgeon$exe" version) -eq "0.1.0") "runs" }
            }
        }
        Download "helper-download-good" 0 "origin: built by"
        Download "helper-download-bad-checksum" 4 "checksum mismatch: the helper was not installed" { Set-Content "$release/SHA256SUMS" "$("0" * 64)  $file" }
        Download "helper-download-missing-sums-line" 4 "checksum mismatch" { Set-Content "$release/SHA256SUMS" "$("0" * 64)  other" }
        Download "helper-download-duplicate-sums-lines" 4 "checksum mismatch" { Add-Content "$release/SHA256SUMS" "$("0" * 64)  $file" }
        Download "helper-download-announces-custom-base" 0 ([regex]::Escape("getting $file from ")) {}
        Download "helper-download-missing-file" 4 "could not be fetched" { Remove-Item "$release/$file" }
        Download "helper-download-wrong-version" 4 "0\.0\.0" {} "0.0.0"
        $env:GH_RESULT = "1"
        Download "helper-download-bad-origin" 4 "could not confirm"
        $env:GH_RESULT = "0"
        Test-Case "helper-build" {
            Copy-Item "$here/$name/scripts" "$repo/$name/scripts" -Recurse
            Setup 0 "-Helper", "build"
            Yes ((& "$repo/bin/surgeon$exe" version) -eq "0.1.0") "runs"
        }
    } else { "skip helper-download and helper-build: go is not installed" }
    $env:PATH = $savedPath
    Remove-Item env:GH_RESULT, env:DEPENDENCY_SURGEON_RELEASE_BASE -ErrorAction Ignore

    # --- options ---
    Test-Case "unknown-option" { Setup 1 "-Bogus"; Lacks "$userHome/.claude" }
    Test-Case "unknown-host" { Setup 2 "-Hosts", "claude,notanagent"; Lacks "$userHome/.claude" }
    Test-Case "help" {
        Setup 0 "-Help"
        foreach ($o in "Project", "Hosts", "Upgrade", "Name", "Force", "Helper", "Help") { Yes ($out -match "(?m)^\s+-$o\b") "names -$o" }
        Lacks "$userHome/.claude"
    }
    Test-Case "incomplete-source" {
        Remove-Item "$repo/$name/SKILL.md"
        Setup 2
        Lacks "$userHome/.claude"
    }
} finally {
    Set-Location $here
    Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction Ignore
}
exit $script:failed

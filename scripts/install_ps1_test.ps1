# install_ps1_test.ps1 - black-box test of install.ps1 with PowerShell 7 on
# Linux (CI) or Windows: a local fake update server (HttpListener), a
# temporary APPDATA/LOCALAPPDATA, fake archivum.exe files. On Linux the
# Windows-only parts (Start menu, PATH, Apps entry) are skipped by the
# installer itself. Usage: pwsh -NoProfile -File scripts/install_ps1_test.ps1
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$installer = Join-Path $root "install.ps1"
$T = Join-Path ([System.IO.Path]::GetTempPath()) ("ps1test-" + [guid]::NewGuid().ToString("N"))
$upd = Join-Path $T "upd"
New-Item -ItemType Directory -Force -Path $upd, (Join-Path $T "appdata"), (Join-Path $T "local") | Out-Null
$script:failures = 0
function Test-Case([string]$Name, [scriptblock]$Condition) {
    if (& $Condition) { Write-Output "ok    $Name" } else { Write-Output "FAIL  $Name"; $script:failures++ }
}

# ---------- fake update server ----------
$port = Get-Random -Minimum 20000 -Maximum 60000
$server = Start-Job -ScriptBlock {
    $dir = $using:upd
    $port = $using:port
    $l = [System.Net.HttpListener]::new()
    $l.Prefixes.Add("http://127.0.0.1:$port/")
    $l.Start()
    while ($true) {
        $c = $l.GetContext()
        $rel = $c.Request.Url.AbsolutePath.TrimStart("/").Replace("/", [System.IO.Path]::DirectorySeparatorChar)
        $f = Join-Path $dir $rel
        if ($rel -and (Test-Path -LiteralPath $f -PathType Leaf)) {
            $b = [System.IO.File]::ReadAllBytes($f)
            $c.Response.ContentType = "application/octet-stream"
            $c.Response.OutputStream.Write($b, 0, $b.Length)
        } else {
            $c.Response.StatusCode = 404
        }
        $c.Response.Close()
    }
}
$base = "http://127.0.0.1:$port"
for ($i = 0; $i -lt 50; $i++) {
    try { Invoke-WebRequest -Uri "$base/none" -UseBasicParsing -TimeoutSec 2 | Out-Null } catch {
        if ($_.Exception.Response) { break }
    }
    Start-Sleep -Milliseconds 200
}

function Get-Sha([string]$Path) { (Get-FileHash -Algorithm SHA256 -LiteralPath $Path).Hash.ToLowerInvariant() }

# Publish VERSION [-BadSha] [-BadSize] [-OtherHost]: the server's /latest answer
function Publish([string]$Version, [switch]$BadSha, [switch]$BadSize, [switch]$OtherHost) {
    $d = Join-Path $upd $Version
    New-Item -ItemType Directory -Force -Path $d | Out-Null
    $exe = Join-Path $d "archivum-windows-amd64.exe"
    Set-Content -LiteralPath $exe -Value "#!/bin/sh`necho `"`$*`" >> '$T/calls'`n# archivum $Version" -NoNewline
    $ps1 = Join-Path $d "archivum-install.ps1"
    Set-Content -LiteralPath $ps1 -Value ((Get-Content -Raw -LiteralPath $installer) + "`n# from the update server $Version`n") -NoNewline
    $exeSha = Get-Sha $exe
    $exeSize = (Get-Item -LiteralPath $exe).Length
    if ($BadSha) { $exeSha = "0" * 64 }
    if ($BadSize) { $exeSize = $exeSize + 1 }
    $exeUrl = "/$Version/archivum-windows-amd64.exe"
    if ($OtherHost) { $exeUrl = "https://evil.example/archivum.exe" }
    $latest = @{
        app = "archivum"; version = $Version; tag = "v$Version"
        assets = @(
            @{ name = "archivum-windows-amd64.exe"; size = $exeSize; sha256 = $exeSha; url = $exeUrl },
            @{ name = "archivum-install.ps1"; size = (Get-Item -LiteralPath $ps1).Length; sha256 = (Get-Sha $ps1); url = "/$Version/archivum-install.ps1" }
        )
    }
    $latest | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $upd "latest")
}

$env:APPDATA = Join-Path $T "appdata"
$env:LOCALAPPDATA = Join-Path $T "local"
$env:ARCHIVUM_UPDATES_URL = $base
$installDir = Join-Path $env:LOCALAPPDATA "Programs/archivum"
$exe = Join-Path $installDir "archivum.exe"
$copy = Join-Path $installDir "install.ps1"
function Invoke-Installer([string[]]$Arguments, [string]$Stdin = "") {
    $out = if ($Stdin) { $Stdin | pwsh -NoProfile -File $installer @Arguments 2>&1 } else { pwsh -NoProfile -File $installer @Arguments 2>&1 }
    return ($out | Out-String)
}
function Get-Installed { if (Test-Path -LiteralPath $exe) { Get-Content -Raw -LiteralPath $exe } else { "" } }

try {
    # ---------- install / update ----------
    Publish "0.7.0"
    $out = Invoke-Installer @()
    Test-Case "install from the update server" { (Get-Installed) -match "archivum 0.7.0" -and $out -match "Installed archivum 0.7.0" }
    Test-Case "installer copy kept next to the program" { (Test-Path -LiteralPath $copy) -and (Get-Content -Raw $copy) -notmatch "from the update server" }
    Test-Case "non-Windows: Windows entries skipped with a note" { $out -match "Not on Windows" }

    $out = Invoke-Installer @()
    Test-Case "same version: already up to date" { $out -match "already installed and up to date" }

    Publish "0.8.0"
    $out = Invoke-Installer @()
    Test-Case "running it again updates" { (Get-Installed) -match "archivum 0.8.0" -and -not (Test-Path -LiteralPath "$exe.old") }

    Publish "0.9.0" -BadSha
    $out = Invoke-Installer @()
    Test-Case "checksum mismatch refused, old version kept" { $out -match "Checksum mismatch" -and (Get-Installed) -match "archivum 0.8.0" }
    Test-Case "no leftover download" { -not (Get-ChildItem -Path $installDir -Filter "*.download") }

    Publish "0.9.0" -BadSize
    $out = Invoke-Installer @()
    Test-Case "size mismatch refused" { $out -match "Checksum mismatch" -and (Get-Installed) -match "archivum 0.8.0" }

    Publish "0.9.0" -OtherHost
    $out = Invoke-Installer @()
    Test-Case "file on another host refused" { $out -match "another host" -and (Get-Installed) -match "archivum 0.8.0" }

    $env:ARCHIVUM_UPDATES_URL = "http://example.invalid/updates/v1/archivum"
    $out = Invoke-Installer @()
    Test-Case "plain http to a remote host refused" { $out -match "Only https" }
    $env:ARCHIVUM_UPDATES_URL = "off"
    $out = Invoke-Installer @()
    Test-Case "no update server: points at -Local" { $out -match "Use -Local" }
    $env:ARCHIVUM_UPDATES_URL = $base

    Remove-Item -LiteralPath (Join-Path $upd "latest")
    $out = Invoke-Installer @()
    Test-Case "no release: clear error" { $out -match "Could not read the latest release" }

    $own = Join-Path $T "own.exe"
    Set-Content -LiteralPath $own -Value "#!/bin/sh`n# archivum own build" -NoNewline
    $out = Invoke-Installer @("-Local", $own)
    Test-Case "-Local installs a file you built" { (Get-Installed) -match "own build" }

    $out = Invoke-Installer @("-Purge")
    Test-Case "-Purge without -Uninstall refused" { $out -match "only works with -Uninstall" }

    $out = Invoke-Installer @("-Status")
    Test-Case "-Status shows the install" { $out -match [regex]::Escape($exe) }

    # ---------- uninstall ----------
    New-Item -ItemType Directory -Force -Path (Join-Path $env:APPDATA "archivum"), (Join-Path $env:LOCALAPPDATA "archivum/backups") | Out-Null
    Set-Content -LiteralPath (Join-Path $env:LOCALAPPDATA "archivum/backups/b.tar.gz") -Value "x"
    Publish "1.0.0"
    Invoke-Installer @() | Out-Null
    if (-not $IsWindows) { chmod +x $exe }
    $out = Invoke-Installer @("-Uninstall")
    Test-Case "uninstall gives curseforge:// links back first" { (Test-Path "$T/calls") -and (Get-Content -Raw "$T/calls") -match "curseforge-links off" }
    Test-Case "uninstall removes the program folder" { -not (Test-Path -LiteralPath $installDir) }
    Test-Case "uninstall keeps settings and backups" { Test-Path -LiteralPath (Join-Path $env:LOCALAPPDATA "archivum/backups/b.tar.gz") }

    Invoke-Installer @() | Out-Null
    $out = Invoke-Installer @("-Uninstall", "-Purge") "n"
    Test-Case "-Purge answered no keeps backups" { Test-Path -LiteralPath (Join-Path $env:LOCALAPPDATA "archivum/backups/b.tar.gz") }
    Invoke-Installer @() | Out-Null
    $out = Invoke-Installer @("-Uninstall", "-Purge") "y"
    Test-Case "-Purge answered yes deletes settings and backups" {
        -not (Test-Path -LiteralPath (Join-Path $env:LOCALAPPDATA "archivum")) -and -not (Test-Path -LiteralPath (Join-Path $env:APPDATA "archivum"))
    }

    # ---------- one-line install (irm | iex) ----------
    Publish "1.1.0"
    $out = pwsh -NoProfile -Command "Get-Content -Raw -LiteralPath '$installer' | Invoke-Expression" 2>&1 | Out-String
    Test-Case "piped install (iex): program installed" { (Get-Installed) -match "archivum 1.1.0" }
    Test-Case "piped install: installer copy comes from the release" { (Test-Path -LiteralPath $copy) -and (Get-Content -Raw $copy) -match "from the update server 1.1.0" }
    $out = pwsh -NoProfile -Command "& ([scriptblock]::Create((Get-Content -Raw -LiteralPath '$installer'))) -Uninstall" 2>&1 | Out-String
    Test-Case "scriptblock form passes options (-Uninstall)" { -not (Test-Path -LiteralPath $installDir) }
} finally {
    Stop-Job $server -ErrorAction SilentlyContinue
    Remove-Job $server -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $T -Recurse -Force -ErrorAction SilentlyContinue
}

Write-Output ""
if ($script:failures) { Write-Output "$($script:failures) test(s) failed"; exit 1 }
Write-Output "all tests passed"

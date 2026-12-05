<#
.SYNOPSIS
    Install, update and remove archivum on Windows (per user, no admin).

.DESCRIPTION
    One-line install (PowerShell):
        irm https://releases.archivum.occuria.com.br/updates/v1/archivum/latest/archivum-install.ps1 | iex

    The same line updates an existing install. With options:
        & ([scriptblock]::Create((irm <url above>))) -Uninstall

    Releases come from archivum's public update server (no account, no
    token; $env:ARCHIVUM_UPDATES_URL overrides it, "off" = none). The
    download is checked against the server's size and SHA-256 before it is
    installed.

    What it installs (all under your user profile):
        %LOCALAPPDATA%\Programs\archivum\archivum.exe   the program
        %LOCALAPPDATA%\Programs\archivum\install.ps1    this script (for uninstall)
        Start menu entry "archivum", the folder added to your user PATH (for
        the command line), an entry in Settings > Apps.
    Your settings (%APPDATA%\archivum) and backups (%LOCALAPPDATA%\archivum)
    are only removed by -Uninstall -Purge, after asking.

    New versions: the archivum tray app checks once a day and notifies you;
    install them from the app (Settings > General) or by running this again.

.PARAMETER Uninstall
    Remove the program, its Start menu entry, PATH entry, Apps entry, its
    start-with-Windows entry and its curseforge:// link handler.

.PARAMETER Purge
    With -Uninstall: also delete settings and ALL backups (asks first).

.PARAMETER Local
    Install this archivum.exe (e.g. one you built) instead of downloading.

.PARAMETER Status
    Show what is installed and where.
#>
[CmdletBinding()]
param(
    [switch]$Uninstall,
    [switch]$Purge,
    [string]$Local = "",
    [switch]$Status
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"   # Windows PowerShell 5.1 downloads crawl with the progress bar
if ($PSVersionTable.PSEdition -eq "Desktop") {
    # Windows PowerShell 5.1 may still default to TLS 1.0/1.1.
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
}

$Asset = "archivum-windows-amd64.exe"
# ($env:X = "" deletes X in PowerShell, so "off" turns the server off.)
$UpdatesUrl = if ($env:ARCHIVUM_UPDATES_URL -eq "off") { "" } elseif ($env:ARCHIVUM_UPDATES_URL) { $env:ARCHIVUM_UPDATES_URL } else { "https://releases.archivum.occuria.com.br/updates/v1/archivum" }
$OnWindows = [System.Environment]::OSVersion.Platform -eq "Win32NT"
$InstallDir = if ($env:ARCHIVUM_INSTALL_DIR) { $env:ARCHIVUM_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\archivum" }
$Exe = Join-Path $InstallDir "archivum.exe"
$InstallerCopy = Join-Path $InstallDir "install.ps1"
$ConfigDir = Join-Path $env:APPDATA "archivum"
$DataDir = Join-Path $env:LOCALAPPDATA "archivum"
$UninstallKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\archivum"
$RunKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"

function Write-Step([string]$Message) { Write-Information "==> $Message" -InformationAction Continue }

function Get-StartMenuShortcut {
    if (-not $OnWindows) { return $null }
    Join-Path ([Environment]::GetFolderPath("Programs")) "archivum.lnk"
}

# ---------- release information ----------
function Assert-SafeUrl([System.Uri]$Url, [System.Uri]$Base) {
    if ($Url.Scheme -ne $Base.Scheme -or $Url.Authority -ne $Base.Authority) {
        throw "The update server pointed to another host ($($Url.Authority)): refused."
    }
    $local = $Url.Host -eq "localhost" -or $Url.Host -eq "127.0.0.1"
    if ($Url.Scheme -ne "https" -and -not ($Url.Scheme -eq "http" -and $local)) {
        throw "Only https downloads are accepted ($Url)."
    }
}

# Get-LatestRelease: the server's /latest -> @{ Version; Files = @{ name = @{ Url; Size; Sha256 } } }
function Get-LatestRelease {
    if (-not $UpdatesUrl) { throw "No update server set (ARCHIVUM_UPDATES_URL is off). Use -Local <file>." }
    $base = [System.Uri]"$UpdatesUrl/latest"
    Assert-SafeUrl $base $base
    try {
        $latest = Invoke-RestMethod -Uri $base -UseBasicParsing -TimeoutSec 30
    } catch {
        throw "Could not read the latest release from $UpdatesUrl (offline, or no release yet): $($_.Exception.Message)"
    }
    if ($latest.version -notmatch '^\d+\.\d+\.\d+(-(alpha|beta|rc)(\.\d+)?)?$') {
        throw "The update server sent an unexpected version: '$($latest.version)'."
    }
    $files = @{}
    foreach ($a in $latest.assets) {
        if ($a.sha256 -notmatch '^[0-9a-f]{64}$') { continue }
        $url = [System.Uri]::new($base, [string]$a.url)
        Assert-SafeUrl $url $base
        $files[[string]$a.name] = @{ Url = $url; Size = [int64]$a.size; Sha256 = [string]$a.sha256 }
    }
    if (-not $files.ContainsKey($Asset)) { throw "The latest release ($($latest.version)) has no $Asset." }
    @{ Version = [string]$latest.version; Files = $files }
}

function Get-Sha256([string]$Path) { (Get-FileHash -Algorithm SHA256 -LiteralPath $Path).Hash.ToLowerInvariant() }

# Save-Checked FILEINFO OUT: download, keep only when size and SHA-256 match
function Save-Checked($File, [string]$Out) {
    $tmp = "$Out.download"
    try {
        Invoke-WebRequest -Uri $File.Url -OutFile $tmp -UseBasicParsing -TimeoutSec 600
    } catch {
        Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue
        throw "Download failed ($($File.Url)): $($_.Exception.Message)"
    }
    $size = (Get-Item -LiteralPath $tmp).Length
    if (($File.Size -gt 0 -and $size -ne $File.Size) -or (Get-Sha256 $tmp) -ne $File.Sha256) {
        Remove-Item -LiteralPath $tmp -Force
        throw "Checksum mismatch for $(Split-Path -Leaf $Out): not installed."
    }
    Move-Item -LiteralPath $tmp -Destination $Out -Force
}

# ---------- install pieces ----------
function Install-Binary([string]$Source) {
    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    if (Test-Path -LiteralPath $Exe) {
        # A running archivum.exe can't be overwritten but can be renamed;
        # archivum deletes archivum.exe.old when it starts.
        $old = "$Exe.old"
        Remove-Item -LiteralPath $old -Force -ErrorAction SilentlyContinue
        Move-Item -LiteralPath $Exe -Destination $old -Force
        try {
            Copy-Item -LiteralPath $Source -Destination $Exe -Force
        } catch {
            Move-Item -LiteralPath $old -Destination $Exe -Force
            throw
        }
        Remove-Item -LiteralPath $old -Force -ErrorAction SilentlyContinue
    } else {
        Copy-Item -LiteralPath $Source -Destination $Exe -Force
    }
}

function Save-Installer($Release) {
    # Keep this script next to the program, for -Uninstall from Settings > Apps.
    if ($PSCommandPath -and (Test-Path -LiteralPath $PSCommandPath)) {
        if ((Resolve-Path -LiteralPath $PSCommandPath).Path -ne $InstallerCopy) {
            Copy-Item -LiteralPath $PSCommandPath -Destination $InstallerCopy -Force
        }
    } elseif ($Release -and $Release.Files.ContainsKey("archivum-install.ps1")) {
        try { Save-Checked $Release.Files["archivum-install.ps1"] $InstallerCopy }
        catch { Write-Warning "Could not keep a copy of the installer: $($_.Exception.Message)" }
    }
}

function Add-AppEntry {
    if (-not $OnWindows) { return }
    # Start menu
    $lnk = Get-StartMenuShortcut
    $shell = New-Object -ComObject WScript.Shell
    $s = $shell.CreateShortcut($lnk)
    $s.TargetPath = $Exe
    $s.WorkingDirectory = $InstallDir
    $s.Description = "Back up, restore and sync World of Warcraft settings and addons"
    $s.IconLocation = "$Exe,0"
    $s.Save()
    # User PATH, so `archivum status` etc. work in a terminal
    $path = [Environment]::GetEnvironmentVariable("Path", "User")
    $parts = @(); if ($path) { $parts = $path.Split(";") | Where-Object { $_ } }
    if ($parts -notcontains $InstallDir) {
        [Environment]::SetEnvironmentVariable("Path", (($parts + $InstallDir) -join ";"), "User")
        Write-Step "Added $InstallDir to your PATH (open a new terminal to use it)"
    }
    # Settings > Apps
    New-Item -Path $UninstallKey -Force | Out-Null
    $values = @{
        DisplayName     = "archivum"
        Publisher       = "archivum"
        InstallLocation = $InstallDir
        DisplayIcon     = $Exe
        UninstallString = "powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$InstallerCopy`" -Uninstall"
    }
    foreach ($k in $values.Keys) { Set-ItemProperty -Path $UninstallKey -Name $k -Value $values[$k] }
    Set-ItemProperty -Path $UninstallKey -Name NoModify -Value 1 -Type DWord
    Set-ItemProperty -Path $UninstallKey -Name NoRepair -Value 1 -Type DWord
}

function Remove-AppEntry {
    [CmdletBinding(SupportsShouldProcess)]
    param()
    if (-not $OnWindows -or -not $PSCmdlet.ShouldProcess("Start menu, PATH, Apps and start-with-Windows entries", "Remove")) { return }
    $lnk = Get-StartMenuShortcut
    Remove-Item -LiteralPath $lnk -Force -ErrorAction SilentlyContinue
    $path = [Environment]::GetEnvironmentVariable("Path", "User")
    if ($path) {
        $parts = $path.Split(";") | Where-Object { $_ -and $_ -ne $InstallDir }
        [Environment]::SetEnvironmentVariable("Path", ($parts -join ";"), "User")
    }
    Remove-Item -Path $UninstallKey -Recurse -Force -ErrorAction SilentlyContinue
    Remove-ItemProperty -Path $RunKey -Name "archivum" -ErrorAction SilentlyContinue   # start with Windows
}

# ---------- commands ----------
function Invoke-Install([string]$LocalFile) {
    if (-not $OnWindows) { Write-Warning "Not on Windows: Start menu, PATH and Apps entries are skipped." }
    $work = Join-Path ([System.IO.Path]::GetTempPath()) ("archivum-" + [guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Force -Path $work | Out-Null
    try {
        $release = $null
        if ($LocalFile) {
            if (-not (Test-Path -LiteralPath $LocalFile -PathType Leaf)) { throw "-Local needs an existing file: $LocalFile" }
            Install-Binary (Resolve-Path -LiteralPath $LocalFile).Path
            Write-Step "Installed $LocalFile to $Exe"
        } else {
            $release = Get-LatestRelease
            $file = $release.Files[$Asset]
            if ((Test-Path -LiteralPath $Exe) -and (Get-Sha256 $Exe) -eq $file.Sha256) {
                Write-Step "archivum $($release.Version) is already installed and up to date."
            } else {
                $download = Join-Path $work "archivum.exe"
                Save-Checked $file $download
                Install-Binary $download
                Write-Step "Installed archivum $($release.Version) to $Exe"
            }
        }
        Save-Installer $release
        Add-AppEntry
        Write-Step "Done. Open archivum from the Start menu."
        Write-Step "New versions: the tray app tells you; install them in Settings > General or run this again."
    } finally {
        Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
    }
}

function Confirm-Purge {
    $answer = Read-Host "Delete them? [y/N]"
    return $answer -match '^[yY]'
}

function Invoke-Uninstall([bool]$DeleteData) {
    Write-Step "Removing archivum"
    if (Test-Path -LiteralPath $Exe) {
        # Give curseforge:// links back to the previous handler first.
        try { & $Exe curseforge-links off *> $null } catch { Write-Verbose "curseforge-links off: $($_.Exception.Message)" }
    }
    Get-Process -Name "archivum" -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -and $_.Path -like "$InstallDir*" } |
        Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 500
    Remove-AppEntry
    Remove-Item -LiteralPath $InstallDir -Recurse -Force -ErrorAction SilentlyContinue
    if (Test-Path -LiteralPath $InstallDir) { Write-Warning "Could not remove everything in $InstallDir (still open?)." }
    Write-Step "Program, Start menu entry, PATH entry, Apps entry and start-with-Windows entry removed."
    if ($DeleteData) {
        Write-Warning "-Purge deletes your settings ($ConfigDir) AND ALL BACKUPS ($DataDir)."
        Write-Warning "Backups in your game folder (WTF) and in a second backup folder you picked are not touched."
        if (Confirm-Purge) {
            Remove-Item -LiteralPath $ConfigDir, $DataDir -Recurse -Force -ErrorAction SilentlyContinue
            Write-Step "Settings and backups deleted."
        } else {
            Write-Step "Kept settings and backups."
        }
    } else {
        Write-Step "Kept your settings ($ConfigDir) and backups ($DataDir). Remove them with -Uninstall -Purge."
    }
}

function Show-Status {
    $installed = Test-Path -LiteralPath $Exe
    "archivum:       " + $(if ($installed) { $Exe } else { "not installed" })
    "update server:  " + $(if ($UpdatesUrl) { $UpdatesUrl } else { "off" })
    "settings:       $ConfigDir"
    "backups/data:   $DataDir"
}

if ($Status) { Show-Status }
elseif ($Uninstall) { Invoke-Uninstall $Purge.IsPresent }
else {
    if ($Purge) { throw "-Purge only works with -Uninstall." }
    Invoke-Install $Local
}

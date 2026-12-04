# lint_ps1.ps1 - PSScriptAnalyzer over the PowerShell scripts (warnings and
# errors fail). Usage: pwsh -NoProfile -File scripts/lint_ps1.ps1
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
if (-not (Get-Module -ListAvailable PSScriptAnalyzer | Where-Object Version -eq "1.22.0")) {
    Set-PSRepository PSGallery -InstallationPolicy Trusted
    for ($i = 1; $i -le 4; $i++) {
        try { Install-Module PSScriptAnalyzer -RequiredVersion 1.22.0 -Scope CurrentUser -Force; break }
        catch {
            if ($i -eq 4) { throw }
            Write-Warning "PSGallery: $($_.Exception.Message); retry $i"
            Start-Sleep -Seconds (15 * $i)
        }
    }
}
Import-Module PSScriptAnalyzer -RequiredVersion 1.22.0
$files = @("install.ps1", "scripts/install_ps1_test.ps1", "scripts/lint_ps1.ps1") | ForEach-Object { Join-Path $root $_ }
$findings = @(foreach ($f in $files) { Invoke-ScriptAnalyzer -Path $f -Severity Warning, Error })
$findings | Format-Table -AutoSize ScriptName, RuleName, Line, Message | Out-String -Width 220
if ($findings.Count) { throw "$($findings.Count) PSScriptAnalyzer finding(s)" }
"PSScriptAnalyzer: 0 findings"

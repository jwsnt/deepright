#Requires -Version 5.1

[CmdletBinding()]
param(
    [ValidateSet("official", "tsinghua")]
    [string]$UbuntuSource
)

# ---------- Fixed config ----------
$DISTRO_NAME   = "deepright"
$WSL_VHD_PATH  = "C:\WSL\deepright"
$APP_DIR       = Join-Path $PSScriptRoot "app"
$LOG_FILE      = Join-Path $PSScriptRoot "install.log"
$ICON_FILE     = Join-Path $PSScriptRoot "DeepRight.ico"
$WSL_SENTINEL  = "/home/deepright/.deepright_initialized"
$LOCAL_SENTINEL_DIR  = "C:\ProgramData\deepright"
$LOCAL_SENTINEL_FILE = Join-Path $LOCAL_SENTINEL_DIR ".deepright_installed"
$SHORTCUT_NAME = "DeepRight"
$WSL_APT_TIMEOUT_SECONDS = 600
$WSL_APT_TIMEOUT_KILL_AFTER_SECONDS = 30
$UBUNTU_OFFICIAL_ROOTFS_URL = "https://cloud-images.ubuntu.com/wsl/releases/noble/current/ubuntu-noble-wsl-amd64-wsl.rootfs.tar.gz"
$UBUNTU_TSINGHUA_ROOTFS_URL = "https://mirrors.tuna.tsinghua.edu.cn/ubuntu-cdimage/ubuntu-base/releases/noble/release/ubuntu-base-24.04.3-base-amd64.tar.gz"
$script:usingTsinghuaAptMirror = $false

# ---------- Log ----------
function L_Step($m) { $l="`n========================================  $m"; Write-Host $l -F Cyan;   Add-Content -Path $LOG_FILE -Value $l -Encoding UTF8 }
function L_OK($m)   {                     Write-Host "  [OK] $m" -F Green;  Add-Content -Path $LOG_FILE -Value "  [OK] $m" -Encoding UTF8 }
function L_Warn($m) {                     Write-Host "  [!] $m" -F Yellow;  Add-Content -Path $LOG_FILE -Value "  [WARN] $m" -Encoding UTF8 }
function L_Err($m)  {                     Write-Host "  [X] $m" -F Red;     Add-Content -Path $LOG_FILE -Value "  [ERROR] $m" -Encoding UTF8 }
function L_Info($m) {                     Write-Host "  [i] $m" -F Gray;    Add-Content -Path $LOG_FILE -Value "  [INFO] $m" -Encoding UTF8 }

# ---------- Helpers ----------
function Invoke-WslWithLiveOutput([string]$Description, [string[]]$Arguments) {
    # Do not redirect or pipe wsl.exe here. Its installer writes progress using
    # terminal control characters, which only render correctly when attached to
    # the current console.
    Add-Content -Path $LOG_FILE -Value "wsl command started: wsl.exe $($Arguments -join ' ')" -Encoding UTF8
    & wsl.exe @Arguments
    $script:LAST_WSL_COMMAND_EXIT_CODE = $LASTEXITCODE
    Add-Content -Path $LOG_FILE -Value "wsl command finished: $Description (exitCode=$script:LAST_WSL_COMMAND_EXIT_CODE)" -Encoding UTF8
}

function Download-FileWithProgress([string]$Url, [string]$Destination, [string]$Activity) {
    $request = $null
    $response = $null
    $input = $null
    $output = $null
    $received = [int64]0

    try {
        $request = [System.Net.HttpWebRequest]::Create($Url)
        $response = $request.GetResponse()
        $total = [int64]$response.ContentLength
        $input = $response.GetResponseStream()
        $output = [System.IO.File]::Open($Destination, [System.IO.FileMode]::Create, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)
        $buffer = New-Object byte[] (1024 * 1024)

        while (($read = $input.Read($buffer, 0, $buffer.Length)) -gt 0) {
            $output.Write($buffer, 0, $read)
            $received += $read

            if ($total -gt 0) {
                $percent = [Math]::Min(100, [Math]::Floor(($received * 100.0) / $total))
                $status = "{0}% ({1:N1} / {2:N1} MB)" -f $percent, ($received / 1MB), ($total / 1MB)
                Write-Progress -Activity $Activity -Status $status -PercentComplete $percent
            } else {
                Write-Progress -Activity $Activity -Status ("{0:N1} MB downloaded" -f ($received / 1MB))
            }
        }
        return
    } catch {
        $webRequestError = $_
        L_Warn "Built-in HTTPS download failed; retrying with curl.exe"
        Add-Content -Path $LOG_FILE -Value "download HttpWebRequest failed: url=$Url error=$webRequestError" -Encoding UTF8
    } finally {
        Write-Progress -Activity $Activity -Completed
        if ($output) { $output.Dispose() }
        if ($input) { $input.Dispose() }
        if ($response) { $response.Dispose() }
    }

    Remove-Item -Path $Destination -Force -ErrorAction SilentlyContinue
    $curl = Get-Command "curl.exe" -ErrorAction SilentlyContinue
    if ($curl) {
        $curlOutput = & $curl.Source --fail --location --retry 3 --connect-timeout 30 --output $Destination $Url 2>&1 | Out-String
        $curlExitCode = $LASTEXITCODE
        Add-Content -Path $LOG_FILE -Value "download curl.exe: url=$Url exitCode=$curlExitCode output=$curlOutput" -Encoding UTF8
        if ($curlExitCode -eq 0 -and (Test-Path $Destination) -and (Get-Item $Destination).Length -gt 0) {
            return
        }
        Remove-Item -Path $Destination -Force -ErrorAction SilentlyContinue
        L_Warn "curl.exe download failed; retrying with Windows BITS"
    } else {
        L_Warn "curl.exe is unavailable; retrying with Windows BITS"
    }

    try {
        Start-BitsTransfer -Source $Url -Destination $Destination -DisplayName "DeepRight Ubuntu Rootfs" -ErrorAction Stop
        if ((Test-Path $Destination) -and (Get-Item $Destination).Length -gt 0) {
            Add-Content -Path $LOG_FILE -Value "download BITS succeeded: url=$Url" -Encoding UTF8
            return
        }
        throw "BITS completed without a downloaded file"
    } catch {
        $bitsError = $_
        Remove-Item -Path $Destination -Force -ErrorAction SilentlyContinue
        Add-Content -Path $LOG_FILE -Value "download BITS failed: url=$Url error=$bitsError" -Encoding UTF8
        throw "HTTPS download failed with HttpWebRequest, curl.exe, and Windows BITS. $webRequestError; BITS: $bitsError"
    }
}

function Select-UbuntuSource([string]$Preset) {
    if ($Preset -eq "official" -or $Preset -eq "tsinghua") {
        L_Info "Ubuntu download source selected by parameter: $Preset"
        return $Preset
    }

    Write-Host ""
    Write-Host "Please select the Ubuntu download source:" -ForegroundColor Cyan
    Write-Host "  1. Microsoft official (recommended)" -ForegroundColor White
    Write-Host "     Uses the official WSL Ubuntu channel; an official Rootfs is used automatically if needed." -ForegroundColor DarkGray
    Write-Host "  2. Tsinghua mirror" -ForegroundColor White
    Write-Host "     Downloads the Ubuntu Rootfs and configures the Tsinghua Ubuntu apt mirror automatically." -ForegroundColor DarkGray
    Write-Host ""

    while ($true) {
        $choice = (Read-Host "Enter 1 or 2").Trim()
        switch ($choice) {
            "1" { L_Info "Ubuntu download source selected: Microsoft official"; return "official" }
            "2" { L_Info "Ubuntu download source selected: Tsinghua mirror"; return "tsinghua" }
            default { L_Warn "Please enter 1 or 2. No manual download or command is required after this choice." }
        }
    }
}

function Set-WslTsinghuaAptMirror([string]$DistroName) {
    $mirrorScript = @'
set -eu
updated=0
for source_file in /etc/apt/sources.list.d/ubuntu.sources /etc/apt/sources.list; do
  [ -f "$source_file" ] || continue
  if grep -Eq 'https?://(archive|security)\.ubuntu\.com/ubuntu/?|https?://ports\.ubuntu\.com/ubuntu-ports/?' "$source_file"; then
    backup="${source_file}.deepright.bak"
    [ -f "$backup" ] || cp "$source_file" "$backup"
    sed -E -i \
      -e 's@https?://(archive|security)\.ubuntu\.com/ubuntu/?@https://mirrors.tuna.tsinghua.edu.cn/ubuntu/@g' \
      -e 's@https?://ports\.ubuntu\.com/ubuntu-ports/?@https://mirrors.tuna.tsinghua.edu.cn/ubuntu-ports/@g' \
      "$source_file"
    updated=1
  fi
done
if [ "$updated" -ne 1 ]; then
  echo "Ubuntu apt source files do not contain a supported official Ubuntu endpoint" >&2
  exit 1
fi
'@
    $encodedScript = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($mirrorScript))
    $output = & wsl.exe -d $DistroName -u root -- bash -c "printf '%s' '$encodedScript' | base64 -d | bash" 2>&1 | Out-String
    $exitCode = $LASTEXITCODE
    Add-Content -Path $LOG_FILE -Value "configure Tsinghua apt mirror: exitCode=$exitCode output=$output" -Encoding UTF8
    if ($exitCode -ne 0) {
        L_Err "Failed to configure the Tsinghua Ubuntu apt mirror: $($output.Trim())"
        return $false
    }
    L_OK "Ubuntu apt source switched to Tsinghua mirror"
    return $true
}

function Test-WslTsinghuaAptMirror([string]$DistroName) {
    & wsl.exe -d $DistroName -u root -- bash -c "grep -Rqs 'mirrors\\.tuna\\.tsinghua\\.edu\\.cn' /etc/apt/sources.list /etc/apt/sources.list.d 2>/dev/null" | Out-Null
    return ($LASTEXITCODE -eq 0)
}

function Restore-WslOfficialAptSources([string]$DistroName) {
    $restoreScript = @'
set -eu
restored=0
for source_file in /etc/apt/sources.list.d/ubuntu.sources /etc/apt/sources.list; do
  backup="${source_file}.deepright.bak"
  [ -f "$backup" ] || continue
  cp "$backup" "$source_file"
  restored=1
done
if [ "$restored" -ne 1 ]; then
  echo "No DeepRight Ubuntu apt source backup was found" >&2
  exit 1
fi
'@
    $encodedScript = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($restoreScript))
    $output = & wsl.exe -d $DistroName -u root -- bash -c "printf '%s' '$encodedScript' | base64 -d | bash" 2>&1 | Out-String
    $exitCode = $LASTEXITCODE
    Add-Content -Path $LOG_FILE -Value "restore official Ubuntu apt sources: exitCode=$exitCode output=$output" -Encoding UTF8
    if ($exitCode -ne 0) {
        L_Err "Failed to restore the official Ubuntu apt sources: $($output.Trim())"
        return $false
    }
    L_OK "Ubuntu apt source restored to the official backup"
    return $true
}

function Get-WslAptSourceName {
    if ($script:usingTsinghuaAptMirror) { return "tsinghua-apt" }
    return "ubuntu-apt"
}

function Fallback-WslAptToOfficial {
    if (-not $script:usingTsinghuaAptMirror) {
        return $false
    }
    L_Warn "Tsinghua Ubuntu apt source failed; restoring the official Ubuntu source and retrying"
    if (-not (Restore-WslOfficialAptSources -DistroName $DISTRO_NAME)) {
        return $false
    }
    $script:usingTsinghuaAptMirror = $false
    return $true
}

function Update-WslTsinghuaCaCertificates {
    # The Tsinghua Ubuntu Base Rootfs has no system CA bundle. Its regular APT
    # source is HTTPS, so use an HTTP bootstrap source only for this initial
    # package: APT verifies Ubuntu's signed Release and package metadata. Once
    # ca-certificates is installed, all configured sources remain HTTPS.
    L_Info "Bootstrapping CA certificates from the Tsinghua Ubuntu apt mirror..."
    $caUpdateCommand = @'
set -eu
bootstrap_source=/tmp/deepright-ca-bootstrap.list
cleanup() { rm -f "$bootstrap_source"; }
trap cleanup EXIT
cat > "$bootstrap_source" <<'EOF'
deb http://mirrors.tuna.tsinghua.edu.cn/ubuntu/ noble main universe restricted multiverse
deb http://mirrors.tuna.tsinghua.edu.cn/ubuntu/ noble-updates main universe restricted multiverse
deb http://mirrors.tuna.tsinghua.edu.cn/ubuntu/ noble-backports main universe restricted multiverse
deb http://mirrors.tuna.tsinghua.edu.cn/ubuntu/ noble-security main universe restricted multiverse
EOF
apt_options='-o Dir::Etc::sourcelist=/tmp/deepright-ca-bootstrap.list -o Dir::Etc::sourceparts=-'
DEBIAN_FRONTEND=noninteractive apt-get $apt_options update -qq
DEBIAN_FRONTEND=noninteractive apt-get $apt_options install -y --reinstall ca-certificates
update-ca-certificates
'@
    $caUpdate = Invoke-WslTimedTsinghuaBootstrapCommand -Command $caUpdateCommand
    if (-not $caUpdate.Success) {
        $reason = if ($caUpdate.TimedOut) { "timed out after $WSL_APT_TIMEOUT_SECONDS seconds" } else { "failed with exit code $($caUpdate.ExitCode)" }
        $details = if ([string]::IsNullOrWhiteSpace($caUpdate.Output)) { "" } else { "`n$($caUpdate.Output)" }
        L_Err "Unable to bootstrap CA certificates: $reason$details"
        return $false
    }

    L_OK "CA certificates refreshed for the Tsinghua Ubuntu image"
    return $true
}

function Test-Admin {
    $id = [Security.Principal.WindowsIdentity]::GetCurrent()
    $p  = New-Object Security.Principal.WindowsPrincipal($id)
    return $p.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}
function Get-WindowsBuild {
    return [int](Get-ItemProperty "HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion").CurrentBuild
}
function Test-WslInstalled {
    try { $null = & wsl.exe --status 2>&1; return ($LASTEXITCODE -eq 0) } catch { return $false }
}

function Get-PendingWindowsRestartReasons {
    # `wsl --status` can already return success immediately after WSL features
    # are enabled, even though the hypervisor and HCS service cannot be used
    # until Windows has restarted. Check the standard pending-restart markers
    # before attempting an import, which would otherwise fail with
    # HCS_E_SERVICE_NOT_AVAILABLE.
    $reasons = @()
    $restartMarkers = @(
        @{ Path = "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending"; Name = "Component Based Servicing" },
        @{ Path = "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired"; Name = "Windows Update" }
    )

    foreach ($marker in $restartMarkers) {
        if (Test-Path $marker.Path) {
            $reasons += $marker.Name
        }
    }

    $sessionManager = "HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager"
    $pendingRename = Get-ItemProperty -Path $sessionManager -Name "PendingFileRenameOperations" -ErrorAction SilentlyContinue
    if ($null -ne $pendingRename) {
        $reasons += "Pending file operations"
    }

    $updateVolatile = Get-ItemProperty -Path "HKLM:\SOFTWARE\Microsoft\Updates" -Name "UpdateExeVolatile" -ErrorAction SilentlyContinue
    if ($null -ne $updateVolatile -and [int]$updateVolatile.UpdateExeVolatile -ne 0) {
        $reasons += "Windows update installation"
    }

    return $reasons | Select-Object -Unique
}

function Exit-ForWslRestart([string]$Reason) {
    L_Err "$Reason"
    L_Warn "WSL2 cannot create a Linux virtual machine until Windows is restarted."
    L_Info "Restart Windows completely, then run install.bat again as Administrator."
    $restartNow = (Read-Host "Restart Windows now? (y/n)").Trim()
    if ($restartNow -eq "y" -or $restartNow -eq "Y") {
        L_Info "Restarting Windows now..."
        Restart-Computer -Force
    }
    exit 3010
}

function Test-DistroExists([string]$N) {
    try {
        $out = & wsl.exe --list --quiet 2>&1 | Out-String
    } catch {
        return $false
    }

    $targets = $out -split "`r?`n" | ForEach-Object { $_.Trim() } | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
    foreach ($target in $targets) {
        if ($target.Equals($N, [System.StringComparison]::OrdinalIgnoreCase)) {
            return $true
        }
    }
    return $false
}

function Test-DistroReachable([string]$N) {
    <# Retry up to 3 times -- WSL VM cold-start can take several seconds #>
    for ($i = 1; $i -le 3; $i++) {
        $out = & wsl.exe -d $N -u root -- echo "ok" 2>&1 | Out-String
        if ($LASTEXITCODE -eq 0 -and $out -match "ok") {
            return $true
        }
        if ($i -lt 3) {
            Start-Sleep -Seconds 3
        }
    }
    return $false
}

function Test-DistroIsUbuntu([string]$N) {
    $out = & wsl.exe -d $N -u root -- bash -c "grep '^ID=ubuntu$' /etc/os-release >/dev/null 2>&1 && echo ok" 2>&1 | Out-String
    return ($LASTEXITCODE -eq 0 -and $out -match "ok")
}

function Test-DistroUserExists([string]$N, [string]$UserName) {
    $out = & wsl.exe -d $N -u root -- id -u $UserName 2>&1 | Out-String
    return ($LASTEXITCODE -eq 0 -and $out.Trim() -match '^\d+$')
}

function Test-WslAppHealthy() {
    $out = & wsl.exe -d $DISTRO_NAME -- bash -c "if [ -x /app/integration ] && [ -x /home/deepright/start-deepright.sh ]; then echo ok; fi" 2>&1 | Out-String
    return ($LASTEXITCODE -eq 0 -and $out -match "ok")
}

function WslPath([string]$P) {
    $d = $P.Substring(0,1).ToLower()
    $r = $P.Substring(2) -replace '\\', '/'
    return "/mnt/$d$r"
}

function Nuke-Distro([string]$Name, [string]$VhdPath) {
    & wsl.exe --shutdown 2>&1 | Out-Null
    Start-Sleep -Seconds 2

    $out1 = & wsl.exe --unregister $Name 2>&1 | Out-String
    Add-Content -Path $LOG_FILE -Value "unregister $Name : $out1" -Encoding UTF8
    Start-Sleep -Seconds 2

    $out2 = & wsl.exe --unregister $Name 2>&1 | Out-String
    Add-Content -Path $LOG_FILE -Value "unregister $Name (2nd): $out2" -Encoding UTF8
    Start-Sleep -Seconds 1

    if (Test-Path $VhdPath) {
        Get-ChildItem -Path $VhdPath -Recurse -Force | Remove-Item -Force -EA SilentlyContinue
    } else {
        New-Item -ItemType Directory -Path $VhdPath -Force | Out-Null
    }
}

function Fix-WslConfig([string]$Path) {
    $content = "[wsl2]`r`nnetworkingMode=mirrored`r`n"
    [System.IO.File]::WriteAllText($Path, $content, [System.Text.Encoding]::ASCII)
}

function Test-WslTool([string]$cmd) {
    & wsl.exe -d $DISTRO_NAME -- bash -c "command -v $cmd > /dev/null 2>&1" | Out-Null
    return ($LASTEXITCODE -eq 0)
}

function Invoke-WslTimedInstallCommand([string]$Package, [string]$Source, [string]$Command) {
    $encodedCommand = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($Command))
    $wslScript = "set -o pipefail; encoded='$encodedCommand'; command=`$(printf '%s' `"`$encoded`" | base64 -d); timeout --signal=TERM --kill-after=${WSL_APT_TIMEOUT_KILL_AFTER_SECONDS}s ${WSL_APT_TIMEOUT_SECONDS}s bash -c `"`$command`""
    $output = & wsl.exe -d $DISTRO_NAME -u root -- bash -c $wslScript 2>&1 | Out-String
    $exitCode = $LASTEXITCODE
    $timedOut = ($exitCode -eq 124 -or $exitCode -eq 137)
    $result = if ($exitCode -eq 0) { "success" } elseif ($timedOut) { "timeout" } else { "failed" }
    Add-Content -Path $LOG_FILE -Value "apt attempt: package=$Package source=$Source timeoutSeconds=$WSL_APT_TIMEOUT_SECONDS result=$result exitCode=$exitCode command=$Command output=$output" -Encoding UTF8
    return [PSCustomObject]@{
        Success = ($exitCode -eq 0)
        TimedOut = $timedOut
        ExitCode = $exitCode
        Output = $output.Trim()
    }
}

function Invoke-WslTimedTsinghuaBootstrapCommand([string]$Command) {
    # Keep this separate from the normal one-line APT command wrapper. The CA
    # bootstrap is a multiline shell program, so pass it as Base64 on stdin
    # instead of allowing PowerShell native-command argument parsing to expand
    # it before WSL receives it.
    $encodedCommand = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($Command))
    $wslScript = "set -o pipefail; printf '%s' '$encodedCommand' | base64 -d | timeout --signal=TERM --kill-after=${WSL_APT_TIMEOUT_KILL_AFTER_SECONDS}s ${WSL_APT_TIMEOUT_SECONDS}s bash"
    $output = & wsl.exe -d $DISTRO_NAME -u root -- bash -c $wslScript 2>&1 | Out-String
    $exitCode = $LASTEXITCODE
    $timedOut = ($exitCode -eq 124 -or $exitCode -eq 137)
    $result = if ($exitCode -eq 0) { "success" } elseif ($timedOut) { "timeout" } else { "failed" }
    Add-Content -Path $LOG_FILE -Value "Tsinghua CA bootstrap: timeoutSeconds=$WSL_APT_TIMEOUT_SECONDS result=$result exitCode=$exitCode output=$output" -Encoding UTF8
    return [PSCustomObject]@{
        Success = ($exitCode -eq 0)
        TimedOut = $timedOut
        ExitCode = $exitCode
        Output = $output.Trim()
    }
}

function Install-WslAptPackage([string]$Package) {
    L_Info "Installing $Package from Ubuntu apt (timeout: $WSL_APT_TIMEOUT_SECONDS seconds)..."
    $command = "DEBIAN_FRONTEND=noninteractive apt-get install -y -- $Package"
    $result = Invoke-WslTimedInstallCommand -Package $Package -Source (Get-WslAptSourceName) -Command $command
    if ($result.Success) {
        L_OK "$Package installed from Ubuntu apt"
        return $true
    }
    if (Fallback-WslAptToOfficial) {
        $result = Invoke-WslTimedInstallCommand -Package $Package -Source "ubuntu-apt-fallback" -Command $command
        if ($result.Success) {
            L_OK "$Package installed from the official Ubuntu apt fallback"
            return $true
        }
    }
    $reason = if ($result.TimedOut) { "timed out after $WSL_APT_TIMEOUT_SECONDS seconds" } else { "failed with exit code $($result.ExitCode)" }
    L_Err "$Package installation from Ubuntu apt $reason, continuing"
    return $false
}

function Install-WslNodeJS {
    L_Info "Installing Node.js 20.x from NodeSource (timeout: $WSL_APT_TIMEOUT_SECONDS seconds)..."
    $nodeSource = Invoke-WslTimedInstallCommand -Package "nodejs" -Source "nodesource-20" -Command "set -o pipefail; curl -fsSL https://deb.nodesource.com/setup_20.x | bash - && DEBIAN_FRONTEND=noninteractive apt-get install -y nodejs"
    if ($nodeSource.Success) {
        L_OK "Node.js 20.x LTS + npm installed from NodeSource"
        return $true
    }

    $reason = if ($nodeSource.TimedOut) { "timed out after $WSL_APT_TIMEOUT_SECONDS seconds" } else { "failed with exit code $($nodeSource.ExitCode)" }
    L_Warn "NodeSource installation $reason; trying Ubuntu apt fallback"
    $fallbackCommand = "DEBIAN_FRONTEND=noninteractive apt-get install -y nodejs npm"
    $fallback = Invoke-WslTimedInstallCommand -Package "nodejs" -Source (Get-WslAptSourceName) -Command $fallbackCommand
    if ($fallback.Success) {
        L_OK "Node.js + npm installed from Ubuntu apt"
        return $true
    }
    if (Fallback-WslAptToOfficial) {
        $fallback = Invoke-WslTimedInstallCommand -Package "nodejs" -Source "ubuntu-apt-fallback" -Command $fallbackCommand
        if ($fallback.Success) {
            L_OK "Node.js + npm installed from the official Ubuntu apt fallback"
            return $true
        }
    }

    $reason = if ($fallback.TimedOut) { "timed out after $WSL_APT_TIMEOUT_SECONDS seconds" } else { "failed with exit code $($fallback.ExitCode)" }
    L_Err "Node.js installation from all sources failed; Ubuntu apt fallback $reason, continuing"
    return $false
}

function New-AppShortcut([string]$ShortcutPath, [string]$TargetPath, [string]$WorkingDir, [string]$IconPath, [string]$Description) {
    try {
        $parentDir = Split-Path -Parent $ShortcutPath
        if (-not (Test-Path $parentDir)) {
            New-Item -ItemType Directory -Path $parentDir -Force | Out-Null
        }

        $shell = New-Object -ComObject WScript.Shell
        $shortcut = $shell.CreateShortcut($ShortcutPath)
        $shortcut.TargetPath = $TargetPath
        $shortcut.WorkingDirectory = $WorkingDir
        $shortcut.Description = $Description
        if ($IconPath) {
            $shortcut.IconLocation = $IconPath
        }
        $shortcut.Save()
        return $true
    } catch {
        Add-Content -Path $LOG_FILE -Value "shortcut $ShortcutPath failed: $_" -Encoding UTF8
        return $false
    }
}

function Install-WindowsShortcuts {
    $targetPath = Join-Path $PSScriptRoot "start.bat"
    if (-not (Test-Path $targetPath)) {
        L_Warn "start.bat not found, skipping shortcut creation"
        return
    }

    $iconLocation = $null
    if (Test-Path $ICON_FILE) {
        $iconLocation = "$ICON_FILE,0"
    } else {
        L_Warn "Icon file not found, shortcuts will use the default script icon: $ICON_FILE"
    }

    $shortcutTargets = @(
        @{ Label = "Desktop";    Path = Join-Path ([Environment]::GetFolderPath("DesktopDirectory")) "$SHORTCUT_NAME.lnk" },
        @{ Label = "Start Menu"; Path = Join-Path ([Environment]::GetFolderPath("Programs")) "$SHORTCUT_NAME.lnk" }
    )

    foreach ($shortcutTarget in $shortcutTargets) {
        if ([string]::IsNullOrWhiteSpace($shortcutTarget.Path)) {
            L_Warn "Unable to resolve $($shortcutTarget.Label) shortcut directory"
            continue
        }
        if (New-AppShortcut -ShortcutPath $shortcutTarget.Path -TargetPath $targetPath -WorkingDir $PSScriptRoot -IconPath $iconLocation -Description "Launch DeepRight") {
            L_OK "$($shortcutTarget.Label) shortcut ready: $($shortcutTarget.Path)"
        } else {
            L_Warn "Failed to create $($shortcutTarget.Label) shortcut: $($shortcutTarget.Path)"
        }
    }
}

# ---------- Main ----------
$runHeader = "`n========================================  NEW RUN: $(Get-Date -F 'yyyy-MM-dd HH:mm:ss')"
Add-Content -Path $LOG_FILE -Value $runHeader -Encoding UTF8

L_Step "Deepright WSL2 Environment Installer"
L_Info "Script dir: $PSScriptRoot"
L_Info "Log file: $LOG_FILE"

# ====================================================================
#   PHASE 0: Sentinel check
#   If local sentinel exists AND distro is alive → skip to integration
# ====================================================================

$needsFullInstall = $true
$copyAppOnlyMode = $false

$hasLocalSentinel = Test-Path $LOCAL_SENTINEL_FILE
$existingDistro = Test-DistroExists -Name $DISTRO_NAME
if ($existingDistro) {
    $copyAppOnlyMode = $true
    if (-not (Test-DistroReachable -N $DISTRO_NAME)) {
        L_Warn "Detected distro '$DISTRO_NAME' in WSL list, but startup probe did not return OK"
        L_Warn "Continuing with app refresh only because the distro is already registered"
    } elseif (-not (Test-DistroIsUbuntu -N $DISTRO_NAME)) {
        L_Warn "Detected distro '$DISTRO_NAME', but it did not confirm Ubuntu via /etc/os-release"
        L_Warn "Continuing with app refresh only because the distro is already registered"
    } elseif (-not (Test-DistroUserExists -N $DISTRO_NAME -UserName "deepright")) {
        L_Warn "Detected distro '$DISTRO_NAME', but user deepright was not confirmed"
        L_Warn "Continuing with app refresh only because the distro is already registered"
    } else {
        L_OK "Detected existing distro '$DISTRO_NAME' -- skipping WSL installation/configuration and refreshing app files only"
    }
} elseif ($hasLocalSentinel) {
    $copyAppOnlyMode = $true
    L_Warn "Local sentinel found, but distro '$DISTRO_NAME' was not detected from WSL list"
    L_Warn "Skipping WSL reinstall and trying app refresh only to avoid deleting an existing distro"
}

if ((-not $existingDistro) -and (-not $copyAppOnlyMode) -and $hasLocalSentinel) {
    if ((Test-DistroExists -Name $DISTRO_NAME) -and (Test-WslAppHealthy)) {
        $needsFullInstall = $false
        L_OK "Sentinel found + distro alive + WSL app healthy -- skipping installation"
        L_OK "To force re-install, delete WSL app files or rerun the installer after cleanup"
    } else {
        L_Warn "Sentinel found but WSL app is incomplete or distro is missing"
        L_Warn "Keeping ProgramData contents and re-installing app files..."
    }
}

# ====================================================================
#   PHASE 1: Full installation (only if sentinel not found)
# ====================================================================

if ($needsFullInstall -or $copyAppOnlyMode) {

if (-not $copyAppOnlyMode) {

# ---- Step 1: Admin ----
L_Step "Step 1/7: Check administrator privileges"
if (-not (Test-Admin)) {
    L_Err "This script requires Administrator privileges"
    L_Info "Launch via install.bat (auto-elevates)"
    exit 1
}
L_OK "Administrator confirmed"

# ---- Step 2: Windows version ----
L_Step "Step 2/7: Check Windows version"
$build = Get-WindowsBuild
L_Info "Windows Build: $build"
if ($build -lt 19041) {
    L_Err "WSL2 requires Windows 10 2004+ (Build 19041+)"
    exit 1
}
L_OK "Windows version OK (Build $build)"

# ---- Step 3: WSL2 ----
$wslWasInstalledThisRun = $false
L_Step "Step 3/7: Check WSL2"
if (Test-WslInstalled) {
    L_OK "WSL already installed"
} else {
    L_Info "Installing WSL (may take several minutes)..."
    Invoke-WslWithLiveOutput -Description "WSL install" -Arguments @("--install", "--no-distribution")
    $wslWasInstalledThisRun = $true
    if (-not (Test-WslInstalled)) {
        L_Info "Trying DISM fallback..."
        $d1 = & dism.exe /online /enable-feature /featurename:Microsoft-Windows-Subsystem-Linux /all /norestart 2>&1 | Out-String
        $d2 = & dism.exe /online /enable-feature /featurename:VirtualMachinePlatform /all /norestart 2>&1 | Out-String
        $wslWasInstalledThisRun = $true
        Add-Content -Path $LOG_FILE -Value "DISM1: $d1`nDISM2: $d2" -Encoding UTF8
        if (-not (Test-WslInstalled)) {
            L_Warn "WSL features enabled. REBOOT REQUIRED, then re-run install.bat"
            $c = Read-Host "Reboot now? (y/n)"
            if ($c -eq 'y' -or $c -eq 'Y') { Restart-Computer -Force }
            exit 0
        }
    }
    L_OK "WSL2 installation complete"
}

if ($wslWasInstalledThisRun) {
    $restartReasons = @(Get-PendingWindowsRestartReasons)
    if ($restartReasons.Count -gt 0) {
        Exit-ForWslRestart "WSL features were enabled and Windows has a pending restart: $($restartReasons -join ', ')."
    }
}
$null = & wsl.exe --set-default-version 2 2>&1

# ---- Step 4: Ubuntu as deepright ----
L_Step "Step 4/7: Install Ubuntu (deepright)"

# 4a: Write clean .wslconfig
L_Info "Writing clean .wslconfig (ASCII, mirrored only)..."
$wcPath = Join-Path $env:USERPROFILE ".wslconfig"
Fix-WslConfig -Path $wcPath
L_OK ".wslconfig written"

# 4b: Update WSL
L_Info "Updating WSL..."
Invoke-WslWithLiveOutput -Description "WSL update" -Arguments @("--update")
L_OK "WSL updated"

# 4c: Shutdown with clean config
L_Info "Shutting down WSL..."
& wsl.exe --shutdown 2>&1 | Out-Null
Start-Sleep -Seconds 3
L_OK "WSL restarted with clean config"

# 4d: Check if deepright already running
$distroExists = Test-DistroExists -Name $DISTRO_NAME

if ($distroExists) {
    L_OK "Distro deepright already exists"

    # Ensure user deepright exists
    $cu = & wsl.exe -d $DISTRO_NAME -u root -- id -u deepright 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0) {
        L_Info "Creating user deepright..."
        & wsl.exe -d $DISTRO_NAME -u root -- useradd -m -s /bin/bash deepright 2>&1 | Out-Null
        & wsl.exe -d $DISTRO_NAME -u root -- bash -c "echo 'deepright:deepright' | chpasswd" 2>&1 | Out-Null
        & wsl.exe -d $DISTRO_NAME -u root -- usermod -aG sudo deepright 2>&1 | Out-Null
        & wsl.exe -d $DISTRO_NAME -u root -- bash -c "echo 'deepright ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/deepright && chmod 440 /etc/sudoers.d/deepright" 2>&1 | Out-Null
        & wsl.exe -d $DISTRO_NAME -u root -- bash -c "printf '[user]\ndefault=deepright\n' > /etc/wsl.conf" 2>&1 | Out-Null
        & wsl.exe --shutdown 2>&1 | Out-Null
        Start-Sleep -Seconds 3
        L_OK "User deepright created"
    } else {
        L_OK "User deepright already exists"
        & wsl.exe -d $DISTRO_NAME -u root -- bash -c "printf '[user]\ndefault=deepright\n' > /etc/wsl.conf" 2>&1 | Out-Null
        & wsl.exe -d $DISTRO_NAME -u root -- bash -c "echo 'deepright ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/deepright && chmod 440 /etc/sudoers.d/deepright" 2>&1 | Out-Null
        L_OK "Default user set to deepright"
    }

    # An interrupted earlier Tsinghua installation can leave the distro
    # imported without a CA bundle. Repair only that existing Tsinghua distro
    # so rerunning the installer never requires manual Linux commands.
    if (Test-WslTsinghuaAptMirror -DistroName $DISTRO_NAME) {
        $script:usingTsinghuaAptMirror = $true
        if (-not (Update-WslTsinghuaCaCertificates)) {
            L_Err "Existing Tsinghua Ubuntu image cannot continue without current CA certificates"
            exit 1
        }
    }

} else {
    L_Info "deepright not found, performing full install..."

    # Nuke any stale registrations
    L_Info "Cleaning stale registrations..."
    Nuke-Distro -Name $DISTRO_NAME -VhdPath $WSL_VHD_PATH
    L_OK "Cleanup done"

    # Get Ubuntu rootfs
    $rootfsFile = $null
    $selectedUbuntuSource = Select-UbuntuSource -Preset $UbuntuSource

    if ($selectedUbuntuSource -eq "official") {
        # Prefer the standard Microsoft WSL distribution workflow. Never use
        # an existing user-owned Ubuntu distro as a temporary export source.
        if (Test-DistroExists -Name "Ubuntu") {
            L_Info "A user-owned Ubuntu distro already exists; preserving it and using the official Rootfs fallback"
        } else {
            L_Info "Microsoft official: wsl --install -d Ubuntu..."
            Invoke-WslWithLiveOutput -Description "Ubuntu install" -Arguments @("--install", "-d", "Ubuntu", "--no-launch")
            Start-Sleep -Seconds 10

            if (Test-DistroExists -Name "Ubuntu") {
                L_OK "Temporary Ubuntu installed via the Microsoft official channel"
                $TEMP_TAR = "C:\Temp\deepright-ubuntu.tar"
                if (-not (Test-Path "C:\Temp")) { New-Item -ItemType Directory -Path "C:\Temp" -Force | Out-Null }
                L_Info "Exporting the temporary Ubuntu instance..."
                & wsl.exe --export Ubuntu $TEMP_TAR 2>&1 | Out-Null
                if (Test-Path $TEMP_TAR) {
                    L_OK "Temporary Ubuntu exported"
                    & wsl.exe --unregister Ubuntu 2>&1 | Out-Null
                    Start-Sleep -Seconds 2
                    $rootfsFile = $TEMP_TAR
                } else {
                    L_Warn "Temporary Ubuntu export failed; removing only the installer-created instance and using the official Rootfs fallback"
                    & wsl.exe --unregister Ubuntu 2>&1 | Out-Null
                    Start-Sleep -Seconds 2
                }
            } else {
                L_Warn "Microsoft official Ubuntu install failed; using the official Rootfs fallback"
            }
        }
    }

    if (-not $rootfsFile) {
        $rootfsUrl = if ($selectedUbuntuSource -eq "tsinghua") { $UBUNTU_TSINGHUA_ROOTFS_URL } else { $UBUNTU_OFFICIAL_ROOTFS_URL }
        $sourceLabel = if ($selectedUbuntuSource -eq "tsinghua") { "Tsinghua mirror" } else { "Microsoft/Ubuntu official" }
        $dlDir = "C:\Temp"
        if (-not (Test-Path $dlDir)) { New-Item -ItemType Directory -Path $dlDir -Force | Out-Null }
        $rootfsFile = Join-Path $dlDir "deepright-ubuntu-$selectedUbuntuSource-rootfs.tar.gz"

        L_Info "Downloading Ubuntu Rootfs from $sourceLabel..."
        L_Info "URL: $rootfsUrl"
        try {
            [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
            Download-FileWithProgress -Url $rootfsUrl -Destination $rootfsFile -Activity "Downloading Ubuntu rootfs"
        } catch {
            if ($selectedUbuntuSource -ne "tsinghua") {
                Remove-Item -Path $rootfsFile -Force -ErrorAction SilentlyContinue
                L_Err "Download error: $_"; exit 1
            }
            $tsinghuaDownloadError = $_
            L_Warn "Tsinghua HTTPS download failed; automatically falling back to the Ubuntu official WSL Rootfs"
            Remove-Item -Path $rootfsFile -Force -ErrorAction SilentlyContinue
            try {
                Download-FileWithProgress -Url $UBUNTU_OFFICIAL_ROOTFS_URL -Destination $rootfsFile -Activity "Downloading official Ubuntu rootfs"
            } catch {
                Remove-Item -Path $rootfsFile -Force -ErrorAction SilentlyContinue
                L_Err "Tsinghua download failed: $tsinghuaDownloadError`nOfficial download failed: $_"; exit 1
            }
        }
        if (-not (Test-Path $rootfsFile)) { L_Err "Download failed"; exit 1 }
        L_OK "Rootfs downloaded ($([math]::Round((Get-Item $rootfsFile).Length/1MB,1)) MB)"
    }

    # Import as deepright
    L_Info "Final cleanup before import..."
    & wsl.exe --shutdown 2>&1 | Out-Null
    Start-Sleep -Seconds 2
    & wsl.exe --unregister $DISTRO_NAME 2>&1 | Out-Null
    Start-Sleep -Seconds 1
    if (Test-Path $WSL_VHD_PATH) {
        Get-ChildItem -Path $WSL_VHD_PATH -Recurse -Force | Remove-Item -Force -EA SilentlyContinue
    } else {
        New-Item -ItemType Directory -Path $WSL_VHD_PATH -Force | Out-Null
    }

    $rtar = (Get-Item $rootfsFile).FullName
    L_Info "Importing: $rtar -> $WSL_VHD_PATH"
    $imp = & wsl.exe --import $DISTRO_NAME $WSL_VHD_PATH $rtar 2>&1 | Out-String
    Add-Content -Path $LOG_FILE -Value "wsl --import: $imp" -Encoding UTF8

    Start-Sleep -Seconds 3
    $verifyOut = & wsl.exe -d $DISTRO_NAME -u root -- echo "imported_ok" 2>&1 | Out-String
    Add-Content -Path $LOG_FILE -Value "verify: $verifyOut" -Encoding UTF8

    if ($verifyOut -notmatch "imported_ok") {
        if ($imp -match "HCS_E_SERVICE_NOT_AVAILABLE" -or $verifyOut -match "HCS_E_SERVICE_NOT_AVAILABLE") {
            Exit-ForWslRestart "The WSL virtual-machine service (HCS) is unavailable."
        }
        L_Err "Import failed. WSL output:"
        L_Info $imp
        L_Info "Verify output: $verifyOut"
        exit 1
    }
    L_OK "deepright imported successfully"

    # Clean up tar
    Remove-Item $rootfsFile -Force -EA SilentlyContinue

    if ($selectedUbuntuSource -eq "tsinghua") {
        L_Info "Configuring the Tsinghua Ubuntu apt mirror..."
        if (-not (Set-WslTsinghuaAptMirror -DistroName $DISTRO_NAME)) {
            exit 1
        }
        $script:usingTsinghuaAptMirror = $true

        if (-not (Update-WslTsinghuaCaCertificates)) {
            L_Err "Tsinghua Ubuntu image setup cannot continue without current CA certificates"
            exit 1
        }
    }

    # Create user deepright
    L_Info "Creating user deepright..."
    & wsl.exe -d $DISTRO_NAME -u root -- useradd -m -s /bin/bash deepright 2>&1 | Out-Null
    & wsl.exe -d $DISTRO_NAME -u root -- bash -c "echo 'deepright:deepright' | chpasswd" 2>&1 | Out-Null
    & wsl.exe -d $DISTRO_NAME -u root -- usermod -aG sudo deepright 2>&1 | Out-Null
    L_OK "User deepright created"

    L_Info "Configuring passwordless sudo..."
    & wsl.exe -d $DISTRO_NAME -u root -- bash -c "echo 'deepright ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/deepright && chmod 440 /etc/sudoers.d/deepright" 2>&1 | Out-Null
    L_OK "Passwordless sudo configured"

    L_Info "Setting default user to deepright..."
    & wsl.exe -d $DISTRO_NAME -u root -- bash -c "printf '[user]\ndefault=deepright\n' > /etc/wsl.conf" 2>&1 | Out-Null
    L_OK "Default user configured"

    L_Info "Restarting WSL..."
    & wsl.exe --shutdown 2>&1 | Out-Null
    Start-Sleep -Seconds 3
    L_OK "WSL restarted"
}

# ---- Step 5: .wslconfig verify ----
L_Step "Step 5/7: Verify mirrored networking"
L_OK ".wslconfig already configured with networkingMode=mirrored"

# ---- Step 6: Tools ----
L_Step "Step 6/7: Install tools (git, npm, python3, ffmpeg, bubblewrap, xdg-open)"

$aptPackages = @(
    @{ Package = "sudo"; Command = "sudo" },
    @{ Package = "git"; Command = "git" },
    @{ Package = "python3"; Command = "python3" },
    @{ Package = "python3-pip"; Command = "pip3" },
    @{ Package = "curl"; Command = "curl" },
    @{ Package = "wget"; Command = "wget" },
    @{ Package = "build-essential"; Command = "make" },
    @{ Package = "ffmpeg"; Command = "ffmpeg" },
    @{ Package = "bubblewrap"; Command = "bwrap" },
    @{ Package = "xdg-utils"; Command = "xdg-open" }
)
$missingAptPackages = @($aptPackages | Where-Object { -not (Test-WslTool ($_.Command)) })
$needNode = -not (Test-WslTool "node")
$needNpm = -not (Test-WslTool "npm")

if ($missingAptPackages.Count -eq 0 -and -not ($needNode -or $needNpm)) {
    L_OK "All tools already installed"
} else {
    L_Info "Updating apt (timeout: $WSL_APT_TIMEOUT_SECONDS seconds)..."
    $aptUpdateCommand = "DEBIAN_FRONTEND=noninteractive apt-get update -qq"
    $aptUpdate = Invoke-WslTimedInstallCommand -Package "apt-get update" -Source (Get-WslAptSourceName) -Command $aptUpdateCommand
    if (-not $aptUpdate.Success -and (Fallback-WslAptToOfficial)) {
        $aptUpdate = Invoke-WslTimedInstallCommand -Package "apt-get update" -Source "ubuntu-apt-fallback" -Command $aptUpdateCommand
    }
    if ($aptUpdate.Success) {
        L_OK "apt updated"
    } else {
        $reason = if ($aptUpdate.TimedOut) { "timed out after $WSL_APT_TIMEOUT_SECONDS seconds" } else { "failed with exit code $($aptUpdate.ExitCode)" }
        L_Err "apt update $reason; continuing with package installation"
    }

    foreach ($aptPackage in $missingAptPackages) {
        $null = Install-WslAptPackage -Package ($aptPackage.Package)
    }

    if ($needNode -or $needNpm) {
        $null = Install-WslNodeJS
    }
}

L_Info "Initializing git identity..."
$gitInit = & wsl.exe -d $DISTRO_NAME -u deepright -- bash -c "git config --global user.email 'deepright@deepright.com' && git config --global user.name 'deepright' 2>&1" | Out-String
Add-Content -Path $LOG_FILE -Value "git-init: $gitInit" -Encoding UTF8
if ($LASTEXITCODE -eq 0) { L_OK "git identity initialized" } else { L_Warn "git identity initialization failed" }

L_Info "Verifying tools..."
$gitV  = (& wsl.exe -d $DISTRO_NAME -- bash -c "git --version 2>&1" | Out-String).Trim()
$nodeV = (& wsl.exe -d $DISTRO_NAME -- bash -c "node --version 2>&1" | Out-String).Trim()
$npmV  = (& wsl.exe -d $DISTRO_NAME -- bash -c "npm --version 2>&1" | Out-String).Trim()
$pyV   = (& wsl.exe -d $DISTRO_NAME -- bash -c "python3 --version 2>&1" | Out-String).Trim()
$ffmpegV = (& wsl.exe -d $DISTRO_NAME -- bash -c "ffmpeg -version 2>&1 | head -n 1" | Out-String).Trim()
$bwrapV = (& wsl.exe -d $DISTRO_NAME -- bash -c "bwrap --version 2>&1" | Out-String).Trim()
L_OK "git:      $gitV"
L_OK "node:     $nodeV"
L_OK "npm:      $npmV"
L_OK "python3:  $pyV"
L_OK "ffmpeg:   $ffmpegV"
L_OK "bwrap:    $bwrapV"
}

# ---- Step 7: Copy app ----
if ($copyAppOnlyMode) {
    L_Step "Existing deepright distro detected: refresh app dir in WSL"
} else {
    L_Step "Step 7/7: Refresh app dir in WSL /app/"
}

$WSL_APP_TARGET = "/app"

if (Test-Path $APP_DIR) {
    $fs = Get-ChildItem -Path $APP_DIR -Recurse -File -EA SilentlyContinue
    if ($fs.Count -eq 0) {
        L_Err "app dir is empty; refusing to install an incomplete release"
        L_Info "Place the complete release, including plugins/, in: $APP_DIR then re-run"
        exit 1
    } else {
        $requiredServerAssets = @(
            "server/deepright-1.0.jar",
            "server/start.sh"
        )
        foreach ($relativePath in $requiredServerAssets) {
            $sourceAsset = Join-Path $APP_DIR $relativePath
            if (-not (Test-Path -LiteralPath $sourceAsset -PathType Leaf)) {
                L_Err "Release is missing a required WSL server asset: $sourceAsset"
                L_Err "Refusing to continue because the WSL server package would be incomplete"
                exit 1
            }
        }

        $sourcePluginsDir = Join-Path $APP_DIR "plugins"
        if (-not (Test-Path -Path $sourcePluginsDir -PathType Container)) {
            L_Err "Release plugins directory is missing: $sourcePluginsDir"
            L_Err "Refusing to continue because WSL plugins must be refreshed from the current release"
            exit 1
        }
        $sourcePluginFiles = @(Get-ChildItem -Path $sourcePluginsDir -Recurse -File -EA SilentlyContinue)
        if ($sourcePluginFiles.Count -eq 0) {
            L_Err "Release plugins directory is empty: $sourcePluginsDir"
            L_Err "Refusing to continue because WSL plugins must be refreshed from the current release"
            exit 1
        }

        if ($copyAppOnlyMode) {
            L_Info "Fast path enabled: force refreshing app files in ${WSL_APP_TARGET}/"
        } else {
            L_Info "Force refreshing app files in ${WSL_APP_TARGET}/"
        }

        L_Info "Source app dir: $APP_DIR"
        L_Info "Target WSL dir: ${WSL_APP_TARGET}/"
        L_Info "Copying $($fs.Count) files..."
        L_Info "Refreshing $($sourcePluginFiles.Count) plugin files from the current release"
        L_Info "Clearing existing ${WSL_APP_TARGET}/ contents before copy"
        $wp = WslPath -P $APP_DIR
        $copyCommand = @"
set -e
source_plugins='${wp}/plugins'
source_server='${wp}/server'
target_app='${WSL_APP_TARGET}'
target_plugins="`$target_app/plugins"
target_server="`$target_app/server"
test -d "`$source_plugins"
find "`$source_plugins" -type f -print -quit | grep -q .
test -f "`$source_server/deepright-1.0.jar"
test -f "`$source_server/start.sh"
mkdir -p "`$target_app"
find "`$target_app" -mindepth 1 -maxdepth 1 -exec rm -rf {} +
cp -a '${wp}'/. "`$target_app/"
test -d "`$target_plugins"
find "`$target_plugins" -type f -print -quit | grep -q .
test -f "`$target_server/deepright-1.0.jar"
test -f "`$target_server/start.sh"
diff -qr "`$source_plugins" "`$target_plugins"
diff -qr "`$source_server" "`$target_server"
chown -R deepright:deepright "`$target_app/"
chmod -R u+rw "`$target_app/"
"@
        $copyCommandBase64 = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($copyCommand))
        $copyRunner = "set -e; printf '%s' '$copyCommandBase64' | base64 -d | bash"
        $copyOut = & wsl.exe -d $DISTRO_NAME -u root -- bash -lc $copyRunner 2>&1 | Out-String
        $copyExitCode = $LASTEXITCODE
        if (-not [string]::IsNullOrWhiteSpace($copyOut)) {
            Add-Content -Path $LOG_FILE -Value "copy-app: $copyOut" -Encoding UTF8
            Write-Host $copyOut -ForegroundColor DarkGray
        }
        if ($copyExitCode -eq 0) {
            L_OK "App package, plugins, and server assets force-copied to ${WSL_APP_TARGET}/"
            $cl = & wsl.exe -d $DISTRO_NAME -- bash -lc "echo '[WSL /app]'; ls -la '${WSL_APP_TARGET}/'; echo; if [ -d '${WSL_APP_TARGET}/plugins' ]; then echo '[WSL /app/plugins]'; ls -la '${WSL_APP_TARGET}/plugins'; fi" 2>&1 | Out-String
            Write-Host $cl -F DarkGray
        } else {
            L_Err "App package, plugins, or server asset refresh verification failed (exit code $copyExitCode)"
            L_Err "Installation stopped so WSL cannot run with a stale or partial release"
            if ($copyAppOnlyMode) {
                L_Info "If the distro is actually missing, remove the local sentinel and rerun the installer for a full install"
            }
            exit 1
        }
    }
} else {
    L_Err "Release app dir not found: $APP_DIR"
    L_Err "Installation stopped because the current release and its plugins cannot be copied"
    exit 1
}

# ====================================================================
#   CREATE START WRAPPER SCRIPT (used by start.bat)
# ====================================================================
L_Info "Creating WSL start wrapper script..."
$startWrapper = @'
#!/bin/bash
set -u

LOG_PATH="/home/deepright/deepright/integration.log"
PID_FILE="/home/deepright/deepright/integration.pid"
WRAPPER_PATH="/home/deepright/start-deepright.sh"

# Integration runs as root, while optional runtimes are commonly added to the
# deepright user's interactive PATH. Load that PATH as deepright, never by
# executing the user's shell configuration as root. This affects subsequent
# service starts; dependency checks also discover managed CPython installs at
# runtime so a completed install does not require a restart.
DEEPRIGHT_HOME="/home/deepright"
DEEPRIGHT_BASHRC="$DEEPRIGHT_HOME/.bashrc"
if [ -r "$DEEPRIGHT_BASHRC" ]; then
  DEEPRIGHT_PATH=""
  if [ "$(id -u)" -eq 0 ] && command -v runuser >/dev/null 2>&1; then
    DEEPRIGHT_PATH="$(runuser -u deepright -- env HOME="$DEEPRIGHT_HOME" /bin/bash --noprofile --norc -ic 'source "$HOME/.bashrc" >/dev/null 2>&1; printf "%s" "$PATH"' 2>/dev/null || true)"
  elif [ "$(id -un)" = "deepright" ]; then
    DEEPRIGHT_PATH="$(/bin/bash --noprofile --norc -ic 'source "$HOME/.bashrc" >/dev/null 2>&1; printf "%s" "$PATH"' 2>/dev/null || true)"
  fi
  if [ -n "$DEEPRIGHT_PATH" ]; then
    export PATH="$DEEPRIGHT_PATH"
  fi
fi

# start.bat invokes this wrapper as root. Minimal Ubuntu rootfs images may
# not include sudo, and root does not need it. Keep the wrapper usable when
# launched directly by the deepright user as well. The Windows launcher opens
# the browser after this command returns: a root-owned WSL process cannot
# reliably activate a browser in the interactive Windows desktop session.
if [ "$(id -u)" -eq 0 ]; then
  ELEVATE=(env)
  LAUNCH_COMMAND="/usr/bin/env HOME=/home/deepright TERM=xterm-256color DEEPRIGHT_INTEGRATION_SKIP_BROWSER=1 /app/integration start"
else
  if ! command -v sudo >/dev/null 2>&1 || ! sudo -n true; then
    printf '%s\n' "integration must be started as root, or with passwordless sudo installed" >&2
    exit 1
  fi
  ELEVATE=(sudo -n)
  LAUNCH_COMMAND="sudo -n /usr/bin/env HOME=/home/deepright TERM=xterm-256color DEEPRIGHT_INTEGRATION_SKIP_BROWSER=1 /app/integration start"
fi

if ! "${ELEVATE[@]}" mkdir -p "$(dirname "$LOG_PATH")"; then
  printf '%s\n' "failed to create integration log directory" >&2
  exit 1
fi

log_launch() {
  if ! printf '%s [integration launcher] %s\n' "$(date --iso-8601=seconds)" "$*" \
    | "${ELEVATE[@]}" tee -a "$LOG_PATH" >/dev/null; then
    printf '%s\n' "failed to write integration log" >&2
    return 1
  fi
}

if ! log_launch "start requested wrapper=$WRAPPER_PATH command=$LAUNCH_COMMAND log_path=$LOG_PATH pid_file=$PID_FILE launcher_pid=$$ launcher_uid=$(id -u)"; then
  exit 1
fi
setsid "${ELEVATE[@]}" /usr/bin/env HOME=/home/deepright TERM=xterm-256color DEEPRIGHT_INTEGRATION_SKIP_BROWSER=1 /app/integration start 2>&1 \
  | "${ELEVATE[@]}" tee -a "$LOG_PATH" >/dev/null
pipeline_status=("${PIPESTATUS[@]}")
status=${pipeline_status[0]}
if [ "${pipeline_status[1]}" -ne 0 ]; then
  printf '%s\n' "failed to write integration output to log" >&2
  status=1
fi
pid=""
integration_uid="unknown"
integration_user="unknown"
if [ "$status" -eq 0 ] && [ -r "$PID_FILE" ]; then
  pid="$(tr -cd '0-9' < "$PID_FILE")"
  if [ -n "$pid" ]; then
    detected_uid="$(ps -o uid= -p "$pid" 2>/dev/null | tr -d '[:space:]')"
    detected_user="$(ps -o user= -p "$pid" 2>/dev/null | xargs)"
    if [ -n "$detected_uid" ]; then integration_uid="$detected_uid"; fi
    if [ -n "$detected_user" ]; then integration_user="$detected_user"; fi
  fi
fi
log_launch "start completed exit_code=$status integration_pid=${pid:-unknown} integration_uid=$integration_uid integration_user=$integration_user pid_file=$PID_FILE"
exit "$status"
'@
$startWrapperBase64 = [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($startWrapper))
& wsl.exe -d $DISTRO_NAME -u root -- bash -c "printf '%s' '$startWrapperBase64' | base64 -d > /home/deepright/start-deepright.sh && chown deepright:deepright /home/deepright/start-deepright.sh && chmod 755 /home/deepright/start-deepright.sh"
if ($LASTEXITCODE -ne 0) {
    L_Err "Failed to create WSL start wrapper"
    exit 1
}
L_OK "Wrapper script: /home/deepright/start-deepright.sh"

# ====================================================================
#   WRITE SENTINELS -- immediately after all setup is complete
# ====================================================================
L_Step "Writing sentinel files"

# Debug: dump all sentinel path variables
Add-Content -Path $LOG_FILE -Value "DEBUG LOCAL_SENTINEL_DIR  = $LOCAL_SENTINEL_DIR" -Encoding UTF8
Add-Content -Path $LOG_FILE -Value "DEBUG LOCAL_SENTINEL_FILE = $LOCAL_SENTINEL_FILE" -Encoding UTF8

# --- 1) Local sentinel (Windows) ---
try {
    $sentinelDir = [System.IO.Path]::GetFullPath($LOCAL_SENTINEL_DIR)
    Add-Content -Path $LOG_FILE -Value "DEBUG Resolved dir = $sentinelDir" -Encoding UTF8

    if (-not (Test-Path $sentinelDir)) {
        $nd = New-Item -ItemType Directory -Path $sentinelDir -Force
        Add-Content -Path $LOG_FILE -Value "DEBUG New-Item exit: dir now exists = $(Test-Path $sentinelDir)" -Encoding UTF8
        L_Info "Created directory: $sentinelDir"
    } else {
        L_Info "Directory already exists: $sentinelDir"
    }

    # Write the file using .NET API (same as .wslconfig)
    [System.IO.File]::WriteAllText($LOCAL_SENTINEL_FILE, "deepright", [System.Text.Encoding]::ASCII)
    Add-Content -Path $LOG_FILE -Value "DEBUG WriteAllText completed" -Encoding UTF8

    # Verify
    if (Test-Path $LOCAL_SENTINEL_FILE) {
        $content = Get-Content $LOCAL_SENTINEL_FILE -Raw
        Add-Content -Path $LOG_FILE -Value "DEBUG Sentinal file content: [$content]" -Encoding UTF8
        L_OK "Local sentinel OK: $LOCAL_SENTINEL_FILE"
    } else {
        Add-Content -Path $LOG_FILE -Value "DEBUG Test-Path returned FALSE for: $LOCAL_SENTINEL_FILE" -Encoding UTF8
        L_Err "Local sentinel NOT created: $LOCAL_SENTINEL_FILE"
        exit 1
    }
} catch {
    Add-Content -Path $LOG_FILE -Value "DEBUG EXCEPTION: $_" -Encoding UTF8
    L_Err "Local sentinel exception: $_"
    exit 1
}

# --- 2) WSL sentinel ---
try {
    $touchOut = & wsl.exe -d $DISTRO_NAME -u deepright -- touch "$WSL_SENTINEL" 2>&1 | Out-String
    Add-Content -Path $LOG_FILE -Value "DEBUG WSL touch output: $touchOut" -Encoding UTF8
    $null = & wsl.exe -d $DISTRO_NAME -u deepright -- test -f "$WSL_SENTINEL" 2>&1
    Add-Content -Path $LOG_FILE -Value "DEBUG WSL test-f exit: $LASTEXITCODE" -Encoding UTF8
    if ($LASTEXITCODE -eq 0) {
        L_OK "WSL sentinel OK: $WSL_SENTINEL"
    } else {
        L_Err "WSL sentinel NOT created: $WSL_SENTINEL"
        Add-Content -Path $LOG_FILE -Value "DEBUG WSL sentinel failed, continuing anyway" -Encoding UTF8
    }
} catch {
    Add-Content -Path $LOG_FILE -Value "DEBUG WSL sentinel exception: $_" -Encoding UTF8
    L_Warn "WSL sentinel write threw exception, continuing"
}

}  # end of needsFullInstall

L_Step "Creating Windows shortcuts"
Install-WindowsShortcuts

# ====================================================================
#   PHASE 2: Start integration (always, regardless of sentinel path)
# ====================================================================

# Populate version vars if not set (sentinel shortcut path)
if (-not $gitV)  { $gitV  = (& wsl.exe -d $DISTRO_NAME -- bash -c "git --version 2>&1" | Out-String).Trim() }
if (-not $nodeV) { $nodeV = (& wsl.exe -d $DISTRO_NAME -- bash -c "node --version 2>&1" | Out-String).Trim() }
if (-not $npmV)  { $npmV  = (& wsl.exe -d $DISTRO_NAME -- bash -c "npm --version 2>&1" | Out-String).Trim() }
if (-not $pyV)   { $pyV   = (& wsl.exe -d $DISTRO_NAME -- bash -c "python3 --version 2>&1" | Out-String).Trim() }
if (-not $bwrapV){ $bwrapV = (& wsl.exe -d $DISTRO_NAME -- bash -c "bwrap --version 2>&1" | Out-String).Trim() }

L_Step "Installation Complete"
Write-Host ""
Write-Host "  ================================================" -F Cyan
Write-Host "    Deepright WSL2 Environment Ready" -F Green
Write-Host "  ================================================" -F Cyan
Write-Host ""
Write-Host "  Distro:  $DISTRO_NAME" -F White
Write-Host "  User:    deepright" -F White
Write-Host "  Pass:    deepright" -F White
Write-Host "  VHD:     $WSL_VHD_PATH" -F White
Write-Host "  Network: mirrored" -F White
Write-Host ""
Write-Host "  Tools:" -F White
Write-Host "    git:      $gitV" -F Gray
Write-Host "    node:     $nodeV" -F Gray
Write-Host "    npm:      $npmV" -F Gray
Write-Host "    python3:  $pyV" -F Gray
Write-Host "    bwrap:    $bwrapV" -F Gray
Write-Host ""
Write-Host "  Enter WSL: wsl -d $DISTRO_NAME" -F Yellow
Write-Host "  Log file:  $LOG_FILE" -F Gray
Write-Host ""

# ---- Start integration ----
L_Step "Starting integration service"
Write-Host ""
$startOutput = & wsl.exe -d $DISTRO_NAME -u root -- bash /home/deepright/start-deepright.sh 2>&1 | Out-String
$startExitCode = $LASTEXITCODE
if (-not [string]::IsNullOrWhiteSpace($startOutput)) {
    Write-Host $startOutput.TrimEnd()
}
Write-Host ""
if ($startExitCode -ne 0) {
    L_Err "Integration failed to start (exit code $startExitCode)"
    exit $startExitCode
}
L_OK "Integration started"

# Open from this PowerShell process, which belongs to the active Windows
# desktop session. The WSL root service deliberately skips its own opener.
$launchPort = 8080
try {
    $runtimeConfig = Get-Content -Raw -Path (Join-Path $APP_DIR "config\config.json") | ConvertFrom-Json
    $configuredPort = 0
    if ([int]::TryParse([string]$runtimeConfig.port, [ref]$configuredPort) -and $configuredPort -gt 0 -and $configuredPort -le 65535) {
        $launchPort = $configuredPort
    }
} catch {
    L_Warn "Unable to read the configured service port; opening the default port 8080"
}
try {
    Start-Process "http://localhost:$launchPort/launch"
    L_OK "Opening http://localhost:$launchPort/launch"
} catch {
    L_Warn "Integration is running, but the browser could not be opened: $_"
}

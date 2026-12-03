# FontGet Installer Script for Windows
# Installs FontGet CLI tool on Windows (PowerShell)
#
# Usage:
#   irm https://raw.githubusercontent.com/Graphixa/FontGet/main/scripts/install.ps1 | iex
#   # Or with a specific version:
#   $env:FONTGET_VERSION="1.0.0"; irm https://raw.githubusercontent.com/Graphixa/FontGet/main/scripts/install.ps1 | iex
#
# Environment:
#   FONTGET_VERSION          Version or latest (default: latest)
#   FONTGET_INSTALL_DIR      Install directory (default: %LOCALAPPDATA%\Programs\FontGet)
#   FONTGET_NONINTERACTIVE=1 Skip "Continue?" (non-interactive install)
#   FONTGET_DRY_RUN=1        Print plan only; no download or install
#   CI                       When non-empty, prompt is skipped (common on CI runners)
#   NO_COLOR=1               Disable ANSI colors / subdued styling where supported
#
# The whole installer runs inside a script block (a child scope) so that, when piped to
# iex, it does not change the caller's $ErrorActionPreference / $ProgressPreference, does
# not define helper functions in the caller's session, and reports failures by throwing
# instead of calling exit (which would close the caller's PowerShell host).

& {
    $ErrorActionPreference = "Stop"
    $ProgressPreference = 'SilentlyContinue'

    function Write-InstallDimLine {
        param([Parameter(Mandatory)][string]$Message)
        if ($env:NO_COLOR -eq '1') {
            Write-Host $Message
        } else {
            Write-Host $Message -ForegroundColor DarkGray
        }
    }

    function Write-InstallOsLine {
        param([Parameter(Mandatory)][string]$OsName, [Parameter(Mandatory)][string]$ArchName)
        if ($env:NO_COLOR -eq '1') {
            Write-Host "OS: $OsName | ARCH: $ArchName"
            return
        }
        Write-Host -NoNewline -ForegroundColor Blue "OS: "
        Write-Host -NoNewline "$OsName "
        Write-Host -NoNewline -ForegroundColor Blue "| "
        Write-Host -NoNewline -ForegroundColor Blue "ARCH: "
        Write-Host $ArchName
    }

    # Repository information
    $Repo = "Graphixa/FontGet"
    $RepoUrl = "https://github.com/$Repo"

    # Detect architecture
    $IsArm64 = $env:PROCESSOR_ARCHITECTURE -eq "ARM64" -or $env:PROCESSOR_ARCHITEW6432 -eq "ARM64"
    if ($IsArm64) {
        $Arch = "arm64"
    } elseif ([Environment]::Is64BitOperatingSystem) {
        $Arch = "amd64"
    } else {
        throw "32-bit Windows is not supported. FontGet requires 64-bit Windows."
    }

    # Determine version to install
    $Version = $env:FONTGET_VERSION
    if (-not $Version -or $Version -eq "") {
        $Version = "latest"
    }

    $Pinned = $true
    if ($Version -eq "latest") {
        $Pinned = $false
        # Resolve the newest release from the /releases/latest redirect. Unlike the GitHub API
        # this has no anonymous rate limit, which matters on shared CI runners.
        $Version = $null
        try {
            $LatestResponse = Invoke-WebRequest -Uri "$RepoUrl/releases/latest" -Method Head -UseBasicParsing
            $LatestBase = $LatestResponse.BaseResponse
            $LatestUrl = $null
            if ($LatestBase.ResponseUri) {
                $LatestUrl = $LatestBase.ResponseUri.AbsoluteUri          # Windows PowerShell 5.1
            } elseif ($LatestBase.RequestMessage) {
                $LatestUrl = $LatestBase.RequestMessage.RequestUri.AbsoluteUri  # PowerShell 7
            }
            if ($LatestUrl -match '/releases/tag/v?([^/?]+)$') {
                $Version = $Matches[1]
            }
        } catch {
            $Version = $null
        }
        if (-not $Version) {
            throw "Could not determine the latest FontGet version. Check your network connection, or set FONTGET_VERSION (for example `$env:FONTGET_VERSION = '2.2.0')."
        }
    } else {
        # Remove 'v' prefix if present
        $Version = $Version -replace '^v', ''
    }
    $BaseUrl = "$RepoUrl/releases/download/v$Version"

    $DisplayVersion = $Version

    # GoReleaser archive: fontget_<version>_windows_<arch>.zip (see .goreleaser.yaml)
    $ArchiveName = "fontget_${Version}_windows_${Arch}.zip"

    $DownloadUrl = "$BaseUrl/$ArchiveName"
    $ChecksumsUrl = "$BaseUrl/checksums.txt"

    # Installation directory (user-local, no admin required)
    if ($env:FONTGET_INSTALL_DIR) {
        $InstallDir = $env:FONTGET_INSTALL_DIR
    } else {
        $LocalAppData = $env:LOCALAPPDATA
        if (-not $LocalAppData) {
            $LocalAppData = Join-Path $env:USERPROFILE "AppData\Local"
        }
        $InstallDir = Join-Path $LocalAppData "Programs\FontGet"
    }
    $InstalledBin = Join-Path $InstallDir "fontget.exe"

    $DryRun = $env:FONTGET_DRY_RUN -in @('1', 'true', 'TRUE', 'True', 'yes', 'YES', 'Yes')

    # --- splash (default terminal foreground — no accent color on banner); aligned with install.sh ---
    $SplashBanner = @'

███████╗░█████╗░███╗░░██╗████████╗░██████╗░███████╗████████╗
██╔════╝██╔══██╗████╗░██║╚══██╔══╝██╔════╝░██╔════╝╚══██╔══╝
█████╗░░██║░░██║██╔██╗██║░░░██║░░░██║░░██╗░█████╗░░░░░██║░░░
██╔══╝░░██║░░██║██║╚████║░░░██║░░░██║░░╚██╗██╔══╝░░░░░██║░░░
██║░░░░░╚█████╔╝██║░╚███║░░░██║░░░╚██████╔╝███████╗░░░██║░░░
╚═╝░░░░░░╚════╝░╚═╝░░╚══╝░░░╚═╝░░░░╚═════╝░╚══════╝░░░╚═╝░░░

'@
    Write-Host $SplashBanner

    $Tagline = "Discover, install & manage fonts from the command line."
    $SplashW = 60
    if ($Tagline.Length -gt $SplashW) {
        Write-InstallDimLine $Tagline
    } else {
        $padL = [math]::Floor(($SplashW - $Tagline.Length) / 2)
        $padR = $SplashW - $Tagline.Length - $padL
        Write-InstallDimLine ((" " * $padL) + $Tagline + (" " * $padR))
    }
    Write-Host ""

    Write-InstallOsLine -OsName "windows" -ArchName $Arch
    Write-Host ""

    Write-Host "This will install FontGet $DisplayVersion to $InstalledBin"
    Write-Host ""

    # Existing install notice before prompt (aligned with install.sh)
    if (Test-Path $InstalledBin) {
        try {
            $CurrentVersion = & $InstalledBin version 2>$null | Select-Object -First 1
            if ($env:NO_COLOR -eq '1') {
                Write-Host "FontGet is already installed at: $InstalledBin"
                Write-Host "Current version: $CurrentVersion"
                Write-Host "This will be overwritten."
            } else {
                Write-Host "FontGet is already installed at: $InstalledBin" -ForegroundColor Yellow
                Write-Host "Current version: $CurrentVersion" -ForegroundColor Yellow
                Write-Host "This will be overwritten." -ForegroundColor Yellow
            }
            Write-Host ""
        } catch {
            # Ignore errors when checking version
        }
    }

    if ($DryRun) {
        Write-Host "[dry-run] No download or install will be performed." -ForegroundColor Blue
        Write-Host "[dry-run] Download:  $DownloadUrl" -ForegroundColor Blue
        Write-Host "[dry-run] Checksums: $ChecksumsUrl" -ForegroundColor Blue
        Write-Host "[dry-run] Install to: $InstalledBin" -ForegroundColor Blue
        return
    }

    # Continue prompt: only when interactive; CI / non-TTY / NONINTERACTIVE skip (aligned with install.sh)
    $ShouldPrompt = $true
    if ($env:FONTGET_NONINTERACTIVE -eq '1') {
        $ShouldPrompt = $false
    } elseif ($env:CI) {
        $ShouldPrompt = $false
    } else {
        try {
            if ([Console]::IsInputRedirected -or [Console]::IsOutputRedirected) {
                $ShouldPrompt = $false
            }
        } catch {
            $ShouldPrompt = $false
        }
    }

    if ($ShouldPrompt) {
        Write-Host -NoNewline "Continue? [y/N] "
        try {
            $reply = [Console]::ReadLine()
        } catch {
            $reply = "n"
        }
        if ([string]::IsNullOrWhiteSpace($reply)) {
            $reply = "n"
        }
        $replyNorm = $reply.Trim().ToLowerInvariant()
        if ($replyNorm -ne "y" -and $replyNorm -ne "yes") {
            if ($env:NO_COLOR -eq '1') {
                Write-Host "Cancelled."
            } else {
                Write-Host "Cancelled." -ForegroundColor Yellow
            }
            return
        }
        Write-Host ""
    }

    # All temporary files live in one directory that is always removed, even on failure.
    $WorkDir = Join-Path ([IO.Path]::GetTempPath()) ("fontget-install-" + [guid]::NewGuid().ToString("N"))
    try {
        New-Item -ItemType Directory -Force -Path $WorkDir | Out-Null

        $TempZip = Join-Path $WorkDir $ArchiveName
        $ChecksumsTemp = Join-Path $WorkDir "checksums.txt"
        $ExtractDir = Join-Path $WorkDir "extract"
        $TempFile = Join-Path $ExtractDir "fontget.exe"

        # Download archive
        Write-Host "Downloading FontGet..." -ForegroundColor Blue
        try {
            Invoke-WebRequest -Uri $DownloadUrl -OutFile $TempZip -UseBasicParsing
        } catch {
            $hint = ""
            if ($Pinned) {
                $hint = " Version v$Version may not exist. Check available versions at: $RepoUrl/releases"
            }
            throw "Failed to download FontGet from $DownloadUrl.$hint"
        }
        if (-not (Test-Path $TempZip)) {
            throw "Downloaded archive not found"
        }

        # Verify SHA256 against release checksums.txt (GoReleaser)
        Write-Host "Downloading checksums..." -ForegroundColor Blue
        try {
            Invoke-WebRequest -Uri $ChecksumsUrl -OutFile $ChecksumsTemp -UseBasicParsing
        } catch {
            throw "Failed to download checksums.txt"
        }

        $expectedHash = $null
        Get-Content -LiteralPath $ChecksumsTemp -ErrorAction SilentlyContinue | ForEach-Object {
            $line = $_.TrimEnd("`r")
            if ($line -match '^\s*([A-Fa-f0-9]{64})\s+[\*]?\s*(.+)$') {
                $name = $Matches[2].Trim()
                if ($name -eq $ArchiveName) {
                    $expectedHash = $Matches[1].ToLowerInvariant()
                }
            }
        }
        if (-not $expectedHash) {
            throw "No checksum line for $ArchiveName in checksums.txt"
        }

        $actualHash = (Get-FileHash -LiteralPath $TempZip -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($actualHash -ne $expectedHash) {
            throw "Checksum mismatch for $ArchiveName"
        }
        Write-Host "✓ Checksum verified" -ForegroundColor Green

        Expand-Archive -Path $TempZip -DestinationPath $ExtractDir -Force
        if (-not (Test-Path $TempFile)) {
            throw "fontget.exe not found in $ArchiveName"
        }

        # Verify binary works (basic check)
        $BinaryOk = $false
        try {
            $null = & $TempFile version 2>$null
            $BinaryOk = ($LASTEXITCODE -eq 0)
        } catch {
            $BinaryOk = $false
        }
        if (-not $BinaryOk) {
            throw "Downloaded binary appears to be invalid"
        }

        # Install binary
        Write-Host "Creating installation directory..." -ForegroundColor Blue
        New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null

        Write-Host "Installing to $InstallDir..." -ForegroundColor Blue
        try {
            Move-Item -Path $TempFile -Destination $InstalledBin -Force
        } catch {
            throw "Could not replace $InstalledBin. If FontGet is running, close it and run the installer again. ($($_.Exception.Message))"
        }
    } finally {
        Remove-Item -LiteralPath $WorkDir -Recurse -Force -ErrorAction SilentlyContinue
    }

    # Get installed version
    try {
        $InstalledVersion = & $InstalledBin version 2>$null | Select-Object -First 1
    } catch {
        $InstalledVersion = "FontGet"
    }

    Write-Host ""
    Write-Host "✓ FontGet installed successfully!" -ForegroundColor Green
    Write-Host ""
    Write-Host "  Location: $InstalledBin"
    Write-Host "  Version:  $InstalledVersion"
    Write-Host ""

    # Check if install directory is in PATH
    $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $PathEntries = if ($UserPath) { $UserPath -split ';' } else { @() }

    if ($PathEntries -contains $InstallDir) {
        Write-Host "✓ $InstallDir is already in your PATH" -ForegroundColor Green
    } else {
        Write-Host "⚠ $InstallDir is not in your PATH" -ForegroundColor Yellow
        Write-Host ""
        Write-Host "Adding to PATH..." -ForegroundColor Blue

        $NewPath = if ($UserPath) { "$UserPath;$InstallDir" } else { $InstallDir }
        [Environment]::SetEnvironmentVariable("Path", $NewPath, "User")

        # Update current session PATH (environment variables are process-wide, so this
        # also applies to the caller when the installer is piped to iex)
        $env:Path = "$env:Path;$InstallDir"

        Write-Host "✓ Added to PATH" -ForegroundColor Green
        Write-Host ""
        Write-Host "Note: You may need to restart your terminal for 'fontget' to be available." -ForegroundColor Yellow
        Write-Host "Or run FontGet directly:" -ForegroundColor Yellow
        Write-Host "  $InstalledBin --help" -ForegroundColor Blue
    }

    Write-Host ""
    Write-Host "You can now use 'fontget' to manage your fonts!" -ForegroundColor Green
    Write-Host "  fontget search `"roboto`"" -ForegroundColor Blue
    Write-Host "  fontget add google.roboto" -ForegroundColor Blue
    Write-Host ""
}

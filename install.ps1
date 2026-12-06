# Awake installer for Windows.
#
#   irm https://raw.githubusercontent.com/awake-client/awake/main/install.ps1 | iex
#
# With options, run it as a script block:
#
#   & ([scriptblock]::Create((irm https://raw.githubusercontent.com/awake-client/awake/main/install.ps1))) -Version v1.2.3
#
# Environment variables:
#   AWAKE_VERSION      Version to install, e.g. v1.2.3 (default: latest release).
#   AWAKE_INSTALL_DIR  Where to install the app (default: %LOCALAPPDATA%\Programs\Awake).
#   GITHUB_TOKEN       Used when the latest release has to go through the API.
#
# The script never calls exit, so piping it to iex cannot close the shell: an
# error stops it with a message instead, and a script run from a file then
# exits with code 1.

[CmdletBinding()]
param(
  [Alias('v')]
  [string]$Version = $env:AWAKE_VERSION,
  [Alias('d')]
  [string]$Dir = $env:AWAKE_INSTALL_DIR,
  [switch]$NoPath,
  [switch]$NoShortcut,
  [switch]$Uninstall,
  [Alias('h')]
  [switch]$Help
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue' # The progress bar makes downloads far slower in Windows PowerShell.

$Repository = 'awake-client/awake'
$AppName = 'Awake'
$Executable = 'awake.exe'
$Asset = 'awake-windows-amd64.zip'

function Show-Usage {
  @'
Install Awake, a git-native API client, on Windows.

Usage:
  irm https://raw.githubusercontent.com/awake-client/awake/main/install.ps1 | iex
  & ([scriptblock]::Create((irm .../install.ps1))) [options]
  .\install.ps1 [options]

Options:
  -Version <tag>  Install a specific version (default: latest release).
  -Dir <path>     Install directory (default: %LOCALAPPDATA%\Programs\Awake,
                  where Awake can update itself without administrator rights).
  -NoPath         Do not add the install directory to the user PATH.
  -NoShortcut     Do not create a Start menu shortcut.
  -Uninstall      Remove a previous install.
  -Help           Show this help.

Environment:
  AWAKE_VERSION, AWAKE_INSTALL_DIR, GITHUB_TOKEN

Examples:
  irm https://raw.githubusercontent.com/awake-client/awake/main/install.ps1 | iex
  & ([scriptblock]::Create((irm .../install.ps1))) -Version v1.2.3
  .\install.ps1 -Uninstall
'@
}

function Write-Step([string]$Message) { Write-Host $Message }
function Write-Note([string]$Message) { Write-Warning $Message }

# ---------------------------------------------------------------- utilities

function Enable-Tls12 {
  # Windows PowerShell 5.1 may still default to TLS 1.0, which GitHub refuses.
  try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
  } catch {
    # PowerShell 7 negotiates TLS on its own.
  }
}

function Get-File([string]$Url, [string]$Destination) {
  Invoke-WebRequest -UseBasicParsing -Uri $Url -OutFile $Destination
}

# Functions return values rather than set $script: variables: run through
# iex, the script scope is the caller's session.
function Resolve-Version([string]$Requested) {
  if ($Requested) {
    if ($Requested -notmatch '^v') { return "v$Requested" }
    return $Requested
  }

  $tag = $null

  # releases/latest redirects to releases/tag/vX.Y.Z; no API rate limit.
  try {
    $response = Invoke-WebRequest -UseBasicParsing -Method Head -Uri "https://github.com/$Repository/releases/latest"
    $final = $null
    if ($response.BaseResponse.ResponseUri) {
      $final = $response.BaseResponse.ResponseUri.AbsoluteUri # Windows PowerShell
    } elseif ($response.BaseResponse.RequestMessage) {
      $final = $response.BaseResponse.RequestMessage.RequestUri.AbsoluteUri # PowerShell 7
    }
    if ($final -match '/tag/([^/?#]+)') { $tag = $Matches[1] }
  } catch {
    # The API below is the fallback.
  }

  if (-not $tag) {
    $headers = @{ 'User-Agent' = 'awake-installer' }
    if ($env:GITHUB_TOKEN) { $headers['Authorization'] = "Bearer $env:GITHUB_TOKEN" }
    try {
      $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repository/releases/latest" -Headers $headers
      $tag = $release.tag_name
    } catch {
      # Reported below.
    }
  }

  if (-not $tag) {
    throw 'could not determine the latest release; pass -Version vX.Y.Z'
  }
  return $tag
}

function Test-Checksum([string]$Archive, [string]$TempDir, [string]$ReleaseUrl) {
  $sums = Join-Path $TempDir 'SHA256SUMS'
  try {
    Get-File "$ReleaseUrl/SHA256SUMS" $sums
  } catch {
    Write-Note 'checksum file unavailable; skipping verification'
    return
  }

  $expected = $null
  foreach ($line in Get-Content $sums) {
    $fields = $line -split '\s+', 2
    if ($fields.Count -eq 2 -and $fields[1].TrimStart('*') -eq $Asset) {
      $expected = $fields[0].ToLowerInvariant()
      break
    }
  }
  if (-not $expected) {
    Write-Note "no checksum published for $Asset; skipping verification"
    return
  }

  $actual = (Get-FileHash -Algorithm SHA256 -Path $Archive).Hash.ToLowerInvariant()
  if ($actual -ne $expected) {
    throw "checksum mismatch for $Asset (expected $expected, got $actual)"
  }
  Write-Step "Verified $Asset"
}

# ------------------------------------------------------------------- system

function Resolve-InstallDir([string]$Requested) {
  if ($Requested) {
    return [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Requested)).TrimEnd('\', '/')
  }
  return Join-Path $env:LOCALAPPDATA "Programs\$AppName"
}

function Get-ShortcutPath {
  return Join-Path ([Environment]::GetFolderPath('Programs')) "$AppName.lnk"
}

function Test-WebView2 {
  # Awake renders in Microsoft Edge WebView2, built into Windows 11 and most
  # up-to-date Windows 10 installs.
  $client = '{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
  $keys = @(
    "HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\$client",
    "HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\$client",
    "HKCU:\SOFTWARE\Microsoft\EdgeUpdate\Clients\$client"
  )
  foreach ($key in $keys) {
    $value = (Get-ItemProperty -Path $key -Name pv -ErrorAction SilentlyContinue).pv
    if ($value -and $value -ne '0.0.0.0') { return $true }
  }
  return $false
}

function Add-ToUserPath([string]$Directory) {
  $current = [Environment]::GetEnvironmentVariable('Path', 'User')
  $entries = @()
  if ($current) { $entries = $current -split ';' | Where-Object { $_ } }
  if ($entries -contains $Directory) { return }

  if ($NoPath) {
    Write-Step "Add $Directory to your PATH to run awake from a terminal."
    return
  }

  [Environment]::SetEnvironmentVariable('Path', (($entries + $Directory) -join ';'), 'User')
  $env:Path = "$env:Path;$Directory"
  Write-Step "Added $Directory to your user PATH (open a new terminal to pick it up)."
}

function Remove-FromUserPath([string]$Directory) {
  $current = [Environment]::GetEnvironmentVariable('Path', 'User')
  if (-not $current) { return }
  $entries = $current -split ';' | Where-Object { $_ -and $_ -ne $Directory }
  $updated = $entries -join ';'
  if ($updated -ne $current) {
    [Environment]::SetEnvironmentVariable('Path', $updated, 'User')
  }
}

function New-Shortcut([string]$Target) {
  $path = Get-ShortcutPath
  $shell = New-Object -ComObject WScript.Shell
  $shortcut = $shell.CreateShortcut($path)
  $shortcut.TargetPath = $Target
  $shortcut.WorkingDirectory = Split-Path $Target
  $shortcut.IconLocation = "$Target,0"
  $shortcut.Description = 'Git-native API client'
  $shortcut.Save()
  Write-Step 'Added Awake to the Start menu.'
}

# -------------------------------------------------------------------- modes

function Install-Awake([string]$InstallDir, [string]$Requested) {
  if (-not [Environment]::Is64BitOperatingSystem) {
    throw 'Awake needs 64-bit Windows'
  }

  Enable-Tls12
  $tag = Resolve-Version $Requested

  $releaseUrl = "https://github.com/$Repository/releases/download/$tag"
  $tempDir = Join-Path ([IO.Path]::GetTempPath()) ("awake-" + [Guid]::NewGuid().ToString('N'))
  New-Item -ItemType Directory -Path $tempDir | Out-Null

  try {
    Write-Step "Installing $AppName $tag (windows/amd64)"

    $archive = Join-Path $tempDir $Asset
    try {
      Get-File "$releaseUrl/$Asset" $archive
    } catch {
      throw "could not download $Asset from $releaseUrl"
    }
    Test-Checksum $archive $tempDir $releaseUrl

    $extract = Join-Path $tempDir 'extract'
    Expand-Archive -Path $archive -DestinationPath $extract
    $binary = Join-Path $extract $Executable
    if (-not (Test-Path $binary)) { throw "archive did not contain $Executable" }

    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    $destination = Join-Path $InstallDir $Executable

    # A running executable cannot be overwritten, but it can be renamed: the
    # open window keeps working and the next launch starts the new version.
    $previous = "$destination.old"
    if (Test-Path $previous) { Remove-Item -Force $previous -ErrorAction SilentlyContinue }
    if (Test-Path $destination) {
      try {
        Move-Item -Force $destination $previous
      } catch {
        throw "could not replace $destination; close Awake and try again"
      }
    }
    Copy-Item -Path $binary -Destination $destination
    if (Test-Path $previous) { Remove-Item -Force $previous -ErrorAction SilentlyContinue }

    if (-not $NoShortcut) { New-Shortcut $destination }
    Add-ToUserPath $InstallDir

    if (-not (Test-WebView2)) {
      Write-Note 'Microsoft Edge WebView2 was not found; Awake needs it to open. Install the Evergreen runtime from https://developer.microsoft.com/microsoft-edge/webview2/'
    }

    Write-Step "Installed $AppName $tag to $destination"
    Write-Step 'Open it from the Start menu or run: awake'
  } finally {
    Remove-Item -Recurse -Force $tempDir -ErrorAction SilentlyContinue
  }
}

function Uninstall-Awake([string]$InstallDir) {
  $destination = Join-Path $InstallDir $Executable
  $removed = $false

  if (Test-Path $destination) {
    try {
      Remove-Item -Force $destination
    } catch {
      throw "could not remove $destination; close Awake and try again"
    }
    Remove-Item -Force "$destination.old" -ErrorAction SilentlyContinue
    Write-Step "Removed $destination"
    $removed = $true
  }

  # The directory may also hold the files of the .exe installer, which shares
  # it: only remove it once it is empty.
  if ((Test-Path $InstallDir) -and -not (Get-ChildItem -Force $InstallDir)) {
    Remove-Item -Force $InstallDir
  }

  $shortcut = Get-ShortcutPath
  if (Test-Path $shortcut) { Remove-Item -Force $shortcut }
  Remove-FromUserPath $InstallDir

  if (-not $removed) { Write-Step "$AppName is not installed in $InstallDir" }
  if (Test-Path (Join-Path $InstallDir 'uninstall.exe')) {
    Write-Step 'Awake was also installed with the .exe installer: remove it from Settings > Apps.'
  }
}

# --------------------------------------------------------------------- main

if ($Help) {
  Show-Usage
  return
}

$installDir = Resolve-InstallDir $Dir
if ($Uninstall) {
  Uninstall-Awake $installDir
} else {
  Install-Awake $installDir $Version
}

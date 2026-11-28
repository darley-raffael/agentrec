# Installs or updates agentrec from the GitHub releases (Windows).
#
#   irm https://raw.githubusercontent.com/darley-raffael/agentrec/main/install.ps1 | iex
#
# Environment:
#   AGENTREC_VERSION         version to install, e.g. 0.2.0 or v0.2.0 (default: latest)
#   AGENTREC_INSTALL_DIR     where to put agentrec.exe (default: %LOCALAPPDATA%\Programs\agentrec)
#   AGENTREC_NO_MODIFY_PATH  set to 1 to leave the user PATH untouched

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$repo = 'darley-raffael/agentrec'
$dir = if ($env:AGENTREC_INSTALL_DIR) { $env:AGENTREC_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\agentrec' }

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default { throw "agentrec install: unsupported architecture $($env:PROCESSOR_ARCHITECTURE)" }
}

$version = $env:AGENTREC_VERSION
if (-not $version) {
    $release = Invoke-RestMethod -UseBasicParsing -Uri "https://api.github.com/repos/$repo/releases/latest" -Headers @{ 'User-Agent' = 'agentrec-installer' }
    $version = $release.tag_name
}
$version = $version.TrimStart('v')
if ($version -notmatch '^\d+\.\d+\.\d+') { throw "agentrec install: could not find the latest version (got '$version')" }

$exe = Join-Path $dir 'agentrec.exe'
$current = ''
if (Test-Path $exe) {
    try { $current = ((& $exe version) -split ' ')[1] } catch { $current = '' }
}
if ($current -eq $version) {
    Write-Host "agentrec $version is already installed in $dir"
    return
}

$archive = "agentrec_${version}_windows_${arch}.zip"
$base = "https://github.com/$repo/releases/download/v$version"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("agentrec-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    Write-Host "Downloading agentrec $version (windows/$arch)..."
    Invoke-WebRequest -UseBasicParsing -Uri "$base/$archive" -OutFile (Join-Path $tmp $archive)
    Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')

    $line = Get-Content (Join-Path $tmp 'checksums.txt') | Where-Object { ($_ -split '\s+')[1] -eq $archive }
    if (-not $line) { throw "agentrec install: $archive is not listed in checksums.txt" }
    $expected = ($line -split '\s+')[0].ToLower()
    $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $archive)).Hash.ToLower()
    if ($expected -ne $actual) { throw "agentrec install: checksum mismatch for $archive" }

    Expand-Archive -Path (Join-Path $tmp $archive) -DestinationPath (Join-Path $tmp 'out') -Force
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    try {
        Copy-Item -Force (Join-Path $tmp 'out\agentrec.exe') $exe
    } catch {
        throw "agentrec install: cannot replace $exe; close programs using it (e.g. an MCP client running 'agentrec mcp') and try again"
    }
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

if ($current) { Write-Host "agentrec updated from $current to $version in $dir" }
else { Write-Host "agentrec $version installed in $dir" }

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
    if ($env:AGENTREC_NO_MODIFY_PATH -eq '1') {
        Write-Host "Note: $dir is not in your PATH."
    } else {
        [Environment]::SetEnvironmentVariable('Path', (($userPath.TrimEnd(';'), $dir) -join ';').TrimStart(';'), 'User')
        $env:Path = "$env:Path;$dir"
        Write-Host "Added $dir to your user PATH; open a new terminal to use 'agentrec'."
    }
}

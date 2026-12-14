# OCBT Community installer for Windows (PowerShell 5.1 or newer).
#
#   irm https://github.com/onyet/ocbt-community/releases/latest/download/install.ps1 | iex
#
# Environment:
#   OCBT_VERSION   version to install, for example 0.1.0 (default: latest release)
#   OCBT_PREFIX    install directory (default: %LOCALAPPDATA%\Programs\ocbt)
#   OCBT_BASE_URL  download location of the release files (for mirrors and offline tests)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$repo = 'onyet/ocbt-community'
$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
  'AMD64' { 'amd64' }
  'ARM64' { 'amd64' } # x64 emulation on Windows on ARM
  default { throw "Arsitektur $($env:PROCESSOR_ARCHITECTURE) tidak didukung" }
}

$version = ($env:OCBT_VERSION -replace '^v', '')
if ($env:OCBT_BASE_URL) { $base = $env:OCBT_BASE_URL }
elseif ($version) { $base = "https://github.com/$repo/releases/download/v$version" }
else { $base = "https://github.com/$repo/releases/latest/download" }

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("ocbt-" + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  Write-Host 'Mengunduh daftar checksum...'
  Invoke-WebRequest -UseBasicParsing "$base/SHA256SUMS" -OutFile (Join-Path $tmp 'SHA256SUMS')
  $line = Get-Content (Join-Path $tmp 'SHA256SUMS') | Where-Object { $_ -match "_windows_$arch\.zip$" } | Select-Object -First 1
  if (-not $line) { throw "Rilis ini tidak memiliki paket untuk windows/$arch" }
  $expected, $archive = $line -split '\s+', 2
  Write-Host "Mengunduh $archive..."
  $zip = Join-Path $tmp $archive
  Invoke-WebRequest -UseBasicParsing "$base/$archive" -OutFile $zip
  $actual = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLowerInvariant()
  if ($actual -ne $expected.ToLowerInvariant()) { throw 'Checksum tidak cocok; unduhan dibatalkan' }

  $prefix = if ($env:OCBT_PREFIX) { $env:OCBT_PREFIX } else { Join-Path $env:LOCALAPPDATA 'Programs\ocbt' }
  New-Item -ItemType Directory -Force -Path $prefix | Out-Null
  Expand-Archive -Path $zip -DestinationPath $tmp -Force
  Copy-Item (Join-Path $tmp 'ocbt.exe') (Join-Path $prefix 'ocbt.exe') -Force
  Unblock-File (Join-Path $prefix 'ocbt.exe') -ErrorAction SilentlyContinue

  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  # Drop empty entries so a missing or empty user PATH never becomes ";C:\...".
  $entries = @($userPath -split ';' | Where-Object { $_ })
  if ($entries -notcontains $prefix) {
    [Environment]::SetEnvironmentVariable('Path', ((@($entries) + $prefix) -join ';'), 'User')
    $env:Path = if ($env:Path) { $env:Path.TrimEnd(';') + ';' + $prefix } else { $prefix }
    Write-Host 'Folder instalasi ditambahkan ke PATH; buka terminal baru agar berlaku.'
  }
  Write-Host ''
  Write-Host "OCBT Community terpasang di $prefix\ocbt.exe"
  & (Join-Path $prefix 'ocbt.exe') version
  Write-Host ''
  Write-Host 'Mulai dengan:  ocbt'
}
finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

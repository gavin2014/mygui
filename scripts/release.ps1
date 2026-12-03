param([switch]$ReuseOcr)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$savedKeyPath = $env:TAURI_SIGNING_PRIVATE_KEY_PATH
$savedKeyPassword = $env:TAURI_SIGNING_PRIVATE_KEY_PASSWORD

Push-Location -LiteralPath $root
try {
    $config = Get-Content -LiteralPath 'src-tauri/tauri.conf.json' -Raw -Encoding UTF8 | ConvertFrom-Json
    $version = $config.version
    if ($version -notmatch '^\d+\.\d+\.\d+$') { throw 'Use a stable version in tauri.conf.json.' }
    if (!$env:TAURI_SIGNING_PRIVATE_KEY -and !$env:TAURI_SIGNING_PRIVATE_KEY_PATH) {
        $keyDir = Join-Path $env:LOCALAPPDATA 'mygui-release-signing'
        $privateKey = Join-Path $keyDir 'updater.key'
        $publicKey = Join-Path $keyDir 'updater.key.pub'
        $protectedPassword = Join-Path $keyDir 'signing.dpapi'
        if (!(Test-Path -LiteralPath $privateKey) -or !(Test-Path -LiteralPath $publicKey) -or !(Test-Path -LiteralPath $protectedPassword)) {
            throw 'Provide the updater signing key with TAURI_SIGNING_PRIVATE_KEY or TAURI_SIGNING_PRIVATE_KEY_PATH.'
        }
        if ((Get-Content -LiteralPath $publicKey -Raw).Trim() -cne $config.plugins.updater.pubkey) {
            throw 'The local signing key does not match the updater public key.'
        }
        $env:TAURI_SIGNING_PRIVATE_KEY_PATH = $privateKey
        $securePassword = ConvertTo-SecureString (Get-Content -LiteralPath $protectedPassword -Raw).Trim()
        $env:TAURI_SIGNING_PRIVATE_KEY_PASSWORD = ConvertFrom-SecureString $securePassword -AsPlainText
    }

    & (Join-Path $PSScriptRoot 'build.ps1') -ReuseOcr:$ReuseOcr
    $installer = "src-tauri/target/release/bundle/nsis/$($config.productName)_${version}_x64-setup.exe"
    $stage = "src-tauri/target/github-release/v$version"
    New-Item -ItemType Directory -Path $stage -Force | Out-Null
    $asset = Join-Path $stage 'mygui-windows-x64-setup.exe'
    Copy-Item -LiteralPath $installer -Destination $asset -Force
    npm run tauri -- signer sign --app-version $version $asset
    if ($LASTEXITCODE -ne 0) { throw 'Updater signature generation failed.' }
    Get-Item -LiteralPath $asset, "$asset.sig" | Select-Object FullName, Length
} finally {
    $env:TAURI_SIGNING_PRIVATE_KEY_PATH = $savedKeyPath
    $env:TAURI_SIGNING_PRIVATE_KEY_PASSWORD = $savedKeyPassword
    Pop-Location
}

param([switch]$NoBundle, [switch]$ReuseOcr)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$cargoBin = Join-Path $env:USERPROFILE '.cargo/bin'
if (Test-Path -LiteralPath $cargoBin) { $env:Path = "$cargoBin;$env:Path" }
Push-Location -LiteralPath $root
try {
    & (Join-Path $PSScriptRoot 'setup-models.ps1')
    if ($ReuseOcr) {
        if (!(Test-Path -LiteralPath 'ocr/dist/ocr-worker/ocr-worker.exe' -PathType Leaf)) {
            throw 'Missing OCR build. Run again without -ReuseOcr.'
        }
    } else {
        uv run --no-project python -m PyInstaller --noconfirm --distpath ocr/dist --workpath ocr/build ocr/worker.spec
        if ($LASTEXITCODE -ne 0) { throw 'OCR worker build failed' }
    }
    $tauriArgs = @('run', 'tauri', '--', 'build', '--config', 'src-tauri/tauri.bundle.json')
    if ($NoBundle) { $tauriArgs += '--no-bundle' }
    npm @tauriArgs
    if ($LASTEXITCODE -ne 0) { throw 'Tauri build failed' }
} finally {
    Pop-Location
}


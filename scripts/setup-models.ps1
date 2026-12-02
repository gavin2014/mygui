$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$modelDir = Join-Path $root 'ocr/models'
New-Item -ItemType Directory -Path $modelDir -Force | Out-Null
$modelHashes = [ordered]@{
    det = 'F42C0FBD294D95EAC1A550E131B277DAC97462C8025FA4B6C3CEC1B7894BD3D5'
    rec = 'E16E242DE5937AD92609223F19BC2AFF3727EE40B095F996907C24749BAD251B'
}
foreach ($part in $modelHashes.Keys) {
    $file = "PP-OCRv6_${part}_tiny.onnx"
    $path = Join-Path $modelDir $file
    $hash = $modelHashes[$part]
    if ((Test-Path -LiteralPath $path) -and (Get-FileHash -LiteralPath $path).Hash -eq $hash) { continue }
    $temp = Join-Path $modelDir "$file.download"
    try {
        $uri = "https://www.modelscope.cn/models/RapidAI/RapidOCR/resolve/v3.10.0/onnx/PP-OCRv6/$part/$file"
        Invoke-WebRequest -Uri $uri -OutFile $temp -TimeoutSec 60 -MaximumRetryCount 2 -RetryIntervalSec 2
        if ((Get-FileHash -LiteralPath $temp).Hash -ne $hash) { throw "OCR model checksum mismatch: $file" }
        Move-Item -LiteralPath $temp -Destination $path -Force
    } finally {
        if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Force }
    }
}

param(
    [string]$Destination = "models/tts"
)

$ErrorActionPreference = "Stop"

$modelName = "sherpa-onnx-supertonic-3-tts-int8-2026-05-11"
$modelUrl = "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/$modelName.tar.bz2"
$targetPath = Join-Path $Destination $modelName

if (Test-Path $targetPath) {
    throw "Model directory already exists: $targetPath"
}

$tempPath = Join-Path $env:TEMP ("game-voice-reader-tts-" + [guid]::NewGuid().ToString("N"))
$archivePath = Join-Path $tempPath "$modelName.tar.bz2"

try {
    New-Item -ItemType Directory -Path $tempPath -Force | Out-Null
    New-Item -ItemType Directory -Path $Destination -Force | Out-Null

    Write-Host "Downloading $modelName..."
    Invoke-WebRequest -Uri $modelUrl -OutFile $archivePath

    Write-Host "Extracting model archive..."
    & tar.exe -xjf $archivePath -C $tempPath
    if ($LASTEXITCODE -ne 0) {
        throw "Failed to extract model archive (tar exit code: $LASTEXITCODE)."
    }

    $extractedPath = Join-Path $tempPath $modelName
    foreach ($requiredFile in @(
        "duration_predictor.int8.onnx",
        "text_encoder.int8.onnx",
        "vector_estimator.int8.onnx",
        "vocoder.int8.onnx",
        "tts.json",
        "unicode_indexer.bin",
        "voice.bin"
    )) {
        if (-not (Test-Path (Join-Path $extractedPath $requiredFile))) {
            throw "Required model file is missing from the archive: $requiredFile"
        }
    }

    Move-Item -Path $extractedPath -Destination $targetPath
    Write-Host "Model installed: $targetPath"
}
finally {
    if (Test-Path $tempPath) {
        Remove-Item -Path $tempPath -Recurse -Force
    }
}

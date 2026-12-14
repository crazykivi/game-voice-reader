param(
    [string]$Destination = "models/tts"
)

$ErrorActionPreference = "Stop"

$modelName = "sherpa-onnx-supertonic-3-tts-int8-2026-05-11"
$modelUrl = "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/$modelName.tar.bz2"
$targetPath = Join-Path $Destination $modelName

if (Test-Path $targetPath) {
    throw "Каталог модели уже существует: $targetPath"
}

$tempPath = Join-Path $env:TEMP ("game-voice-reader-tts-" + [guid]::NewGuid().ToString("N"))
$archivePath = Join-Path $tempPath "$modelName.tar.bz2"

try {
    New-Item -ItemType Directory -Path $tempPath -Force | Out-Null
    New-Item -ItemType Directory -Path $Destination -Force | Out-Null

    Write-Host "Скачивание $modelName..."
    Invoke-WebRequest -Uri $modelUrl -OutFile $archivePath

    Write-Host "Распаковка модели..."
    & tar.exe -xjf $archivePath -C $tempPath
    if ($LASTEXITCODE -ne 0) {
        throw "Не удалось распаковать архив модели (tar exit code: $LASTEXITCODE)."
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
            throw "В архиве отсутствует обязательный файл: $requiredFile"
        }
    }

    Move-Item -Path $extractedPath -Destination $targetPath
    Write-Host "Модель установлена: $targetPath"
}
finally {
    if (Test-Path $tempPath) {
        Remove-Item -Path $tempPath -Recurse -Force
    }
}

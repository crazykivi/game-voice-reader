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
$tarPath = [System.IO.Path]::ChangeExtension($archivePath, ".tar")

try {
    New-Item -ItemType Directory -Path $tempPath -Force | Out-Null
    New-Item -ItemType Directory -Path $Destination -Force | Out-Null

    Write-Host "Downloading $modelName..."
    Invoke-WebRequest -Uri $modelUrl -OutFile $archivePath

    $bzip2Command = Get-Command bzip2.exe -ErrorAction SilentlyContinue
    $bzip2Path = if ($bzip2Command) { $bzip2Command.Source } else { $null }

    if (-not $bzip2Path) {
        $candidatePaths = @(
            (Join-Path $env:ProgramFiles "Git\usr\bin\bzip2.exe"),
            (Join-Path $env:LOCALAPPDATA "Programs\Git\usr\bin\bzip2.exe"),
            "C:\msys64\usr\bin\bzip2.exe",
            "C:\mingw64\bin\bzip2.exe"
        )

        foreach ($candidatePath in $candidatePaths) {
            if (Test-Path $candidatePath) {
                $bzip2Path = $candidatePath
                break
            }
        }
    }

    if (-not $bzip2Path) {
        throw "bzip2.exe was not found. Install it with MSYS2 (pacman -S bzip2) or Git for Windows, then run this script again."
    }

    Write-Host "Decompressing archive..."
    & $bzip2Path -dkf $archivePath
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path $tarPath)) {
        throw "Failed to decompress model archive (bzip2 exit code: $LASTEXITCODE)."
    }

    Write-Host "Extracting model files..."
    & tar.exe -xf $tarPath -C $tempPath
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

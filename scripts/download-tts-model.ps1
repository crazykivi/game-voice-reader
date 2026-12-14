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

    $sevenZipCommand = Get-Command 7z.exe -ErrorAction SilentlyContinue
    if (-not $sevenZipCommand) {
        $sevenZipCommand = Get-Command 7zz.exe -ErrorAction SilentlyContinue
    }

    $sevenZipPath = if ($sevenZipCommand) { $sevenZipCommand.Source } else { $null }

    if (-not $sevenZipPath) {
        $candidatePaths = @(
            (Join-Path $env:ProgramFiles "7-Zip\7z.exe"),
            (Join-Path ${env:ProgramFiles(x86)} "7-Zip\7z.exe"),
            (Join-Path $env:LOCALAPPDATA "Programs\7-Zip\7z.exe")
        )

        foreach ($candidatePath in $candidatePaths) {
            if (Test-Path $candidatePath) {
                $sevenZipPath = $candidatePath
                break
            }
        }
    }

    if ($sevenZipPath) {
        Write-Host "Extracting archive with 7-Zip..."
        & $sevenZipPath x $archivePath "-o$tempPath" -y
        if ($LASTEXITCODE -ne 0) {
            throw "Failed to decompress model archive with 7-Zip (exit code: $LASTEXITCODE)."
        }

        # BZip2 streams do not always preserve the expected output filename in 7-Zip.
        $decompressedFiles = @(
            Get-ChildItem -LiteralPath $tempPath -File -Recurse |
                Where-Object { $_.FullName -ne $archivePath }
        )

        if (-not (Test-Path $tarPath)) {
            if ($decompressedFiles.Count -ne 1) {
                throw "Expected one decompressed TAR file, found $($decompressedFiles.Count)."
            }

            Move-Item -LiteralPath $decompressedFiles[0].FullName -Destination $tarPath
        }

        Write-Host "Extracting TAR contents with 7-Zip..."
        & $sevenZipPath x $tarPath "-o$tempPath" -y
        if ($LASTEXITCODE -ne 0) {
            throw "Failed to extract model files with 7-Zip (exit code: $LASTEXITCODE)."
        }
    }
    else {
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
            throw "Neither 7-Zip nor bzip2.exe was found. Install 7-Zip or bzip2, then run this script again."
        }

        Write-Host "Decompressing archive with bzip2..."
        & $bzip2Path -dkf $archivePath
        if ($LASTEXITCODE -ne 0 -or -not (Test-Path $tarPath)) {
            throw "Failed to decompress model archive (bzip2 exit code: $LASTEXITCODE)."
        }

        Write-Host "Extracting model files with tar..."
        & tar.exe -xf $tarPath -C $tempPath
        if ($LASTEXITCODE -ne 0) {
            throw "Failed to extract model archive (tar exit code: $LASTEXITCODE)."
        }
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

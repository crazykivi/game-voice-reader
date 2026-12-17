# -*- mode: python ; coding: utf-8 -*-
"""PyInstaller spec для Windows-сборки Game Voice Reader (onedir, консоль)."""
import os

from PyInstaller.utils.hooks import collect_submodules

project_root = os.path.abspath(globals().get("SPECPATH") or os.getcwd())

hiddenimports = collect_submodules("mss") + [
    "winocr",
    "winrt",
    "winrt.runtime",
    "winrt.system",
    "winrt.windows.foundation",
    "winrt.windows.foundation.collections",
    "winrt.windows.globalization",
    "winrt.windows.graphics.imaging",
    "winrt.windows.media.ocr",
    "winrt.windows.storage.streams",
    "keyboard",
    "sounddevice",
    "omegaconf",
    "PIL.ImageTk",
]

datas = []
for name in ("LICENSE", "README.md", os.path.join("docs", "THIRD-PARTY-NOTICES.md")):
    path = os.path.join(project_root, name)
    if os.path.isfile(path):
        datas.append((path, "."))

model_dir = os.path.join(project_root, "models", "silero")
if os.path.isdir(model_dir):
    datas.append((model_dir, os.path.join("models", "silero")))

a = Analysis(
    [os.path.join(project_root, "voice_sub.py")],
    pathex=[project_root],
    binaries=[],
    datas=datas,
    hiddenimports=hiddenimports,
    hookspath=[],
    hooksconfig={},
    runtime_hooks=[],
    excludes=["pytest", "mypy", "ruff"],
    noarchive=False,
)

pyz = PYZ(a.pure)

exe = EXE(
    pyz,
    a.scripts,
    [],
    exclude_binaries=True,
    name="GameVoiceReader",
    debug=False,
    bootloader_ignore_signals=False,
    strip=False,
    upx=False,
    console=True,
)

coll = COLLECT(
    exe,
    a.binaries,
    a.datas,
    strip=False,
    upx=False,
    upx_exclude=[],
    name="GameVoiceReader",
)

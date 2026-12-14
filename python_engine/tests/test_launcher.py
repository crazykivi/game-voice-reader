import os
import subprocess
import sys
from pathlib import Path


def test_launcher_import_does_not_eagerly_load_torch():
    root = Path(__file__).resolve().parents[1]
    result = subprocess.run(
        [
            sys.executable,
            "-c",
            "import sys; import launcher; assert 'torch' not in sys.modules",
        ],
        cwd=root,
        env={**os.environ, "PYTHONPATH": str(root)},
        capture_output=True,
        text=True,
        check=False,
    )
    assert result.returncode == 0, result.stdout + result.stderr

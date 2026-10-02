#!/usr/bin/env python3
"""
Run only when src/requirements.txt changes.
Downloads manylinux wheels compatible with Lambda (Linux x86_64 / Python 3.12)
and zips them into layer.zip for the CDK LayerVersion construct.

Usage: python zip_layer.py
"""
import shutil
import subprocess
import zipfile
from pathlib import Path

ROOT = Path(__file__).parent
BUILD_DIR = ROOT / ".layer_build" / "python"
LAYER_ZIP = ROOT / "layer.zip"


def main():
    print("Cleaning build dir...")
    if BUILD_DIR.exists():
        shutil.rmtree(BUILD_DIR)
    BUILD_DIR.mkdir(parents=True)

    print("Downloading Linux x86_64 wheels...")
    subprocess.run(
        [
            "pip", "install",
            "--platform", "manylinux2014_x86_64",
            "--implementation", "cp",
            "--python-version", "3.12",
            "--only-binary=:all:",
            "-r", str(ROOT / "src" / "requirements.txt"),
            "-t", str(BUILD_DIR),
            "--quiet",
        ],
        check=True,
    )

    print(f"Writing {LAYER_ZIP}...")
    zip_root = BUILD_DIR.parent  # .layer_build/ — zip preserves python/ prefix
    with zipfile.ZipFile(LAYER_ZIP, "w", zipfile.ZIP_DEFLATED) as zf:
        for f in zip_root.rglob("*"):
            if f.is_file():
                zf.write(f, f.relative_to(zip_root))

    print(f"Done — {LAYER_ZIP.stat().st_size / 1024 / 1024:.1f} MB")


if __name__ == "__main__":
    main()

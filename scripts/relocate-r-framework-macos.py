#!/usr/bin/env python3
"""Copy an R.framework into an app bundle with a relocatable R_HOME.

Usage: relocate-r-framework-macos.py <source R.framework> <destination R.framework>

The copied launcher, Rscript wrapper and Mach-O install names are rewritten so
that R resolves its home from the bundle location, not /Library/Frameworks.
Framework-root symlinks are removed afterwards because codesign rejects
unsealed root entries; Versions/Current is kept.
"""
from __future__ import annotations

import os
import shutil
import subprocess
import sys
from pathlib import Path

PREFIXES = (
    "/Library/Frameworks/R.framework/Versions/4.5-arm64/Resources/",
    "/Library/Frameworks/R.framework/Resources/",
)


def run(args: list[str]) -> None:
    subprocess.run(args, check=True, capture_output=True)


def macho_deps(path: Path) -> list[str] | None:
    completed = subprocess.run(["otool", "-L", str(path)], capture_output=True, text=True)
    if completed.returncode != 0:
        return None
    lines = completed.stdout.splitlines()
    if len(lines) < 2:
        return None
    return [line.strip().split(" (", 1)[0] for line in lines[1:] if line.strip()]


def main() -> None:
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    src = Path(sys.argv[1])
    dst = Path(sys.argv[2])
    if not src.is_dir():
        sys.exit(f"R.framework not found: {src}")
    if dst.exists():
        shutil.rmtree(dst)
    dst.parent.mkdir(parents=True, exist_ok=True)
    shutil.copytree(src, dst, symlinks=True)

    version_dir = dst / "Versions" / "4.5-arm64"
    resources = version_dir / "Resources"

    launcher = resources / "bin" / "R"
    text = launcher.read_text()
    text = text.replace(
        "R_HOME_DIR=/Library/Frameworks/R.framework/Resources",
        'R_HOME_DIR="$(cd "$(dirname "$0")/.." && pwd -P)"',
    )
    text = text.replace("/Library/Frameworks/R.framework/Resources", "${R_HOME_DIR}")
    launcher.write_text(text)

    rscript = resources / "bin" / "Rscript"
    rscript_bin = resources / "bin" / "Rscript-bin"
    if rscript_bin.exists():
        rscript_bin.unlink()
    rscript.rename(rscript_bin)
    rscript.write_text(
        "#!/bin/sh\n"
        'R_HOME_DIR="$(cd "$(dirname "$0")/.." && pwd -P)"\n'
        'if [ "$#" -eq 0 ]; then\n'
        '  exec "$R_HOME_DIR/bin/R" --no-echo --no-restore\n'
        'fi\n'
        'case "$1" in\n'
        '  --version) exec "$R_HOME_DIR/bin/R" --version ;;\n'
        '  --help) exec "$R_HOME_DIR/bin/R" --help ;;\n'
        '  -e)\n'
        '    expr="$2"\n'
        '    shift 2\n'
        '    exec "$R_HOME_DIR/bin/R" --no-echo --no-restore -e "$expr" --args "$@"\n'
        '    ;;\n'
        '  *)\n'
        '    script="$1"\n'
        '    shift\n'
        '    exec "$R_HOME_DIR/bin/R" --no-echo --no-restore --file="$script" --args "$@"\n'
        '    ;;\n'
        'esac\n'
    )
    rscript.chmod(0o755)

    patched = 0
    for path in resources.rglob("*"):
        if path.is_symlink() or not path.is_file():
            continue
        if ".dSYM" in path.parts:
            continue
        deps = macho_deps(path)
        if deps is None:
            continue
        changed = False
        for dep in deps:
            rel = None
            for prefix in PREFIXES:
                if dep.startswith(prefix):
                    rel = dep[len(prefix):]
                    break
            if rel is None:
                continue
            target = resources / rel
            new = "@loader_path/" + os.path.relpath(target, path.parent)
            run(["install_name_tool", "-change", dep, new, str(path)])
            changed = True
        if path.parent == resources / "lib" and path.suffix == ".dylib":
            run(["install_name_tool", "-id", f"@loader_path/{path.name}", str(path)])
            changed = True
        if changed:
            subprocess.run(["codesign", "--force", "-s", "-", str(path)], capture_output=True)
            patched += 1

    for entry in dst.iterdir():
        if entry.is_symlink():
            entry.unlink()

    print(f"relocated R framework: {dst} (patched {patched} Mach-O files)")


if __name__ == "__main__":
    main()

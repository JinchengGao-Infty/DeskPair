"""Build an attended-only Windows executable without modifying the Go cache."""
from pathlib import Path
import os
import shutil
import subprocess
import tempfile

root = Path(__file__).resolve().parent
dest = root / "dist" / "DeskPair.exe"
dest.parent.mkdir(exist_ok=True)
env = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0", GOWORK="off")
with tempfile.TemporaryDirectory(prefix="deskpair-") as temp:
    src = Path(temp)
    for name in ("go.mod", "go.sum", "known_hosts", "LICENSE", "NOTICE", "THIRD_PARTY.txt"):
        shutil.copyfile(root / name, src / name)
    for path in root.glob("*.go"):
        shutil.copyfile(path, src / path.name)
    subprocess.run(["go", "run", "github.com/tc-hib/go-winres@v0.3.3", "make",
                    "--arch", "amd64", "--out", str(src / "rsrc")], cwd=root, check=True)
    subprocess.run(["go", "mod", "vendor"], cwd=src, env=env, check=True)
    upstream = src / "vendor/github.com/owenthereal/upterm"
    subprocess.run(["git", "apply", str(root / "tools/attended.patch")],
                   cwd=upstream, check=True)
    subprocess.run(["go", "build", "-mod=vendor", "-trimpath",
                    "-ldflags=-s -w -H=windowsgui", "-o", str(dest), "."],
                   cwd=src, env=env, check=True)
print(dest)

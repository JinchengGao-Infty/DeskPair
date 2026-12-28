"""Build DeskPair with its attended-session restrictions in a private vendor tree."""
import argparse
import os
from pathlib import Path
import plistlib
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent
DIST = ROOT / "dist"
VERSION = "0.4.0"
NOTICES = ("LICENSE", "NOTICE", "THIRD_PARTY.txt")


def run(*cmd, cwd=ROOT, **env):
    subprocess.run(cmd, cwd=cwd, env=dict(os.environ, GOWORK="off", **env), check=True)


def prepare(src):
    for name in ("go.mod", "go.sum", "known_hosts", *NOTICES):
        shutil.copyfile(ROOT / name, src / name)
    for pattern in ("*.go", "*.m", "*.h"):
        for path in ROOT.glob(pattern):
            shutil.copyfile(path, src / path.name)
    run("go", "mod", "vendor", cwd=src)
    upstream = src / "vendor/github.com/owenthereal/upterm"
    run("git", "apply", ROOT / "tools/attended.patch", cwd=upstream)


def compile_host(src, target, arch, output):
    flags = "-s -w"
    if target == "windows":
        run("go", "run", "github.com/tc-hib/go-winres@v0.3.3", "make",
            "--arch", arch, "--out", src / "rsrc")
        flags += " -H=windowsgui"
    run("go", "build", "-mod=vendor", "-trimpath", "-ldflags=" + flags,
        "-o", output, ".", cwd=src, GOOS=target, GOARCH=arch,
        CGO_ENABLED="1" if target == "darwin" else "0", MACOSX_DEPLOYMENT_TARGET="13.0")


def mac_app(src):
    app = src / "DeskPair.app"
    binary = app / "Contents/MacOS/DeskPair"
    resources = app / "Contents/Resources"
    resources.mkdir(parents=True)
    binary.parent.mkdir()
    for name in NOTICES:
        shutil.copyfile(ROOT / name, resources / name)
    iconset = src / "DeskPair.iconset"
    iconset.mkdir()
    for n in (16, 32, 128, 256, 512):
        for scale, suffix in ((1, ""), (2, "@2x")):
            run("rsvg-convert", "-w", str(n*scale), "-o", iconset / f"icon_{n}x{n}{suffix}.png",
                ROOT / "winres/deskpair.svg")
    run("iconutil", "-c", "icns", iconset, "-o", resources / "DeskPair.icns")
    info = dict(CFBundleIdentifier="com.github.JinchengGao-Infty.DeskPair",
                CFBundleName="DeskPair", CFBundleExecutable="DeskPair",
                CFBundlePackageType="APPL", CFBundleIconFile="DeskPair.icns",
                CFBundleVersion=VERSION, CFBundleShortVersionString=VERSION,
                LSMinimumSystemVersion="13.0", NSHighResolutionCapable=True)
    (app / "Contents/Info.plist").write_bytes(plistlib.dumps(info))
    for arch in ("arm64", "amd64"):
        compile_host(src, "darwin", arch, src / arch)
    run("lipo", "-create", src / "arm64", src / "amd64", "-output", binary)
    run("codesign", "--force", "--sign", "-", app)
    run("codesign", "--verify", "--strict", app)
    run("ditto", "-c", "-k", "--keepParent", app, DIST / "DeskPair-macOS-universal.zip")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("platform", nargs="?", default="windows", choices=("windows", "linux", "macos"))
    target = parser.parse_args().platform
    DIST.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="deskpair-") as temp:
        src = Path(temp)
        prepare(src)
        if target == "macos":
            mac_app(src)
        elif target == "linux":
            for arch in ("amd64", "arm64"):
                compile_host(src, "linux", arch, DIST / ("deskpair-linux-" + arch))
        else:
            compile_host(src, "windows", "amd64", DIST / "DeskPair.exe")
    print(DIST)

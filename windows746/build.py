"""Build the Windows 746 launcher without redistributing the client sources."""
import hashlib
import os
from pathlib import Path
import subprocess
import urllib.request
import zipfile

URL = "https://raw.githubusercontent.com/TerryGomes/System-Interlude-W10/3140565bc/system/l2.ini"
SHA256 = "47ec2250baf066df88fb441f5d804bf4bfceafd3a8f6600b6212ae0076ce3270"


def main():
    os.chdir(Path(__file__).resolve().parent)
    ini = Path("l2.ini")
    if ini.exists():
        data = ini.read_bytes()
    else:
        with urllib.request.urlopen(URL, timeout=30) as response:
            data = response.read(65536)
    if hashlib.sha256(data).hexdigest() != SHA256:
        raise SystemExit("Unexpected l2.ini SHA-256")
    if not ini.exists():
        with ini.open("xb") as file:
            file.write(data)
    subprocess.run(
        ["go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w -H windowsgui",
         "-o", "Solo746.exe", "."],
        env=dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0"),
        check=True,
    )
    folder = Path("releases")
    folder.mkdir(exist_ok=True)
    target = folder / "Solo746-Windows.zip"
    with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as archive:
        for name in ("Solo746.exe", "README.txt"):
            archive.write(name)
    print(target, hashlib.sha256(target.read_bytes()).hexdigest())


if __name__ == "__main__":
    main()

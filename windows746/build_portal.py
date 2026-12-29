"""Build both public Windows launchers without including game files."""
from pathlib import Path
import hashlib
import os
import subprocess
import tempfile
import zipfile

out = Path("releases")
out.mkdir(exist_ok=True)
for edition in ("Interlude", "HighFive"):
    name = "Solo-" + edition
    target = out / (name + ".zip")
    with tempfile.TemporaryDirectory() as work:
        exe = Path(work) / (name + ".exe")
        subprocess.run(["go", "build", "-buildvcs=false", "-trimpath",
                        "-ldflags=-s -w -X main.edition=" + edition, "-o", exe,
                        "portal_windows.go", "relay.go", "launch_windows.go"],
                       env=dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0"), check=True)
        with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as z:
            z.write(exe, exe.name)
            z.writestr("README.txt", "L2Solo · " + edition + "\r\nИзвлеките лаунчер в отдельную папку. Запустите EXE и подтвердите установку с https://l2.etk3.xyz/. Если сборка ещё не опубликована, повторите позже. Лаунчер проверяет SHA-256. Существующие папки не обновляются. Для входа используйте игровой пароль.\r\n")
    print(hashlib.sha256(target.read_bytes()).hexdigest(), target)

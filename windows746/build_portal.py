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
    select = r"system\L2.exe" if edition == "Interlude" else r"system\L2.bin или system\L2.exe"
    target = out / (name + ".zip")
    with tempfile.TemporaryDirectory() as work:
        exe = Path(work) / (name + ".exe")
        subprocess.run(["go", "build", "-buildvcs=false", "-trimpath",
                        "-ldflags=-s -w -X main.edition=" + edition, "-o", exe,
                        "portal_windows.go", "relay.go", "launch_windows.go"],
                       env=dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0"), check=True)
        with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as z:
            z.write(exe, exe.name)
            z.writestr("README.txt", "L2Solo · " + edition + "\r\nЕсли клиент установлен, распакуйте лаунчер рядом с папкой system или выберите " + select + " при запуске. Для загрузки новой игры запустите лаунчер в пустой папке и выберите «Нет». Закройте игру перед обновлением. Лаунчер проверит хроники, подпись и SHA-256. Исходные файлы сохраняются в L2Solo-backup-*. Для ручного отката закройте игру, удалите только файлы из списка added.txt относительно корня игры, затем верните содержимое system и systextures из резервной копии. Если сайт недоступен, можно запустить установленную игру без проверки файлов и обновления. Подтверждайте запуск только для доверенного клиента. Для входа используйте игровой пароль.\r\n")
    print(hashlib.sha256(target.read_bytes()).hexdigest(), target)

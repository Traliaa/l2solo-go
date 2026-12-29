"""Exercise supervisor crashes and database lock contention on disposable PostgreSQL."""
import json
import os
from pathlib import Path
import re
import signal
import socket
import struct
import subprocess as sp
import tempfile
import time
from urllib.request import urlopen


def wait(check, timeout=30):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if check():
            return
        time.sleep(.1)
    raise RuntimeError("timeout waiting for supervisor test")


def port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def verify(root, env):
    binary = "bin/l2solo"
    logs = root / "events.log"
    login, first, second = port(), 7780, 7781
    status = f"127.0.0.1:{port()}"
    env.update(LOGIN_STATUS_LISTEN=status, LOGIN_LISTEN=f"127.0.0.1:{login}", GAME_LISTEN=f"127.0.0.1:{first}",
               L2_RUNTIME_DIR=str(root), DATABASE_URL=f"host={root} dbname=postgres sslmode=disable")

    psql = ["psql", "-XAt", "-h", str(root), "-d", "postgres", "-v", "ON_ERROR_STOP=1"]

    def query(stmt):
        return sp.check_output([*psql, "-c", stmt], env=env, text=True, timeout=5).strip()

    def pids(event):
        return [int(pid) for pid in re.findall(event + r" pid=(\d+)", logs.read_text())]

    def states():
        return query("SELECT string_agg(runtime_state,',' ORDER BY id) FROM game_servers")

    def handshake():
        with socket.create_connection(("127.0.0.1", login), timeout=3) as sock:
            if not sock.recv(194):
                raise RuntimeError("login connection closed")

    sp.run([binary, "migrate"], check=True, env=env, timeout=30, stderr=sp.PIPE)
    query("INSERT INTO game_servers(id,name,address,port,wanted) VALUES "
          f"(1,'First','127.0.0.1',{first},true),(2,'Second','127.0.0.1',{second},true)")
    with logs.open("w") as out:
        proc = sp.Popen([binary, "supervisor"], env=env, stderr=out, start_new_session=True)

        def send(pid, sig):
            if os.getpgid(pid) != proc.pid:
                raise RuntimeError("unexpected process group")
            os.kill(pid, sig)

        try:
            wait(lambda: states() == "online,online" and pids("login started"))
            def check_status():
                with urlopen(f"http://{status}/", timeout=3) as response:
                    expected = f"Solo · Interlude\nLogin Server · TCP {login}\nGame Server · ONLINE · character preview\n"
                    if response.read().decode() != expected:
                        raise RuntimeError("incompatible status with two worlds")

            check_status()

            def observe(server, game_port):
                for route in ("snapshot", "actors", "heroes"):
                    with urlopen(f"http://127.0.0.1:{18100 + game_port - 7777}/{route}", timeout=4) as response:
                        if json.load(response)["server"] != server:
                            raise RuntimeError(f"wrong world on {route}")

            observe(1, first)
            observe(2, second)
            original = set(pids(r"worker attached server=\d+"))
            if len(original) != 3:
                raise RuntimeError("expected login and two worlds")
            with socket.create_connection(("127.0.0.1", second), timeout=2) as game:
                for generation in (1, 2):
                    wait(lambda: len(pids("supervisor standby armed")) >= generation)
                    active = pids("supervisor active")[-1]
                    spare = pids("supervisor standby armed")[-1]
                    send(spare, signal.SIGSTOP)
                    try:
                        send(active, signal.SIGKILL)
                        if generation == 1:
                            proc.wait(timeout=5)
                        time.sleep(.5)
                        handshake()
                    finally:
                        send(spare, signal.SIGCONT)
                    wait(lambda: len(pids(r"worker attached server=\d+")) >= 3*(generation+1))
                    if pids("supervisor active")[-1] != spare or set(pids(r"worker attached server=\d+")) != original:
                        raise RuntimeError("unexpected worker replacement")
                    handshake()
                    game.settimeout(.2)
                    try:
                        game.recv(1)
                        raise RuntimeError("game connection closed")
                    except socket.timeout:
                        pass
                    print(f"supervisor {active} -> {spare}, workers {sorted(original)}")
            wait(lambda: len(pids("supervisor standby armed")) >= 3)
            # Force an actual command timeout, then hold the old owner's lock
            # beyond the former three-attempt limit without blocking world reads.
            spare = pids("supervisor standby armed")[-1]
            with (sp.Popen(psql, env=env, stdin=sp.PIPE, text=True, stdout=sp.DEVNULL) as blocker,
                  socket.create_connection(("127.0.0.1", first), timeout=3) as game1,
                  socket.create_connection(("127.0.0.1", second), timeout=3) as game2,
                  socket.create_connection(("127.0.0.1", login), timeout=3) as auth):
                if len(auth.recv(194, socket.MSG_WAITALL)) != 194:
                    raise RuntimeError("login handshake failed")
                send(spare, signal.SIGSTOP)
                try:
                    lock_count = ("SELECT count(*) FROM pg_locks WHERE locktype='advisory' "
                                  "AND classid=751006 AND objid=2106 AND granted")
                    if query(lock_count) != "1":
                        raise RuntimeError("expected one active manager")
                    blocker.stdin.write("BEGIN; LOCK TABLE game_servers IN ACCESS EXCLUSIVE MODE;\n")
                    blocker.stdin.flush()
                    wait(lambda: query(lock_count) == "0", timeout=12)
                    blocker.stdin.write("COMMIT; SELECT pg_advisory_lock(751006,2106);\n")
                    blocker.stdin.flush()
                    wait(lambda: query(lock_count) == "1", timeout=5)
                finally:
                    send(spare, signal.SIGCONT)
                wait(lambda: "supervisor takeover delayed" in logs.read_text())
                time.sleep(7)
                handshake()
                observe(1, first)
                observe(2, second)
                if len(pids("supervisor active")) != 3:
                    raise RuntimeError("takeover before management lock release")
                blocker.stdin.close()
                blocker.wait(timeout=5)
                wait(lambda: len(pids(r"worker attached server=\d+")) >= 12, timeout=15)
                adopted = set(pids(r"worker attached server=\d+")[-3:])
                if pids("supervisor active")[-1] != spare or adopted != original:
                    raise RuntimeError("worker replacement after lock contention")
                for game in (game1, game2):
                    game.sendall(struct.pack("<HBI", 7, 0, 746))
                    if game.recv(4, socket.MSG_WAITALL) != struct.pack("<HBB", 25, 0, 1):
                        raise RuntimeError("game connection lost during lock contention")
                auth.settimeout(.2)
                try:
                    auth.recv(1)
                    raise RuntimeError("login connection lost during lock contention")
                except socket.timeout:
                    pass
            wait(lambda: len(pids("supervisor standby armed")) >= 4 and states() == "online,online")
            check_status()
            print(f"database lock released, supervisor {spare} adopted {sorted(original)}")
            spare = pids("supervisor standby armed")[-1]
            send(spare, signal.SIGSTOP)
            try:
                send(pids("supervisor active")[-1], signal.SIGKILL)
                time.sleep(.5)
                query("UPDATE game_servers SET wanted=false,command_revision=command_revision+1 WHERE id=1")
            finally:
                send(spare, signal.SIGCONT)
            wait(lambda: states() == "offline,online" and not list(root.glob("l2-*/1.sock")))
            handshake()
            if pids("supervisor active")[-1] != spare or set(pids(r"worker attached server=\d+")) != original:
                raise RuntimeError("unexpected replacement after queued stop")
            observe(2, second)
            print("stop queued during failover applied")
            query("UPDATE game_servers SET wanted=true,command_revision=command_revision+1 WHERE id=1")
            wait(lambda: states() == "online,online")
            handshake()
            observe(1, first)
            send(pids("supervisor active")[-1], signal.SIGTERM)
            wait(lambda: not list(root.glob("l2-*/*.sock")))
            print("manual stop/start and clean shutdown passed")
        except Exception:
            print(logs.read_text()[-2500:])
            raise
        finally:
            try:
                os.killpg(proc.pid, signal.SIGTERM)
            except ProcessLookupError:
                pass
            proc.wait(timeout=10)


if __name__ == "__main__":
    env = {key: os.environ[key] for key in ("HOME", "PATH", "CT0_DATAPACK")}
    with tempfile.TemporaryDirectory(dir="/tmp", prefix="l2-fail-") as tmp:
        base = Path(tmp)
        data = str(base / "data")
        sp.run(["initdb", "-D", data, "-A", "trust", "-E", "UTF8", "--locale=C"], env=env, check=True, stdout=sp.DEVNULL)
        env["PGPORT"] = str(port())
        env["LC_ALL"] = "C"
        try:
            sp.run(["pg_ctl", "-D", data, "-l", str(base / "pg.log"), "-o", f"-k {base} -c listen_addresses=", "start"], env=env, check=True)
        except Exception:
            print((base / "pg.log").read_text())
            raise
        try:
            verify(base, env)
        finally:
            sp.run(["pg_ctl", "-D", data, "stop"], env=env, check=True)

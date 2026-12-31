#!/usr/bin/python3 -I
"""Owner opt-in on the Debian application host after migrations 082 and 083.

Run as root with the migration owner's trusted PGSERVICE. Use a dedicated
admin panel role (l2solo_panel or soloapp) and the verified active systemd
--supervisor-unit. The shared l2solo_web role is revocation-only.
See docs/WORLD_WIPE_INSTALL.md. Re-enable after login-worker replacement
or host reboot. No world command, role creation or password change.
"""

import argparse
import ctypes as C
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import tempfile

PROOF = Path("/run/l2solo-world-wipe.json")
SYSTEMCTL = "/usr/bin/systemctl"
PSQL = "/usr/bin/psql"


def require(condition, reason):
    if not condition:
        raise RuntimeError(reason)


def output(*args):
    return subprocess.check_output(args, text=True, timeout=5).strip()


def unit(name, field):
    return output(SYSTEMCTL, "show", "--property=" + field, "--value", name)


def process(name, commands):
    require(unit(name, "ActiveState") == "active", "inactive service: " + name)
    pid = int(unit(name, "MainPID"))
    require(pid > 1, "service not running: " + name)
    proc = Path("/proc") / str(pid)
    require(proc.stat().st_uid != 0, "root service not supported")
    require(
        os.path.samefile(proc / "ns/net", "/proc/self/ns/net"),
        "network namespaces differ",
    )
    args = (proc / "cmdline").read_bytes().split(b"\0")
    require(len(args) > 1 and args[1] in commands, "unexpected service command")
    return proc


def conninfo(proc):
    # Parse only. No shell, no DSN on argv and no connection as the service.
    env = dict(
        x.split(b"=", 1)
        for x in (proc / "environ").read_bytes().split(b"\0")
        if b"=" in x
    )
    require(env.get(b"DATABASE_URL"), "missing service database configuration")

    class Option(C.Structure):
        _fields_ = [
            (k, C.c_char_p)
            for k in ("keyword", "envvar", "compiled", "val", "label", "dispchar")
        ] + [("dispsize", C.c_int)]

    lib = C.CDLL("libpq.so.5")
    lib.PQconninfoParse.restype = C.POINTER(Option)
    lib.PQconninfoParse.argtypes = [C.c_char_p, C.POINTER(C.c_char_p)]
    lib.PQconninfoFree.argtypes = [C.POINTER(Option)]
    lib.PQconninfoFree.restype = None
    opts = lib.PQconninfoParse(env[b"DATABASE_URL"], None)
    require(opts, "cannot parse service database configuration")
    try:
        values = {}
        for opt in opts:
            if not opt.keyword:
                break
            if opt.val and opt.keyword in (
                b"user",
                b"host",
                b"port",
                b"dbname",
                b"service",
            ):
                values[opt.keyword] = opt.val.decode()
        require(
            b"service" not in values and not env.get(b"PGSERVICE"),
            "ambiguous DB service",
        )
        return values[b"user"], (
            values[b"host"],
            values.get(b"port", "5432"),
            values[b"dbname"],
        )
    finally:
        lib.PQconninfoFree(opts)


def group_processes(supervisor_unit):
    group = unit(supervisor_unit, "ControlGroup")
    require(
        group.startswith("/") and group != "/" and not group.startswith("//") and ".." not in group,
        "unexpected cgroup",
    )
    pids = (Path("/sys/fs/cgroup") / group[1:] / "cgroup.procs").read_text().split()
    return [Path("/proc") / pid for pid in pids]


def socket_ids(proc):
    result = set()
    for fd in (proc / "fd").iterdir():
        link = os.readlink(fd)
        if link.startswith("socket:["):
            result.add(link[8:-1])
    return result


def login_socket(supervisor, supervisor_unit, expected=None):
    processes = group_processes(supervisor_unit)
    require(supervisor in processes, "supervisor outside service cgroup")
    sockets = set()
    workers = []
    for child in processes:
        if (child / "cmdline").read_bytes().split(b"\0")[1:2] != [b"login-worker"]:
            continue
        require(
            child.stat().st_uid == supervisor.stat().st_uid
            and os.path.samefile(child / "ns/net", supervisor / "ns/net")
            and os.path.samefile(child / "exe", supervisor / "exe"),
            "unexpected login identity",
        )
        workers.append(child)
        sockets.update(socket_ids(child))
    require(len(workers) == 1 and (expected is None or workers == [expected]),
            "ambiguous login-worker identity")
    matches = []
    for line in Path("/proc/net/unix").read_text().splitlines()[1:]:
        f = line.split()
        if len(f) != 8 or f[6] not in sockets or f[3:6] != ["00010000", "0001", "01"]:
            continue
        path = Path(f[7])
        if path.name != "0.sock":
            continue
        uid = supervisor.stat().st_uid
        require(
            path.is_absolute()
            and re.fullmatch(r"l2-%d-[0-9a-f]{16}" % uid, path.parent.name),
            "unexpected login socket",
        )
        folder = workers[0] / "root" / str(path.parent)[1:]
        info = folder.lstat()
        require(
            folder.is_dir()
            and not folder.is_symlink()
            and info.st_uid == uid
            and info.st_mode & 0o777 == 0o700
            and (folder / "0.sock").is_socket(),
            "unsafe worker directory",
        )
        matches.append((str(path.parent), f[6]))
    require(len(matches) == 1, "cannot uniquely identify login worker")
    if expected is not None:
        inode = matches[0][1]
        require(all(inode not in socket_ids(p) for p in processes if p != expected),
                "login socket has multiple owners")
    return matches[0]


def initial_target(target):
    # Compare complete DSNs first. pgx uses the first endpoint for runtimeDir
    # even with fallbacks. Require the owner to reach that same primary route.
    hosts, ports, database = target
    names, numbers = hosts.split(","), ports.split(",")
    require(all(names) and len(set(names)) == len(names)
            and len(numbers) in (1, len(names))
            and all(re.fullmatch(r"[0-9]{1,5}", n) and 0 < int(n) <= 65535
                    for n in numbers), "ambiguous database endpoints")
    return names[0], str(int(numbers[0])), database


def inspect(role, supervisor_unit="l2login.service", standby=False, direct=False, runtime_host=None):
    require(role in ("l2solo_panel", "soloapp"), "dedicated panel role required")
    require(
        re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.@-]{0,245}\.service", supervisor_unit),
        "invalid supervisor unit",
    )
    require(not direct or standby, "direct TCP requires --standby-cgroup")
    require(not runtime_host or direct, "--runtime-host requires --direct-tcp")
    panel = process("l2panel-web.service", (b"admin",))
    if standby:
        require(role == "l2solo_panel", "standby requires dedicated l2solo_panel")
        return inspect_standby(role, supervisor_unit, panel, direct, runtime_host)
    supervisor = process(
        supervisor_unit, (b"supervisor", b"supervisor-standby", b"login-server")
    )
    actual, target = conninfo(panel)
    game, game_target = conninfo(supervisor)
    require(
        actual == role and game != role and target == game_target,
        "wrong panel or game DB identity",
    )
    panel_uid = panel.stat().st_uid
    require(panel_uid != supervisor.stat().st_uid, "dedicated panel OS user required")
    for unit_name, command in (
        ("l2world.service", b"observer"),
        ("l2portal.service", b"portal"),
    ):
        if unit(unit_name, "LoadState") == "not-found":
            continue
        peer = process(unit_name, (command,))
        other, _ = conninfo(peer)
        require(other != role, "panel DB role must be exclusive")
        require(peer.stat().st_uid != panel_uid, "dedicated panel OS user required")
    target = initial_target(target)
    folder, inode = login_socket(supervisor, supervisor_unit)
    require(Path(folder).name == runtime_dir_name(supervisor.stat().st_uid, *target),
            "worker DB endpoint mismatch")
    require(
        unit(supervisor_unit, "MainPID") == supervisor.name
        and unit("l2panel-web.service", "MainPID") == panel.name,
        "service restarted during inspection",
    )
    return dict(Role=actual, Database=target[2], Directory=folder, Inode=inode), target


PREFLIGHT = """
BEGIN;
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='2s';
SET LOCAL statement_timeout='5s';
SELECT set_config('l2solo.install_tcp', :'tcp',true) AS tcp_setting,
       set_config('l2solo.install_manager', :'manager',true) AS manager_setting,
       set_config('l2solo.install_role', :'panel',true) AS role_setting,
       set_config('l2solo.install_endpoint', (:'HOST'=:'expected_host' AND :'PORT'=:'expected_port')::text,true) AS endpoint_setting,
       set_config('l2solo.install_database', :'database',true) AS db_setting \\gset
DO $$
DECLARE
 r oid:=current_setting('l2solo.install_role')::regrole;
 f oid:='public.world_wipe(integer,integer,text,text)'::regprocedure;
BEGIN
 IF pg_is_in_recovery() OR current_setting('l2solo.install_endpoint') IS DISTINCT FROM 'true'
  OR current_database()<>current_setting('l2solo.install_database')
  OR current_user<>(SELECT pg_get_userbyid(proowner) FROM pg_proc WHERE oid=f)
  OR NOT EXISTS(SELECT FROM pg_roles WHERE oid=r AND rolname IN ('l2solo_panel','soloapp') AND rolcanlogin AND NOT rolsuper
     AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolbypassrls AND NOT rolreplication)
  OR pg_has_role(r,(SELECT proowner FROM pg_proc WHERE oid=f),'MEMBER')
  OR NOT has_column_privilege(r,'public.game_servers','command_revision','UPDATE')
  -- 083 grants the panel column writes. The panel cannot write paused directly.
  OR EXISTS(
     SELECT FROM (VALUES
       ('SELECT','server_id,paused,request,action,status,revision,requested_at,disconnected'),
       ('INSERT','server_id,action,request,status,revision'),
       ('UPDATE','action,request,status,revision,requested_at,disconnected')
     ) AS required(op,names)
     CROSS JOIN LATERAL unnest(string_to_array(names,',')) AS cols(col)
     WHERE has_column_privilege(r,'public.world_session_control',col,op) IS NOT TRUE)
  OR has_column_privilege(r,'public.world_session_control','paused','INSERT,UPDATE')
  OR has_schema_privilege(r,'public','CREATE')
  OR EXISTS(SELECT FROM pg_proc p WHERE p.pronamespace='public'::regnamespace
     AND starts_with(p.proname,'world_wipe') AND p.oid<>f AND has_function_privilege(r,p.oid,'EXECUTE'))
  OR EXISTS(SELECT FROM pg_class c WHERE c.oid IN ('public.world_wipe_rows'::regclass,
     'public.world_wipe_history'::regclass) AND (has_table_privilege(r,c.oid,'DELETE,TRUNCATE')
     OR has_any_column_privilege(r,c.oid,'SELECT,INSERT,UPDATE')))
  OR EXISTS(SELECT FROM pg_proc p,LATERAL aclexplode(coalesce(p.proacl,acldefault('f',p.proowner))) x
     WHERE p.oid=f AND (x.grantee NOT IN (p.proowner,r) OR (x.grantee=r AND x.is_grantable)))
  OR EXISTS(SELECT FROM pg_roles WHERE oid<>r AND NOT rolsuper AND pg_has_role(oid,r,'MEMBER'))
  OR (current_setting('l2solo.install_tcp')<>'' AND NOT EXISTS(
    SELECT FROM pg_stat_activity a WHERE a.datname=current_database()
    AND a.pid=current_setting('l2solo.install_manager')::integer
    AND jsonb_build_array(host(inet_server_addr()),inet_server_port(),host(a.client_addr),
        a.client_port,a.usename)=current_setting('l2solo.install_tcp')::jsonb
    AND a.client_addr=inet_client_addr()))
  OR NOT EXISTS(SELECT FROM pg_locks WHERE locktype='advisory' AND granted
     AND database=(SELECT oid FROM pg_database WHERE datname=current_database())
     AND (current_setting('l2solo.install_manager')='0' OR pid=current_setting('l2solo.install_manager')::integer)
     AND classid=751006 AND objid=2106 AND objsubid=2 AND mode='ExclusiveLock')
 THEN RAISE EXCEPTION 'Invalid migration owner, privileges, target database or manager'; END IF;
END $$;
SELECT current_user;
"""
GRANT = """
GRANT EXECUTE ON FUNCTION public.world_wipe(integer,integer,text,text) TO :"panel";
SELECT 1 / has_function_privilege(:'panel','public.world_wipe(integer,integer,text,text)','EXECUTE')::int;
COMMIT;
"""
REVOKE = """
BEGIN;
SET LOCAL search_path=pg_catalog,pg_temp;
REVOKE EXECUTE ON FUNCTION public.world_wipe(integer,integer,text,text) FROM :"panel";
COMMIT;
"""


def sql(role, target, text, manager=0, tcp=None):
    require(os.environ.get("PGSERVICE"), "set PGSERVICE for the migration owner")
    return subprocess.check_output(
        [
            PSQL,
            "-XqAt",
            "-v",
            "ON_ERROR_STOP=1",
            "-v",
            "panel=" + role,
            "-v",
            "manager=" + str(manager),
            "-v",
            "tcp=" + (json.dumps(tcp) if tcp else ""),
            "-v",
            "database=" + target[2],
            "-v",
            "expected_host=" + target[0],
            "-v",
            "expected_port=" + target[1],
        ],
        input=text,
        text=True,
        timeout=12,
    ).strip()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--role", choices=("soloapp", "l2solo_panel", "l2solo_web"), required=True)
    parser.add_argument("--supervisor-unit", default="l2login.service")
    parser.add_argument("--standby-cgroup", action="store_true",
                        help="verify two standbys and login-worker using local PostgreSQL peers")
    parser.add_argument("--direct-tcp", action="store_true",
                        help="verify remote PostgreSQL using direct IPv4 socket tuples")
    parser.add_argument("--runtime-host", help="exact single pgx host for runtimeDir")
    modes = parser.add_mutually_exclusive_group(required=True)
    for mode in ("enable", "check", "revoke"):
        modes.add_argument("--" + mode, action="store_true")
    args = parser.parse_args()
    require(os.geteuid() == 0, "root required to verify systemd process ownership")
    if args.revoke:
        sql(args.role, ("", "", ""), REVOKE)
        PROOF.unlink(missing_ok=True)
        return
    options = (args.role, args.supervisor_unit, args.standby_cgroup, args.direct_tcp, args.runtime_host)
    proof, target = inspect(*options)
    manager = int(proof["ManagerPID"]) if args.standby_cgroup else 0
    require(not args.standby_cgroup or manager > 1, "invalid manager backend")
    tcp = proof.get("ManagerTCP")
    require(not args.direct_tcp or tcp, "missing manager TCP identity")
    owner = sql(args.role, target, PREFLIGHT + "ROLLBACK;", manager=manager, tcp=tcp)
    require(owner and "\n" not in owner, "unexpected migration owner")
    if args.check:
        print("World wipe prerequisites verified. No changes.")
        return
    require(
        (proof, target) == inspect(*options),
        "service identity changed during preflight",
    )
    proof.pop("ManagerTCP", None)
    proof["Owner"] = owner
    with tempfile.NamedTemporaryFile(mode="w", dir="/run", delete=False) as f:
        try:
            json.dump(proof, f)
            f.flush()
            os.fchmod(f.fileno(), 0o644)
            # Install the non-secret attestation first. Permission is the
            # final atomic step. A failed grant never leaves a new grant
            # waiting for a file that could not be installed.
            os.replace(f.name, PROOF)
            try:
                sql(args.role, target, PREFLIGHT + GRANT, manager=manager, tcp=tcp)
            except BaseException:
                # A lost COMMIT acknowledgement also invalidates local use.
                PROOF.unlink(missing_ok=True)
                raise
        finally:
            Path(f.name).unlink(missing_ok=True)


# No environment, stdin, SQL text or credentials from the target services.
# The owner service must connect directly to the same PostgreSQL server.
SNAPSHOT = """
BEGIN READ ONLY;
SET LOCAL search_path=pg_catalog,pg_temp;
SELECT json_build_object('target',json_build_array(:'HOST',:'PORT',current_database()),
 'server',json_build_array(host(inet_server_addr()),inet_server_port(),host(inet_client_addr())),
 'clients',json_object_agg(a.pid::text,json_build_array(host(a.client_addr),a.client_port)),
 'sessions',json_agg(json_build_array(a.pid,a.usename,EXISTS(
 SELECT FROM pg_locks l WHERE l.pid=a.pid AND l.locktype='advisory'
 AND l.database=a.datid AND l.classid=751006 AND l.objid=2106 AND l.objsubid=2
 AND l.mode='ExclusiveLock' AND l.granted))))
 FROM pg_stat_activity a WHERE a.datname=current_database()
 AND a.usename IN (:'panel','sologin','l2solo_game');
ROLLBACK;
"""


def runtime_dir_name(uid, host, port, db):
    # Match runtimeDir(cfg) in cmd/l2solo/worker_socket.go exactly. pgx keeps
    # the configured hostname; a resolved address is not interchangeable.
    key = f"{host}:{int(port)}/{db}".encode("utf-8")
    return f"l2-{uid}-{hashlib.sha256(key).digest()[:8].hex()}"


def single_address(host, port):
    require(re.fullmatch(r"[a-zA-Z0-9._-]+", host), "invalid direct host")
    addresses = {row[4][0] for row in socket.getaddrinfo(
        host, port, type=socket.SOCK_STREAM, proto=socket.IPPROTO_TCP
    )}
    require(len(addresses) == 1, "ambiguous PostgreSQL address")
    return addresses.pop()


def tcp4_endpoint(address, port):
    require(address and isinstance(port, int) and 0 < port <= 65535,
            "missing TCP tuple or insufficient pg_stat_activity visibility")
    ip = ipaddress.IPv4Address(address)
    require(not (ip.is_multicast or ip.is_unspecified or ip.is_loopback), "invalid remote address")
    # /proc/net/tcp prints a native-endian word followed by a numeric port.
    return f"{int.from_bytes(ip.packed, sys.byteorder):08X}:{port:04X}"


def direct_clients(snapshot, runtime_host):
    host, port, _ = snapshot["target"]
    server, server_port, source = snapshot["server"]
    require(server and source and server != source and str(server_port) == port,
            "owner endpoint differs from PostgreSQL; direct connection required")
    require(all(single_address(h, server_port) == server for h in {host, runtime_host}),
            "configured host differs from PostgreSQL")
    remote = tcp4_endpoint(server, server_port)
    sockets = {}
    for line in Path("/proc/net/tcp").read_text().splitlines()[1:]:
        f = line.split()
        if f[2] == remote and f[3] == "01" and f[9] != "0":
            key = (f[1], f[2])
            require(key not in sockets, "ambiguous established TCP tuple")
            sockets[key] = f[9]
    clients = {}
    used = set()
    for pid, _, _ in snapshot["sessions"] or []:
        address, client_port = snapshot["clients"][str(pid)]
        require(address == source, "client IP mismatch or pg_stat_activity unavailable")
        key = (tcp4_endpoint(address, client_port), remote)
        inode = sockets.get(key)
        require(inode and inode not in used and pid not in clients,
                "no unique direct client socket; check NAT or proxy")
        clients[pid] = inode
        used.add(inode)
    return clients


def local_peers(host, port):
    # Map the PostgreSQL end of each established connection to its client.
    if host.startswith("/"):
        peers = {}
        for line in output("/usr/bin/ss", "-xHn").splitlines():
            fields = line.split()
            if len(fields) >= 8 and fields[:2] == ["u_str", "ESTAB"]:
                if fields[4] == str(Path(host) / (".s.PGSQL." + port)):
                    peers[fields[5]] = fields[7]
        return peers
    require(host == "127.0.0.1", "direct local PostgreSQL required")
    endpoint = "0100007F:%04X" % int(port)
    pairs = {}
    for line in Path("/proc/net/tcp").read_text().splitlines()[1:]:
        f = line.split()
        if f[3] == "01" and f[9] != "0":
            pairs[f[1], f[2]] = f[9]
    return {ino: pairs[b, a] for (a, b), ino in pairs.items()
            if a == endpoint and b.startswith("0100007F:") and (b, a) in pairs}


def backend_client(pid, peers):
    backend = Path("/proc") / str(pid)
    require((backend / "exe").readlink().name == "postgres"
            and os.path.samefile(backend / "ns/net", "/proc/self/ns/net"),
            "cannot verify local PostgreSQL backend")
    clients = {peers[fd] for fd in socket_ids(backend) if fd in peers}
    require(len(clients) == 1, "ambiguous database peer")
    return clients.pop()


def bind_sessions(role, sessions, clients, panel, standbys, login):
    managers = [(pid, user) for pid, user, locked in sessions if locked]
    require(len(managers) == 1 and managers[0][1] in ("sologin", "l2solo_game"),
            "missing or ambiguous game lease")
    manager, game = managers[0]
    elected = [p for p in standbys if clients[manager] in socket_ids(p)]
    require(len(elected) == 1, "lease outside standby pair")
    panel_fds = socket_ids(panel)
    panel_clients = {clients[pid] for pid, user, _ in sessions if user == role}
    require(panel_clients and panel_clients <= panel_fds, "panel DB role must be exclusive")
    game_fds = {clients[pid] for pid, user, _ in sessions if user == game and pid != manager}
    require(game_fds & socket_ids(login), "login-worker has no verified DB connection")
    return elected[0], manager


def inspect_standby(role, name, panel, direct, runtime_host):
    require(unit(name, "ActiveState") == "active" and unit(name, "MainPID") == "0",
            "expected active service with MainPID=0")
    procs = group_processes(name)
    commands = {p: (p / "cmdline").read_bytes().split(b"\0")[1:2] for p in procs}
    standbys = [p for p in procs if commands[p] == [b"supervisor-standby"]]
    workers = [p for p in procs if commands[p] == [b"login-worker"]]
    require(len(standbys) == 2 and len(workers) == 1, "unexpected standby topology")
    login = workers[0]
    uid = login.stat().st_uid
    panel_uid = panel.stat().st_uid
    require(uid != 0 and uid != panel_uid, "dedicated panel OS user required")
    for proc in standbys + workers:
        require(proc.stat().st_uid == uid
                and os.path.samefile(proc / "exe", login / "exe")
                and os.path.samefile(proc / "ns/net", "/proc/self/ns/net"),
                "unexpected standby identity")
    for peer, command in (("l2world.service", b"observer"), ("l2portal.service", b"portal")):
        if unit(peer, "LoadState") != "not-found":
            require(process(peer, (command,)).stat().st_uid != panel_uid,
                    "dedicated panel OS user required")
    snapshot = json.loads(sql(role, ("", "", ""), SNAPSHOT))
    host, port, db = target = tuple(snapshot["target"])
    sessions = snapshot["sessions"] or []
    if direct:
        clients = direct_clients(snapshot, runtime_host or host)
    else:
        peers = local_peers(host, port)
        clients = {pid: backend_client(pid, peers) for pid, _, _ in sessions}
    supervisor, manager = bind_sessions(role, sessions, clients, panel, standbys, login)
    folder, inode = login_socket(supervisor, name, login)
    require(Path(folder).name == runtime_dir_name(uid, runtime_host or host, port, db),
            "worker DB endpoint mismatch")
    require(unit(name, "MainPID") == "0" and unit("l2panel-web.service", "MainPID") == panel.name,
            "service restarted during inspection")
    proof = dict(Role=role, Database=db, Directory=folder, Inode=inode,
                 ManagerPID=manager, Supervisor=supervisor.name, Worker=login.name,
                 Panel=panel.name)
    if direct:
        game = next(user for pid, user, _ in sessions if pid == manager)
        proof["ManagerTCP"] = snapshot["server"][:2] + snapshot["clients"][str(manager)] + [game]
    return proof, target


if __name__ == "__main__":
    try:
        main()
    except RuntimeError as err:
        sys.exit(str(err))
    except Exception:
        sys.exit(
            "Cannot confirm world wipe installation. Check the owner grant and service configuration."
        )

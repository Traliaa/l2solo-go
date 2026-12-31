#!/usr/bin/python3 -I
"""Owner opt-in on the Debian application host after migrations 081 and 082.

Run as root with the migration owner's trusted PGSERVICE. Use a dedicated
admin panel role (l2solo_panel or soloapp) and the verified active systemd
--supervisor-unit. The shared l2solo_web role is revocation-only.
See docs/WORLD_WIPE_INSTALL.md. Re-enable after login-worker replacement
or host reboot. No world command, role creation or password change.
"""

import argparse
import ctypes as C
import json
import os
from pathlib import Path
import re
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


def login_socket(supervisor, supervisor_unit):
    group = unit(supervisor_unit, "ControlGroup")
    require(
        group.startswith("/") and group != "/" and not group.startswith("//") and ".." not in group,
        "unexpected cgroup",
    )
    pids = (Path("/sys/fs/cgroup") / group[1:] / "cgroup.procs").read_text().split()
    require(supervisor.name in pids, "supervisor outside service cgroup")
    sockets = set()
    for pid in pids:
        child = Path("/proc") / pid
        if (child / "cmdline").read_bytes().split(b"\0")[1:2] != [b"login-worker"]:
            continue
        require(
            child.stat().st_uid == supervisor.stat().st_uid
            and os.path.samefile(child / "ns/net", supervisor / "ns/net")
            and os.path.samefile(child / "exe", supervisor / "exe"),
            "unexpected login identity",
        )
        for fd in (child / "fd").iterdir():
            link = os.readlink(fd)
            if link.startswith("socket:["):
                sockets.add(link[8:-1])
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
        folder = supervisor / "root" / str(path.parent)[1:]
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
    return matches[0]


def inspect(role, supervisor_unit="l2login.service"):
    require(role in ("l2solo_panel", "soloapp"), "dedicated panel role required")
    require(
        re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.@-]{0,245}\.service", supervisor_unit),
        "invalid supervisor unit",
    )
    panel = process("l2panel-web.service", (b"admin",))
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
    folder, inode = login_socket(supervisor, supervisor_unit)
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
SELECT set_config('l2solo.install_role', :'panel',true) AS role_setting,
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
  -- 082 grants the panel column writes. The panel cannot write paused directly.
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
  OR NOT EXISTS(SELECT FROM pg_locks WHERE locktype='advisory' AND granted
     AND database=(SELECT oid FROM pg_database WHERE datname=current_database())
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


def sql(role, target, text):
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
    modes = parser.add_mutually_exclusive_group(required=True)
    for mode in ("enable", "check", "revoke"):
        modes.add_argument("--" + mode, action="store_true")
    args = parser.parse_args()
    require(os.geteuid() == 0, "root required to verify systemd process ownership")
    if args.revoke:
        sql(args.role, ("", "", ""), REVOKE)
        PROOF.unlink(missing_ok=True)
        return
    proof, target = inspect(args.role, args.supervisor_unit)
    owner = sql(args.role, target, PREFLIGHT + "ROLLBACK;")
    require(owner and "\n" not in owner, "unexpected migration owner")
    if args.check:
        print("World wipe prerequisites verified. No changes.")
        return
    require(
        (proof, target) == inspect(args.role, args.supervisor_unit),
        "service identity changed during preflight",
    )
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
                sql(args.role, target, PREFLIGHT + GRANT)
            except BaseException:
                # A lost COMMIT acknowledgement also invalidates local use.
                PROOF.unlink(missing_ok=True)
                raise
        finally:
            Path(f.name).unlink(missing_ok=True)


if __name__ == "__main__":
    try:
        main()
    except RuntimeError as err:
        sys.exit(str(err))
    except Exception:
        sys.exit(
            "Cannot confirm world wipe installation. Check the owner grant and service configuration."
        )

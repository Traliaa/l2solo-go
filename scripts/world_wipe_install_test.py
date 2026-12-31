"""Offline checks. No systemd, socket access, grants or connections."""

import hashlib
import json
import re
import runpy
import sys
import unittest
from pathlib import Path
from unittest.mock import patch, Mock

install = runpy.run_path(str(Path(__file__).with_name("world_wipe_install.py")))
functions = install["main"].__globals__


class WorldWipeInstallation(unittest.TestCase):
    @staticmethod
    def proc(pid, uid):
        proc = Mock()
        proc.name = str(pid)
        proc.stat.return_value.st_uid = uid
        return proc

    def test_supervisor_unit_and_panel_role(self):
        target = ("127.0.0.1", "5432", "solo")
        panel = self.proc(25, 1001)
        game = self.proc(26, 1002)
        observer = self.proc(27, 1003)
        socket = Mock(return_value=("/run/" + install["runtime_dir_name"](1002, *target), "99"))
        unit = Mock(side_effect=["loaded", "not-found", "26", "25"])
        process = Mock(side_effect=[panel, game, observer])
        with patch.dict(
            functions,
            unit=unit,
            process=process,
            conninfo=Mock(side_effect=[
                ("l2solo_panel", target), ("l2solo_game", target), ("l2solo_web", target)
            ]),
            login_socket=socket,
        ):
            proof, endpoint = install["inspect"]("l2solo_panel", "l2solo.service")
        self.assertEqual(endpoint, target)
        self.assertEqual(proof["Role"], "l2solo_panel")
        self.assertEqual(process.call_args_list[1].args[0], "l2solo.service")
        socket.assert_called_once_with(game, "l2solo.service")

    def test_foreground_proxy_requires_exact_runtime_directory(self):
        target = ("ha.example,backup.example", "6432,6432", "solo")
        first = ("ha.example", "6432", "solo")
        for port in ("6432", "5432"):
            folder = "/run/" + install["runtime_dir_name"](1002, first[0], port, first[2])
            with patch.dict(
                functions, process=Mock(side_effect=[self.proc(25, 1001), self.proc(26, 1002)]),
                unit=Mock(side_effect=["not-found", "not-found", "26", "25"]),
                conninfo=Mock(side_effect=[("l2solo_panel", target), ("l2solo_game", target)]),
                login_socket=Mock(return_value=(folder, "99")),
            ):
                if port == "6432":
                    self.assertEqual(install["inspect"]("l2solo_panel")[1], first)
                else:
                    with self.assertRaisesRegex(RuntimeError, "endpoint mismatch"):
                        install["inspect"]("l2solo_panel")

    def test_pgx_initial_target(self):
        resolve = install["initial_target"]
        for ports in ("6432", "6432,6433"):
            self.assertEqual(resolve(("ha,backup", ports, "solo")), ("ha", "6432", "solo"))
        for hosts, ports in (("ha,", "6432"), ("ha,ha", "6432"), ("ha", "6432,5432"),
                             ("ha,backup", "0"), ("ha,backup", "6432,65536")):
            with self.assertRaises(RuntimeError):
                resolve((hosts, ports, "solo"))

    def test_no_pid_or_arbitrary_unit_fallback(self):
        with patch.dict(functions, unit=Mock(side_effect=["active", "0"])):
            with self.assertRaisesRegex(RuntimeError, "not running"):
                install["process"]("l2login.service", (b"supervisor",))
        for value in ("--all.service", "../test.service", "*.service", "l2login"):
            with self.assertRaisesRegex(RuntimeError, "invalid supervisor"):
                install["inspect"]("l2solo_panel", value)

    def test_web_cannot_enable_even_if_observer_is_missing(self):
        with self.assertRaisesRegex(RuntimeError, "dedicated panel role"):
            install["inspect"]("l2solo_web")
        self.assertIn("rolname IN ('l2solo_panel','soloapp')", install["PREFLIGHT"])

    def test_exclusive_os_user(self):
        target = ("db", "5432", "solo")
        with patch.dict(
            functions,
            process=Mock(side_effect=[self.proc(1, 21),self.proc(2, 22),self.proc(3, 21)]),
            unit=Mock(return_value="loaded"),
            conninfo=Mock(side_effect=[
                ("l2solo_panel", target), ("l2solo_game", target), ("l2solo_web", target)
            ]),
        ):
            with self.assertRaisesRegex(RuntimeError, "OS user"):
                install["inspect"]("l2solo_panel")

    def test_wrong_cgroup(self):
        with patch.dict(functions, unit=Mock(return_value="/system.slice/active.service")), patch.object(
            Path, "read_text", return_value="10\n11\n"
        ):
            with self.assertRaisesRegex(RuntimeError, "outside service cgroup"):
                install["login_socket"](Path("/proc/12"), "active.service")

    def test_shared_role(self):
        target = ("db", "5432", "solo")
        with patch.dict(
            functions,
            process=Mock(side_effect=[self.proc(1, 21), self.proc(2, 22), self.proc(3, 23)]),
            unit=Mock(return_value="loaded"),
            conninfo=Mock(
                side_effect=[
                    ("soloapp", target),
                    ("sologin", target),
                    ("soloapp", target),
                ]
            ),
        ):
            with self.assertRaisesRegex(RuntimeError, "exclusive"):
                install["inspect"]("soloapp")

    def test_wrong_role_or_database(self):
        target = ("db", "5432", "solo")
        for role, endpoint in [
            ("sologin", target),
            ("soloapp", ("other", "5432", "solo")),
        ]:
            with patch.dict(
                functions,
                process=Mock(),
                conninfo=Mock(side_effect=[(role, target), ("sologin", endpoint)]),
            ):
                with self.assertRaisesRegex(RuntimeError, "identity"):
                    install["inspect"]("soloapp")

    def test_preflight_has_no_grant(self):
        sql = Mock(return_value="migration_owner")
        observed = ({"Role": "soloapp", "Inode": "123"}, ("db", "5432", "solo"))
        with patch.dict(functions, sql=sql, inspect=Mock(return_value=observed)), patch(
            "os.geteuid", return_value=0
        ), patch.object(sys, "argv", ["test", "--check", "--role", "soloapp"]):
            install["main"]()
        sql.assert_called_once()
        statement = sql.call_args.args[2]
        self.assertNotIn("GRANT ", statement)
        self.assertTrue(statement.endswith("ROLLBACK;"))

    def test_changed_worker_aborts_before_grant(self):
        sql = Mock(return_value="migration_owner")
        before = ({"Inode": "123"}, ("db", "5432", "solo"))
        after = ({"Inode": "124"}, ("db", "5432", "solo"))
        with patch.dict(
            functions, sql=sql, inspect=Mock(side_effect=[before, after])
        ), patch("os.geteuid", return_value=0), patch.object(
            sys, "argv", ["test", "--enable", "--role", "soloapp"]
        ):
            with self.assertRaisesRegex(RuntimeError, "changed"):
                install["main"]()
        sql.assert_called_once()
        self.assertNotIn("GRANT ", sql.call_args.args[2])

    def test_panel_column_privileges_083(self):
        sql = install["PREFLIGHT"]
        required = {
            op: columns.split(",")
            for op, columns in re.findall(r"\('(SELECT|INSERT|UPDATE)','([a-z_,]+)'\)", sql)
        }
        self.assertEqual(
            required,
            {
                "SELECT": "server_id,paused,request,action,status,revision,requested_at,disconnected".split(","),
                "INSERT": "server_id,action,request,status,revision".split(","),
                "UPDATE": "action,request,status,revision,requested_at,disconnected".split(","),
            },
        )
        self.assertIn(
            "has_column_privilege(r,'public.world_session_control',col,op) IS NOT TRUE",
            sql,
        )
        self.assertIn("has_any_column_privilege(r,c.oid,'SELECT,INSERT,UPDATE')", sql)
        self.assertNotIn("has_table_privilege(r,'public.world_session_control'", sql)

    def test_grant_scope(self):
        statements = [
            s for s in install["GRANT"].splitlines() if s.startswith("GRANT ")
        ]
        self.assertEqual(
            statements,
            [
                'GRANT EXECUTE ON FUNCTION public.world_wipe(integer,integer,text,text) TO :"panel";'
            ],
        )


class StandbyInstallation(unittest.TestCase):
    def setUp(self):
        self.panel, self.active, self.waiting, self.login = [
            Path("/proc") / str(i) for i in range(10, 14)
        ]
        self.role = "l2solo_panel"
        self.sessions = [[100, "l2solo_game", True], [101, "l2solo_game", False],
                         [102, self.role, False]]
        self.clients = {100: "1", 101: "2", 102: "3"}
        self.fds = {self.active: {"1"}, self.waiting: set(),
                    self.login: {"2"}, self.panel: {"3"}}

    def bind(self):
        with patch.dict(functions, socket_ids=self.fds.__getitem__):
            return install["bind_sessions"](
                self.role, self.sessions, self.clients, self.panel,
                [self.waiting, self.active], self.login
            )

    def test_manager_pinned_in_preflight(self):
        sql = Mock(return_value="owner")
        observed = ({"ManagerPID": 123}, ("127.0.0.1", "5432", "solo"))
        with patch.dict(functions, inspect=Mock(return_value=observed), sql=sql), patch(
            "os.geteuid", return_value=0
        ), patch.object(sys, "argv", ["test", "--role", self.role, "--standby-cgroup", "--check"]):
            install["main"]()
        self.assertEqual(sql.call_args.kwargs["manager"], 123)
        self.assertIn("pid=current_setting('l2solo.install_manager')::integer", sql.call_args.args[2])

    def test_exact_owner(self):
        self.assertEqual(self.bind(), (self.active, 100))
        self.fds[self.waiting].add("1")
        with self.assertRaisesRegex(RuntimeError, "standby pair"):
            self.bind()
        self.fds[self.waiting].clear()
        self.fds[self.active].clear()
        with self.assertRaisesRegex(RuntimeError, "standby pair"):
            self.bind()

    def test_idle_worker_and_shared_panel(self):
        self.sessions.append([103, self.role, False])
        self.clients[103] = "4"
        with self.assertRaisesRegex(RuntimeError, "exclusive"):
            self.bind()
        self.sessions.pop()
        self.fds[self.login].clear()
        with self.assertRaisesRegex(RuntimeError, "no verified DB"):
            self.bind()

    def test_duplicate_or_missing_lock(self):
        for locked in (True, False):
            self.sessions[0][2] = self.sessions[1][2] = locked
            with self.assertRaisesRegex(RuntimeError, "lease"):
                self.bind()

    def test_local_clients(self):
        sample = "u_str ESTAB 0 0 /run/postgresql/.s.PGSQL.5432 30 * 40\n"
        with patch.dict(functions, output=Mock(return_value=sample)):
            self.assertEqual(install["local_peers"]("/run/postgresql", "5432"), {"30":"40"})
            self.assertFalse(install["local_peers"]("/run/postgresql", "5433"))
        tcp = ("header\n0: 0100007F:1538 0100007F:FFFF 01 x x x x x 30\n"
               "1: 0100007F:FFFF 0100007F:1538 01 x x x x x 40\n")
        with patch.object(Path, "read_text", return_value=tcp):
            self.assertEqual(install["local_peers"]("127.0.0.1", "5432"), {"30":"40"})
        with self.assertRaisesRegex(RuntimeError, "local PostgreSQL"):
            install["local_peers"]("db", "5432")

    def test_topology_without_service_secrets(self):
        target = ["127.0.0.1", "5432", "solo"]
        digest = hashlib.sha256(b"127.0.0.1:5432/solo").hexdigest()[:16]
        folder = "/run/l2-42-" + digest
        group = [self.waiting, self.login, self.active]

        def cmdline(path):
            self.assertEqual(path.name, "cmdline")
            return b"solo\0" + (b"login-worker" if path.parent == self.login
                                else b"supervisor-standby") + b"\0"

        def unit(name, field):
            return {"ActiveState": "active", "LoadState": "not-found",
                    "MainPID": "10" if name == "l2panel-web.service" else "0"}[field]

        def snapshot(*args):
            self.assertEqual(args[2], install["SNAPSHOT"])
            return json.dumps(dict(
                target=target, sessions=self.sessions,
                server=["192.0.2.10", 5432, "192.0.2.20"],
                clients={str(pid): ["192.0.2.20", 49152+i]
                         for i, (pid, _, _) in enumerate(self.sessions)}
            ))

        socket = Mock(return_value=(folder, "777"))
        with patch.dict(
            functions, sql=snapshot, process=Mock(return_value=self.panel),
            unit=unit, group_processes=Mock(return_value=group), login_socket=socket,
            socket_ids=self.fds.__getitem__, local_peers=Mock(return_value={}),
            backend_client=lambda pid, _: self.clients[pid],
            conninfo=Mock(side_effect=AssertionError("service environment")),
        ), patch.object(Path, "read_bytes", cmdline), patch.object(
            Path, "stat", lambda p: Mock(st_uid=41 if p == self.panel else 42)
        ), patch("os.path.samefile", return_value=True):
            proof, _ = install["inspect"](self.role, "l2login.service", True)
            self.assertEqual(proof["ManagerPID"], 100)
            socket.assert_called_once_with(self.active, "l2login.service", self.login)
            target[0] = "owner.example"
            rows = "".join(f"{i}: 140200C0:C00{i} 0A0200C0:1538 01 x x x x x {i+1}\n"
                           for i in range(3))
            directory = install["runtime_dir_name"](42, "primary.example", 5432, "solo")
            socket.return_value = ("/custom/root/" + directory, "777")
            with patch.object(Path, "read_text", return_value="header\n" + rows), patch(
                "socket.getaddrinfo", return_value=[(0, 0, 0, "", ("192.0.2.10", 5432))]
            ):
                proof, _ = install["inspect"](self.role, "l2login.service", True,
                                              True, "primary.example")
                self.assertEqual(proof["ManagerTCP"], [
                    "192.0.2.10", 5432, "192.0.2.20", 49152, "l2solo_game"
                ])
                with self.assertRaisesRegex(RuntimeError, "endpoint mismatch"):
                    install["inspect"](self.role, "l2login.service", True, True)
            target[0] = "127.0.0.1"
            socket.return_value = (folder + "0", "777")
            with self.assertRaisesRegex(RuntimeError, "endpoint mismatch"):
                install["inspect"](self.role, "l2login.service", True)
            group.append(Path("/proc/99"))
            with self.assertRaisesRegex(RuntimeError, "topology"):
                install["inspect"](self.role, "l2login.service", True)


class DirectPostgres(unittest.TestCase):
    def setUp(self):
        self.target = ["primary.example", "5432", "solo"]
        self.server = ["192.0.2.10", 5432, "192.0.2.20"]
        self.snapshot = dict(
            target=self.target, server=self.server,
            clients={"7": ["192.0.2.20", 49152]},
            sessions=[[7, "l2solo_game", True]],
        )
        self.row = " 1: 140200C0:C000 0A0200C0:1538 01 x x x x x 8788\n"

    def resolve(self, rows=None, addresses=("192.0.2.10",)):
        info = [(0, 0, 0, "", (ip, 5432)) for ip in addresses]
        with patch("socket.getaddrinfo", return_value=info), patch.object(
            Path, "read_text", return_value="header\n" + (self.row if rows is None else rows)
        ):
            return install["direct_clients"](self.snapshot, "game-db.example")

    def test_exact_tuple(self):
        self.assertEqual(self.resolve(), {7: "8788"})
        self.assertIn("a.client_addr=inet_client_addr()", install["PREFLIGHT"])
        self.assertIn("a.client_port,a.usename", install["PREFLIGHT"])

    def test_nat_proxy_and_hidden_sessions(self):
        for addr, port in ((None, None), ("192.0.2.21", 49152), ("192.0.2.20", 49153)):
            self.snapshot["clients"]["7"] = [addr, port]
            with self.assertRaises(RuntimeError):
                self.resolve()
        self.target[1] = "6432"
        with self.assertRaisesRegex(RuntimeError, "endpoint differs"):
            self.resolve()

    def test_missing_ambiguous_stale_or_wrong_socket(self):
        for rows in ("", self.row*2, self.row.replace(" 01 ", " 06 "),
                     self.row.replace("1538", "1920"), self.row.replace("0A02", "0B02"),
                     self.row.replace("8788", "0")):
            with self.assertRaises(RuntimeError):
                self.resolve(rows)
        self.snapshot["clients"]["8"] = self.snapshot["clients"]["7"]
        self.snapshot["sessions"].append([8, "l2solo_panel", False])
        with self.assertRaises(RuntimeError):
            self.resolve()

    def test_ambiguous_or_different_host(self):
        for addresses in (("192.0.2.10", "192.0.2.11"), ("192.0.2.11",)):
            with self.assertRaises(RuntimeError):
                self.resolve(addresses=addresses)

    def test_runtime_directory_uses_pgx_hostname(self):
        name = install["runtime_dir_name"]
        expected = hashlib.sha256(b"game-db.example:5432/solo").hexdigest()[:16]
        self.assertEqual(name(42, "game-db.example", "5432", "solo"), "l2-42-" + expected)
        self.assertNotEqual(name(42, "192.0.2.10", "5432", "solo"), "l2-42-" + expected)

    def test_direct_mode_requires_standby(self):
        with self.assertRaisesRegex(RuntimeError, "standby"):
            install["inspect"]("l2solo_panel", direct=True)
        with self.assertRaisesRegex(RuntimeError, "direct-tcp"):
            install["inspect"]("l2solo_panel", runtime_host="db.example")


if __name__ == "__main__":
    unittest.main()

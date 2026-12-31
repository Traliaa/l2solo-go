"""Offline checks. No systemd, socket access, grants or connections."""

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
        target = ("db", "5432", "solo")
        panel = self.proc(25, 1001)
        game = self.proc(26, 1002)
        observer = self.proc(27, 1003)
        socket = Mock(return_value=("/run/test", "99"))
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

    def test_panel_column_privileges_082(self):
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


if __name__ == "__main__":
    unittest.main()

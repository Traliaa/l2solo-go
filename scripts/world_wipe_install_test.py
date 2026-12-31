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
    def test_shared_role(self):
        target = ("db", "5432", "solo")
        with patch.dict(
            functions,
            process=Mock(),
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

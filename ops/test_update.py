import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import update as u


class ReleaseTest(unittest.TestCase):
    def test_gate(self):
        run = dict(workflow_id=u.WORKFLOW, path=".github/workflows/check.yml",
                   head_repository=dict(full_name=u.REPO), event="push", head_branch="main",
                   status="completed", conclusion="success", head_sha="a"*40, id=7)
        self.assertTrue(u.approved(run))
        for key, bad in dict(workflow_id=0, head_repository=dict(full_name="fork"),
                             event="pull_request", head_branch="feat", head_sha="../",
                             status="queued", conclusion="failure", path="test.yml").items():
            self.assertFalse(u.approved({**run, key: bad}))
        job = dict(conclusion="success", head_sha="a"*40, name="deploy-"+"f"*64)
        with patch.object(u, "api", return_value={"jobs": [job]}):
            self.assertEqual(u.digest(run), "f"*64)
        for jobs in ([], [job, job], [dict(job, head_sha="b"*40)]):
            with patch.object(u, "api", return_value={"jobs": jobs}), self.assertRaises(RuntimeError):
                u.digest(run)

    def test_protocol(self):
        self.assertTrue(u.handshake(2106, bytes.fromhex("c2005b2b")))
        self.assertTrue(u.handshake(7777, bytes.fromhex("19000001")))
        self.assertFalse(u.handshake(7777, bytes.fromhex("19000000")))
        self.assertFalse(u.handshake(2106, b""))

    def test_failed_release_restores_previous(self):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            with patch.multiple(u, REL=root, LIVE=root/"current", PENDING=root/"pending"), \
                    patch.object(u.sp, "run"), patch.object(u.time, "sleep"), \
                    patch.object(u, "healthy", side_effect=[False]*40+[True, True]):
                u.LIVE.symlink_to("old")
                with self.assertRaises(RuntimeError):
                    u.activate("bad")
                self.assertEqual(os.readlink(u.LIVE), "old")
                self.assertFalse(u.PENDING.exists())
                self.assertEqual((root/"failed").read_text(), "bad")

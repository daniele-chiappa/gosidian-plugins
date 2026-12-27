"""Tests of the page the plugin serves for the browser's conversion:
python -m unittest test_browser (scripts/test.sh runs them). The module is a
stand-in: browser/convert.test.js tests what the page does with a document."""

import os
import pathlib
import sys
import tempfile
import unittest

from starlette.applications import Starlette
from starlette.testclient import TestClient

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import browser  # noqa: E402


def site() -> str:
    d = pathlib.Path(tempfile.mkdtemp(prefix="docling-rs-page-"))
    e = d / "engine-9.9.9"
    e.mkdir()
    (d / "index.html").write_text("<!doctype html>")
    (d / "page.js").write_text("// page")
    (d / "convert.test.js").write_text("// test")
    (d / "notes.md").write_text("not served")
    (e / "docling_wasm_bg.wasm").write_bytes(b"\0asm raw")
    (e / "docling_wasm_bg.wasm.br").write_bytes(b"packed br")
    return str(d)


def settings(**env):
    return browser.Settings({
        "CONVERT_PUBLIC_URL": "https://docling-rs.example.com/", "CONVERT_FRAME_ANCESTORS": "https://vault.example.com, http://192.0.2.10:8080",
        "CONVERT_BROWSER_DIR": site(), **env})


class Configuration(unittest.TestCase):
    def test_off_without_an_address(self):
        self.assertFalse(browser.Settings({}).on)

    def test_the_app_of_the_manifest(self):
        got = browser.app(settings(CONVERT_ALT_URLS="http://192.0.2.10:8101"))
        self.assertEqual(got["url"], "https://docling-rs.example.com/browser/")
        self.assertEqual(got["alt_urls"], ["http://192.0.2.10:8101/browser/"])
        self.assertEqual((got["bridge"], got["engine"]), ("convert/1", "docling.rs-wasm 9.9.9"))
        self.assertNotIn("note_type", got)

    def test_what_it_refuses(self):
        for bad in ({"CONVERT_PUBLIC_URL": "docling-rs.example.com"}, {"CONVERT_PUBLIC_URL": "https://a.example.com/?x=1"},
                    {"CONVERT_PUBLIC_URL": "https://me:pw@a.example.com"}, {"CONVERT_FRAME_ANCESTORS": ""},
                    {"CONVERT_FRAME_ANCESTORS": "https://vault.example.com/app"}, {"CONVERT_FRAME_ANCESTORS": "https://a.example.com;script-src"},
                    {"CONVERT_ALT_URLS": ",".join(["https://a.example.com"] * 5)}, {"CONVERT_BROWSER_DIR": tempfile.mkdtemp()}):
            with self.assertRaises(ValueError, msg=str(bad)):
                settings(**bad)


class Page(unittest.TestCase):
    def setUp(self):
        self.web = TestClient(Starlette(routes=browser.routes(settings(CONVERT_BROWSER_MAX_BYTES="1000"))))

    def test_the_files_and_their_policy(self):
        r = self.web.get("/browser/")
        self.assertEqual((r.status_code, r.headers["content-type"]), (200, "text/html; charset=utf-8"))
        csp = r.headers["content-security-policy"]
        self.assertIn("frame-ancestors https://vault.example.com http://192.0.2.10:8080", csp)
        self.assertIn("default-src 'none'", csp)
        self.assertNotIn("unsafe-inline", csp)
        # The worker's policy is its own answer's.
        self.assertEqual(self.web.get("/browser/page.js").headers["content-security-policy"], csp)
        self.assertEqual(self.web.get("/browser/config.json").json(), {"engine": "engine-9.9.9", "max_bytes": 1000, "timeout": 120})

    def test_the_module_comes_compressed_and_is_kept(self):
        at = "/browser/engine-9.9.9/docling_wasm_bg.wasm"
        r = self.web.get(at, headers={"Accept-Encoding": "identity"})
        self.assertEqual((r.content, r.headers["content-type"]), (b"\0asm raw", "application/wasm"))
        self.assertIn("immutable", r.headers["cache-control"])
        with self.web.stream("GET", at, headers={"Accept-Encoding": "gzip, br"}) as r:
            self.assertEqual((r.headers["content-encoding"], b"".join(r.iter_raw())), ("br", b"packed br"))
        with self.web.stream("GET", at, headers={"Accept-Encoding": "br;q=0"}) as r:
            self.assertNotIn("content-encoding", r.headers)

    def test_nothing_else_is_served(self):
        for name in ("convert.test.js", "notes.md", "../browser.py", "%2e%2e/browser.py", "engine-9.9.9/docling_wasm_bg.wasm.br", "nope"):
            self.assertEqual(self.web.get("/browser/" + name).status_code, 404, name)
        self.assertEqual(self.web.post("/browser/", content=b"a document").status_code, 405)


if __name__ == "__main__":
    unittest.main()

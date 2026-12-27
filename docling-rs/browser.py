"""The app of the docling-rs plugin: a page that converts a document in the
browser, with docling.rs compiled to WebAssembly, before anything is
uploaded.

gosidian frames the page out of sight when somebody makes a note from a
document, hands it the file through the bridge convert/1 (gosidian's
docs/plugins.md) and gets the markdown and the pictures back: the page only
serves its files, no document comes here. The app is off until the plugin
knows the address the browsers reach it at:

CONVERT_PUBLIC_URL         that address, https://docling-rs.example.com
CONVERT_ALT_URLS           other addresses of it, comma-separated, at most 4
CONVERT_FRAME_ANCESTORS    gosidian's origins, the only pages that may frame
                           it, comma-separated; needed with the first
CONVERT_BROWSER_MAX_BYTES  the largest document it converts, default 50 MiB
CONVERT_BROWSER_TIMEOUT    seconds a document may take, default 120
CONVERT_BROWSER_DIR        its files, default browser/ beside this one
"""

from __future__ import annotations

import pathlib
import re
import urllib.parse

from starlette.requests import Request
from starlette.responses import FileResponse, JSONResponse, PlainTextResponse, Response
from starlette.routing import Route

TYPES = {".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".wasm": "application/wasm", ".txt": "text/plain; charset=utf-8"}


class Settings:
    """The app's settings, from the environment: on says whether it is offered."""

    def __init__(self, env):
        self.url = address("CONVERT_PUBLIC_URL", env.get("CONVERT_PUBLIC_URL", ""))
        self.alt_urls = [address("CONVERT_ALT_URLS", v) for v in listed(env.get("CONVERT_ALT_URLS", ""))]
        self.ancestors = [origin("CONVERT_FRAME_ANCESTORS", v) for v in listed(env.get("CONVERT_FRAME_ANCESTORS", ""))]
        self.max_bytes = int(env.get("CONVERT_BROWSER_MAX_BYTES") or 50 << 20)
        self.timeout = int(env.get("CONVERT_BROWSER_TIMEOUT") or 120)
        self.dir = pathlib.Path(env.get("CONVERT_BROWSER_DIR") or pathlib.Path(__file__).parent / "browser")
        self.on = bool(self.url)
        if not self.on:
            return
        if not self.ancestors:
            raise ValueError("CONVERT_FRAME_ANCESTORS: gosidian's address, the only page that may frame the converter")
        if len(self.alt_urls) > 4:
            raise ValueError("CONVERT_ALT_URLS: at most 4 other addresses, as gosidian takes them")
        # The folder of the module, which the Dockerfile names by its version.
        engines = sorted(d.name for d in self.dir.glob("engine-*") if (d / "docling_wasm_bg.wasm").is_file())
        if len(engines) != 1:
            raise ValueError(f"{self.dir}: one engine-<version> folder with docling_wasm_bg.wasm, found {engines or 'none'}")
        self.engine = engines[0]


def listed(v: str) -> list[str]:
    return [x.strip() for x in v.split(",") if x.strip()]


def address(name: str, v: str) -> str:
    """An address the browsers reach the plugin at, without its last slash."""
    v = v.strip().rstrip("/")
    if not v:
        return ""
    u = urllib.parse.urlsplit(v)
    if u.scheme not in ("http", "https") or not u.hostname or "@" in u.netloc or re.search(r"[\s;,'\"?#]", v):
        raise ValueError(f"{name}: {v!r} is no address (https://docling-rs.example.com)")
    return v


def origin(name: str, v: str) -> str:
    a = address(name, v)
    if urllib.parse.urlsplit(a).path:
        raise ValueError(f"{name}: {v!r} is no origin (https://vault.example.com)")
    return a


def app(s: Settings) -> dict:
    """The app as the manifest offers it. It opens no type of note, so it has
    no note_type: gosidian takes that for the bridge convert/1 only."""
    out = {
        "name": "browser",
        "title": "docling-rs",
        "description": "Text PDFs, Word, Excel and PowerPoint to markdown in the browser, before anything is uploaded.",
        "url": s.url + "/browser/",
        "bridge": "convert/1",
        "engine": s.engine.replace("engine-", "docling.rs-wasm "),
    }
    if s.alt_urls:
        out["alt_urls"] = [u + "/browser/" for u in s.alt_urls]
    return out


def routes(s: Settings) -> list[Route]:
    """The page's files, each at its name, none but these. A worker takes its
    policy from its own answer, so every file carries it."""
    csp = (
        "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self'; connect-src 'self'; "
        f"base-uri 'none'; form-action 'none'; frame-ancestors {' '.join(s.ancestors)}"
    )
    headers = {"Content-Security-Policy": csp, "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer"}
    files = {f.relative_to(s.dir).as_posix(): f for f in s.dir.rglob("*") if f.suffix in TYPES and not f.name.endswith(".test.js")}

    async def serve(request: Request) -> Response:
        name = request.path_params["name"] or "index.html"
        if name == "about":
            name = "about.html"
        if name == "config.json":
            return JSONResponse({"engine": s.engine, "max_bytes": s.max_bytes, "timeout": s.timeout}, headers={**headers, "Cache-Control": "no-cache"})
        f = files.get(name)
        if f is None:
            return PlainTextResponse("not found", status_code=404, headers=headers)
        # The module's folder is named by its version: kept for good.
        h = {**headers, "Cache-Control": "public, max-age=31536000, immutable" if name.startswith("engine-") else "no-cache", "Vary": "Accept-Encoding"}
        kind = TYPES[f.suffix]
        takes = {e.split(";")[0].strip() for e in request.headers.get("accept-encoding", "").split(",") if not re.search(r";\s*q=0(\.0*)?\s*$", e)}
        for enc, ext in (("br", ".br"), ("gzip", ".gz")):
            packed = f.with_name(f.name + ext)
            if enc in takes and packed.is_file():
                f, h["Content-Encoding"] = packed, enc
                break
        return FileResponse(f, media_type=kind, headers=h)

    return [Route("/browser/{name:path}", serve, methods=["GET"])]

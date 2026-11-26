#!/usr/bin/env python3
"""
pappa - Hämta LinkedIn-profilfakta för personerna i databasen.

Kräver en inloggad LinkedIn-session i en Chromium som körs med
--remote-debugging-port. Skriptet kopplar upp sig mot den via CDP
(Chrome DevTools Protocol) och läser profilens "contact info"-sektion:
aktuell arbetsgivare, utbildning, antal kontakter och graden i nätverket
(1st/2nd/3rd).

Resultatet skrivs till data/linkedin-profiles.yaml. Därifrån bygger
db/build_linkedin_relations.py relationerna.

VARNING: LinkedIn upptäcker massläsning. Vid för hög fart svarar LinkedIn
med "Security Verification" och kontot spärras tillfälligt. Kör därför
sparsamt (standard ~5 s mellan profilerna) och stoppa om LinkedIn börjar
svara med verifieringssidan.

Kör:
  chromium --headless=new --user-data-dir=/tmp/chli --remote-debugging-port=9333 about:blank
  uv run --with pyyaml python db/scrape_linkedin_profiles.py

Flaggor:
  --port PORT          CDP-porten (default 9333)
  --delay SECONDS      Paus mellan profilerna (default 5)
  --out PATH           Utfil (default data/linkedin-profiles.yaml)
"""
from __future__ import annotations

import argparse
import base64
import json
import os
import socket
import struct
import sys
import time
import urllib.parse
import urllib.request
from pathlib import Path

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent
DEFAULT_OUT = REPO_ROOT / "data" / "linkedin-profiles.yaml"

# Läser profilens header + contact info. Strukturen är LinkedIns nuvarande
# "flagship"-design; texten är det enda som är stabilt över versioner.
EXTRACT_JS = r"""
(() => {
  const secs = [...document.querySelectorAll('section')];
  const card = secs.map(s => s.innerText).filter(t => /connections/i.test(t))[0] || '';
  const lines = card.split('\n').map(s => s.trim()).filter(Boolean);
  const out = {title: document.title, lines};
  out.degree = (card.match(/·\s*(1st|2nd|3rd\+?)/) || [])[1] || null;
  out.headline = (card.split('\n').find(l => /\bpå\b|\bat\b|\bfor\b/.test(l) && !/^·/.test(l)) || null);
  out.connections = (card.match(/([\d.,]+)\s*\n?connections/i) || [])[1] || null;
  out.followers = (card.match(/([\d.,]+)\s*\n?followers/i) || [])[1] || null;
  const i = lines.findIndex(l => /contact info/i.test(l));
  out.contact = i >= 0 ? lines.slice(i + 1, i + 6) : [];
  out.blocked = /security verification|sign up/i.test(document.title);
  return JSON.stringify(out);
})()
"""


# ---------------------------------------------------------------------------
# Minimal CDP-klient (websocket utan beroenden)
# ---------------------------------------------------------------------------
class WS:
    """Enkel websocket-klient - bara det CDP behöver."""

    def __init__(self, url: str):
        u = urllib.parse.urlparse(url)
        self.sock = socket.create_connection((u.hostname, u.port), timeout=60)
        key = base64.b64encode(os.urandom(16)).decode()
        path = u.path + ("?" + u.query if u.query else "")
        self.sock.sendall(
            f"GET {path} HTTP/1.1\r\nHost: {u.hostname}:{u.port}\r\n"
            "Upgrade: websocket\r\nConnection: Upgrade\r\n"
            f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n\r\n".encode()
        )
        buf = b""
        while b"\r\n\r\n" not in buf:
            buf += self.sock.recv(4096)
        self.buf = buf.split(b"\r\n\r\n", 1)[1]

    def _recv(self, n: int) -> bytes:
        while len(self.buf) < n:
            data = self.sock.recv(65536)
            if not data:
                raise IOError("stängd")
            self.buf += data
        out, self.buf = self.buf[:n], self.buf[n:]
        return out

    def send(self, data: bytes) -> None:
        mask = os.urandom(4)
        masked = bytes(b ^ mask[i % 4] for i, b in enumerate(data))
        n = len(data)
        if n < 126:
            header = struct.pack("!BB", 0x81, 0x80 | n)
        elif n < 65536:
            header = struct.pack("!BBH", 0x81, 0x80 | 126, n)
        else:
            header = struct.pack("!BBQ", 0x81, 0x80 | 127, n)
        self.sock.sendall(header + mask + masked)

    def recv(self) -> str:
        while True:
            b0, b1 = struct.unpack("!BB", self._recv(2))
            opcode = b0 & 0x0F
            length = b1 & 0x7F
            if length == 126:
                length = struct.unpack("!H", self._recv(2))[0]
            elif length == 127:
                length = struct.unpack("!Q", self._recv(8))[0]
            payload = self._recv(length)
            if opcode == 0x8:
                raise IOError("stängd av servern")
            if opcode in (0x0, 0x1, 0x2):
                return payload.decode("utf-8", "replace")


class Browser:
    def __init__(self, port: int):
        self.port = port
        self.msg_id = 0
        self.ws: WS | None = None

    def new_tab(self, url: str = "about:blank") -> dict:
        req = urllib.request.Request(
            f"http://127.0.0.1:{self.port}/json/new?{urllib.parse.quote(url, safe='')}",
            method="PUT",
        )
        with urllib.request.urlopen(req) as r:
            return json.load(r)

    def connect(self, ws_url: str) -> None:
        self.ws = WS(ws_url)

    def cmd(self, method: str, params: dict | None = None, timeout: int = 60) -> dict:
        assert self.ws is not None
        self.msg_id += 1
        mid = self.msg_id
        self.ws.send(json.dumps({"id": mid, "method": method, "params": params or {}}).encode())
        deadline = time.time() + timeout
        while time.time() < deadline:
            data = json.loads(self.ws.recv())
            if data.get("id") == mid:
                if "error" in data:
                    raise RuntimeError(f"{method}: {data['error']}")
                return data.get("result", {})
        raise TimeoutError(method)

    def eval(self, expression: str, timeout: int = 60):
        result = self.cmd(
            "Runtime.evaluate",
            {"expression": expression, "returnByValue": True},
            timeout=timeout,
        )
        if result.get("exceptionDetails"):
            raise RuntimeError(str(result["exceptionDetails"])[:200])
        return result["result"].get("value")


def db_url() -> str:
    sys.path.insert(0, str(REPO_ROOT / "src" / "neon"))
    from env import load_env

    load_env()
    url = os.environ.get("DATABASE_URL")
    if not url:
        sys.exit("DATABASE_URL saknas - kör 'npm run neon:env' eller sätt variabeln.")
    return url


def people_with_linkedin() -> list[tuple[str, str]]:
    import psycopg

    with psycopg.connect(db_url()) as conn, conn.cursor() as cur:
        cur.execute(
            "select full_name, linkedin_slug from person "
            "where linkedin_slug is not null order by full_name"
        )
        rows = cur.fetchall()
    out = []
    for name, slug in rows:
        slug = urllib.parse.unquote(slug).strip("/")
        for suffix in ("/sv", "/en", "/de"):
            if slug.endswith(suffix):
                slug = slug[: -len(suffix)]
        out.append((name, slug))
    return out


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--port", type=int, default=9333)
    ap.add_argument("--delay", type=float, default=5.0)
    ap.add_argument("--out", type=Path, default=DEFAULT_OUT)
    ap.add_argument("--only", help="bara denna person (debugg)")
    args = ap.parse_args()

    profiles: dict[str, dict] = {}
    if args.out.is_file():
        profiles = (yaml.safe_load(args.out.read_text(encoding="utf-8")) or {}).get("profiles") or {}

    rows = people_with_linkedin()
    if args.only:
        rows = [r for r in rows if args.only.lower() in r[0].lower()]
    todo = [(n, s) for n, s in rows if n not in profiles]
    print(f"{len(profiles)} klara, {len(todo)} kvar", flush=True)

    browser = Browser(args.port)
    tab = browser.new_tab()
    browser.connect(tab["webSocketDebuggerUrl"])
    browser.cmd("Page.enable")
    browser.cmd("Runtime.enable")

    for i, (name, slug) in enumerate(todo):
        try:
            browser.cmd("Page.navigate", {"url": f"https://www.linkedin.com/in/{slug}/"}, timeout=60)
            time.sleep(max(args.delay, 2.5))
            data = json.loads(browser.eval(EXTRACT_JS) or "{}")
            if data.get("blocked"):
                print(f"[{i+1}/{len(todo)}] {name}: LinkedIn svarar med verifieringssidan - stoppar.")
                break
            data["slug"] = slug
            profiles[name] = data
            print(f"[{i+1}/{len(todo)}] {name}: {data.get('headline')} | {data.get('contact')}", flush=True)
        except Exception as exc:  # noqa: BLE001 - en trasig profil får inte stoppa körningen
            profiles[name] = {"error": str(exc)[:200], "slug": slug}
            print(f"[{i+1}/{len(todo)}] {name}: FEL {exc}", flush=True)
        args.out.write_text(
            yaml.safe_dump(
                {
                    "fetched_at": time.strftime("%Y-%m-%d"),
                    "source": "LinkedIn-profiler, lästa ur en inloggad session via CDP",
                    "profiles": profiles,
                },
                allow_unicode=True,
                sort_keys=True,
            ),
            encoding="utf-8",
        )
        time.sleep(args.delay)

    print(f"Klart - {len(profiles)} profiler i {args.out}")
    return 0


if __name__ == "__main__":
    sys.exit(main())

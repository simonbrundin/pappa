#!/usr/bin/env python3
"""
pappa - Verifiera de hittade LinkedIn-slugarna mot själva profilen.

Sökningen (db/find_linkedin_profiles.py) matchar på det som syns i
sökresultatet. Det kan vara ett bolagsslugg, eller en post som gjorts av
någon annan. Verifieringen hämtar varje profil och kontrollerar att det
ÄR personen: profilens eget headline måste bära personens namn.

Profiler som inte stämmer tas bort ur data/linkedin-slugs.yaml - hellre en
lucka än en felaktig länk i rekryteringsdatabasen.

Kör:
  uv run --with pyyaml python db/verify_linkedin_slugs.py
"""
from __future__ import annotations

import argparse
import concurrent.futures
import importlib.util
import sys
import threading
import time
from pathlib import Path

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent
SLUGS = REPO_ROOT / "data" / "linkedin-slugs.yaml"

spec = importlib.util.spec_from_file_location(
    "find_linkedin_profiles", REPO_ROOT / "db" / "find_linkedin_profiles.py")
finder = importlib.util.module_from_spec(spec)
spec.loader.exec_module(finder)

_print_lock = threading.Lock()


def verify(name: str, slug: str, key: str) -> tuple[str, str, str]:
    """Kontrollerar att profilen med slugen tillhör personen.

    Returnerar (namn, slug, status) där status är:
      ok       - profilens headline bär personens namn
      mismatch - profilen tillhör någon annan (t.ex. ett bolag)
      unknown  - LinkedIn gick inte att hämta; vi vet inte, så vi
                 behåller länken i stället för att kasta bort den
    """
    text = finder.exa_contents(finder.profile_url(slug), key)
    if not text:
        return name, slug, "unknown"
    identity = finder.profile_identity(finder.profile_url(slug), "", text)
    if not identity or not identity[0]:
        return name, slug, "unknown"
    if not finder.same_person(identity[0], name):
        return name, slug, "mismatch"
    return name, slug, "ok"


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--file", default=str(SLUGS))
    ap.add_argument("--workers", type=int, default=12)
    ap.add_argument("--apply", action="store_true",
                    help="ta bort profiler som inte stämmer (annars bara rapport)")
    args = ap.parse_args()

    key = finder.exa_key()
    path = Path(args.file)
    doc = yaml.safe_load(path.read_text()) or {}
    profiles = doc.get("profiles", {})

    todo = {name: data["slug"] for name, data in profiles.items() if data.get("slug")}
    print(f"verifierar {len(todo)} profiler", flush=True)

    bad: list[str] = []
    unknown: list[str] = []
    done = 0
    with concurrent.futures.ThreadPoolExecutor(args.workers) as ex:
        futures = {ex.submit(verify, name, slug, key): (name, slug)
                   for name, slug in todo.items()}
        for fut in concurrent.futures.as_completed(futures):
            name, slug = futures[fut]
            try:
                _, _, status = fut.result()
            except Exception as err:  # noqa: BLE001
                status, name = "unknown", f"{name} ({err})"
            done += 1
            if status == "mismatch":
                bad.append(name)
                with _print_lock:
                    print(f"[{done}/{len(todo)}] MISSTÄMMER: {name} ({slug})", flush=True)
            elif status == "unknown":
                unknown.append(name)
                with _print_lock:
                    print(f"[{done}/{len(todo)}] okänt: {name} ({slug})", flush=True)
            elif done % 10 == 0:
                with _print_lock:
                    print(f"[{done}/{len(todo)}] ok", flush=True)

    print(f"\n{len(bad)} av {len(todo)} profiler stämmer inte, "
          f"{len(unknown)} gick inte att hämta", flush=True)
    for name in bad:
        print(f"  - {name}")

    if args.apply and bad:
        for name in bad:
            profiles.pop(name, None)
        path.write_text(yaml.safe_dump(
            {"fetched_at": time.strftime("%Y-%m-%d"), "profiles": profiles},
            allow_unicode=True, sort_keys=True, width=100))
        print(f"tog bort {len(bad)} - {len(profiles)} profiler kvar", flush=True)


if __name__ == "__main__":
    main()

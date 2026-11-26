#!/usr/bin/env python3
"""Hämta IT-bolag i Västernorrlands län och deras registrerade styrelse.

Källa: letabolag.se (Bolagsverket-data). Varje bolagssida innehåller
"Aktuella roller" - VD, ordförande, styrelseledamöter - som ger namngivna
personer med källa. Bolagen hittas via kommunlistorna (säte i kommunen)
och via branschlistorna (SNI-nära verksamhet).

Output: data/bolagsregister-sundsvall.yaml (rådata, idempotent).

Kör:
    python db/scrape_sundsvall_bolagsregister.py
"""

from __future__ import annotations

import argparse
import json
import re
import sys
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "data" / "bolagsregister-sundsvall.yaml"

BASE = "https://letabolag.se"
LAN = "vasternorrlands"

# Kommunerna i Västernorrlands län (ordning = prioritet).
KOMMUNER = [
    "sundsvall",
    "harnosand",
    "timra",
    "ange",
    "kramfors",
    "solleftea",
    "ornskoldsvik",
]

# SNI-grupper som räknas som IT-verksamhet (62xxx information och kommunikation,
# 61xxx telekom, 58.2 programvara). Matchas mot SNI-namnet på bolagssidan.
IT_SNI = [
    "datakonsultverksamhet",
    "dataprogrammering",
    "datordrifttjanster",
    "datainfrastruktur",
    "databehandling",
    "hosting",
    "webbportal",
    "programvara",
    "telekomaktiviteter",
    "telekommunikation",
    "programutveckling",
    "systemutveckling",
]

# Branschlistor (SNI-nära) - hittar bolag vars säte ligger i länet men som
# inte dyker upp under kommunlistan med IT-SNI.
BRANCHES = [
    "datakonsultverksamhet",
    "dataprogrammering",
    "datordrifttjanster",
    "datainfrastruktur-databehandling-hosting-o-d",
    "utgivning-av-annan-programvara",
    "webbportaler",
    "tradbunden-och-tradlos-telekommunikation-samt-telekommunikation-via-satellit",
]

UA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Safari/537.36"

OFFICER_RE = re.compile(
    r'<a href="/person/([^"]+)">([^<]+)</a>\s*<span class="byear">\s*\(f\. (\d{4})\)</span>\s*</span>\s*'
    r'<span class="role">([^<]+)</span>\s*<span class="from">([^<]*)</span>'
)

LIST_RE = re.compile(
    r'<a href="/foretag/([^"]+-\d{6}-\d{4})" class="name">([^<]+)</a>'
    r'<div><span class="city">([^<]*)</span><span class="sni">\s*·\s*([^<]*)</span>'
    r'(?:<span class="rev">([^<]*)</span>)?(?:<span class="emp">([^<]*)</span>)?'
)


def fetch(url: str, tries: int = 3) -> str:
    for attempt in range(tries):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": UA})
            with urllib.request.urlopen(req, timeout=30) as resp:
                return resp.read().decode("utf-8", "replace")
        except Exception as exc:  # noqa: BLE001
            if attempt == tries - 1:
                print(f"  ! FEL {url}: {exc}", file=sys.stderr)
                return ""
            time.sleep(2 * (attempt + 1))
    return ""


def list_page(url: str, found: dict[str, dict]) -> int:
    """Hämta en lista (kommun eller bransch), returnera antal nya bolag."""
    new = 0
    for page in range(1, 200):
        page_url = url + (f"?sida={page}" if page > 1 else "")
        html = fetch(page_url)
        if not html:
            break
        items = LIST_RE.findall(html)
        if not items:
            break
        new_here = 0
        for slug, name, city, sni_text, rev, emp in items:
            if slug in found:
                continue
            employees = None
            m = re.search(r"(\d+)\s*anställda", emp or "")
            if m:
                employees = int(m.group(1))
            found[slug] = {
                "slug": slug,
                "name": name.strip(),
                "city": city.strip(),
                "sni_text": sni_text.strip(),
                "employees": employees,
            }
            new_here += 1
        new += new_here
        if new_here == 0:
            break
        time.sleep(0.3)
    return new


def is_it_sni(sni_text: str) -> bool:
    low = (sni_text or "").lower()
    return any(key in low for key in IT_SNI)


def parse_company(slug: str) -> dict | None:
    html = fetch(f"{BASE}/foretag/{slug}")
    if not html:
        return None
    m = re.search(r"<dt>Organisationsnummer</dt>\s*<dd>([^<]+)</dd>", html)
    orgnr = m.group(1).strip() if m else None
    m = re.search(r"<h1[^>]*>([^<]+)</h1>", html)
    name = m.group(1).strip() if m else None
    m = re.search(
        r"<strong>Bransch:</strong>\s*<a[^>]*>([^<]+)</a>\s*\(SNI (\d+)\)", html
    )
    sni = m.group(1).strip() if m else None
    sni_code = m.group(2) if m else None
    m = re.search(r"Antalet anst\xe4llda uppgick senast till (\d+) personer", html)
    employees = int(m.group(1)) if m else None
    m = re.search(r'<p class="business-desc">(.*?)</p>', html, flags=re.S)
    business = re.sub(r"<[^>]+>", " ", m.group(1)) if m else ""
    business = re.sub(r"\s+", " ", business).strip()
    m = re.search(r'href="/kommun/([a-z0-9-]+)"', html)
    kommun = m.group(1) if m else None
    m = re.search(r"Postadress:[^0-9]*(\d{3})\s?(\d{2})", html)
    postal = m.group(1) + m.group(2) if m else None
    m = re.search(r'class="officers"[^>]*>(.*?)</section>', html, flags=re.S)
    officers: list[dict] = []
    if m:
        for pslug, pname, born, role, since in OFFICER_RE.findall(m.group(1)):
            since = since.strip()
            if "\u2013" in since or " - " in since:
                continue  # tidigare roller
            officers.append(
                {
                    "name": pname.strip(),
                    "person_slug": pslug,
                    "born": born,
                    "role": role.strip(),
                    "since": since,
                }
            )
    return {
        "slug": slug,
        "orgnr": orgnr,
        "name": name,
        "sni": sni,
        "sni_code": sni_code,
        "employees": employees,
        "business": business,
        "postal": postal,
        "kommun": kommun,
        "officers": officers,
        "url": f"{BASE}/foretag/{slug}",
    }


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default=str(OUT))
    ap.add_argument("--limit", type=int, default=0, help="max antal bolag (0 = alla)")
    args = ap.parse_args()

    companies: dict[str, dict] = {}

    print("-> kommunlistor", file=sys.stderr)
    for kommun in KOMMUNER:
        n = list_page(f"{BASE}/kommun/{kommun}", companies)
        print(f"   {kommun}: {n} nya", file=sys.stderr)
    print(f"   {len(companies)} bolag i kommunerna", file=sys.stderr)

    print("-> branschlistor", file=sys.stderr)
    for branch in BRANCHES:
        n = list_page(f"{BASE}/bransch/{branch}/{LAN}", companies)
        print(f"   {branch}: {n} nya", file=sys.stderr)

    # IT-relaterade SNI + bolag som redan har IT-SNI i branschlistan
    candidates = {
        slug: c
        for slug, c in companies.items()
        if is_it_sni(c.get("sni_text") or "")
    }
    print(f"   {len(candidates)} IT-bolag att hämta", file=sys.stderr)

    slugs = sorted(candidates)
    if args.limit:
        slugs = slugs[: args.limit]

    out = []
    for i, slug in enumerate(slugs, 1):
        detail = parse_company(slug)
        if not detail:
            continue
        meta = candidates.get(slug, {})
        detail["city"] = meta.get("city")
        detail["list_employees"] = meta.get("employees")
        out.append(detail)
        if i % 25 == 0:
            print(f"  {i}/{len(slugs)} bolag", file=sys.stderr)
        time.sleep(0.5)

    payload = {
        "meta": {
            "source": "letabolag.se (Bolagsverket-data)",
            "generated": time.strftime("%Y-%m-%d"),
            "kommuner": KOMMUNER,
            "branches": BRANCHES,
            "companies": len(out),
        },
        "companies": out,
    }
    Path(args.out).write_text(
        json.dumps(payload, ensure_ascii=False, indent=1), encoding="utf-8"
    )
    print(f"skrev {args.out} ({len(out)} bolag)", file=sys.stderr)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

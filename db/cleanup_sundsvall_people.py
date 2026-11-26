#!/usr/bin/env python3
"""Städa datakvaliteten i data/sundsvall-it-people.yaml.

Tre problem som uppstod när listan byggdes upp ihop:

1. HTML-escapade bolagsnamn ("&amp;" -> "&") gav dubbletter: samma bolag
   fanns en gång med "Fostira Webb & Consulting AB" och en gång med
   "Fostira Webb &amp; Consulting AB".
2. Samma person dök upp under flera bolag i samma grupp (XLENT Sundsvall AB
   och XLENT Sverige Holding AB, Nordlo Group AB och Nordlo Sundsvall AB).
   Sådana poster slås ihop - de är samma person.
3. Kvarvarande namn-dubbletter (t.ex. två "Jens Altbäck" i helt olika bolag)
   kan vara olika personer. De behålls, men märks med en kollisionsnotis.

Kör:
    python db/cleanup_sundsvall_people.py [--dry-run] [--report]
"""

from __future__ import annotations

import argparse
import html
import re
import sys
import unicodedata
from pathlib import Path

import yaml

sys.path.insert(0, str(Path(__file__).resolve().parent))
from yaml_emit import emit_people  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
PEOPLE = ROOT / "data" / "sundsvall-it-people.yaml"
RAW = ROOT / "data" / "bolagsregister-sundsvall.yaml"

# Personer med fasta id:n i appen (se db/import_from_yaml.py).
PROTECTED_IDS = {"soulmate-michael-brundin"}

# Ord som inte identifierar ett bolag i sig - "Nordlo Group AB" och
# "Nordlo Sundsvall AB" är samma koncern.
GENERIC = {
    "ab", "aktiebolag", "as", "oy", "hb", "kb", "gmbh", "the", "och", "and",
    "group", "holding", "holdings", "sverige", "sweden", "nordic", "norden",
    "europe", "international", "international", "consulting", "konsult",
    "technology", "tech", "system", "systems", "digital", "solutions",
    "management", "service", "services", "company", "co", "fd",
}


def norm_name(name: str) -> str:
    s = unicodedata.normalize("NFKD", name or "")
    s = "".join(c for c in s if not unicodedata.combining(c)).lower()
    return re.sub(r"[^a-z0-9]+", " ", s).strip()


def org_tokens(org: str) -> set[str]:
    s = html.unescape(org or "").lower()
    s = s.replace("&", " ")
    s = re.sub(r"[^a-z0-9åäö]+", " ", s)
    return {t for t in s.split() if len(t) >= 3 and t not in GENERIC}


def same_org(a: str, b: str) -> bool:
    return norm_name(html.unescape(a or "")) == norm_name(html.unescape(b or ""))


def unescape_obj(obj):
    if isinstance(obj, str):
        return html.unescape(obj)
    if isinstance(obj, list):
        return [unescape_obj(x) for x in obj]
    if isinstance(obj, dict):
        return {k: unescape_obj(v) for k, v in obj.items()}
    return obj


def merge_entries(keep: dict, drop: dict) -> None:
    """Flytta in information från drop i keep."""
    keep_sources = keep.setdefault("sources", [])
    urls = {s.get("url") for s in keep_sources}
    for s in drop.get("sources") or []:
        if s.get("url") not in urls:
            keep_sources.append(s)
            urls.add(s.get("url"))

    for field in ("contact",):
        merged = dict(drop.get(field) or {})
        merged.update(keep.get(field) or {})
        keep[field] = merged

    for field in ("title", "seniority", "location", "location_confidence",
                  "org_type", "confidence", "notes"):
        if not keep.get(field) and drop.get(field):
            keep[field] = drop[field]

    if len(keep.get("competence") or []) < len(drop.get("competence") or []):
        keep["competence"] = drop["competence"]

    extra = drop.get("notes") or ""
    if extra and extra not in (keep.get("notes") or ""):
        keep["notes"] = ((keep.get("notes") or "") + " " + extra).strip()


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--report", action="store_true", help="visa vilka poster som slås ihop")
    args = ap.parse_args()

    text = PEOPLE.read_text(encoding="utf-8")
    doc = yaml.safe_load(text)
    people = doc["people"]
    relations = doc.get("relations") or []

    # 1. HTML-escape i alla strängfält (och i id:t, som också bygger på org)
    id_map: dict[str, str] = {}
    for p in people:
        old_id = p.get("id")
        for field in ("name", "title", "org", "notes"):
            if isinstance(p.get(field), str):
                p[field] = html.unescape(p[field])
        p["sources"] = unescape_obj(p.get("sources") or [])
        p["contact"] = unescape_obj(p.get("contact") or {})
        new_id = html.unescape(old_id or "")
        if new_id != old_id:
            id_map[old_id] = new_id
    for r in relations:
        r["a"] = id_map.get(r["a"], r["a"])
        r["b"] = id_map.get(r["b"], r["b"])

    # 2. Slå ihop poster för samma person i samma koncern
    by_name: dict[str, list[dict]] = {}
    for p in people:
        by_name.setdefault(norm_name(p.get("name") or ""), []).append(p)

    merged: list[tuple[dict, dict]] = []
    for group in by_name.values():
        if len(group) < 2:
            continue
        used: set[int] = set()
        for i, a in enumerate(group):
            if i in used:
                continue
            for j in range(i + 1, len(group)):
                if j in used:
                    continue
                b = group[j]
                if same_org(a.get("org"), b.get("org")) or (
                    org_tokens(a.get("org") or "") & org_tokens(b.get("org") or "")
                ):
                    # Michaels固定的 person-id får aldrig bytas ut
                    if PROTECTED_IDS & {a.get("id"), b.get("id")}:
                        if a.get("id") in PROTECTED_IDS:
                            continue
                    used.add(j)
                    merged.append((a, b))

    if args.report:
        for a, b in merged:
            print(f"slår ihop: {a.get('name')} | {a.get('org')} + {b.get('org')}",
                  file=sys.stderr)

    dropped_ids: set[str] = set()
    for keep, drop in merged:
        merge_entries(keep, drop)
        dropped_ids.add(drop.get("id"))

    if dropped_ids:
        people = [p for p in people if p.get("id") not in dropped_ids]
        kept = []
        seen = set()
        for r in relations:
            a, b = r["a"], r["b"]
            if a in dropped_ids:
                a = next((k.get("id") for k, d in merged if d.get("id") == a), a)
            if b in dropped_ids:
                b = next((k.get("id") for k, d in merged if d.get("id") == b), b)
            if a == b:
                continue
            key = tuple(sorted((a, b)))
            if key in seen:
                continue
            seen.add(key)
            r["a"], r["b"] = key
            kept.append(r)
        relations = kept

    # 3. Namnkollision: samma namn i listan men olika bolag
    by_name = {}
    for p in people:
        by_name.setdefault(norm_name(p.get("name") or ""), []).append(p)
    collisions = 0
    for group in by_name.values():
        if len(group) < 2:
            continue
        orgs = sorted({p.get("org") or "okänd" for p in group})
        for p in group:
            note = (
                " Namnkollision: det finns en annan person med samma namn i "
                f"listan ({', '.join(orgs)}) - kontrollera vem som är vem."
            )
            if "Namnkollision" not in (p.get("notes") or ""):
                p["notes"] = ((p.get("notes") or "") + note).strip()
                collisions += 1

    # 4. Registerposter: orten är bolagets säteskommun, inte personens boort
    for p in people:
        if (p.get("notes") or "").startswith("Registrerad "):
            p["location_confidence"] = "medium"
            if "säteskommun" not in p["notes"]:
                p["notes"] += (
                    " Angiven ort är bolagets säteskommun, inte personens "
                    "arbetsplats."
                )

    print(
        f"slagna poster: {len(merged)}, kollisionsnotiser: {collisions}, "
        f"personer: {len(people)}",
        file=sys.stderr,
    )

    if args.dry_run:
        return 0

    head = text[: text.index("\npeople:\n") + 1]
    rest = text[text.index("\npeople:\n") + 1 :]
    rest = re.sub(
        r"^people:\n.*?(?=^[a-z_]+:\n)",
        "people:\n" + emit_people(people) + "\n",
        rest,
        count=1,
        flags=re.S | re.M,
    )
    rest = re.sub(
        r"^relations:\n.*?(?=^[a-z_]+:\n)",
        "relations:\n" + emit_people(relations) + "\n",
        rest,
        count=1,
        flags=re.S | re.M,
    )
    PEOPLE.write_text(head + rest, encoding="utf-8")

    # Rådata: samma HTML-escape ska inte återkomma nästa gång skriptet körs
    if RAW.exists():
        raw_text = RAW.read_text(encoding="utf-8")
        new_raw = html.unescape(raw_text)
        if new_raw != raw_text:
            RAW.write_text(new_raw, encoding="utf-8")
            print("rådata: HTML-escape avtaget", file=sys.stderr)

    check = yaml.safe_load(PEOPLE.read_text(encoding="utf-8"))
    ids = {p["id"] for p in check["people"]}
    dangling = [
        r for r in check.get("relations") or []
        if r["a"] not in ids or r["b"] not in ids
    ]
    print(
        f"kontroll: {len(check['people'])} personer, "
        f"{len(check.get('relations') or [])} relationer, "
        f"danglande: {len(dangling)}",
        file=sys.stderr,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

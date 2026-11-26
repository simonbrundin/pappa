#!/usr/bin/env python3
"""
pappa - Lägg in LinkedIn-länkar i frölistan och databasen.

Tar de verifierade LinkedIn-profilerna (data/linkedin-slugs.yaml, hittade
av db/find_linkedin_profiles.py) och gör två saker:

  1. Skriver in dem i data/sundsvall-it-people.yaml som en källa med
     typen linkedin_public. Frölistan är källan till sanning - databasen
     är en spegel av den. Kommentarerna i YAML-filen bevaras (textbaserad
     redigering, inte yaml.dump).

  2. Speglar in länkarna i databasen: person.linkedin_slug, extra->>
     linkedin_urn och en person_source-rad (så att länken syns som
     källa i appen).

Gamla länkar normaliseras också: LinkedIn har flera sätt att skriva samma
profil - "se.linkedin.com/in/x", "/in/x/", "/in/x/sv", "x%C3%B6". Alla
blir "https://www.linkedin.com/in/<slug>".

Kör:
  uv run --with "psycopg[binary]" --with pyyaml python db/apply_linkedin_slugs.py
  uv run --with pyyaml python db/apply_linkedin_slugs.py --yaml-only
"""
from __future__ import annotations

import argparse
import os
import re
import sys
import urllib.parse
from pathlib import Path

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent
SEED = REPO_ROOT / "data" / "sundsvall-it-people.yaml"
SLUGS = REPO_ROOT / "data" / "linkedin-slugs.yaml"
PROFILES = REPO_ROOT / "data" / "linkedin-profiles.yaml"
MANUAL = REPO_ROOT / "data" / "linkedin-manual.yaml"
APPROVED = REPO_ROOT / "data" / "linkedin-approved.yaml"

# Lokaliseringar som kan sitta efter slugen: /sv, /no, ...
LOCALE_SUFFIX = re.compile(r"/(sv|no|da|fi|de|en|fr)$")


def canonical_slug(value: str) -> str | None:
    """Normaliserar en LinkedIn-URL eller -slug till en ren slug."""
    text = (value or "").strip()
    if not text:
        return None
    m = re.search(r"linkedin\.com/in/([^/?#]+)", text, re.I)
    slug = urllib.parse.unquote(m.group(1)) if m else text
    slug = slug.strip("/").lower()
    slug = LOCALE_SUFFIX.sub("", slug)
    return slug or None


def canonical_url(slug: str) -> str:
    return f"https://www.linkedin.com/in/{urllib.parse.quote(slug)}/"


# ---------------------------------------------------------------------------
# Insamling av slugs
# ---------------------------------------------------------------------------
def collect_slugs() -> dict[str, str]:
    """namn -> slug, från de verifierade sökresultaten och de skrapade
    profilerna. Sökresultaten vinner - de är verifierade mot headlinet."""
    out: dict[str, str] = {}
    if PROFILES.exists():
        profiles = (yaml.safe_load(PROFILES.read_text()) or {}).get("profiles", {})
        for name, data in profiles.items():
            slug = canonical_slug(data.get("slug") or data.get("requested_slug") or "")
            if slug:
                out[name] = slug
    if SLUGS.exists():
        found = (yaml.safe_load(SLUGS.read_text()) or {}).get("profiles", {})
        for name, data in found.items():
            slug = canonical_slug(data.get("slug") or "")
            if slug:
                out[name] = slug
    if MANUAL.exists():
        manual = (yaml.safe_load(MANUAL.read_text()) or {}).get("profiles", {})
        for name, data in manual.items():
            slug = canonical_slug(data.get("slug") or "")
            if slug:
                out[name] = slug
    # Manuellt godkända profiler vinner över allt annat - de är
    # uttryckligen granskade för hand med dokumenterat skäl.
    if APPROVED.exists():
        approved = (yaml.safe_load(APPROVED.read_text()) or {}).get("profiles", {})
        for name, data in approved.items():
            slug = canonical_slug(data.get("slug") or "")
            if slug:
                out[name] = slug
    return out


# ---------------------------------------------------------------------------
# Redigering av YAML-filen (textbaserad - kommentarerna bevaras)
# ---------------------------------------------------------------------------
def existing_slug(person: dict) -> str | None:
    """Slugen ur en redan befintlig linkedin-källa i frölistan."""
    for s in person.get("sources", []):
        url = s.get("url", "")
        if "linkedin.com/in/" in url:
            return canonical_slug(url)
    return None


def update_seed(path: Path, slugs: dict[str, str]) -> tuple[int, int]:
    """Sätter in/ersätter linkedin-källan per person.

    En person får högst EN linkedin-källa, alltid i kanonisk form
    ("https://www.linkedin.com/in/<slug>/"). En befintlig länk tas inte
    bort - den normaliseras bara. Sökresultaten (slugs) vinner över
    frölistas egen länk, eftersom de är verifierade mot headlinet.

    Returnerar (antal personer med länk, antal personer totalt).
    """
    lines = path.read_text().splitlines()
    doc = yaml.safe_load("\n".join(lines))
    people = doc.get("people", [])

    # Personerna ligger i sektionen "people:". Andra sektioner (relations,
    # employers_to_work, sources) har också "- id:"-rader - de får inte
    # röras, så vi avgränsar till people-sektionen.
    people_start = next((i for i, ln in enumerate(lines)
                         if re.match(r"^people:\s*$", ln)), 0)
    people_end = next((i for i, ln in enumerate(lines)
                        if i > people_start and re.match(r"^[A-Za-z_][\w]*:\s*$", ln)),
                       len(lines))

    # Blockindelning: varje person börjar på "  - id: <id>".
    starts: list[tuple[int, str]] = []
    for i, line in enumerate(lines):
        if not (people_start < i < people_end):
            continue
        m = re.match(r"^(\s*)- id:\s*(\S+)\s*$", line)
        if m:
            starts.append((i, m.group(2)))
    blocks: list[tuple[int, int, str]] = []
    for idx, (start, pid) in enumerate(starts):
        end = starts[idx + 1][0] if idx + 1 < len(starts) else len(lines)
        blocks.append((start, end, pid))

    by_id = {p["id"]: p for p in people if p.get("id")}
    changed = 0
    with_link = 0

    for start, end, pid in reversed(blocks):  # bakvänt - radnummer hålls giltiga
        person = by_id.get(pid)
        if not person:
            continue
        if not (people_start < start < people_end):
            continue
        name = person.get("name", "")
        slug = slugs.get(name) or existing_slug(person)
        block = lines[start:end]

        if not slug:
            continue

        # 1. Ta bort befintliga linkedin.com/in/-rader i blocket.
        kept = [ln for ln in block if "linkedin.com/in/" not in ln]

        # 2. Sätt in den kanoniska länken direkt efter "sources:".
        url = canonical_url(slug)
        new_line = f"      - {{ url: {url}, type: linkedin_public }}"
        src_idx = next((i for i, ln in enumerate(kept)
                        if re.match(r"^\s*sources:\s*$", ln)), None)
        if src_idx is None:
            kept = kept + ["    sources:", new_line]
        else:
            kept.insert(src_idx + 1, new_line)

        if kept != block:
            lines[start:end] = kept
            changed += 1
        with_link += 1

    path.write_text("\n".join(lines) + "\n")
    return with_link, len(people)


# ---------------------------------------------------------------------------
# Spegling till databasen
# ---------------------------------------------------------------------------
def sync_db(slugs: dict[str, str]) -> None:
    try:
        import psycopg
    except ImportError:
        print("psycopg saknas -> kör med: uv run --with 'psycopg[binary]' --with pyyaml",
              file=sys.stderr)
        return

    url = os.environ.get("DATABASE_URL")
    if not url:
        print("DATABASE_URL saknas - hoppar över databassynk", file=sys.stderr)
        return

    seed = yaml.safe_load(SEED.read_text())
    people = seed.get("people", [])

    with psycopg.connect(url) as conn:
        with conn.cursor() as cur:
            updated = 0
            for p in people:
                name = p.get("name", "")
                slug = canonical_slug(
                    next((s["url"] for s in p.get("sources", [])
                          if "linkedin.com/in/" in s.get("url", "")), "")
                ) or slugs.get(name)
                if not slug:
                    continue
                url_urn = canonical_url(slug)
                cur.execute(
                    "update person set linkedin_slug = %s, "
                    "extra = jsonb_set(coalesce(extra,'{}'::jsonb), '{linkedin_urn}', "
                    "to_jsonb(%s::text), true), updated_at = now() "
                    "where external_id = %s "
                    "   or (external_id is null and fn_normalize(full_name) = fn_normalize(%s))",
                    (slug, url_urn, p.get("id"), name),
                )
                if cur.rowcount:
                    updated += cur.rowcount
                    # Källan ska också synas som källa i appen.
                    cur.execute(
                        "insert into source (url, title, kind) values (%s,%s,'profile') "
                        "on conflict (url) do update set kind = 'profile' returning id",
                        (url_urn, name),
                    )
                    src_id = cur.fetchone()[0]
                    cur.execute(
                        "insert into person_source (person_id, source_id) "
                        "select id, %s from person "
                        "where external_id = %s "
                        "   or (external_id is null and fn_normalize(full_name) = fn_normalize(%s)) "
                        "on conflict do nothing",
                        (src_id, p.get("id"), name),
                    )
            print(f"databasen: {updated} personer uppdaterade")

            # Personer som lagts till manuellt i appen finns bara i
            # databasen (external_id is null). De får sin länk på samma
            # sätt - matchat på namnet mot den hittade slug-kartan.
            manual = 0
            cur.execute("select id, full_name from person where external_id is null")
            for pid, full_name in cur.fetchall():
                slug = slugs.get(full_name.strip())
                if not slug:
                    continue
                url_urn = canonical_url(slug)
                cur.execute(
                    "update person set linkedin_slug = %s, "
                    "extra = jsonb_set(coalesce(extra,'{}'::jsonb), '{linkedin_urn}', "
                    "to_jsonb(%s::text), true), updated_at = now() where id = %s",
                    (slug, url_urn, pid),
                )
                cur.execute(
                    "insert into source (url, title, kind) values (%s,%s,'profile') "
                    "on conflict (url) do update set kind = 'profile' returning id",
                    (url_urn, full_name),
                )
                src_id = cur.fetchone()[0]
                cur.execute(
                    "insert into person_source (person_id, source_id) values (%s,%s) "
                    "on conflict do nothing",
                    (pid, src_id),
                )
                manual += 1
            print(f"databasen: {manual} manuellt tillagda personer fick länk")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--yaml-only", action="store_true", help="rör bara YAML-filen")
    ap.add_argument("--no-db", action="store_true", help="rör inte databasen")
    args = ap.parse_args()

    slugs = collect_slugs()
    print(f"{len(slugs)} LinkedIn-slugs kända till")

    with_link, total = update_seed(SEED, slugs)
    print(f"frölista: {with_link}/{total} personer har nu en LinkedIn-länk")

    if not (args.yaml_only or args.no_db):
        # Samma env-laddning som importören använder.
        sys.path.insert(0, str(REPO_ROOT / "src" / "neon"))
        try:
            from env import load_env
            load_env()
        except Exception as err:  # noqa: BLE001
            print(f"env kunde inte laddas: {err}", file=sys.stderr)
        sync_db(slugs)


if __name__ == "__main__":
    main()

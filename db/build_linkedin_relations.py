#!/usr/bin/env python3
"""
pappa - Bygg relationslistan ur de hämtade LinkedIn-profilerna.

Läser data/linkedin-profiles.yaml (av db/scrape_linkedin_profiles.py) och
skriver data/linkedin-relations.yaml - i samma format som sektionen
"relations:" i data/sundsvall-it-people.yaml, så att den kan importeras med
den vanliga importören:

    uv run --with "psycopg[binary]" --with pyyaml python db/import_from_yaml.py \
        --file data/linkedin-relations.yaml

Två sorters relationer:

  Arbetskamrat  - samma aktuell arbetsgivare enligt profilens "contact info"
  Studiekamrat  - samma universitet/högskola enligt profilens "contact info"

Detta är svaga struktursamband, inte "känner varandra"-kontakter.
Styrkan sätts därför till 2 (arbetskamrat) resp. 1 (studiekamrat), och
noten skriver ut vilket underlaget är.

Regler:
  - Arbetsgivare och skola canonicaliseras mot databasens organisationer
    (t.ex. "One Group Sverige" -> "Visionite AB", "Mid Sweden University"
    -> "Mittuniversitetet").
  - Om profilens headline och "contact info" pekar på olika arbetsgivare
    är uppgiften oklar - personen används då inte för arbetsgivargruppering.
  - Ett par (a, b) skrivs en gång. Har de två olika underlag blir det en
    rad med båda i noten.

Kör:
  uv run --with pyyaml python db/build_linkedin_relations.py

Flaggor:
  --profiles PATH   Profilfil (default: data/linkedin-profiles.yaml)
  --out PATH        Relationsfil (default: data/linkedin-relations.yaml)
  --seed PATH       Frölistan - den ger personernas yaml-id:n
                    (default: data/sundsvall-it-people.yaml)
"""
from __future__ import annotations

import argparse
import re
from collections import defaultdict
from pathlib import Path

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent
DEFAULT_PROFILES = REPO_ROOT / "data" / "linkedin-profiles.yaml"
DEFAULT_OUT = REPO_ROOT / "data" / "linkedin-relations.yaml"
DEFAULT_SEED = REPO_ROOT / "data" / "sundsvall-it-people.yaml"

# Markören i noten - så att relationer som kommer härifrån går att hitta
# igen i databasen, och så att appen visar vem som la in dem.
BY = "linkedin-import"

# LinkedIn-namn -> organisation i databasen.
EMPLOYER = {
    "visionite ab": "Visionite AB",
    "visionite sverige": "Visionite AB",
    "one group sverige": "Visionite AB",
    "soulmate": "Soulmate",
    "kvadrat ab": "Kvadrat",
    "sogeti": "Sogeti Sverige AB",
    "region västernorrland": "Region Västernorrland",
    "xlent": "XLENT Sundsvall AB",
    "gdm konsult ab": "Aderian GDM (fd GDM Konsult AB)",
    "nordlo sundsvall": "Nordlo Sundsvall AB",
    "knowit experience norrland ab": "Knowit Experience Norrland AB",
}

SCHOOL = {
    "mittuniversitetet": "Mittuniversitetet",
    "mid sweden university": "Mittuniversitetet",
    "umeå universitet": "Umeå universitet",
    "umeå university": "Umeå universitet",
    "luleå university of technology": "Luleå tekniska universitet",
    "luleå tekniska universitet": "Luleå tekniska universitet",
    "chalmers tekniska högskola": "Chalmers tekniska högskola",
    "chalmers university of technology": "Chalmers tekniska högskola",
    "kungliga tekniska högskolan": "KTH",
    "kth royal institute of technology": "KTH",
    "linnaeus university": "Linnéuniversitetet",
    "linköpings universitet": "Linköpings universitet",
    "högskolan i skövde": "Högskolan i Skövde",
    "dalarna university": "Dalarna universitet",
}

NOISE = ("connections", "connect", "message", "follow", "mutual")


def base_company(text: str | None) -> str | None:
    """'Digg - Myndigheten ... + 1 more' -> 'Digg'."""
    if not text:
        return None
    text = re.sub(r"\s*\+\s*\d+\s*more\s*$", "", text).strip()
    text = re.split(r"\s+[-–—]\s+", text)[0].strip()
    return text or None


def canon_company(text: str | None) -> str | None:
    base = base_company(text)
    if not base:
        return None
    key = base.lower()
    if key in EMPLOYER:
        return EMPLOYER[key]
    for known, canonical in EMPLOYER.items():
        if key.startswith(known):
            return canonical
    return base


def canon_school(text: str | None) -> str | None:
    """Kan vara flera skolor: 'Mittuniversitetet / Mid Sweden University'."""
    if not text:
        return None
    text = text.strip()
    if not text or re.match(r"^\d", text) or text.lower() in NOISE:
        return None
    names = []
    for part in re.split(r"\s*/\s*", text):
        key = part.strip().lower()
        if not key or key in NOISE:
            continue
        names.append(SCHOOL.get(key, part.strip()))
    return names[0] if names else None


def headline_company(headline: str | None) -> str | None:
    if not headline:
        return None
    m = re.search(r"\b(?:at|på|@)\s+([A-Za-zÅÄÖåäö0-9&/\.\-]{2,30})", headline)
    return canon_company(m.group(1)) if m else None


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--profiles", type=Path, default=DEFAULT_PROFILES)
    ap.add_argument("--out", type=Path, default=DEFAULT_OUT)
    ap.add_argument("--seed", type=Path, default=DEFAULT_SEED,
                    help="frölistan - den ger personernas yaml-id:n")
    args = ap.parse_args()

    raw = yaml.safe_load(args.profiles.read_text(encoding="utf-8")) or {}
    profiles = raw.get("profiles") or {}

    seed = yaml.safe_load(args.seed.read_text(encoding="utf-8")) or {}
    yaml_id = {
        p["name"]: p["id"]
        for p in (seed.get("people") or [])
        if p.get("name") and p.get("id")
    }

    employer: dict[str, str | None] = {}
    school: dict[str, str | None] = {}
    slug: dict[str, str] = {}

    for name, profile in profiles.items():
        if profile.get("error") or not profile.get("contact"):
            continue
        slug[name] = profile.get("slug") or profile.get("requested_slug") or ""
        contact = [c for c in profile["contact"] if c]
        emp = canon_company(contact[0])
        hl = headline_company(profile.get("headline"))
        if hl and emp and hl != emp:
            emp = None  # motstridiga uppgifter - används inte
        employer[name] = emp
        school[name] = canon_school(contact[1]) if len(contact) > 1 else None

    def pairs_by(key_of: dict[str, str | None]) -> list[tuple[str, str, str]]:
        groups: dict[str, list[str]] = defaultdict(list)
        for name, key in key_of.items():
            if key:
                groups[key].append(name)
        out = []
        for key, names in groups.items():
            for i in range(len(names)):
                for j in range(i + 1, len(names)):
                    a, b = sorted((names[i], names[j]))
                    if a != b:
                        out.append((a, b, key))
        return out

    merged: dict[tuple[str, str], dict] = {}
    for a, b, org in pairs_by(employer):
        merged[(a, b)] = {
            "type": "Arbetskamrat",
            "strength": 2,
            "evidence": [f"Arbetar båda hos {org} (LinkedIn)"],
        }
    for a, b, school_name in pairs_by(school):
        key = (a, b)
        if key in merged:
            merged[key]["evidence"].append(f"Studerade båda vid {school_name} (LinkedIn)")
        else:
            merged[key] = {
                "type": "Studiekamrat",
                "strength": 1,
                "evidence": [f"Studerade båda vid {school_name} (LinkedIn)"],
            }

    fetched = raw.get("fetched_at") or ""
    lines = [
        "# Relationer härledda ur LinkedIn-profiler",
        "#",
        "# Genererad av db/build_linkedin_relations.py ur data/linkedin-profiles.yaml.",
        f"# Källa: LinkedIn-profiler, hämtade {fetched}.",
        "#",
        "# Två sorters relationer:",
        "#   Arbetskamrat  - samma aktuell arbetsgivare enligt LinkedIn-profilen.",
        "#   Studiekamrat  - samma universitet/högskola enligt LinkedIn-profilen.",
        "#",
        "# Detta är INTE 'känner varandra'-kontakter - det är svaga struktursamband.",
        "# Styrkan är därför låg (1-2) och ändras när någon vet mer.",
        "# a och b är personernas yaml-id:n (samma som i sundsvall-it-people.yaml).",
        "",
        "relations:",
    ]
    skipped = 0
    for (a, b), rel in sorted(merged.items()):
        if a not in yaml_id or b not in yaml_id:
            skipped += 1
            continue
        evidence = "; ".join(rel["evidence"])
        source = f"https://www.linkedin.com/in/{slug.get(a, '')}/"
        note = f'{evidence} - källa: {source}'
        lines.append(
            f'  - {{ a: {yaml_id[a]}, b: {yaml_id[b]}, strength: {rel["strength"]}, '
            f'type: {rel["type"]}, note: "{note}", by: {BY} }}'
        )

    args.out.write_text("\n".join(lines) + "\n", encoding="utf-8")
    counts: dict[str, int] = defaultdict(int)
    for rel in merged.values():
        counts[rel["type"]] += 1
    print(f"{len(merged) - skipped} relationer skrivna till {args.out} - {dict(counts)}")
    if skipped:
        print(f"  {skipped} par hoppades över (personen saknas i frölistan)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

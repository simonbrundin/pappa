#!/usr/bin/env python3
"""Bygg personposter från bolagsregistret (data/bolagsregister-sundsvall.yaml).

Källa för namnen är letabolag.se (Bolagsverket-data): varje bolagssida listar
"Aktuella roller" - VD, ordförande, styrelseledamöter - med namn och
tillträde. Det ger namngivna personer med källa, till skillnad från de
anonyma utvecklare som inte syns någonstans.

Skriver in i data/sundsvall-it-people.yaml:
  - nya personer läggs till (dedupe mot befintliga poster på namn)
  - befintliga poster får registerkälla och uppdaterad titel om de saknar en
  - nya styrelsekollega-relationer genereras för bolag med flera kända personer

Kör:
    python db/build_people_from_bolagsregister.py [--dry-run]
"""

from __future__ import annotations

import argparse
import json
import re
import sys
import unicodedata
from pathlib import Path

import yaml

sys.path.insert(0, str(Path(__file__).resolve().parent))
from yaml_emit import emit_people  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
RAW = ROOT / "data" / "bolagsregister-sundsvall.yaml"
PEOPLE = ROOT / "data" / "sundsvall-it-people.yaml"

KOMMUNER = {
    "sundsvall": "Sundsvall",
    "harnosand": "Härnösand",
    "timra": "Timrå",
    "ange": "Ånge",
    "kramfors": "Kramfors",
    "solleftea": "Sollefteå",
    "ornskoldsvik": "Örnsköldsvik",
}

# SNI-koder som är IT-verksamhet.
IT_SNI_CODES = {
    "62100",  # Dataprogrammering
    "62201",  # Datakonsultverksamhet
    "62202",  # Datordrifttjänster
    "63110",  # Datahantering
    "63111",  # Datalager
    "63112",  # Webbportaler
    "61900",  # Övriga telekomaktiviteter
    "58290",  # Annan programvarutveckling
}

# Ord i verksamhetsbeskrivningen som visar att bolaget faktiskt gör IT.
IT_WORDS = re.compile(
    r"\bIT\b|informationsteknologi|datakonsult|dataprogrammering|systemutveckling|"
    r"programvara|mjukvara|nätverk|server|hosting|cloud|digitalisering|"
    r"databehandling|datalager|webbportaler|webbutveckling|apputveckling",
    re.IGNORECASE,
)

# Roller som inte är personer i IT-verksamheten.
SKIP_ROLES = {
    "Revisor",
    "Huvudansvarig revisor",
    "Revisorsuppleant",
    "Extern firmatecknare",
    "Bolagsman",
}

# Roll -> (svensk titel, seniority)
ROLE_MAP = {
    "Verkställande direktör": ("Verkställande direktör", "cxo"),
    "Extern VD": ("Verkställande direktör", "cxo"),
    "Vice VD": ("Vice vd", "cxo"),
    "Extern vice VD": ("Vice vd", "cxo"),
    "Ordförande": ("Styrelseordförande", "lead"),
    "Styrelseordförande": ("Styrelseordförande", "lead"),
    "Styrelseledamot": ("Styrelseledamot", "lead"),
    "Styrelsesuppleant": ("Styrelsesuppleant", "unknown"),
    "Kommanditdelägare": ("Kommanditdelägare", "unknown"),
    "Komplementär": ("Komplementär", "unknown"),
    "Delgivningsbar person": ("Delgivningsbar person", "unknown"),
}

ROLE_PRIORITY = [
    "Verkställande direktör",
    "Extern VD",
    "Vice VD",
    "Extern vice VD",
    "Ordförande",
    "Styrelseordförande",
    "Styrelseledamot",
    "Styrelsesuppleant",
    "Kommanditdelägare",
    "Komplementär",
    "Delgivningsbar person",
]


def norm_name(name: str) -> str:
    s = unicodedata.normalize("NFKD", name or "")
    s = "".join(c for c in s if not unicodedata.combining(c))
    s = s.lower()
    s = re.sub(r"[^a-z0-9]+", " ", s).strip()
    return s


def slugify(text: str) -> str:
    s = unicodedata.normalize("NFKD", text or "")
    s = "".join(c for c in s if not unicodedata.combining(c))
    s = s.lower()
    return re.sub(r"[^a-z0-9]+", "-", s).strip("-")


def role_rank(role: str) -> int:
    try:
        return ROLE_PRIORITY.index(role)
    except ValueError:
        return len(ROLE_PRIORITY)


def keep_company(c: dict) -> bool:
    if not c.get("kommun") or c["kommun"] not in KOMMUNER:
        return False
    if (c.get("sni_code") or "") in IT_SNI_CODES:
        return True
    return bool(IT_WORDS.search(c.get("business") or ""))


def norm_org(name: str) -> str:
    """Normaliserad bolagsnamn-jämförelse (AB, aktiebolag, parenteser bort)."""
    s = (name or "").lower()
    s = re.sub(r"\(.*?\)", " ", s)
    s = re.sub(r"\b(aktiebolag|ab)\b", " ", s)
    s = re.sub(r"[^a-z0-9åäö]+", " ", s)
    return re.sub(r"\s+", " ", s).strip()


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()

    raw = json.loads(RAW.read_text(encoding="utf-8"))
    companies = [c for c in raw["companies"] if keep_company(c)]
    print(f"bolag kvar efter filter: {len(companies)}", file=sys.stderr)

    # person -> [(company, role, since, name)]
    engagements: dict[str, list[tuple[dict, str, str, str]]] = {}
    for c in companies:
        for o in c.get("officers") or []:
            role = (o.get("role") or "").strip()
            if role in SKIP_ROLES or role not in ROLE_MAP:
                continue
            key = norm_name(o["name"])
            engagements.setdefault(key, []).append((c, role, o.get("since") or "", o["name"]))

    text = PEOPLE.read_text(encoding="utf-8")
    doc = yaml.safe_load(text)
    people = doc["people"]
    by_name = {}
    for p in people:
        by_name.setdefault(norm_name(p["name"]), []).append(p)
    existing_ids = {p.get("id") for p in people}

    new_entries: list[dict] = []
    updated = 0
    company_members: dict[str, list[str]] = {}

    for key, engs in sorted(engagements.items()):
        engs.sort(key=lambda e: (role_rank(e[1]), -(e[0].get("employees") or 0)))
        primary_c, primary_role, primary_since, primary_name = engs[0]
        title, seniority = ROLE_MAP[primary_role]
        others = ", ".join(
            sorted({f"{c['name']} ({r})" for c, r, _, _ in engs[1:]})
        )

        existing = None
        collisions = []
        for cand in by_name.get(key, []):
            if not cand.get("org") or norm_org(cand["org"]) == norm_org(primary_c["name"]):
                existing = cand
                break
            collisions.append(cand)
        if existing:
            urls = {s.get("url") for s in existing.get("sources") or []}
            reg_url = primary_c["url"]
            if reg_url not in urls:
                existing.setdefault("sources", []).append(
                    {"url": reg_url, "type": "public_record"}
                )
            if not existing.get("title"):
                existing["title"] = title
                if not existing.get("seniority"):
                    existing["seniority"] = seniority
            extra = f" Bolagsregister: {primary_role} i {primary_c['name']}."
            if others:
                extra += f" Även styrelseuppdrag i: {others}."
            if extra.strip() not in (existing.get("notes") or ""):
                existing["notes"] = ((existing.get("notes") or "") + extra).strip()
            updated += 1
            company_members.setdefault(primary_c["name"], []).append(existing["id"])
            for c, r, _, _ in engs[1:]:
                company_members.setdefault(c["name"], []).append(existing["id"])
            continue

        pid = f"{slugify(primary_c['name'])}-{slugify(primary_name)}"
        base, n = pid, 2
        while pid in existing_ids:
            pid = f"{base}-{n}"
            n += 1
        existing_ids.add(pid)

        notes = (
            f"Registrerad {primary_role.lower()} i {primary_c['name']}"
            + (f" sedan {primary_since.replace('sedan ', '')}" if primary_since else "")
            + ". Bolagsregistret visar inte vilken arbetsroll personen har i "
            "IT-verksamheten."
        )
        if others:
            notes += f" Även styrelseuppdrag i: {others}."
        if collisions:
            others_org = ", ".join(sorted({c["org"] for c in collisions if c.get("org")}))
            notes += (
                f" Namnkollision: det finns en annan person med samma namn i "
                f"listan ({others_org}) - kontrollera vem som är vem."
            )

        entry = {
            "id": pid,
            "name": primary_name,
            "title": title,
            "org": primary_c["name"],
            "org_type": "privat",
            "location": KOMMUNER[primary_c["kommun"]],
            "location_confidence": "high",
            "seniority": seniority,
            "competence": ["it_leadership"] if seniority == "cxo" else [],
            "contact": {},
            "sources": [
                {"url": primary_c["url"], "type": "public_record"},
                {
                    "url": f"https://letabolag.se/person/{primary_c['officers'][0]['person_slug']}"
                    if primary_c.get("officers")
                    else primary_c["url"],
                    "type": "public_record",
                },
            ],
            "confidence": "high",
            "notes": notes,
        }
        new_entries.append(entry)
        by_name.setdefault(key, []).append(entry)
        company_members.setdefault(primary_c["name"], []).append(pid)
        for c, r, _, _ in engs[1:]:
            company_members.setdefault(c["name"], []).append(pid)

    print(
        f"befintliga som matchas register: {updated}, nya: {len(new_entries)}",
        file=sys.stderr,
    )

    # Relationer: styrelsekollegor i samma bolag
    existing_relations = {
        tuple(sorted((r["a"], r["b"]))) for r in doc.get("relations") or []
    }
    new_relations = []
    for company, members in sorted(company_members.items()):
        uniq = sorted(set(members))
        for i, a in enumerate(uniq):
            for b in uniq[i + 1 :]:
                key = tuple(sorted((a, b)))
                if key in existing_relations:
                    continue
                existing_relations.add(key)
                new_relations.append(
                    {
                        "a": key[0],
                        "b": key[1],
                        "strength": 4,
                        "type": "Styrelsekollega",
                        "note": f"Ledamöter i samma styrelse - {company}",
                    }
                )
    print(f"nya relationer: {len(new_relations)}", file=sys.stderr)

    if args.dry_run:
        for e in new_entries[:15]:
            print(f"  {e['id']} | {e['title']} | {e['org']} | {e['location']}")
        return 0

    people.extend(new_entries)
    doc["relations"] = list(doc.get("relations") or []) + new_relations

    # Skriv filen: filhuvudet (med kommentarer) + ny people-sektion + resten.
    # relations- och sources-sektionerna skrivs om, resten lämnas orörd.
    head = text[: text.index("\npeople:\n") + 1]
    rest = text[text.index("\nrelations:\n") + 1 :]

    # Kommentaren om relationerna ligger mitt i people-sektionen - flytta den
    # till rätt ställe istället för att tappa bort den.
    rel_comment = ""
    m = re.search(
        r"\n(# =+\n# Relationer - vem känner vem\n.*?\n# =+\n)", text, flags=re.S
    )
    if m:
        rel_comment = m.group(1).strip() + "\n"

    all_relations = list(doc.get("relations") or []) + new_relations
    all_sources = list(doc.get("sources") or [])
    source_url = "https://letabolag.se/"
    if not any(s.get("url") == source_url for s in all_sources):
        all_sources.append(
            {
                "url": source_url,
                "type": "registry",
                "used_for": "Bolagsverket-data via letabolag.se - styrelse och ledning i IT-bolag",
            }
        )

    people_block = "people:\n" + emit_people(people) + "\n"
    relations_block = (
        "relations:\n" + emit_people(all_relations) + "\n"
        if all_relations
        else "relations: []\n"
    )
    sources_block = "sources:\n" + emit_people(all_sources) + "\n"

    def replace_section(body: str, key: str, new_block: str) -> str:
        m = re.search(rf"^{key}:\n", body, flags=re.M)
        if not m:
            return body
        start = m.start()
        nxt = re.search(r"^[a-z_]+:\n", body[m.end():], flags=re.M)
        end = m.end() + nxt.start() if nxt else len(body)
        return body[:start] + new_block + body[end:]

    rest = replace_section(rest, "relations", relations_block)
    rest = replace_section(rest, "sources", sources_block)
    if rel_comment:
        rest = rel_comment + "\n" + rest

    new_text = head + people_block + rest
    PEOPLE.write_text(new_text, encoding="utf-8")

    # Metadata: antal namngivna personer och täckningsgrad
    total = len(people)
    pct = round(100 * total / 3469)
    new_text = re.sub(
        r"named_in_this_file: \d+", f"named_in_this_file: {total}", new_text
    )
    new_text = re.sub(
        r"coverage_pct: .*", f"coverage_pct: ~{pct}% av IT-arbetsplatserna i Sundsvall", new_text
    )
    new_text = re.sub(
        r"\b\d+ namngivna personer = ~\d+ %",
        f"{total} namngivna personer = ~{pct} %",
        new_text,
    )
    PEOPLE.write_text(new_text, encoding="utf-8")

    check = yaml.safe_load(PEOPLE.read_text(encoding="utf-8"))
    print(
        f"totalt i filen: {len(check['people'])} personer, "
        f"{len(check.get('relations') or [])} relationer",
        file=sys.stderr,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

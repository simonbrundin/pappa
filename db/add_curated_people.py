#!/usr/bin/env python3
"""Lägg till handplockade personer från öppna källor (ej bolagsregistret).

Bolagsregistret ger oss styrelser och ledning. Det ger inte de anställda.
Den här filen innehåller de personer som hittats på arbetsgivarnas egna
sidor, universitets personaldirectory och konferensprogram - alltså folk
som faktiskt jobbar med IT i regionen.

Varje post har minst en url som källa. Kör:
    python db/add_curated_people.py [--dry-run]
"""

from __future__ import annotations

import argparse
import re
import sys
import unicodedata
from pathlib import Path

import yaml

sys.path.insert(0, str(Path(__file__).resolve().parent))
from yaml_emit import emit_people  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
PEOPLE = ROOT / "data" / "sundsvall-it-people.yaml"

CGI_PAGE = "https://www.cgi.com/se/sv/karriar/cgi-sundsvall"
CGI_OFFICES = "https://www.cgi.com/se/sv/offices"
MIU_STAFF = "https://www.miun.se/kontakt/personal/avdelningen-digitalisering-och-service/"
KOMMUN_TEAM = "https://utveckling.sundsvall.se/att-jobba-hos-oss/vi-som-jobbar-har"
KOMMUN_FOKUS = (
    "https://utveckling.sundsvall.se/metoder-och-riktlinjer/"
    "fokusomraden-som-arbetssatt-vid-digitalisering"
)
CYGATE_NORR = "https://www.teliacygate.se/kontakt/norr"
GTC_TALARE = "https://goodtechconference.se/talare"


def miu(name: str, title: str, email: str, phone: str, competence: list[str],
        seniority: str = "mid", notes: str = "") -> dict:
    return {
        "name": name,
        "title": title,
        "org": "Mittuniversitetet",
        "org_type": "akademi",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": seniority,
        "competence": competence,
        "contact": {"email": email, "phone": phone},
        "sources": [{"url": MIU_STAFF, "type": "org_website"}],
        "confidence": "high",
        "notes": notes or "Publicerad på Mittuniversitetets personaldirectory för DOS.",
    }


MIU = [
    miu("Ronny Alander", "Systemingenjör", "ronny.alander@miun.se", "+46 10-1427844",
        ["infrastructure", "system_development"]),
    miu("Sofie Almqvist", "IT-säkerhetsspecialist", "sofie.almqvist@miun.se", "+46 10-1427948",
        ["cybersecurity", "information_security"], "senior"),
    miu("Lena Andersson", "Serviceadministratör", "lena.andersson@miun.se", "+46 10-1428965",
        ["it_operations"]),
    miu("Tony Backlund", "Tekniker", "tony.backlund@miun.se", "+46 10-1428667",
        ["it_operations", "networks"]),
    miu("Christer Backlund Enered", "Enhetschef IT Supporten", "christer.backlundenered@miun.se",
        "+46 10-1428807", ["it_leadership", "managed_it"], "lead",
        "Chef för IT Supporten enligt Mittuniversitetets personaldirectory."),
    miu("Sonja Balaz", "IT-samordnare", "sonja.balaz@miun.se", "+46 10-1428576",
        ["it_operations"]),
    miu("Jenny Bergfors", "Supporttekniker", "jenny.bergfors@miun.se", "+46 10-1428673",
        ["it_operations"]),
    miu("Per Bergman", "Systemingenjör", "per.bergman@miun.se", "+46 10-1428371",
        ["infrastructure", "system_development"]),
    miu("Bengt-Erik Eliasson", "Systemspecialist", "bengt-erik.eliasson@miun.se",
        "+46 10-1428605", ["system_development"], "senior"),
    miu("Peter Eriksson", "IT-samordnare", "peter.eriksson@miun.se", "+46 10-1428874",
        ["it_operations"]),
    miu("Elisabeth Gradin", "Supporttekniker", "elisabeth.gradin@miun.se", "+46 10-1428211",
        ["it_operations"]),
    miu("Patrik Gustavsson", "Systemspecialist", "patrik.gustavsson@miun.se", "+46 10-1428451",
        ["system_development"], "senior"),
    miu("Hans Hallén", "Systemingenjör", "hans.hallen@miun.se", "+46 10-1428708",
        ["infrastructure", "system_development"]),
    miu("Andreas Haugen", "Nätverksansvarig", "andreas.haugen@miun.se", "+46 10-1428632",
        ["networks"], "senior"),
    miu("Lars Hägglund", "Enhetschef", "lars.hagglund@miun.se", "+46 10-1428974",
        ["it_leadership"], "lead"),
    miu("Henrik Johansson", "Systemingenjör", "henrik.johansson@miun.se", "+46 10-1427984",
        ["system_development"]),
    miu("Urban Karlsson", "Ingenjör", "urban.karlsson@miun.se", "+46 10-1428447",
        ["system_development"]),
    miu("Anders Lindberg", "Datatekniker", "anders.lindberg@miun.se", "+46 10-1428202",
        ["it_operations"]),
    miu("Jennie Lindqvist", "IT-samordnare", "jennie.lindqvist@miun.se", "+46 10-1428757",
        ["it_operations"]),
    miu("Anders Lundberg", "IT-arkitekt", "anders.lundberg@miun.se", "+46 10-1726567",
        ["enterprise_architecture", "architecture"], "senior"),
    miu("Magnus Löwengren", "Systemingenjör", "magnus.lowengren@miun.se", "+46 10-1428393",
        ["infrastructure", "system_development"]),
    miu("Roger Mårtensson", "Systemspecialist", "roger.martensson@miun.se", "+46 10-1427888",
        ["system_development"], "senior"),
    miu("Ove Olander", "IT-arkitekt", "ove.olander@miun.se", "+46 10-1427887",
        ["enterprise_architecture", "architecture"], "senior"),
    miu("Robert Olofsson", "Supporttekniker", "robert.olofsson@miun.se", "+46 10-1428998",
        ["it_operations"]),
    miu("Anette Rickardsson", "Serviceadministratör", "anette.rickardsson@miun.se",
        "+46 10-1428964", ["it_operations"]),
    miu("Eva Rodin Svantesson", "IT-informationssäkerhetssamordnare",
        "eva.rodinsvantesson@miun.se", "+46 10-1428721",
        ["information_security", "cybersecurity"], "senior"),
    miu("Jad Shahda", "Nätverksansvarig", "jad.shahda@miun.se", "+46 10-1428313",
        ["networks"], "senior"),
    miu("Ann-Charlotte Staverfelt", "IT-samordnare", "ann-charlotte.staverfelt@miun.se",
        "+46 10-1427823", ["it_operations"]),
    miu("Petter Sundblad", "Systemadministratör", "petter.sundblad@miun.se", "+46 10-1428109",
        ["it_operations", "managed_it"]),
    miu("Helena Wallskog", "Avdelningschef", "helena.wallskog@miun.se", "+46 10-1428976",
        ["it_leadership"], "cxo"),
    miu("Andreas Weckman", "Enhetschef IT Drift och utveckling", "andreas.weckman@miun.se",
        "+46 10-1428857", ["it_leadership", "it_operations"], "lead",
        "Kontaktperson enligt Mittuniversitetets sida om IT Drift och utveckling."),
    miu("Sven-Bertil Westberg", "Systemspecialist", "sven-bertil.westberg@miun.se",
        "+46 10-1726555", ["system_development"], "senior"),
    miu("Peter Öberg", "Systemingenjör", "peter.oberg@miun.se", "+46 10-1428341",
        ["infrastructure", "system_development"]),
    miu("Annelie Öberg", "Serviceadministratör", "annelie.oberg@miun.se", "+46 10-1428961",
        ["it_operations"]),
]

OTHER: list[dict] = [
    # CGI - kontoret i Sundsvall/Härnösand
    {
        "name": "Carl Ersbacken",
        "title": "Kontaktperson CGI Sundsvall",
        "org": "CGI",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["consulting", "it_leadership"],
        "contact": {"email": "carl.ersbacken@cgi.com"},
        "sources": [{"url": CGI_PAGE, "type": "org_website"}],
        "confidence": "high",
        "notes": "Kontaktperson angiven på CGI:s sida om kontoret i Sundsvall/Härnösand.",
    },
    {
        "name": "Susanne Cillerwall",
        "title": "Kontaktperson CGI Sundsvall",
        "org": "CGI",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["consulting"],
        "contact": {"email": "susanne.cillerwall@cgi.com"},
        "sources": [{"url": CGI_PAGE, "type": "org_website"}],
        "confidence": "high",
        "notes": "Kontaktperson angiven på CGI:s sida om kontoret i Sundsvall/Härnösand.",
    },
    {
        "name": "Jessica Rådemark",
        "title": "Resurskonsult, funktionell systemtestare",
        "org": "CGI",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "mid",
        "competence": ["test_qa"],
        "contact": {},
        "sources": [{"url": CGI_PAGE, "type": "org_website"}],
        "confidence": "high",
        "notes": "Intervjuad på CGI:s sida om kontoret i Sundsvall/Härnösand.",
    },
    {
        "name": "Sebastian Försth",
        "title": "Resurskonsult och Scrum Master",
        "org": "CGI",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "medium",
        "seniority": "mid",
        "competence": ["scrum", "agile", "consulting"],
        "contact": {},
        "sources": [{"url": CGI_PAGE, "type": "org_website"}],
        "confidence": "medium",
        "notes": "Intervjuad på CGI:s sida om kontoret i Sundsvall/Härnösand.",
    },
    {
        "name": "Mathias Wiklander",
        "title": "Resurskonsult, utvecklare och teamledare",
        "org": "CGI",
        "org_type": "privat",
        "location": "Härnösand",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["system_development", "test_qa", "team_leadership"],
        "contact": {},
        "sources": [{"url": CGI_PAGE, "type": "org_website"}],
        "confidence": "high",
        "notes": "Intervjuad på CGI:s sida om kontoret i Sundsvall/Härnösand.",
    },
    {
        "name": "Petra Hultén",
        "title": "IT-konsult",
        "org": "CGI",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["consulting"],
        "contact": {},
        "sources": [
            {"url": "https://www.linkedin.com/in/petra-hult%C3%A9n-750a442a6/",
             "type": "linkedin_public"}
        ],
        "confidence": "high",
        "notes": "LinkedIn anger CGI som arbetsgivare och Sundsvall som ort.",
    },
    # Sundsvalls kommun - Digitalisering och IT
    {
        "name": "Camilla Eriksson",
        "title": "Biträdande informationssäkerhetsansvarig",
        "org": "Sundsvalls kommun",
        "org_type": "offentlig",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["information_security", "cybersecurity"],
        "contact": {},
        "sources": [{"url": KOMMUN_TEAM, "type": "org_website"}],
        "confidence": "high",
        "notes": "Porträtt på kommunens sida Vi som jobbar här. Namnet förekommer "
                 "även i bolagsregistret - kontrollera att det inte är en annan person.",
    },
    {
        "name": "Erika Olofsson",
        "title": "Systemförvaltare digitala kanaler",
        "org": "Sundsvalls kommun",
        "org_type": "offentlig",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "mid",
        "competence": ["web_development", "managed_it"],
        "contact": {},
        "sources": [{"url": KOMMUN_TEAM, "type": "org_website"}],
        "confidence": "high",
        "notes": "Porträtt på kommunens sida Vi som jobbar här.",
    },
    {
        "name": "Pelle Persson",
        "title": "Chefsarkitekt",
        "org": "Sundsvalls kommun",
        "org_type": "offentlig",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "lead",
        "competence": ["enterprise_architecture", "architecture"],
        "contact": {},
        "sources": [{"url": KOMMUN_TEAM, "type": "org_website"}],
        "confidence": "high",
        "notes": "Porträtt på kommunens sida Vi som jobbar här (rubriken anger "
                 "\"Per Persson\").",
    },
    {
        "name": "Tina Svingstedt",
        "title": "Projektledare",
        "org": "Sundsvalls kommun",
        "org_type": "offentlig",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "mid",
        "competence": ["project_management"],
        "contact": {},
        "sources": [{"url": KOMMUN_TEAM, "type": "org_website"}],
        "confidence": "high",
        "notes": "Porträtt på kommunens sida Vi som jobbar här.",
    },
    {
        "name": "Maria Granqvist",
        "title": "IT-strateg och fokusområdesledare",
        "org": "Sundsvalls kommun",
        "org_type": "offentlig",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["it_strategy", "digital_transformation", "public_sector_it"],
        "contact": {"email": "maria.granqvist@sundsvall.se"},
        "sources": [{"url": KOMMUN_FOKUS, "type": "org_website"}],
        "confidence": "high",
        "notes": "Fokusområdesledare för \"Morgondagens lärande\" enligt kommunens "
                 "sida om fokusområden.",
    },
    {
        "name": "Niklas Rahm",
        "title": "Fokusområdesledare",
        "org": "Sundsvalls kommun",
        "org_type": "offentlig",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["it_strategy", "digital_transformation", "public_sector_it"],
        "contact": {"email": "niklas.rahm@sundsvall.se"},
        "sources": [{"url": KOMMUN_FOKUS, "type": "org_website"}],
        "confidence": "high",
        "notes": "Fokusområdesledare för \"Morgondagens välfärd\" enligt kommunens "
                 "sida om fokusområden.",
    },
    {
        "name": "Peter Karlsson",
        "title": "IT-strateg och fokusområdesledare",
        "org": "Sundsvalls kommun",
        "org_type": "offentlig",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["it_strategy", "digital_transformation", "public_sector_it"],
        "contact": {"email": "peter.karlsson@sundsvall.se"},
        "sources": [{"url": KOMMUN_FOKUS, "type": "org_website"}],
        "confidence": "high",
        "notes": "Fokusområdesledare för \"Digital vardag för medarbetare och chef\" "
                 "enligt kommunens sida om fokusområden.",
    },
    # Telia Cygate
    {
        "name": "Stefan Ålander",
        "title": "Account Manager",
        "org": "Telia Cygate",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["sales", "account_management"],
        "contact": {"email": "stefan.alander@cygate.se", "phone": "072-5098537"},
        "sources": [{"url": "https://www.linkedin.com/in/stefanalander",
                     "type": "linkedin_public"}],
        "confidence": "high",
        "notes": "Account Manager på Cygate i Sundsvall.",
    },
    {
        "name": "Stefan Kärnestad",
        "title": "Nätverkskonsult, ansvarig för konsultgrupperingen i Sundsvall",
        "org": "Telia Cygate",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "senior",
        "competence": ["networks", "cybersecurity", "consulting"],
        "contact": {"email": "stefan.karnestad@cygate.se", "phone": "076-7677212"},
        "sources": [
            {"url": "https://www.arbetslivsinstitutet.se/jobb/"
                    "natverkskonsult-till-telia-cygate-sundsvall/", "type": "other"},
            {"url": CYGATE_NORR, "type": "org_website"},
        ],
        "confidence": "high",
        "notes": "Ansvarar för Cygates lokala konsultgruppering i Sundsvall enligt "
                 "arbetsannons.",
    },
    {
        "name": "Alexander Lindborg",
        "title": "Hybrid IT-konsult",
        "org": "Telia Cygate",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "mid",
        "competence": ["cloud", "hybrid_it", "devops"],
        "contact": {},
        "sources": [{"url": "https://www.linkedin.com/in/alexander-lindborg",
                     "type": "linkedin_public"}],
        "confidence": "high",
        "notes": "LinkedIn anger Cygate i Sundsvall sedan 2023.",
    },
    {
        "name": "Jens Johansson",
        "title": "Portföljansvarig Hybrid Cloud & AI",
        "org": "Telia Cygate",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "medium",
        "seniority": "lead",
        "competence": ["ai", "cloud", "infrastructure"],
        "contact": {},
        "sources": [
            {"url": "https://goodtechconference.se/jens-johansson", "type": "conference"},
            {"url": GTC_TALARE, "type": "conference_program"},
        ],
        "confidence": "medium",
        "notes": "Talare på Good Tech Conference 2026 i Sundsvall. Cygate har "
                 "kontor i Sundsvall - orten är inte bekräftad av personen själv.",
    },
    # Knowit
    {
        "name": "Sandra Abremark",
        "title": "Konsultchef",
        "org": "Knowit",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "high",
        "seniority": "lead",
        "competence": ["consulting", "it_leadership"],
        "contact": {},
        "sources": [
            {"url": "https://se.linkedin.com/posts/sandraabremark_weareknowit-"
                    "knowitsolutions-activity-7368353813365145603-ARvz",
             "type": "linkedin_public"}
        ],
        "confidence": "medium",
        "notes": "Konsultchef på Knowit i Sundsvall enligt LinkedIn-inlägg.",
    },
    {
        "name": "Ulrika Sjödin",
        "title": "Scrum Master",
        "org": "Knowit",
        "org_type": "privat",
        "location": "Sundsvall",
        "location_confidence": "medium",
        "seniority": "mid",
        "competence": ["scrum", "agile"],
        "contact": {},
        "sources": [
            {"url": "https://www.linkedin.com/in/ulrika-sjodin-1019a647",
             "type": "linkedin_public"}
        ],
        "confidence": "medium",
        "notes": "Knowit-kollega som skriver om kollegor i Sundsvall.",
    },
]


def slugify(text: str) -> str:
    s = unicodedata.normalize("NFKD", text or "")
    s = "".join(c for c in s if not unicodedata.combining(c)).lower()
    return re.sub(r"[^a-z0-9]+", "-", s).strip("-")


def norm_org(name: str) -> str:
    """Normaliserad bolagsnamn-jämförelse (AB, aktiebolag, parenteser bort)."""
    s = (name or "").lower()
    s = re.sub(r"\(.*?\)", " ", s)
    s = re.sub(r"\b(aktiebolag|ab)\b", " ", s)
    s = re.sub(r"[^a-z0-9åäö]+", " ", s)
    return re.sub(r"\s+", " ", s).strip()


def orgs_match(a: str, b: str) -> bool:
    """Samma organisation om normaliserade namnen är lika eller innehåller varandra."""
    na, nb = norm_org(a), norm_org(b)
    if not na or not nb:
        return False
    return na == nb or na in nb or nb in na


def norm_name(name: str) -> str:
    s = unicodedata.normalize("NFKD", name or "")
    s = "".join(c for c in s if not unicodedata.combining(c)).lower()
    return re.sub(r"[^a-z0-9]+", " ", s).strip()


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()

    text = PEOPLE.read_text(encoding="utf-8")
    doc = yaml.safe_load(text)
    people = doc["people"]
    existing_names = {norm_name(p["name"]) for p in people}
    existing_ids = {p.get("id") for p in people}

    by_name: dict[str, list[dict]] = {}
    for p in people:
        by_name.setdefault(norm_name(p["name"]), []).append(p)

    added: list[dict] = []
    skipped: list[str] = []
    for entry in MIU + OTHER:
        key = norm_name(entry["name"])
        same_name = by_name.get(key, [])
        same_org = [
            p for p in same_name
            if orgs_match(p.get("org") or "", entry["org"])
        ]
        if same_org:
            skipped.append(entry["name"])
            continue
        pid = slugify(entry["name"])
        base, n = pid, 2
        while pid in existing_ids:
            pid = f"{base}-{n}"
            n += 1
        existing_ids.add(pid)
        existing_names.add(key)
        if same_name:
            others = ", ".join(sorted({p.get("org") or "okänd" for p in same_name}))
            entry["notes"] = (
                entry["notes"]
                + f" Namnkollision: det finns en annan person med samma namn i "
                f"listan ({others}) - kontrollera vem som är vem."
            )
        full = {"id": pid}
        full.update(entry)
        added.append(full)
        by_name.setdefault(key, []).append(full)

    print(f"nya: {len(added)}, redan i listan: {len(skipped)}", file=sys.stderr)
    for name in skipped:
        print(f"  (fanns redan) {name}", file=sys.stderr)

    if args.dry_run:
        for e in added:
            print(f"  {e['id']} | {e['title']} | {e['org']}", file=sys.stderr)
        return 0

    people.extend(added)

    head = text[: text.index("\npeople:\n") + 1]
    rest = text[text.index("\npeople:\n") + 1 :]
    rest = re.sub(
        r"^people:\n.*?(?=^[a-z_]+:\n)",
        "people:\n" + emit_people(people) + "\n",
        rest,
        count=1,
        flags=re.S | re.M,
    )
    PEOPLE.write_text(head + rest, encoding="utf-8")

    check = yaml.safe_load(PEOPLE.read_text(encoding="utf-8"))
    print(f"totalt i filen: {len(check['people'])} personer", file=sys.stderr)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

#!/usr/bin/env python3
"""
pappa - Poängomräkning av LinkedIn-träffar mot profilens egen text.

Sökningen (db/find_linkedin_profiles.py) matchar på det som syns i
SÖKRESULTATET - ett utdrag som kan innehålla fel sorts information.
Den här omräkningen gör matchningen mot PROFILEN: den hämtade texten
med profilens eget headline, nuvarande roller och ort.

Det är den strängare kontrollen. En träff som inte klarar den tas bort
ur data/linkedin-slugs.yaml - hellre en lucka än en felaktig länk.

Matchningen på organisation kräver ett ORD (med ordgräns) i headline
eller i en nuvarande roll. Svagord som "connection" räknas inte - de
finns i "500 connections" på varje profil.

Kör:
  uv run --with pyyaml python db/rescore_linkedin_profiles.py [--apply]
"""
from __future__ import annotations

import argparse
import concurrent.futures
import importlib.util
import json
import re
import sys
from pathlib import Path

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent
SLUGS = REPO_ROOT / "data" / "linkedin-slugs.yaml"
APPROVED = REPO_ROOT / "data" / "linkedin-approved.yaml"
CACHE = Path("/tmp/pappa-linkedin-cache")

spec = importlib.util.spec_from_file_location(
    "find_linkedin_profiles", REPO_ROOT / "db" / "find_linkedin_profiles.py")
finder = importlib.util.module_from_spec(spec)
spec.loader.exec_module(finder)


def cached_contents(slug: str, key: str) -> str:
    CACHE.mkdir(parents=True, exist_ok=True)
    path = CACHE / f"{slug}.txt"
    if path.exists():
        return path.read_text()
    text = finder.exa_contents(finder.profile_url(slug), key)
    path.write_text(text)
    return text


def current_roles(text: str) -> list[str]:
    """Nuvarande roller.

    LinkedIn-profilens erfarenhet är en lista där varje post börjar med
    "###". En post som är nuvarande är markerad med "(Current)" - ibland
    på rubriken, ibland på underrubriken:

        ### Owner/Partner - synetics consulting ab (Current)
        ### [Visionite AB](url)
        #### BID Manager (Current)

    Funktionen returnerar hela postens rubriktext för de som är
    markerade - då syns både bolaget och titeln.
    """
    roles: list[str] = []
    posts = re.split(r"\n(?=###\s)", text)
    for post in posts:
        if "(Current)" not in post:
            continue
        head = post.split("\n", 1)[0].strip()
        head = head.lstrip("#").strip()
        # Ta med underrubriken om den bär rollen.
        sub = re.search(r"####\s*(.+?)\s*\(Current\)", post)
        if sub and sub.group(1).strip() not in head:
            head = f"{head} {sub.group(1).strip()}"
        # Städa bort markdown-länkar till bolagssidor.
        head = re.sub(r"\[([^\]]+)\]\([^)]*\)", r"\1", head)
        if head:
            roles.append(head)
    return roles


def approved_slugs() -> dict[str, dict]:
    """Manuellt granskade undantag.

    Varje post i data/linkedin-approved.yaml är en profil som är RÄTT
    men inte klarar den automatiska kontrollen - typiskt för att
    styrelseposter inte syns i en headline, eller för att titeln är
    översatt mellan svenska och engelska. Skälet står i "reason".

    De ska aldrig tas bort av --apply. De är uttryckligen godkända.
    """
    if not APPROVED.exists():
        return {}
    return (yaml.safe_load(APPROVED.read_text()) or {}).get("profiles", {})


def rescore(name: str, data: dict, key: str) -> tuple[str, dict | None, str]:
    slug = data["slug"]
    text = cached_contents(slug, key)
    if not text:
        return name, None, "kunde inte hämta profilen"

    url = finder.profile_url(slug)
    identity = finder.profile_identity(url, "", text)
    if not identity or not identity[0]:
        return name, None, "profilen gick inte att tolka"
    prof_name, headline, prof_loc = identity

    if not finder.same_person(prof_name, name):
        return name, None, f"profilen heter {prof_name!r}"

    roles = current_roles(text)
    head_hay = f" {finder.norm(headline)} "
    role_hay = f" {finder.norm(' '.join(roles))} "
    body_hay = f" {finder.norm(text)} "

    ows = finder.org_words(data.get("org"))
    org = data.get("org")
    org_head = finder.org_evidence(headline, org)
    org_role = finder.org_evidence(" ".join(roles), org)
    org_body = finder.org_evidence(text, org)

    title_ok = finder.title_matches(finder.norm(headline), data.get("title"))
    loc_ok = finder.location_matches(prof_loc, data.get("location"))

    info = {
        "profile_name": prof_name,
        "headline": headline,
        "profile_location": prof_loc,
        "current_roles": roles,
        "org_words": ows,
        "org_in_headline": org_head,
        "org_in_current_role": org_role,
        "org_in_body": org_body,
        "title_matches": title_ok,
        "location_matches": loc_ok,
    }
    return name, info, ""


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--apply", action="store_true",
                    help="ta bort träffar som inte klarar kontrollen")
    ap.add_argument("--workers", type=int, default=12)
    args = ap.parse_args()

    key = finder.exa_key()
    doc = yaml.safe_load(SLUGS.read_text()) or {}
    profiles = doc.get("profiles", {})
    approved = approved_slugs()
    if approved:
        print(f"{len(approved)} profiler är manuellt godkända och skyddas "
              f"från borttagning\n")

    keep: dict[str, dict] = {}
    drop: list[str] = []
    unknown: list[str] = []

    def check(item):
        name, data = item
        return rescore(name, data, key)

    with concurrent.futures.ThreadPoolExecutor(args.workers) as ex:
        for name, info, err in ex.map(check, profiles.items()):
            if info is None:
                if name in approved:
                    # Godkänd manuellt trots att hämtningen misslyckades.
                    keep[name] = {"manual": True}
                elif "kunde inte" in err:
                    unknown.append(f"{name} ({err})")
                else:
                    drop.append(f"{name} ({err})")
                continue

            # Organisationen ska kunna identifieras i profilen. Tre nivåer:
            #   1. headline eller nuvarande roll - starkast
            #   2. brödtexten OCH titeln stämmer - personen har varit
            #      där, nuvarande eller tidigare
            #   3. annars: manuell granskning
            strong = info["org_in_headline"] or info["org_in_current_role"]
            medium = info["org_in_body"] and info["title_matches"]
            if strong or medium:
                keep[name] = info
            elif name in approved:
                # Manuellt granskad och godkänd - ska inte tas bort.
                keep[name] = info
            else:
                drop.append(f"{name} (organisationen [{data_org(profiles, name)}] "
                            f"finns varken i headline, roll eller tillsammans "
                            f"med stämande titel)")
                continue

    print(f"{len(keep)} klarar kontrollen, {len(drop)} faller bort, "
          f"{len(unknown)} kunde inte kontrolleras\n")
    for d in drop:
        print(f"  UT: {d}")
    for u in unknown:
        print(f"  OKÄNT: {u}")

    if args.apply:
        removed = 0
        for d in drop:
            nm = d.split(" (")[0]
            if profiles.pop(nm, None) is not None:
                removed += 1
        SLUGS.write_text(yaml.safe_dump(
            {"fetched_at": doc.get("fetched_at"),
             "profiles": {k: profiles[k] for k in sorted(profiles)}},
            allow_unicode=True, sort_keys=True, width=100))
        print(f"\ntog bort {removed} - {len(profiles)} profiler kvar i {SLUGS}")


def data_org(profiles: dict, name: str) -> str:
    return (profiles.get(name) or {}).get("org", "?")


if __name__ == "__main__":
    main()

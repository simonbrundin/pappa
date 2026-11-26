#!/usr/bin/env python3
"""
pappa - Granska de svagaste LinkedIn-träffarna.

Sökningen ger poäng utifrån organisation, titel och ort. En träff med
låg poäng kan bero på att profilen faktiskt tillhör en annan person med
samma namn - eller bara på att orten stämmer dåligt.

Det här steget hämtar profilen och tittar på den DEL av profilen som
bevisar organisationstillhörighet: profilens headline och dess
"nuvarande roll". Organisationen i brödtexten räcker inte - där nämns
alla arbetsgivare någon gång arbetat hos.

Rapporten skrivs till /tmp så att den kan läsas av en människa.

Kör:
  uv run --with pyyaml python db/review_linkedin_matches.py [--max-score 90]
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
CACHE = Path("/tmp/pappa-linkedin-cache")

spec = importlib.util.spec_from_file_location(
    "find_linkedin_profiles", REPO_ROOT / "db" / "find_linkedin_profiles.py")
finder = importlib.util.module_from_spec(spec)
spec.loader.exec_module(finder)


def cached_contents(slug: str, key: str) -> str:
    """Hämtar profiltexten, med cache så att upprepad körning är snabb."""
    CACHE.mkdir(parents=True, exist_ok=True)
    path = CACHE / f"{slug}.txt"
    if path.exists():
        return path.read_text()
    text = finder.exa_contents(finder.profile_url(slug), key)
    path.write_text(text)
    return text


def current_roles(text: str) -> list[str]:
    """Arbetsgivare som står som nuvarande roll i profilens erfarenhet."""
    roles = []
    for m in re.finditer(r"###\s*(.+?)\s*-\s*\[([^\]]+)\][^\n]*\(Current\)", text):
        roles.append(f"{m.group(1).strip()} @ {m.group(2).strip()}")
    for m in re.finditer(r"###\s*(Current|[^-\n]*Current[^\n]*)", text):
        pass
    return roles


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--max-score", type=int, default=90,
                    help="granska profiler med poäng <= detta")
    ap.add_argument("--workers", type=int, default=12)
    ap.add_argument("--out", default="/tmp/pappa-linkedin-review.json")
    args = ap.parse_args()

    key = finder.exa_key()
    doc = yaml.safe_load(SLUGS.read_text()) or {}
    profiles = doc.get("profiles", {})
    todo = {n: d for n, d in profiles.items()
            if d.get("slug") and d.get("score", 100) <= args.max_score}

    print(f"granskar {len(todo)} profiler med poäng <= {args.max_score}", flush=True)

    def review(item):
        name, data = item
        slug = data["slug"]
        text = cached_contents(slug, key)
        if not text:
            return name, slug, data, {"status": "kunde inte hämta"}
        identity = finder.profile_identity(finder.profile_url(slug), "", text)
        headline = identity[1] if identity else ""
        prof_loc = identity[2] if identity else ""
        hay = finder.norm(f"{headline}\n{text}")
        roles = current_roles(text)
        org = data.get("org")
        ows = finder.org_words(org)
        role_hay = f" {finder.norm(' '.join(roles))} "
        head_hay = f" {finder.norm(headline)} "
        body_hay = f" {hay} "
        return name, slug, data, {
            "status": "ok",
            "profile_name": identity[0] if identity else "",
            "headline": headline,
            "profile_location": prof_loc,
            "current_roles": roles,
            "org_words": ows,
            "org_in_headline": any(f" {w} " in head_hay for w in ows),
            "org_in_current_role": any(f" {w} " in role_hay for w in ows),
            "org_in_body": any(f" {w} " in body_hay for w in ows),
        }

    out = {}
    with concurrent.futures.ThreadPoolExecutor(args.workers) as ex:
        for name, slug, data, info in ex.map(review, todo.items()):
            out[name] = {"slug": slug, "score": data.get("score"),
                         "yaml_org": data.get("org"), "yaml_title": data.get("title"),
                         **info}
            flag = "ORG-SAKNAS" if not (info.get("org_in_headline")
                                        or info.get("org_in_current_role")) else "ok"
            print(f"[{flag}] {name} ({slug}) headline={info.get('headline','')[:70]!r} "
                  f"roller={info.get('current_roles', [])[:2]}", flush=True)

    Path(args.out).write_text(json.dumps(out, ensure_ascii=False, indent=2))
    print(f"\nrapport: {args.out}", flush=True)


if __name__ == "__main__":
    main()

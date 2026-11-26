#!/usr/bin/env python3
"""
pappa - Hitta LinkedIn-profillänkar för personer som saknar dem.

Databasen har ~70 personer med LinkedIn-länk, men de flesta av de 230
personerna i frölistan saknar en. Det här skriptet söker upp dem via Exa
(webbsökning mot api.exa.ai), verifierar att träffen faktiskt är rätt
person - namn + arbetsgivare/titel måste stämma - och skriver resultatet
till data/linkedin-slugs.yaml.

Varför inte bara ta första träffen? LinkedIn-profiler med vanliga namn
(finns en handfull "Anna Sundström"-profiler) hamnar fel. Därför
kontrolleras, mot profilens egen text:
  1. Namnet i profilen matchar personens namn.
  2. Om personen har en organisation hittas den i profiltexten.
  3. Om personen har en titel hittas den (mjuk matchning) i profiltexten.

Träffar som inte går att verifiera skrivs INTE ut - hellre en lucka än
en felaktig länk.

Exa är långsamt (~4 min per sökning), därför körs sökningarna
parallellt. Resultatet sparas efter varje person, så en avbruten körning
kan fortsätta där den slutade.

Krav: EXA_API_KEY (eller exaApiKey i ~/.config/pi/web-search.json).

Kör:
  uv run --with pyyaml python db/find_linkedin_profiles.py
  uv run --with pyyaml python db/find_linkedin_profiles.py --only "Anna Sundström"
"""
from __future__ import annotations

import argparse
import concurrent.futures
import json
import os
import re
import sys
import threading
import time
import unicodedata
import urllib.parse
import urllib.request
from pathlib import Path

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent
DEFAULT_SEED = REPO_ROOT / "data" / "sundsvall-it-people.yaml"
DEFAULT_OUT = REPO_ROOT / "data" / "linkedin-slugs.yaml"
CONFIG_PATH = Path(os.path.expanduser("~/.config/pi/web-search.json"))

EXA_API = "https://api.exa.ai/search"

# Ord som inte betyder något i en organisationsnamn eller en titel.
STOP_WORDS = {
    "ab", "as", "oy", "och", "the", "of", "in", "fd", "ca", "kg", "hb",
    "gruppen", "group", "konsult", "konsulter", "it", "sverige", "sweden",
    "sundsvall", "stockholm", "swedish", "nordic", "nordics", "teamchef",
    "ledare", "chef", "ansvarig", "konsult", "utvecklare", "specialist",
}

# Ord som är så vanliga att de inte kan identifiera en arbetsgivare.
# "connection" finns i "500 connections" på varje LinkedIn-profil, och
# "gruppen" i nästan varje företagsnamn - utan dessa skulle
# "Swedish Connection AB" matcha varje profil i värden.
WEAK_ORG_WORDS = {
    "connection", "connections", "network", "networks", "company",
    "companies", "systems", "solutions", "consulting", "digital",
    "technologies", "technology", "global", "international", "partner",
    "partners", "enterprise", "business", "services", "service",
    "management", "gruppen", "koncernen", "holding", "invest",
}

_print_lock = threading.Lock()


# ---------------------------------------------------------------------------
# hjälpfunktioner
# ---------------------------------------------------------------------------
def exa_key() -> str:
    key = os.environ.get("EXA_API_KEY")
    if key:
        return key
    if CONFIG_PATH.exists():
        cfg = json.loads(CONFIG_PATH.read_text())
        if cfg.get("exaApiKey"):
            return str(cfg["exaApiKey"])
    sys.exit("EXA_API_KEY saknas (eller exaApiKey i ~/.config/pi/web-search.json)")


def exa_search(query: str, key: str, num_results: int = 6) -> list[dict]:
    """Sök via Exa. Returnerar resultatlistan (url, title, text)."""
    body = {
        "query": query,
        "includeDomains": ["linkedin.com"],
        "numResults": num_results,
        "contents": {"text": {"maxCharacters": 2500}},
    }
    req = urllib.request.Request(
        EXA_API,
        data=json.dumps(body).encode(),
        headers={"x-api-key": key, "Content-Type": "application/json"},
    )
    for attempt in range(3):
        try:
            with urllib.request.urlopen(req, timeout=300) as resp:
                data = json.loads(resp.read())
            return data.get("results", [])
        except Exception as err:  # noqa: BLE001 - nätverksfel, försök igen
            if attempt == 2:
                print(f"    sökfel: {err}", file=sys.stderr)
                return []
            time.sleep(5 * (attempt + 1))
    return []


def exa_contents(url: str, key: str) -> str:
    """Hämtar en LinkedIn-profils text via Exa /contents."""
    body = {"urls": [url], "text": {"maxCharacters": 8000}}
    req = urllib.request.Request(
        "https://api.exa.ai/contents",
        data=json.dumps(body).encode(),
        headers={"x-api-key": key, "Content-Type": "application/json"},
    )
    for attempt in range(3):
        try:
            with urllib.request.urlopen(req, timeout=180) as resp:
                data = json.loads(resp.read())
            return "\n".join(r.get("text", "") for r in data.get("results", []))
        except Exception as err:  # noqa: BLE001
            if attempt == 2:
                print(f"    contents-fel: {err}", file=sys.stderr)
                return ""
            time.sleep(5 * (attempt + 1))
    return ""


def strip_accents(text: str) -> str:
    normalized = unicodedata.normalize("NFKD", text)
    return "".join(ch for ch in normalized if not unicodedata.combining(ch)).lower()


def norm(text: str) -> str:
    """Normaliserar för jämförelse: gemener, inga accenter, alfanumeriskt."""
    return re.sub(r"[^a-z0-9]+", " ", strip_accents(text)).strip()


def words(text: str) -> list[str]:
    return [w for w in norm(text).split() if w and w not in STOP_WORDS]


def org_words(org: str | None) -> list[str]:
    """De ord i ett organisationsnamn som faktiskt kan identifiera det.

    Svagord ("connection", "gruppen" ...) tas bort - de matchar nästan
    varje profil. Finns inget kvar är namnet oanvändbart som signal.
    """
    return [w for w in words(org or "") if w not in WEAK_ORG_WORDS]


# Generiska slutningar i organisationsnamn ("AB", "Gruppen AB" ...).
ORG_SUFFIX = re.compile(
    r"\b(ab|hb|kb|as|oy|fd|gruppen|koncernen|holding|group)\b", re.I)

# Vissa arbetsgivare heter olika på LinkedIn än i frölistan. Utan
# alias skulle en korrekt profil bedömas som fel.
ORG_ALIASES = {
    "mittuniversitetet": ["mid sweden university", "miun", "mid sweden"],
    "region vasternorrland": ["region vasternorrland", "rvn"],
    "sundsvalls kommun": ["sundsvalls kommun", "sundsvall municipality"],
    "vasterbottens universitet": ["umea universitet"],
    "malardalens hogskola": ["malardalens hogskola", "mdu"],
    "svenska handelshogskolan": ["shh", "stockholm handelshogskolan"],
    "telia cygate": ["teliacygate", "cygate"],
    "orange cyberdefense sweden": ["orange cyberdefense"],
    "knowit experience norrland": ["knowit experience sverige", "knowit"],
    "nordlo sundsvall": ["nordlo"],
    "sleipner robotics": ["sleipner robotics"],
    "bron innovation": ["bron innovation"],
    "azure user group sweden": ["azure user group"],
}


def org_phrases(org: str | None) -> list[str]:
    """Namnformer av en organisation som kan identifiera den.

    För "Swedish Connection AB" blir det "swedish connection" - två ord
    tillsammans. Enstaka ord som "connection" räcker inte, men hela
    namnet gör det. Parentesiserade former ("fd GDM Konsult AB") ger en
    egen variant.
    """
    if not org:
        return []
    parts = re.split(r"\(([^)]*)\)", org)
    phrases = []
    for chunk in [parts[0]] + parts[2::2]:
        cleaned = ORG_SUFFIX.sub(" ", chunk)
        cleaned = re.sub(r"\s+", " ", cleaned).strip(" ,.-")
        phrase = norm(cleaned)
        if len(phrase.split()) >= 2:
            phrases.append(phrase)
    return phrases


def slug_of(url: str) -> str | None:
    """Plockar ut slugen ur en LinkedIn-profil-URL."""
    m = re.search(r"linkedin\.com/in/([^/?#]+)", url, re.I)
    if not m:
        return None
    slug = urllib.parse.unquote(m.group(1)).strip("/")
    # "/sv" och "/no" är lokaliseringar - de ska bort.
    slug = re.sub(r"/(sv|no|da|fi|de|en|fr)$", "", slug)
    return slug or None


def slug_from_post(url: str) -> str | None:
    """En post-URL innehåller profilens slug först: /posts/<slug>_<text>."""
    m = re.search(r"linkedin\.com/posts/([^/?_]+)", url, re.I)
    return urllib.parse.unquote(m.group(1)) if m else None


def profile_url(slug: str) -> str:
    return f"https://www.linkedin.com/in/{urllib.parse.quote(slug)}/"


# ---------------------------------------------------------------------------
# matchning
# ---------------------------------------------------------------------------
def name_matches(text: str, name: str) -> bool:
    hay = norm(text)
    return norm(name) in hay


# ---------------------------------------------------------------------------
# Profilens identitet
#
# En LinkedIn-profil har ett "headline"-fält: "Namn | Titel | Ort". Det är
# det enda fältet som tillhör personen själv. Att namnet nämns någonstans
# i profilens brödtext betyder ingenting - det kan vara en rekommendation
# från någon annan. Därför extraheras identiteten ur headlinet, inte ur
# brödtexten.
# ---------------------------------------------------------------------------
NAME_RE = re.compile(r"\*\*([^*]{2,60})\*\*\s*:\s*([^\n]{2,160})")


def profile_identity(url: str, title: str, text: str) -> tuple[str, str, str] | None:
    """Returnerar (namn, headline, ort) ur en träff, eller None.

    Profilsidor (/in/) börjar med "# Namn\\nTitel\\nOrt ...". Poster
    (/posts/) innehåller "**Namn**: headline".
    """
    if "/in/" in url:
        lines = [ln.strip() for ln in text.splitlines() if ln.strip()]
        if not lines:
            return None
        first = lines[0].lstrip("# ").strip()
        headline = lines[1] if len(lines) > 1 else ""
        location = lines[2] if len(lines) > 2 else ""
        # LinkedIn-sidor har titeln "Namn – Land | Yrkesprofil" (eller
        # "Namn - Sweden | Professional Profile"). Det är inte en headline,
        # utan sidans titel. Namnet är det som står före "–".
        if "|" in first and ("Yrkesprofil" in first or "Profile" in first):
            name_part, _, rest = first.partition("–")
            if not name_part.strip():
                name_part, _, rest = first.partition("-")
            first = name_part.split("|")[0].strip()
            headline = ""
            location = rest.split("|")[0].strip()
        return first, headline, location

    # En post: "**Namn**: headline" i texten, eller "… | Namn · LinkedIn" i titeln.
    m = NAME_RE.search(text)
    if m:
        loc = ""
        lm = re.search(r"([A-ZÅÄÖ][\wåäöÅÄÖ' -]+(?:, [A-ZÅÄÖ][\wåäöÅÄÖ' -]+)*,"
                       r" [A-ZÅÄÖ][\wåäöÅÄÖ ]+ County, Sweden)", text)
        if lm:
            loc = lm.group(1)
        return m.group(1).strip(), m.group(2).strip(), loc
    if title:
        parts = [p.strip() for p in re.split(r"\s*\|\s*", title) if p.strip()]
        for part in parts:
            if "· LinkedIn" in part:
                return part.split("·")[0].strip(), "", ""
    return None


def same_person(profile_name: str, person_name: str) -> bool:
    """Jämför profilnamn med personnamn.

    Accepterar "Anna Maria (Mia) Axelsson" mot "Anna Maria Axelsson"
    och "Mia Axelsson" - efternamnet väger tyngre än förnamnet, och
    smeknamnet i parentes räknas som ett alternativt förnamn.
    """
    def given_names(name: str) -> list[str]:
        clean = re.sub(r"\([^)]*\)", " ", name)
        tokens = [t for t in re.split(r"\s+", clean.strip()) if t]
        if len(tokens) < 2:
            return []
        given = tokens[:-1]
        # Smeknamn i parentes: "Anna Maria (Mia) Axelsson" -> mia.
        for nick in re.findall(r"\(([^)]*)\)", name):
            given += [t for t in re.split(r"\s+", nick.strip()) if t]
        return given

    def family(name: str) -> str:
        tokens = [t for t in re.split(r"\s+", name.strip()) if t]
        return tokens[-1] if tokens else ""

    p_family = family(person_name)
    q_family = family(profile_name)
    if not p_family or not q_family:
        return False
    if norm(p_family) != norm(q_family):
        return False

    p_given = given_names(person_name)
    q_given = given_names(profile_name)
    if not p_given or not q_given:
        return True
    p_g = {norm(w) for w in p_given}
    q_g = {norm(w) for w in q_given}
    if p_g & q_g:
        return True
    # "Anna Maria" mot "Mia" - smeknamnets initial matchar förnamnet.
    for a in p_g:
        for b in q_g:
            if (len(a) == 1 and b.startswith(a)) or (len(b) == 1 and a.startswith(b)):
                return True
    return False


def org_matches(text: str, org: str | None) -> bool | None:
    """True/False om organisationen hittas, None om den inte går att pröva.

    Matchningen sker på ordgräns ("kvadrat" fångar inte "kvadrater"),
    och svagord räknas inte som bevis.
    """
    if not org:
        return None
    parts = org_words(org)
    phrases = org_phrases(org)
    if not parts and not phrases:
        return None
    hay = f" {norm(text)} "
    if any(f" {p} " in hay for p in parts):
        return True
    if any(f" {p} " in hay for p in phrases):
        return True
    return False


def org_evidence(text: str, org: str | None) -> bool:
    """Sant om organisationen kan identifieras i texten.

    Använder både enskilda signifikanta ord och hela namnformer
    ("Swedish Connection" räcker, "connection" ensamt gör det inte).
    """
    if not org:
        return False
    hay = f" {norm(text)} "
    parts = org_words(org)
    phrases = org_phrases(org)
    if any(f" {p} " in hay for p in parts):
        return True
    if any(f" {p} " in hay for p in phrases):
        return True
    # Alias per ord: "Mittuniversitetet" heter "Mid Sweden University"
    # på LinkedIn, och "STC Forskningscenter (Mittuniversitetet)" ska
    # kunna matcha via aliaset.
    for part in parts:
        for alias in ORG_ALIASES.get(part, []):
            if f" {alias} " in hay:
                return True
    return False


def title_matches(text: str, title: str | None) -> bool | None:
    if not title:
        return None
    parts = words(title)
    if not parts:
        return None
    hay = norm(text)
    return any(p in hay for p in parts)


def location_matches(profile_loc: str, person_loc: str | None) -> bool | None:
    """Ort: går att kontrollera bara om båda sidorna är kända.

    "Sweden (SE)" eller "Greater Stockholm Metropolitan Area" räknas
    inte som en ort - då vet vi inget och straffar inte.
    """
    if not profile_loc or not person_loc:
        return None
    prof = norm(profile_loc)
    want = norm(person_loc)
    if not want:
        return None
    # Profilens ort är "Sundsvall Municipality, Västernorrland County, Sweden".
    for part in want.split():
        if part in prof:
            return True
    # Generiska ortangivelser ger ingen information.
    generic = {"sweden", "se", "sverige", "metropolitan", "area", "county"}
    known = [w for w in prof.split() if w not in generic]
    if not known:
        return None
    return False


def score_candidate(person: dict, identity: tuple[str, str, str], text: str) -> tuple[int, str]:
    """Poäng 0-100 för en kandidatprofil. Högre = bättre.

    Profilens EGET headline måste bära personens namn. Namnet i
    brödtexten räcker inte - där kan vem som helst nämnas.
    """
    prof_name, headline, profile_loc = identity
    if not same_person(prof_name, person["name"]):
        return 0, f"profilen heter {prof_name!r}, inte {person['name']!r}"

    score = 50
    reasons = ["namn"]

    hay = norm(f"{headline}\n{text}")

    org_ok = org_matches(hay, person.get("org"))
    if org_ok is True:
        score += 30
        reasons.append("organisation")
    elif org_ok is False:
        score -= 25
        reasons.append("organisation stämmer inte")

    title_ok = title_matches(norm(headline), person.get("title"))
    if title_ok is None and not headline:
        # Profilen saknar headline (tunn "178 följare"-rad). Då får
        # personens egna inlägg användas - där skriver hen sin roll.
        title_ok = title_matches(norm(text), person.get("title"))
    if title_ok is True:
        score += 20
        reasons.append("titel")

    loc_ok = location_matches(profile_loc, person.get("location"))
    if loc_ok is True:
        score += 10
        reasons.append("ort")
    elif loc_ok is False:
        # Ort är ett svagt signal - folk flyttar. Straffet är därför
        # litet, till skillnad från organisationen.
        score -= 10
        reasons.append("ort stämmer inte")

    return score, ", ".join(reasons)


# ---------------------------------------------------------------------------
# sökning per person
# ---------------------------------------------------------------------------
def find_for_person(person: dict, key: str) -> tuple[str | None, int, str, str]:
    """Returnerar (slug, poäng, förklaring, källa) för bästa verifierade träff.

    Källan är "profil" när slugen kommer från en /in/-URL (då vet vi att
    den pekar på en personprofil) och "post" när den kommer ur en
    post-URL. Post-sluggar verifieras mot profilen - annars kan en
    bolagspost ge företagets slug (t.ex. "bron-innovation").
    """
    name = person["name"]
    org = person.get("org") or ""
    query = f'"{name}" {org} linkedin'.strip()
    results = exa_search(query, key)

    # Samla kandidater: /in/-URL:er (profil) och poster (slug ur URL:en).
    profile_candidates: dict[str, list[dict]] = {}
    post_candidates: dict[str, list[dict]] = {}
    for r in results:
        url = r.get("url", "")
        text = r.get("text", "") or ""
        hit = {"url": url, "text": text, "title": r.get("title", "")}
        pslug = slug_of(url)
        if pslug:
            profile_candidates.setdefault(pslug, []).append(hit)
            continue
        tslug = slug_from_post(url)
        if tslug:
            post_candidates.setdefault(tslug, []).append(hit)

    if not profile_candidates and not post_candidates:
        return None, 0, "inga LinkedIn-träffar", ""

    def evaluate(candidates: dict[str, list[dict]]) -> tuple[str | None, int, str]:
        best = (None, 0, "ingen kandidat")
        for slug, hits in candidates.items():
            own = [h for h in hits if "/in/" in h["url"]]
            chosen = own or hits
            # Inlägg som personen själv skrivit har samma slug som
            # profilen (/posts/<slug>_...). De är då skrivna av personen
            # och får användas som bevis - en tunn profil-rad ("178
            # följare") säger ingenting, men ett eget inlägg som nämner
            # rollen och arbetsgivaren gör det.
            own_posts = [h for h in post_candidates.get(slug, [])
                         if h["text"]]
            text = " ".join(h["text"] for h in chosen + own_posts)
            headline = " ".join(h["title"] for h in chosen)

            identity = None
            for h in chosen:
                identity = profile_identity(h["url"], h["title"], h["text"])
                if identity and identity[0]:
                    break
            if not identity:
                continue

            score, why = score_candidate(person, identity, text)
            if score > best[1]:
                best = (slug, score, why)
            if score >= 90:
                break
        return best

    # 1. Riktiga profil-URL:er har företräde.
    slug, score, why = evaluate(profile_candidates)
    if slug and score >= 60:
        return slug, score, why, "profil"

    # 2. Annars: post-sluggar. De verifieras mot profilen - en post från
    #    ett bolag ger bolagets slug, inte personens.
    if post_candidates:
        for pslug, hits in post_candidates.items():
            if slug and pslug == slug:
                continue
            profile_text = exa_contents(profile_url(pslug), key)
            if not profile_text:
                continue
            identity = profile_identity(profile_url(pslug), "", profile_text)
            if not identity:
                continue
            if not same_person(identity[0], person["name"]):
                continue
            pscore, pwhy = score_candidate(person, identity, profile_text)
            if pscore >= 60 and (not slug or pscore > score):
                slug, score, why = pslug, pscore, pwhy + ", verifierad mot profil"
                if pscore >= 90:
                    break
        if slug:
            return slug, score, why, "post"

    return slug, score, why, "profil" if slug else ""


# ---------------------------------------------------------------------------
# huvudflöde
# ---------------------------------------------------------------------------
def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--seed", default=str(DEFAULT_SEED))
    ap.add_argument("--out", default=str(DEFAULT_OUT))
    ap.add_argument("--only", help="bara personer vars namn innehåller detta")
    ap.add_argument("--limit", type=int, help="max antal personer att bearbeta")
    ap.add_argument("--workers", type=int, default=8)
    args = ap.parse_args()

    key = exa_key()
    seed = yaml.safe_load(Path(args.seed).read_text())
    people = seed["people"]

    out_path = Path(args.out)
    profiles = {}
    if out_path.exists():
        profiles = (yaml.safe_load(out_path.read_text()) or {}).get("profiles", {})

    todo = []
    for p in people:
        has_link = any("linkedin.com/in/" in s.get("url", "") for s in p.get("sources", []))
        if has_link:
            continue
        if p["name"] in profiles:
            continue
        todo.append(p)
    if args.only:
        todo = [p for p in todo if args.only.lower() in p["name"].lower()]
    if args.limit:
        todo = todo[: args.limit]

    print(f"{len(todo)} personer utan LinkedIn-länk att söka "
          f"({args.workers} samtidiga sökningar)", flush=True)

    def save() -> None:
        out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_text(yaml.safe_dump(
            {"fetched_at": time.strftime("%Y-%m-%d"), "profiles": profiles},
            allow_unicode=True, sort_keys=True, width=100))

    done = 0
    with concurrent.futures.ThreadPoolExecutor(args.workers) as ex:
        futures = {ex.submit(find_for_person, p, key): p for p in todo}
        for fut in concurrent.futures.as_completed(futures):
            p = futures[fut]
            try:
                slug, score, why, origin = fut.result()
            except Exception as err:  # noqa: BLE001
                slug, score, why, origin = None, 0, f"fel: {err}", ""
            done += 1
            if slug and score >= 60:
                profiles[p["name"]] = {
                    "slug": slug,
                    "url": profile_url(slug),
                    "score": score,
                    "match": why,
                    "origin": origin,
                    "yaml_id": p.get("id"),
                    "org": p.get("org"),
                    "title": p.get("title"),
                    "found_at": time.strftime("%Y-%m-%d"),
                }
                line = f"[{done}/{len(todo)}] {p['name']}: {slug} (poäng {score} - {why})"
            else:
                line = f"[{done}/{len(todo)}] {p['name']}: ingen säker träff (bästa {score})"
            with _print_lock:
                print(line, flush=True)
            save()
    save()
    print(f"klart: {len(profiles)} profiler i {out_path}", flush=True)


if __name__ == "__main__":
    main()

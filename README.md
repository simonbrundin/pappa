# pappa

Masterdatabas för IT-rekrytering i Sundsvall. Personer, organisationer,
kompetenser och källor - med GDPR inbyggt i schemat, inte i ett papper.

Körs på [Neon](https://neon.com) (Lakebase Postgres) i EU-regionen.

## Struktur

```
data/           Frölistan (YAML) + SCB-statistik
  sundsvall-it-people.yaml    230 namngivna personer med källor
  employment-history.yaml      Anställningshistorik i CV-format (kuraterad)
  linkedin-slugs.yaml      Sökträffar (slug + poäng + matchning)
  linkedin-approved.yaml   Manuellt godkända undantag, med bevis i "reason"
  linkedin-unresolved.yaml Personer som saknar säker LinkedIn-profil ännu
db/             Applikationens datalager
  schema.sql      Tabeller, vyer, GDPR-funktioner
  import_from_yaml.py  Importerar frölistan + anställningshistorik (idempotent)
  extract_employment_candidates.py  Kandidater ur notes (halvautomatiskt)
  scrape_linkedin_profiles.py  LinkedIn-profiler -> data/linkedin-profiles.yaml
  build_linkedin_relations.py  Profiler -> data/linkedin-relations.yaml
  find_linkedin_profiles.py  Söker LinkedIn-länkar för personer som saknar dem
  verify_linkedin_slugs.py  Kontrollerar att hittade profiler är rätt person
  rescore_linkedin_profiles.py  Räknar om träffar mot profilens egen text
  apply_linkedin_slugs.py  Skriver in länkarna i frölistan + databasen
  regenerate_people_yaml.py  Skriver om people:-sektionen i YAML ur databasen
  migrate.sh / backup.sh / restore.sh  Drift
  queries.sql     Driftfrågor
src/nuxt/       Webappen (Nuxt) - läser personerna via /api/people
  app/pages/mail/   Mailagentens sidor (inkorg, regler, Kameo-lån)
  server/api/mail/  Proxy till mailagentens HTTP-API
src/go/         Mailagenten - AI-tjänsten som läser och sorterar mail
  main.go          HTTP-server (API v1 + MCP)
  imap/ oauth/ ai/ actions/ rules/   IMAP/SMTP, Microsoft-inloggning, modell, åtgärder
  config/config.yaml  Konton och AI-inställningar
  rules.md          Regler som AI:n följer
src/neon/       Neon-integration (policy, env-variabler, anslutning)
  neon.ts         Policy: vilka tjänster branchen har
  env.sh / env.py / pappa_db.py  Env + anslutning
specs/          Feature-specifikationer (t.ex. mailagenten)
environments/   Kubernetes-manifest (Kustomize + Tilt)
  dev/             Dev-miljön - kör mot Neon, ingen databas i klustret
  prod/            Produktionsmanifest
```

Webappen och datalagret delar samma Neon-databas: `src/neon/.env.local` är
den enda källan för anslutningssträngen, och båda läser den.

## Snabbstart

```bash
npm run build        # validera Neon-policyn + kompilera Python-koden
npm run db:migrate   # skapa schemat
npm run db:import    # ladda frölistan + anställningshistorik
npm run neon:deploy  # applicera Neon-policyn

cd src/nuxt && npm run build && npm run dev   # webappen
```

### Mailagenten lokalt

```bash
docker build -t mailagent:latest src/go
docker run -d --name mailagent -p 8401:8401 \
  --env-file environments/dev/mail.env mailagent:latest
cd src/nuxt && npm run dev    # proxar /api/mail -> localhost:8401
```

## Dev i klustret (Tilt)

Dev kör mot samma Neon-databas - det finns ingen Postgres i klustret:

```bash
environments/dev/neon/sync-env.sh   # genererar neon.env ur src/neon/.env.local
cd environments/dev && tilt up
```

Mer i `db/README.md`, `src/neon/README.md` och `environments/dev/neon/README.md`.

## Anställningshistorik

Utöver den aktuella tjänsten finns en **kuraterad anställningshistorik** per
person - var, vad, hur länge - i `data/employment-history.yaml`. Den gör det
möjligt att bedöma erfarenhet på riktigt i stället för att gissa ur rollnivå,
och den visas som ett CV i personkortet.

```bash
python db/extract_employment_candidates.py   # kandidater ur notes att granska
npm run db:import                            # idempotent import av båda filerna
```

## LinkedIn-länkar

Varje person ska ha en **rätt** LinkedIn-länk - en som pekar på just den
personens profil. Fel länk är värre än ingen: den leder till en helt
annan person.

Flödet är tre steg:

```bash
npm run db:linkedin:find     # 1. sök upp profiler för personer som saknar dem
npm run db:linkedin:verify   # 2. kontrollera att varje profil är rätt person
npm run db:linkedin:apply    # 3. skriv in länkarna i frölistan + databasen
```

**Sökningen** (`db/find_linkedin_profiles.py`) frågar Exa (webbsökning)
per person och matchar träffen mot profilens *eget* headline - namnet
måste stämma där, inte bara nämnas i brödtexten. Organisation, titel och
ort väger in. En träff som inte går att verifiera skrivs inte ut.

**Verifieringen** (`db/verify_linkedin_slugs.py`) hämtar varje profil och
kontrollerar att profilens headline bär personens namn. Det är steget som
fångar fällan: en LinkedIn-post från ett *bolag* har bolagets slug i
URL:en (`/posts/bron-innovation_...`), och utan verifiering blir
"personen" till företaget.

`db/rescore_linkedin_profiles.py` gör den strängare varianten: den
räknar om varje träff mot profilens **egna text** och kräver att
organisationen kan identifieras i headlinet eller i en roll markerad
`(Current)` - annars i brödtexten tillsammans med en stämande titel.
Profiler som inte klarar det tas bort ur `data/linkedin-slugs.yaml` med
`--apply`: hellre en lucka än en felaktig länk.

Undantag granskas för hand och dokumenteras i
`data/linkedin-approved.yaml`. Varje post där har ett `reason`-fält med
beviset - t.ex. att en styrelsepost inte syns i en headline, eller att
titeln är översatt mellan svenska och engelska. De skyddas från
borttagning av `--apply` och vinner över sökresultaten vid inläggning.

Personer som **fortfarande saknar** en säker LinkedIn-profil finns i
`data/linkedin-unresolved.yaml`, med den bekräftade organisationen och
de kandidater som rensats bort. Syftet är att nästa körning inte ska
göra om samma arbete - och att en lucka ska vara medveten, inte glömd.

**Inläggningen** (`db/apply_linkedin_slugs.py`) skriver in länken i
frölistan (YAML) och speglar den till databasen: `person.linkedin_slug`,
`extra->>'linkedin_urn'` och en rad i `person_source` - så den syns som
källa i appen. Länkarna normaliseras till
`https://www.linkedin.com/in/<slug>/` - `se.linkedin.com`, `/sv` och
URL-kodade tecken plockas bort, så samma person har en och samma länk.

I appen visas länken som **"in LinkedIn"** på personkortet och i
detaljvyn.

## Personer

Sidan **/personer** (tidigare `/kandidater` - gamla länkar redirectar dit)
visar hela masterdatabasen: filter, fliken "Potentiella"/"Ej aktuella nu",
dubblettpanel och detaljvy per person.

### Lägg till personer manuellt

Knappen **"＋ Lägg till person"** lägger in en person som inte finns i
YAML-importen - t.ex. någon vi träffat på ett samtal eller som en
namnkunnig tipsat om. Förnamn och efternamn är obligatoriska; titel,
organisation, ort, senioritet, kontaktuppgifter, LinkedIn, kompetenser
och anteckningar fylls i när vi vet mer.

Skrivningen kräver adminsession (inloggning på `/admin`), precis som
parkering och dubblettsammanslagning. API:t är `POST /api/people` och
gör följande:

- **Dubblettkoll först** - ett namn som nästan stämmer med en befintlig
  person avvisas med 409 och appen erbjuder att öppna den som finns.
- Organisationen återanvänds om den finns, annars skapas den.
- En aktuell anställning läggs in så att CV:t inte är tomt.
- Kompetenserna läggs in som taggar (nya taggar skapas).
- Källan blir `manual://person/<id>` med `kind = 'manual'`, och
  `extra.added_manually = true` - det går alltså att se vilka personer
  som lagts in manuellt.

Reningen av inmatningen ligger i `src/nuxt/shared/utils/candidate.ts` så
att samma regler gäller i webbläsaren och i CLI:er.

### Markera flera personer som ej aktuella

Rutan längst upp i varje personkort markerar kandidaten. Markera flera och
tryck **"⏸ Markera ej aktuella"** i fältet längst ner - hela gänget parkas
med **samma skäl** och **samma datum för genomgång** i en enda satsning.
"Markera alla synliga" markerar hela den aktuella fliken.

API:t är `PATCH /api/potential-bulk` (kräver adminsession):

```json
{
  "person_ids": ["<uuid>", "<uuid>"],
  "is_potential": false,
  "not_relevant_reason": "Driver eget bolag",
  "potential_review_at": "2027-05-01"
}
```

Uppdateringen sker i en transaktion och loggas i `audit_log` med
`bulk: true` - en rad per person. Enskild parkering går via
`PATCH /api/potential`.

## Dubbletter

Knappar "⇄ Dubbletter" visar par som bör granskas av en människa. En kandidat
kräver att **både förnamn och efternamn** stämmer (eller att e-post/telefon är
identiska) - ett gemensamt förnamn räcker inte, så "Mikael Gidlund" och
"Mikael Nordlund" inte längre föreslås som dubbletter. Varje par kan antingen
**slås ihop** eller markeras som **"behåll båda"**, så att det inte visas
igen.

Sammanslagning kräver adminsession (inloggning på `/admin` med
`NUXT_ADMIN_TOKEN`) och registreras i
`person_merge`, så att nästa YAML-import inte skapar tillbaka den raderade
posten. Se `db/README.md` för matchningsregeln i detalj och
`db/test_merge.sql` för testerna.

## Relationer mellan kandidater

Kandidater kan **känna varandra**. Relationen är symmetrisk - "A och B känner
varandra" är ett påstående om paret - och har en styrka 1-10 (1 = känner
igen, 10 = nära vän).

**Klicka på ett kort** för att öppna detaljvyn: allt om kandidaten (CV,
källor, pipeline, kontakt) och det som gör relationerna användbara - de
**gemensamma vägarna**. "Kandidaten känner Z, och Z känner B" är en
introduktion att gå via; kandidater du inte känner markeras **"kan nås
via"**. Under varje kontakt står vem mer som känner samma person.

Chipen **💞 n kända** på personkortet öppnar dialogen där relationerna
redigeras: lägg till person, sätt styrka, typ ("Kollega", "Styrelsekollega")
och en anteckning. Samma organisation listas först i väljaren - beslutet är
alltid människans.

**Automatiska, svaga samband (från LinkedIn).** `data/linkedin-relations.yaml`
innehåller relationer som härleds ur LinkedIn-profiler: samma aktuella
arbetsgivare (`Arbetskamrat`, styrka 2) eller samma universitet
(`Studiekamrat`, styrka 1). De är gemensamma - ingen ägare - och har
`updated_by = 'linkedin-import'`, så att de går att hitta igen och ta bort
igen. Det är struktursamband, inte kontakter: i konsultmarknaden är många
"kollegor" egenförsökare anknutna till samma konsultbolag utan att känna
varandra. Justera styrkan när du vet mer.

**Personer du känner:** fliken **Personer jag känner** på samma sida. Där
lägger du in kontakter - som kan vara kandidater i registret eller personer
utanför det - med en styrka (hur väl du känner dem). Varje kontakt kan
dessutom kopplas till kandidater hon känner: det är introduktionen du kan
gå via. I kandidatens detaljvy visas då **"Nåbar via dig"** - vägar från
dig till kandidaten, med styrkan på den svagaste länken.

**Var du ser dina egna relationer:** sidan **💞 Relationer** i menyn. Där
väljer du vem du är ("Redigerar som") och ser relationerna du lagt in -
eller de gemensamma, eller alla. Klick på ett namn öppnar kandidatens
detaljvy direkt. Knappen **＋ Lägg till relation** öppnar dialogen där
du väljer de två personerna själv - du behöver inte gå via ett
kandidatkort för att registrera en relation.

**Vem som får ändra vad.** Appen har ingen användarinloggning (samma
modell som rörare och grundare i pipen), så man väljer sitt namn ur
redigerarlistan. Relationen blir då **ägd** av den som lade in den: bara
ägaren eller en chef får ändra styrkan eller ta bort den, och API:t svarar
403 med en förklaring ("Relationen ägs av Anna"). Varje relation visar
"ägs av X" och "ändrad av Y". Relationer utan ägare - de som importerats
ur YAML - är **gemensamma**, och alla får röra dem.

Relationerna ligger i `person_relation` (ett par per rad, alltid med lägsta
uuid:en först) och kan också skrivas i YAML:en:

```yaml
relations:
  - { a: fostira-alexander-mollersen, b: xlent-anders-franzen,
      strength: 4, type: Styrelsekollega, note: "Ledamöter i samma styrelse" }
```

Importen lägger bara in nya par - en relation som justerats i appen skrivs
inte över. Skrivning kräver adminsession, och ändringar loggas i
`audit_log`. Se `specs/candidate-relations.md` och `db/README.md` avsnitt 11.

## Uppdragsmatchning

Knappar **"⬆ Uppdrag"** (eller `/uppdrag`) leder till vyn där en kravprofil
formuleras och kandidaterna rankas mot den.

`fn_match_candidates()` rankar kandidaterna mot en kravprofil i
`job_profile`. Poängen är alltid delpoäng + förklaring, så att beslutet kan
motiveras:

```sql
select score, full_name, organization, array_to_string(explanation, E'\n  - ')
from fn_match_candidates('PROFIL-ID'::uuid)
where eligible;
```

Profilen sätts upp i UI:t: must-have, "minst N av M", nice-to-have, ort,
pendelorter, senioritet, minsta antal år och vikter per del. Vikterna ligger i
profilens `weights` (jsonb) och justeras per uppdrag utan kodändring.

Att spara en kravprofil kräver adminsession (inloggning på `/admin`) - samma
lösenord som dubblettsammanslagningen. Läsning och rankning kräver ingen
inloggning.

## Pipelinen (kanban)

Sidan **/pipeline** är rekryteringsflödet: en board över de kandidater som är
aktiva just nu.

| Kolumn | Steg | Går vidare när |
|---|---|---|
| 🔍 Sökt | `sourced` | Kandidaten är lagd in från `/personer` |
| 🪪 Teams-koll | `teams_check` | Svar: finns inte i Planner-listan |
| 👍 Granskning | `review` | Anställd **och** grundare har tumme upp |
| ✉️ Kontaktad | `contacted` | Kandidaten har svarat |
| 🍽️ Lunch | `lunch` | Lunchen är genomförd |
| 🥂 Kritat papper | `paper` | Pappersgranskningen är klar |
| ✅ Anställd | `hired` | - |
| 🚫 Bortfall | `dropped` | Alltid med orsak |

Boarden är per **person**, inte per uppdrag. En person kan ha flera roller -
då visas en rad per person med en chip per roll, och kolumnen är den roll
som kommit längst.

**Sourcingen är inget stadium.** Sökvägen (LinkedIn, Arbetsförmedlingen,
Boolag, myndigheter, IT-bolag i Sundsvall, Soulmate-kontakt) är ett fält på
kortet, och "solla" (yrke, stad, teknikkompetens) är de filter som redan
finns på `/personer`.

Varje flytt loggas i `pipeline_event` (vem, när, varför). Röterna i
granskningssteget ligger i `pipeline_vote` - en anställd och en grundare per
kort, och först när båda är gröna går kortet vidare till "kontaktad".

Rörare identifieras via en namnlista (`pipeline_voter`) - appen har ingen
användarinloggning, så man väljer sitt namn i toppen av sidan. Skrivning kräver
adminsession, precis som resten av databasen.

### Teams/Planner-listan

Knappar **"🪪 Planner-lista"** importerar er rekryteringslista från Planner
(export till CSV) och matchar korten mot personregistret med
`fn_match_person()`. Kort som inte matchar visas som omatchade och kan
länkas manuellt - **automatiska felmatchningar är inte acceptabla**, det är
personuppgifter.

När kandidaten matchar sätts `teams_ref` på pipeline-kortet, så att boarden
visar "🪪 I Planner" - den är redan rekryterad i teamets lista.

Graph/Planner-automatik (`Tasks.Read.All` + admin consent i tenanten) är
nästa steg; CSV-importen använder samma matchningsmotor, bara källan skiljer.

Se `specs/candidate-pipeline.md` och `db/test_pipeline.sql`.

## Admin-inloggning

Skrivning mot masterdatabasen (dubblettsammanslagning, kravprofiler) kräver
att man är inloggad som admin. Lösenordet sätts i appens miljö och sprids med
ett skript - aldrig för hand och aldrig i repot:

```bash
npm run admin:token init      # skapa lösenord i src/nuxt/.env (gitignorad, 600)
npm run admin:token login     # öppna /admin i webbläsaren
npm run admin:token apply <namespace>   # skapa Secret pappa-admin i klustret
npm run admin:token status    # var lösenordet finns
```

Servern letar upp lösenordet i `NUXT_ADMIN_TOKEN` (processmiljön eller
Kubernetes Secret `pappa-admin`) och faller tillbaka på `src/nuxt/.env`.
På `/admin` matas lösenordet in och skickas till servern, som byter det mot en
httpOnly-cookie - lösenordet syns aldrig i UI:t och lagras aldrig i
webbläsaren. Utan inloggning är skrivning avstängd (401) - läsning och
rankning fungerar ändå. CLI:er kan fortfarande skicka `x-admin-token`.
Se `src/nuxt/README.md` för detaljer.

`src/nuxt/.dockerignore` hindrar att env-filen kopieras in i Docker-imagen.
Lösenordet får aldrig finnas i en image.

```bash
curl localhost:3000/api/profiles
curl "localhost:3000/api/matches?profile=PROFIL-ID"
```

Se `db/README.md` (avsnitt 10) och `db/test_match.sql`.

## Mailagenten

Utöver masterdatabasen kör repot **mailagenten** (`src/go`) - en AI-tjänst
som läser mejl, matchar dem mot regler och föreslår åtgärder (svara, flytta,
arkivera). Klienten är en Go-tjänst med två ytor:

- HTTP-API `/api/v1` - används av webbappen
- MCP-endpoint `/mcp` - används av agenter (Claude m.fl.)

### Sidor i webbappen

| Sida | Innehåll |
|---|---|
| `/mail` | Inkorgen - läsa mejl, analysera med AI, godkänna åtgärder eller justera reglerna i en konversation med AI |
| `/mail/rules` | Regeleditorn |

Utanför mailagentens sidor:

| Sida | Innehåll |
|---|---|
| `/kameo-utbetalningar` | Låneuppgifter från Kameo (kort- och långsiktig), flikar för aktiva och återbetalade lån |
| `/kameo-ranteutbetalningar` | Räntebetalningsmejl från Kameo - välj mapp, PDF-underlag, bokföringskonto och uttag till Företagskonto |

### Så pratar webbappen med klienten

Webbappen går **aldrig** direkt mot mailagenten. Anropen går via Nuxt:s egen
serverproxy `server/api/mail/[...path].ts`, som vidarebefordrar till
`NUXT_MAIL_API_BASE` (`http://mailagent:8401/api/v1` i klustret). Det ger
tre fördelar: webbläsaren slipper CORS, SSR i klustret når klienten via
DNS-namnet `mailagent`, och klientens adress behöver inte finnas i klienten.

### Hemligheter

`MAIL_PASSWORD_MICHAEL` (IMAP) och Kameo-uppgifterna
(`KAMEO_EMAIL`, `KAMEO_PASSWORD`, `KAMEO_TOTP_SECRET`) ligger i
`environments/dev/mail.env` (gitignorad) och sprids till klustret som
Secret `pappa-mail-secrets`. Modellanropen går via klustrets agentgateway
(samma gateway som agentgateway.simonbrundin.com) och behöver ingen nyckel i
klustret:

```bash
npm run mail:secrets apply <namespace>   # skapa/uppdatera Secretet
npm run mail:secrets status               # var hemligheterna finns
```

Utan Secretet startar tjänsterna ändå - men klienten kan inte logga in, och
Kameo-sidan svarar 502.

### I klustret

`environments/base/mailagent-deployment.yaml` deployar klienten (Tilt bygger
imagen ur `src/go/Dockerfile`). OAuth-token cachas i en emptyDir, så en
inloggning (Microsoft device-code) måste göras om när poden skapas om.
Inloggningen sker från UI:t: `/mail` → välj kontot → "Logga in med Microsoft"
→ mata in koden i webbläsaren.

### Bifogade .eml expanderas till egna mejl

Ett mejl kan bära ett helt annat mejl som bilaga - ett vidarebefordrat
mejl som sparats som `forward.eml`, eller flera mejl som Outlook packat i
ett `message/rfc822`-paket. När inkorgen hämtas expanderas sådana bilagor
automatiskt: varje bifogat mejl läggs in som ett **eget mejl i samma mapp**
(APPEND), så att det blir ett riktigt mejl.

- Upptäckten sker i `src/go/imap/expand.go` - MIME-delen av mejlet genomsöks
  rekursivt efter `message/rfc822` och bilagor med filnamnet `.eml`.
- Kopian märks med `X-Pappa-Expanded-From: <moderpostens UID>`. En moderpost
  som redan har kopior i mappen expanderas inte igen - samma bilaga läggs
  alltså inte in varje gång listan hämtas.
- Eftersom kopiorna är riktiga mejl fungerar hela kedjan på dem: "Processa
  mejl" analyserar dem, de kan godkännas, arkiveras, flyttas och svaras på.
- Samtliga bilagor expanderas, inte bara den första. Ett mejl med 15 bifogade
  mejl ger 15 nya mejl i mappen.
- Kan inte servern läggas in i (APPEND stängs av) visas bilagorna i listan i
  stället, som rader utan egen UID. Då går de inte att analysera eller
  arkivera.

### Regler

Regeleditorn i UI:t (`/mail/rules`) läser och sparar den riktiga regelfilen:
`GET /api/v1/rules` returnerar innehållet i `-rules` (i klustret
`/app/rules/rules.md`, på en PVC), `PUT /api/v1/rules` sparar den. Innehållet
valideras först - tomt innehåll eller markdown utan regelrubriker avvisas med
400 - och den sparade filen används av AI:n direkt, utan omstart.

Begränsning: filen ligger i containerns filystem och överlever en
container-omstart, men inte att poden skapas om. Då går den tillbaka till
`src/go/rules.md` från imagen.

### Justera reglerna med AI (feedback-loop)

I stället för att bara godkänna eller avvisa ett mejl kan man prata med AI:t
om vad som inte fungerade. Knappen **💬 Justera med AI** (i granskningsvyn och
i listan) öppnar en konversation:

1. Användaren skriver vad som var fel - t.ex. "det här ska inte arkiveras".
2. `POST /api/v1/accounts/{konto}/feedback` skickar frågan till AI:t tillsammans
   med de nuvarande reglerna, analysen av mejlet och mejlets innehåll.
3. AI:t svarar och föreslår nya regler i ett markdown-block. Blocket valideras
   (`rules.ParseMarkdown`) innan det sparas - en regeluppsättning som inte kan
   tolkas tas inte över, de fungerande reglerna ligger kvar.
4. Mejlet analyseras om med de nya reglerna, så granskningsvyn visar den nya
   rekommendationen direkt. Godkännandet kör sedan den nya analysen.

Dialogen sparas per mejl (konto + mapp + UID), så flera frågor i rad bygger på
varandra. En ny körning av "Processa mejl" rensar konversationerna, eftersom
de då pratar om en analys som inte längre gäller.

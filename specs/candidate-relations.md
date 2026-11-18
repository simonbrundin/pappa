---
status: implemented
priority: medium
tags: [rekrytering, relationer, kandidater, gdpr]
created: 2026-11-10
completed: 2026-11-10
---

# Relationer mellan kandidater - "känner varandra"

## Problem

Masterdatabasen vet vilka personer som finns, vad de kan och var de satt.
Den vet ingenting om **hur de hänger ihop med varandra**.

Det är just den informationen som avgör om ett kallt mejl når fram:

- En kandidat som känner en annan kandidat kan vara referens - "känner du
  X?" ger en helt annan träffkraft än ett mejl till X.
- Två kandidater från samma bolag kan ha arbetat ihop i tre år, och det
  vet ingenting i dag.
- När man söker i listan och ser "3 kända", vet man vem som kan svara
  på frågan "känner du någon här?".

I dag ligger den kunskapen i huvuden på rekryterarna. Den skrivs inte
ner, och den är inte sökbär.

## Beslut

| Fråga | Beslut |
|---|---|
| Riktad eller symmetrisk relation? | **Symmetrisk.** "De känner varandra" är ett påstående om paret, inte om en enskild riktning. |
| Styrka? | **Heltal 1-10.** 1 = känner igen, 10 = nära vän/familj. |
| Vem fyller i? | **En människa**, via appen eller YAML-filen. Inget gissas automatiskt. |
| Ska det gå att skriva utan inloggning? | **Nej** - samma adminmodell som resten av databasen. |
| Var lagras det? | **En tabell, `person_relation`** - ett par per rad. |
| Vem får ändra en relation? | **Ägaren eller en chef.** Ägandet är kopplat till identiteten i redigerarlistan (i den här installationen: Michael Brundin), inte till inloggning - appen har ingen användarinloggning. |

## Lösning

### Datamodell

```sql
create table person_relation (
  id                uuid primary key default gen_random_uuid(),
  person_id         uuid not null references person(id) on delete cascade,
  related_person_id uuid not null references person(id) on delete cascade,
  strength          int  not null check (strength between 1 and 10),
  relation_type     text,          -- t.ex. Kollega, Styrelsekollega
  note              text,
  owner_name        text,          -- vem som lade in den (null = gemensam)
  updated_by        text,          -- vem som senast ändrade den
  ...
  constraint person_relation_pair_unique unique (person_id, related_person_id),
  constraint person_relation_not_self    check (person_id <> related_person_id),
  constraint person_relation_canonical   check (person_id < related_person_id)
);
```

Tre saker bär hela symmetrin:

1. **Ett par, en rad.** `unique (person_id, related_person_id)`.
2. **Canonicalisering.** Raden lagras alltid med lägsta uuid:en först, och
   ett CHECK-villkor gör att en bakvänt rad inte går att skriva. Utan det
   skulle "A känner B" och "B känner A" kunna ligga som två rader.
3. **Ingen självrelation.** `person_id <> related_person_id`.

Uuid:er jämförs som bytes i Postgres, vilket är samma sak som att jämföra
de kanoniska hexsträngarna lexikografiskt - klientens `normalizeRelationPair`
och databasens CHECK-villkor landar därför i samma rad.

### GDPR

Relationen är personuppgifter om tredje part: "A och B känner varandra"
säger något om båda. Därför:

- raderas relationerna när någon av parterna raderas (cascade delete),
- skrivning kräver adminsession,
- varje ändring loggas i `audit_log` (vem, när, vilket par, vilken styrka).

### API

| Anrop | Metod | Kräver admin | Beskrivning |
|---|---|---|---|
| `/api/relations` | GET | Nej | Alla relationer, med båda personernas namn |
| `/api/relations` | POST | Ja | Spara/uppdatera ett par (upsert) |
| `/api/relations` | DELETE | Ja | Ta bort ett par |
| `/api/relation-editors` | GET | Nej | Redigerarlistan |
| `/api/relation-editors` | POST | Ja | Lägg till/aktivera/stäng av en redigerare |

`GET /api/people` returnerar numera `relations` per person - samma lista
hos båda i paret.

### UI

- **Klicka på kortet** öppnar en detaljvy: allt om kandidaten (CV, källor,
  pipeline, kontakt) plus relationerna och de **gemensamma vägarna**.
- **Gemensamma vägar** är grafens intressanta del: andra kandidater som
  delar en kontakt med den valda kandidaten. En väg "A – Z – B" är en
  introduktion att gå via. Vägens styrka är den svagaste länken
  (`min(styrka hos A, styrka hos B)`), och kandidater man inte känner
  direkt markeras **"kan nås via"** - de sorteras först.
- Under varje kontakt står **"känns också av"** - vem mer som känner
  samma person. Det är den billigaste frågan i rekryteringen: "känner du
  Z?".
- **Översikten** (`/relationer`) svarar på "var ser jag alla mina
  relationer?": filtren **Mina** / **Gemensamma** / **Alla** per ägare,
  sökning på person/organisation/typ och en ägarlista. Klick på ett namn
  öppnar kandidatens detaljvy (`/personer?person=<id>`). Aktören är fast
  (Michael Brundin) - **Mina** visar relationer där han är en part.
- **Lägg till från översikten**: samma dialog kan öppnas utan en vald
  kandidat - då väljer man båda parterna själv. En relation som redan
  finns upptäcks och spar-knappen låses. Det gör det möjligt att
  registrera en relation utan att hitta rätt kandidatkort först.
- **Dialogen** (💞-knappen) visar och redigerar relationerna: lägg till
  person, sätta styrka (1-10), typ och anteckning, ändra styrka i efterhand,
  ta bort.
- Personer från **samma organisation** listas först i väljaren - det är
  oftast där relationen finns, men beslutet är alltid människans.

### Vem får ändra vad

Relationerna är gemensamma arbetsmaterial, men alla redigerar inte allt.
Appen har ingen användarinloggning, så identiteten är ett **namn ur
redigerarlistan** (`relation_editor`) - samma modell som rörare och grundare
i pipen.

I den här installationen finns **en** aktör: Michael Brundin. Aktören är
inte användarval - UI:t, klienten och servern använder alltid samma namn,
och servern hämtar rollen ur `relation_editor` (aldrig från klienten).

| Aktör | Får ändra |
|---|---|
| Ägaren (`owner_name`) | Sina egna relationer |
| Chef (`role = 'lead'`) | Alla relationer |
| Annan redigerare | Bara relationer utan ägare |
| CLI (ingen `actor`) | Alla - relationen sparas utan ägare |

Servern slår upp rollen ur listan, så klienten inte kan skicka sig till
`lead`, och ett okänt namn avvisas med 403. En relation med en ägare ger
403 med en förklaring ("Relationen ägs av Anna") i stället för att bara
göra något - den som försöker ska veta vem hen ska fråga.

**Ärlighet om modellen:** namnet är ett *påstående*, inte ett bevis -
det är samma tilltro som rörare i pipen. Modellen är ändå värdefull: den
flyttar frågan från "vem rörde den här?" till "den här relationen är
min", och den gör att chefen kan rätta till i strid på kvoten. Vill man
starkare kontroll krävs riktiga konton - det är en egen uppgift, inte
något den här lösningen påstår sig lösa.

Relationer som importerats ur YAML har ingen ägare och är därför
**gemensamma**. Varje relation visar "ägs av X" och "ändrad av Y" så att
det går att svara på "varför är styrkan 3?".

### Min nod i grafen

Alla kopplingar är nu vanliga `person_relation`-rader. Michael Brundin
är en vanlig `person` med ett fast person-id:
`00000000-0000-4000-8000-000000000001`
(`external_id = 'self-michael-brundin'`).

Det betyder att "Michael känner X" är exakt samma sorts relation som
"A känner B". En kontakt som inte redan finns får en egen `person`-rad,
och en kontakt som redan finns återanvänder samma personrad. Därmed finns
inga parallella kontakt- och kandidatnoder.

Relationer mellan kandidater visas i kandidatvyerna. `/relationer` visar
hela grafen, inklusive Michael och nätverkspersoner, och filtret **Mina**
visar alla relationer där Michaels person-nod är en part - inte där
`owner_name` pekar på någon. Eftersom Michael är den enda aktören äger
han ändå sina egna relationer, så ägandet och "mina" pekar ut samma
par. Relationer utan ägare som inte rör mig är **gemensamma**.

Migreringen `db/migrate_self_node.sql`:

1. skapar min nod om den saknas,
2. **viktar in** varje annan "Michael Brundin"-rad i min nod - relationer,
   källor, kompetenser, anställningar, bevakningslista, pipeline och
   kontaktlogg flyttas, och den gamla raden tas bort först när allt är
   flyttat. Dubbletter i relationerna slås ihop (den starkaste styrkan
   vinner) och paren canonicaliseras om - min uuid är den lägsta, så
   relationen hamnar på rätt sida,
3. gör om gamla `my_contact` och `my_contact_relation` till personer och
   vanliga relationer, och tar sedan bort de gamla tabellerna,
4. knytar redigerarlistan (`relation_editor.person_id`) till min nod,
5. äger mina relationer, så "mina" och "gemensamma" inte överlappar.

Migreringen är idempotent - den kan köras flera gånger utan att dubblera.

**Importen får inte skapa mig på nytt.** I YAML-filen heter Michael
`soulmate-michael-brundin` (han är en av bolagets konsulter). Importen
uppdaterar min nod i stället för att skapa en andra Michael - och låser
titeln ("Rekryterare"), eftersom titeln säger vilken roll jag har i appen,
inte vilken roll jag har på jobbet. Jag står inte heller på bevakningslistan
- jag söker inte mig själv.

### Var grafen räknas ut

Grafen räknas ut i klienten (`shared/utils/relations.ts`), inte i SQL.
Skälet: relationerna är små (hundratals rader), och klienten har redan
hela personlistan med sina relationer - inga extra anrop behövs när man
öppnar en kandidat. Funktionerna är rena och testade:
`buildRelationIndex`, `sharedContacts`, `findMutualConnections`, `knownBy`.

### Import från YAML

```yaml
relations:
  - { a: fostira-alexander-mollersen, b: xlent-anders-franzen,
      strength: 4, type: Styrelsekollega, note: "Ledamöter i samma styrelse" }
```

`a` och `b` är personernas yaml-id. Importen:

- lägger bara in **nya** par (`on conflict do nothing`) - en relation som
  justerats i appen skrivs inte över,
- **tar inte bort** par som försvunnit ur YAML:en - de gallras med
  personerna i stället,
- hoppar över par där en person inte finns (t.ex. en som slagits ihop).

## Vad som INTE görs

- **Ingen automatisk härledning** av relationer ur "samma bolag" eller
  "samma konferens". Det vore en hypotes, och hypoteser som presenteras
  som fakta är värre än inget - samma princip som i dubblettslagningen.
- **Ingen riktning.** "A känner B" och "B känner A" är samma påstående.
  Vill man säga att just A kan rekommendera B skrivs det i anteckningen.
- **Ingen i/uppgifterna i granskningssteget.** Styrcans "Granskning" i
  pipen handlar om teamets egen bedömning - en relation mellan kandidater
  är ett annat påstående och blandar inte ihop signalerna.

## Tester

- `db/test_relations.sql` - symmetri, canonicalisering, styrkevillkor,
  cascade delete (körs i en transaktion som rullas tillbaka).
- `src/nuxt/server/tests/relations.test.ts` - klientlogiken:
  canonicalisering, styrkevalidering, bandindelning.
- `src/nuxt/server/tests/relations-graph.test.ts` - grafen: gemensamma
  kontakter, vägar, sortering, flaskhalsen i vägens styrka.
- `src/nuxt/server/tests/relations-permissions.test.ts` - behörighet:
  ägaren, chefen, gemensamma relationer, namnmatchning.
- `src/nuxt/server/tests/my-contacts.test.ts` - vägarna från mig till en
  kandidat: direkt, via kontakt, via kandidat, och den svagaste länken.

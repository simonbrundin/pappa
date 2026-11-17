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

`GET /api/people` returnerar numera `relations` per person - samma lista
hos båda i paret.

### UI

- **Personkortet** visar en chip **💞 n kända** (bara om det finns
  relationer) och listan i den utfällda delen, med styrka som prickar.
- **Dialogen** (💞-knappen) visar och redigerar relationerna: lägg till
  person, sätt styrka (1-10), typ och anteckning, ändra styrka i efterhand,
  ta bort.
- Personer från **samma organisation** listas först i väljaren - det är
  oftast där relationen finns, men beslutet är alltid människans.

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

-- ---------------------------------------------------------------------------
-- Migration: jag som statisk personnod i relationsgrafen
--
-- Före: jag fanns inte i grafen. Kontakterna låg i my_contact/
-- my_contact_relation, och en importerad "soulmate-michael-brundin"-rad
-- levde med ett slumpgenererat id - så "mina relationer" hittade inget.
--
-- Efter: Michael Brundin är EN vanlig person-rad med ett fast id:
--
--     00000000-0000-4000-8000-000000000001
--
-- och alla kopplingar till mig är vanliga person_relation-rader. Paret
-- lagras symmetriskt med lägst uuid först, så relationen till mig hamnar
-- på rätt sida när den pekas om.
--
-- Kör EFTER db/schema.sql, mot den direkta anslutningen:
--   psql "$DATABASE_URL_UNPOOLED" -v ON_ERROR_STOP=1 -f db/migrate_self_node.sql
--
-- Idempotent: kan köras flera gånger utan att dubblera. En redan
-- invikt personrad tas inte bort förrän dess relationer och övriga
-- beroenden har flyttats över.
-- ---------------------------------------------------------------------------

begin;

-- ---------------------------------------------------------------------------
-- 0. Min nod. Skapas här om den saknas - db/schema.sql gör samma sak, men
--    migrationen ska kunna köras fristående.
-- ---------------------------------------------------------------------------
insert into person (id, external_id, full_name, normalized_name, given_name, family_name,
                     title, is_potential, contact_state, data_confidence, notes)
select '00000000-0000-4000-8000-000000000001'::uuid, 'self-michael-brundin',
       'Michael Brundin', fn_normalize('Michael Brundin'), 'Michael', 'Brundin',
       'Rekryterare', false, 'not_relevant', 'high',
       'Jag - min egen nod i grafen.'
 where not exists (
         select 1 from person
          where id = '00000000-0000-4000-8000-000000000001'::uuid
       );

-- En äldre rad kan redan bära mitt external_id men ha ett annat id. Då
-- måste external_id flyttas först - annars krockar inserten ovan med den
-- unika indexen. Raden viks sedan in i min nod (steg 2).
update person
   set external_id = 'legacy-self-michael-' || id
 where external_id = 'self-michael-brundin'
   and id <> '00000000-0000-4000-8000-000000000001'::uuid;

-- ---------------------------------------------------------------------------
-- 1. Hjälpfunktion: vikta in en personrad i en annan.
--
--    Allt som pekar på personen flyttas med: relationer, källor,
--    kompetenser, anställningar, bevakningslistor, pipeline, kort,
--    kontaktlogg. Personfält fylls bara där de saknas - min egen titel
--    ("Rekryterare") och mina noteringar står kvar.
-- ---------------------------------------------------------------------------
create or replace function pg_temp.fn_fold_person(p_from uuid, p_into uuid)
returns void
language plpgsql
as $$
declare
  v_from   record;
  v_into   record;
  r        record;
  v_ex     record;
  v_other  uuid;
  v_low    uuid;
  v_high   uuid;
begin
  select * into v_from from person where id = p_from;
  if v_from is null then
    return;
  end if;
  select * into v_into from person where id = p_into;
  if v_into is null or p_from = p_into then
    return;
  end if;

  -- Relationer först: de har ett unikt par och en canonical-ordning
  -- (lägst uuid först). Varje relation som rör p_from pekas om, och
  -- collisioner slås ihop (den starkaste styrkan vinner).
  for r in
    select * from person_relation
     where person_id = p_from or related_person_id = p_from
  loop
    v_other := case when r.person_id = p_from
                    then r.related_person_id else r.person_id end;
    if v_other = p_into then
      continue;   -- relation till mig själv - kan inte finnas
    end if;

    v_low  := least(p_into, v_other);
    v_high := greatest(p_into, v_other);

    select * into v_ex from person_relation
     where person_id = v_low and related_person_id = v_high;
    if v_ex.id is null then
      update person_relation
         set person_id = v_low, related_person_id = v_high
       where id = r.id;
    elsif v_ex.id = r.id then
      continue;   -- raden ligger redan rätt
    else
      update person_relation
         set strength      = greatest(person_relation.strength, v_ex.strength),
             relation_type = coalesce(person_relation.relation_type, v_ex.relation_type),
             note          = coalesce(person_relation.note, v_ex.note),
             owner_name    = coalesce(person_relation.owner_name, v_ex.owner_name),
             updated_by    = coalesce(person_relation.updated_by, v_ex.updated_by)
       where id = v_ex.id;
      delete from person_relation where id = r.id;
    end if;
  end loop;

  -- Dubbletter i nyckelbärande tabeller tas bort först, annars krockar
  -- uppdateringen (primary key / unique).
  delete from person_source s
   where s.person_id = p_from
     and exists (select 1 from person_source s2
                  where s2.person_id = p_into and s2.source_id = s.source_id);
  update person_source set person_id = p_into where person_id = p_from;

  delete from person_competence c
   where c.person_id = p_from
     and exists (select 1 from person_competence c2
                  where c2.person_id = p_into and c2.competence_id = c.competence_id);
  update person_competence set person_id = p_into where person_id = p_from;

  delete from watchlist_entry w
   where w.person_id = p_from
     and exists (select 1 from watchlist_entry w2
                  where w2.person_id = p_into and w2.watchlist_id = w.watchlist_id);
  update watchlist_entry set person_id = p_into where person_id = p_from;

  delete from candidate_pipeline cp
   where cp.person_id = p_from
     and exists (select 1 from candidate_pipeline cp2
                  where cp2.person_id = p_into and cp2.role_label = cp.role_label);
  update candidate_pipeline set person_id = p_into where person_id = p_from;

  delete from duplicate_dismissal d
   where d.person_a_id = p_from
     and exists (select 1 from duplicate_dismissal d2
                  where d2.person_a_id = p_into and d2.person_b_id = d.person_b_id);
  delete from duplicate_dismissal d
   where d.person_b_id = p_from
     and exists (select 1 from duplicate_dismissal d2
                  where d2.person_b_id = p_into and d2.person_a_id = d.person_a_id);
  delete from duplicate_dismissal
   where (person_a_id = p_from and person_b_id = p_into)
      or (person_a_id = p_into and person_b_id = p_from);
  update duplicate_dismissal set person_a_id = p_into
   where person_a_id = p_from and person_b_id <> p_into;
  update duplicate_dismissal set person_b_id = p_into
   where person_b_id = p_from and person_a_id <> p_into;

  -- Enkla kopplingar - ingen unik nyckel att krocka med.
  update person_employment set person_id = p_into where person_id = p_from;
  update contact_event       set person_id = p_into where person_id = p_from;
  update planner_card        set person_id = p_into where person_id = p_from;
  update person_merge        set keep_person_id = p_into where keep_person_id = p_from;

  -- Redigerarlistan och den gamla kontaktlistan kan saknas - kolumnen
  -- relation_editor.person_id tillkommer först i db/schema.sql.
  if exists (
    select 1 from information_schema.columns
     where table_name = 'relation_editor' and column_name = 'person_id'
  ) then
    update relation_editor set person_id = p_into where person_id = p_from;
  end if;
  if to_regclass('public.my_contact') is not null then
    update my_contact set person_id = p_into where person_id = p_from;
  end if;

  -- Personfält: luckor fylls, min egen titel står kvar. Anteckningar
  -- slås ihop - båda sidor har något att säga.
  update person p
     set given_name       = coalesce(p.given_name, v_from.given_name),
         family_name      = coalesce(p.family_name, v_from.family_name),
         seniority        = coalesce(p.seniority, v_from.seniority),
         organization_id  = coalesce(p.organization_id, v_from.organization_id),
         location         = coalesce(p.location, v_from.location),
         location_confidence = coalesce(p.location_confidence, v_from.location_confidence),
         data_confidence  = coalesce(p.data_confidence, v_from.data_confidence),
         linkedin_urn     = coalesce(p.linkedin_urn, v_from.linkedin_urn),
         linkedin_slug    = coalesce(p.linkedin_slug, v_from.linkedin_slug),
         email            = coalesce(p.email, v_from.email),
         phone            = coalesce(p.phone, v_from.phone),
         lawful_basis     = coalesce(p.lawful_basis, v_from.lawful_basis),
         legal_basis_note = coalesce(p.legal_basis_note, v_from.legal_basis_note),
         it_experience_years = coalesce(p.it_experience_years, v_from.it_experience_years),
         it_experience_basis = coalesce(p.it_experience_basis, v_from.it_experience_basis),
         available_from   = coalesce(p.available_from, v_from.available_from),
         spoken_languages = coalesce(p.spoken_languages, v_from.spoken_languages),
         retention_until  = coalesce(p.retention_until, v_from.retention_until),
         notes            = case
                               when v_from.notes is null or p.notes is null
                                 then coalesce(p.notes, v_from.notes)
                               when position(v_from.notes in p.notes) > 0
                                 then p.notes
                               else p.notes || E'\n\n' || v_from.notes
                             end,
         extra            = p.extra || v_from.extra,
         updated_at       = now()
   where p.id = p_into;

  -- Den gamla raden tas bort först när allt ovan är flyttat. Kaskaden
  -- tar med sig det som glömdes - men det ska inte finnas något kvar.
  delete from person where id = p_from;

  -- Registrera nedläggningen, så att framtida importer inte skapar
  -- tillbaka raden. keep_external_id pekar på min nod.
  if v_from.external_id is not null then
    insert into person_merge (dropped_external_id, dropped_name, keep_person_id,
                              keep_external_id, actor, note)
    values (v_from.external_id, v_from.full_name, p_into,
            'self-michael-brundin', 'migrate_self_node',
            'Michael Brundin är appens aktör och har en fast nod i grafen.')
    on conflict (dropped_external_id) do update
       set keep_person_id = excluded.keep_person_id,
           keep_external_id = excluded.keep_external_id,
           note = excluded.note;
  end if;
end;
$$;

-- ---------------------------------------------------------------------------
-- 2. Vika in alla andra "Michael Brundin"-rader i min nod.
--
--    Det kan vara den importerade raden (external_id
--    'soulmate-michael-brundin') eller en äldre, slumpgenererad rad.
--    Raden tas inte bort förrän dess relationer och beroenden flyttats.
-- ---------------------------------------------------------------------------
do $$
declare
  v_other record;
begin
  for v_other in
    select id from person
     where id <> '00000000-0000-4000-8000-000000000001'::uuid
       and (normalized_name = fn_normalize('Michael Brundin')
            or external_id in ('soulmate-michael-brundin', 'self-michael-brundin')
            or external_id like 'legacy-self-michael-%')
     order by id
  loop
    perform pg_temp.fn_fold_person(
      v_other.id, '00000000-0000-4000-8000-000000000001'::uuid);
  end loop;
end $$;

-- ---------------------------------------------------------------------------
-- 3. Kontakter som saknas i personregistret blir vanliga person-rader.
--    Kontakter som redan finns återanvänder samma nod.
-- ---------------------------------------------------------------------------
do $$
begin
  if to_regclass('public.my_contact') is null then
    return;
  end if;

  insert into person (full_name, normalized_name, title, is_potential,
                       contact_state, data_confidence, notes)
  select c.name, fn_normalize(c.name), c.title, false,
         'not_relevant', 'medium', 'Kontakt i mitt nätverk.'
    from my_contact c
   where c.person_id is null
     and not exists (
       select 1 from person p
        where p.normalized_name = fn_normalize(c.name)
     );

  update my_contact c
     set person_id = p.id
    from person p
   where c.person_id is null
     and p.normalized_name = fn_normalize(c.name)
     and p.id = (
       select p2.id from person p2
        where p2.normalized_name = fn_normalize(c.name)
        order by p2.id
        limit 1
     );
end $$;

-- ---------------------------------------------------------------------------
-- 4. "Jag känner X" blir en vanlig symmetrisk person_relation.
-- ---------------------------------------------------------------------------
do $$
begin
  if to_regclass('public.my_contact') is null then
    return;
  end if;

  insert into person_relation (person_id, related_person_id, strength,
                               relation_type, note, owner_name, updated_by)
  select case when s.id < c.person_id then s.id else c.person_id end,
         case when s.id < c.person_id then c.person_id else s.id end,
         c.strength, c.relation_type, c.note, c.owner_name, c.updated_by
    from my_contact c
    cross join (select '00000000-0000-4000-8000-000000000001'::uuid as id) s
   where c.person_id is not null
     and c.person_id <> s.id
  on conflict (person_id, related_person_id) do update
     set strength      = greatest(person_relation.strength, excluded.strength),
         relation_type = coalesce(excluded.relation_type, person_relation.relation_type),
         note          = coalesce(excluded.note, person_relation.note),
         owner_name    = coalesce(person_relation.owner_name, excluded.owner_name);
end $$;

-- ---------------------------------------------------------------------------
-- 5. Kontaktens introduktion till en kandidat blir också en vanlig relation.
-- ---------------------------------------------------------------------------
do $$
begin
  if to_regclass('public.my_contact_relation') is null then
    return;
  end if;

  insert into person_relation (person_id, related_person_id, strength,
                               note, owner_name, updated_by)
  select case when c.person_id < l.person_id then c.person_id else l.person_id end,
         case when c.person_id < l.person_id then l.person_id else c.person_id end,
         l.strength, l.note, c.owner_name, c.updated_by
    from my_contact_relation l
    join my_contact c on c.id = l.contact_id
   where c.person_id is not null
     and c.person_id <> l.person_id
  on conflict (person_id, related_person_id) do update
     set strength   = greatest(person_relation.strength, excluded.strength),
         note       = coalesce(excluded.note, person_relation.note),
         owner_name = coalesce(person_relation.owner_name, excluded.owner_name);
end $$;

-- ---------------------------------------------------------------------------
-- 6. De gamla specialtabellerna behövs inte längre.
-- ---------------------------------------------------------------------------
drop table if exists my_contact_relation;
drop table if exists my_contact;

-- ---------------------------------------------------------------------------
-- 7. Redigeraren pekar på det fasta person-id:t, så att "mina relationer"
--    hittar mig i grafen.
-- ---------------------------------------------------------------------------
do $$
begin
  if exists (
    select 1 from information_schema.columns
     where table_name = 'relation_editor' and column_name = 'person_id'
  ) then
    update relation_editor
       set person_id = '00000000-0000-4000-8000-000000000001'::uuid
     where lower(name) = lower('Michael Brundin');
  else
    raise notice 'relation_editor.person_id saknas - kör db/schema.sql först';
  end if;
end $$;

-- ---------------------------------------------------------------------------
-- 8. Mina relationer ägs av mig. Ägandet är det som skiljer "mina" från
--    "gemensamma" i gränssnittet - och den enda aktören i appen är jag.
-- ---------------------------------------------------------------------------
update person_relation
   set owner_name = 'Michael Brundin'
 where owner_name is null
   and (person_id = '00000000-0000-4000-8000-000000000001'::uuid
        or related_person_id = '00000000-0000-4000-8000-000000000001'::uuid);

commit;

-- ---------------------------------------------------------------------------
-- Verifiering - ska köras efterånt:
--
--   select id, external_id, full_name, title from person
--    where id = '00000000-0000-4000-8000-000000000001'::uuid;
--
--   select count(*) from person where normalized_name = fn_normalize('Michael Brundin');
--   -> ska vara 1
--
--   select r.* from person_relation r
--     join person p on p.id = r.related_person_id
--    where p.full_name = 'Mattias Lindahl';
--   -> relationen ska finnas kvar, med mig som person_id
-- ---------------------------------------------------------------------------
select 'self_node' as check, count(*) as value
  from person where id = '00000000-0000-4000-8000-000000000001'::uuid
union all
select 'michael_rows', count(*)
  from person where normalized_name = fn_normalize('Michael Brundin')
union all
select 'my_relations', count(*)
  from person_relation
 where person_id = '00000000-0000-4000-8000-000000000001'::uuid
    or related_person_id = '00000000-0000-4000-8000-000000000001'::uuid
union all
select 'editor_linked', count(*)
  from relation_editor
 where lower(name) = lower('Michael Brundin')
   and person_id = '00000000-0000-4000-8000-000000000001'::uuid;

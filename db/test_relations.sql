-- ============================================================================
-- Test: relationer mellan kandidater (person_relation)
--
-- Körs i en transaktion som rullas tillbaka:
--
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f db/test_relations.sql
--
-- Testet fäller med undantag (och avbryter med ON_ERROR_STOP) om något
-- beteende avviker från det som dokumenteras nedan.
-- ============================================================================

\set ON_ERROR_STOP on

begin;

-- ---------------------------------------------------------------------------
-- Testdata: två personer
-- ---------------------------------------------------------------------------
do $$
declare
  v_org uuid;
  v_a uuid;
  v_b uuid;
  v_c uuid;
  v_count int;
  v_strength int;
  v_low uuid;
  v_high uuid;
begin
  insert into organization (name, normalized_name)
  values ('Testrelation AB', 'testrelation ab') returning id into v_org;

  insert into person (external_id, full_name, normalized_name, organization_id)
  values ('test-rel-a', 'Relation Alfa', 'relation alfa', v_org)
  returning id into v_a;
  insert into person (external_id, full_name, normalized_name, organization_id)
  values ('test-rel-b', 'Relation Beta', 'relation beta', v_org)
  returning id into v_b;
  insert into person (external_id, full_name, normalized_name, organization_id)
  values ('test-rel-c', 'Relation Gamma', 'relation gamma', v_org)
  returning id into v_c;

  -- -------------------------------------------------------------------------
  -- 1. En relation kan sparas, och bara EN rad finns för paret
  -- -------------------------------------------------------------------------
  insert into person_relation (person_id, related_person_id, strength, relation_type)
  values (least(v_a, v_b), greatest(v_a, v_b), 6, 'Kollega');

  select count(*) into v_count from person_relation
   where person_id = least(v_a, v_b) and related_person_id = greatest(v_a, v_b);
  if v_count <> 1 then
    raise exception 'FEL: relationen sparades inte exakt en gång, fick % rader', v_count;
  end if;

  -- -------------------------------------------------------------------------
  -- 2. Paret kan inte sparas två gånger - upsert ändrar i stället styrkan
  -- -------------------------------------------------------------------------
  insert into person_relation (person_id, related_person_id, strength)
  values (least(v_a, v_b), greatest(v_a, v_b), 9)
  on conflict (person_id, related_person_id) do update set strength = excluded.strength;

  select count(*) into v_count from person_relation
   where person_id = least(v_a, v_b) and related_person_id = greatest(v_a, v_b);
  if v_count <> 1 then
    raise exception 'FEL: samma par fick flera rader, fick %', v_count;
  end if;

  select strength into v_strength from person_relation
   where person_id = least(v_a, v_b) and related_person_id = greatest(v_a, v_b);
  if v_strength <> 9 then
    raise exception 'FEL: styrkan uppdaterades inte, fick %', v_strength;
  end if;

  -- -------------------------------------------------------------------------
  -- 3. En person kan inte känna sig själv
  -- -------------------------------------------------------------------------
  begin
    insert into person_relation (person_id, related_person_id, strength)
    values (v_a, v_a, 5);
    raise exception 'FEL: självrelation tilläts';
  exception when check_violation then
    null;
  end;

  -- -------------------------------------------------------------------------
  -- 4. Styrkan måste ligga mellan 1 och 10
  -- -------------------------------------------------------------------------
  begin
    insert into person_relation (person_id, related_person_id, strength)
    values (least(v_a, v_c), greatest(v_a, v_c), 11);
    raise exception 'FEL: styrka 11 tilläts';
  exception when check_violation then
    null;
  end;

  begin
    insert into person_relation (person_id, related_person_id, strength)
    values (least(v_a, v_c), greatest(v_a, v_c), 0);
    raise exception 'FEL: styrka 0 tilläts';
  exception when check_violation then
    null;
  end;

  -- -------------------------------------------------------------------------
  -- 5. Relationen är symmetrisk - raden lagras med lägsta uuid först
  -- -------------------------------------------------------------------------
  select person_id, related_person_id into v_low, v_high
    from person_relation
   where person_id = least(v_a, v_b) and related_person_id = greatest(v_a, v_b);
  if v_low >= v_high then
    raise exception 'FEL: relationen är inte canonicaliserad (% >= %)', v_low, v_high;
  end if;

  -- -------------------------------------------------------------------------
  -- 6. En bakvänt rad är inte tillåten - samma par kan inte finnas två gånger
  -- -------------------------------------------------------------------------
  begin
    insert into person_relation (person_id, related_person_id, strength)
    values (greatest(v_a, v_b), least(v_a, v_b), 5);
    raise exception 'FEL: bakvänt relation tilläts';
  exception when check_violation then
    null;
  end;

  -- -------------------------------------------------------------------------
  -- 7. Relationen försvinner när personen raderas (GDPR - tredje part)
  -- -------------------------------------------------------------------------
  delete from person where id = v_c;
  select count(*) into v_count from person_relation where related_person_id = v_c;
  if v_count <> 0 then
    raise exception 'FEL: relationer finns kvar efter att personen raderades (% rader kvar)', v_count;
  end if;

  raise notice 'OK: relationer fungerar som dokumenterat';
end $$;

rollback;

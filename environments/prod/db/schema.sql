-- Genererad ur db/schema.sql för Atlas Community (declarative).
-- Atlas hanterar inte funktioner, vyer, triggers eller extensioner; de ligger i
-- runtime.sql och appliceras av pappa-db-runtime-jobben. pg_trgm-indexen är
-- utelämnade (se runtime.sql).


create type org_kind as enum ('consultancy','public_sector','industry','academia','vendor','other');

create type confidence as enum ('high','medium','low');

create type source_kind as enum ('company_site','conference','community','public_record', 'press','profile','register','manual','other');

create type contact_state as enum ('lead','verified','contacted','in_process','hired', 'rejected','not_relevant','do_not_contact');

create type contact_channel as enum ('email','phone','linkedin','teams','other');

create type contact_outcome as enum ('sent','delivered','replied','no_reply','bounced', 'opted_out','interested','not_interested','wrong_person');

create type dsr_kind as enum ('access','erasure','rectification','objection','restriction');

create type dsr_state as enum ('open','in_progress','completed','refused');

create table if not exists organization (
  id              uuid primary key default gen_random_uuid(),
  name            text        not null,
  normalized_name text        not null,
  aliases         text[]      not null default '{}',
  kind            org_kind,
  website         text,
  linkedin_org    text,                          city            text,
  employees       int,                           employee_source text,
  notes           text,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  constraint organization_name_unique unique (normalized_name)
);

create table if not exists person (
  id                  uuid primary key default gen_random_uuid(),
  external_id         text,                      full_name           text        not null,
  normalized_name     text        not null,
  given_name          text,
  family_name         text,
  title               text,
  seniority           text check (seniority in
                        ('cxo','chef','lead','senior','mid','junior','unknown')),
  organization_id     uuid references organization(id) on delete set null,
  location            text,
  location_confidence confidence not null default 'low',
  data_confidence     confidence not null default 'low',
  linkedin_urn        text,
  linkedin_slug       text,
  email               text,
  phone               text,
  contact_published   boolean not null default false,    lawful_basis        text        not null default 'legitimate_interests',
  legal_basis_note    text,
              it_experience_years  int,
  it_experience_basis  text,
    available_from  date,
    spoken_languages text[] not null default '{}'::text[],
  contact_state       contact_state not null default 'lead',
  do_not_contact      boolean     not null default false,
  retention_until     date,                        is_potential        boolean not null default true,
  not_relevant_reason text,                      potential_review_at date,                      notes               text,
  extra               jsonb       not null default '{}'::jsonb,
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now()
);

alter table person add constraint person_it_experience_basis_check check (it_experience_basis is null or it_experience_basis in ('explicit','documented','notes','seniority'));

create index if not exists person_org            on person (organization_id);

create index if not exists person_state          on person (contact_state);

create index if not exists person_retention      on person (retention_until);

create index if not exists person_linkedin_urn   on person (linkedin_urn);

create index if not exists person_it_experience   on person (it_experience_years);

create unique index if not exists person_external_id_uniq
  on person (external_id) where external_id is not null;

create table if not exists person_employment (
  id              uuid primary key default gen_random_uuid(),
  person_id       uuid not null references person(id) on delete cascade,
  organization_id uuid references organization(id) on delete set null,
  title           text,
  is_current      boolean not null default true,
  valid_from      date,
  valid_to        date,
  source_id       uuid,
  note            text,
  ref             text,
  employment_type text,
  seniority       text,
  confidence      confidence not null default 'low',
  stack           text[] not null default '{}'::text[],
  created_at      timestamptz not null default now()
);

create index if not exists employment_person  on person_employment (person_id);

create index if not exists employment_current on person_employment (organization_id) where is_current;

alter table person_employment add constraint person_employment_type_check check (employment_type is null or employment_type in ('employment','freelance','consultant','project','education'));

alter table person_employment add constraint person_employment_seniority_check check (seniority is null or seniority in ('cxo','chef','lead','senior','mid','junior','unknown'));

create unique index if not exists employment_person_ref_uniq
  on person_employment (person_id, ref) where ref is not null;

create table if not exists competence (
  id          serial primary key,
  tag         text unique not null,
  category    text,            description text
);

create table if not exists person_competence (
  person_id      uuid not null references person(id) on delete cascade,
  competence_id  int not null references competence(id) on delete cascade,
  level          text,          source_id      uuid,
  primary key (person_id, competence_id)
);

create table if not exists employment_competence (
  employment_id uuid not null references person_employment(id) on delete cascade,
  competence_id int  not null references competence(id) on delete cascade,
  primary key (employment_id, competence_id)
);

create index if not exists employment_competence_comp on employment_competence (competence_id);

create table if not exists source (
  id          uuid primary key default gen_random_uuid(),
  url         text        not null,
  title       text,
  kind        source_kind not null default 'other',
  publisher   text,
  accessed_at date        not null default current_date,
  note        text,
  created_at  timestamptz not null default now()
);

create unique index if not exists source_url_unique on source (url);

alter table person_employment add constraint person_employment_source_fk foreign key (source_id) references source(id) on delete set null;

create table if not exists person_source (
  person_id   uuid not null references person(id) on delete cascade,
  source_id   uuid not null references source(id) on delete cascade,
  retrieved_at timestamptz not null default now(),
  quote       text,
  primary key (person_id, source_id)
);

create table if not exists person_merge (
  id                  uuid primary key default gen_random_uuid(),
  dropped_external_id text unique not null,    dropped_name        text,
  dropped_detail      jsonb not null default '{}'::jsonb,
  keep_person_id      uuid references person(id) on delete cascade,
  keep_external_id    text,
  actor               text,
  merged_at           timestamptz not null default now(),
  note                text
);

create table if not exists watchlist (
  id          uuid primary key default gen_random_uuid(),
  name        text not null unique,
  description text,
  owner_email text,
  created_at  timestamptz not null default now()
);

create table if not exists watchlist_entry (
  id             uuid primary key default gen_random_uuid(),
  watchlist_id   uuid not null references watchlist(id) on delete cascade,
  person_id      uuid not null references person(id) on delete cascade,
  owner_email    text,
  state          contact_state not null default 'lead',
  added_at       timestamptz not null default now(),
  last_contacted timestamptz,
  next_action    text,
  note           text,
  unique (watchlist_id, person_id)
);

create table if not exists contact_event (
  id            uuid primary key default gen_random_uuid(),
  person_id     uuid not null references person(id) on delete cascade,
  watchlist_entry_id uuid references watchlist_entry(id) on delete set null,
  channel       contact_channel not null,
  outcome       contact_outcome,
  occurred_at   timestamptz not null default now(),
  art14_sent    boolean not null default false,
  art14_sent_at timestamptz,
  operator      text,
  note          text
);

create index if not exists contact_event_person on contact_event (person_id, occurred_at desc);

create table if not exists dsr_request (
  id          uuid primary key default gen_random_uuid(),
  kind        dsr_kind not null,
  subject_ref text,             state       dsr_state not null default 'open',
  received_at timestamptz not null default now(),
  due_at      date not null default (current_date + 30),
  handled_at  timestamptz,
  handled_by  text,
  note        text
);

create table if not exists import_run (
  id           uuid primary key default gen_random_uuid(),
  started_at   timestamptz not null default now(),
  finished_at  timestamptz,
  source_file  text,
  source_sha   text,
  persons_in   int,
  persons_new  int,
  persons_upd  int,
  note         text
);

create table if not exists audit_log (
  id         bigserial primary key,
  at         timestamptz not null default now(),
  actor      text,
  action     text not null,
  table_name text,
  row_id     text,
  detail     jsonb
);

create table if not exists duplicate_dismissal (
  id           uuid primary key default gen_random_uuid(),
  person_a_id  uuid not null references person(id) on delete cascade,
  person_b_id  uuid not null references person(id) on delete cascade,
  actor        text,
  note         text,
  dismissed_at timestamptz not null default now(),
  unique (person_a_id, person_b_id)
);

create table if not exists job_profile (
  id                 uuid primary key default gen_random_uuid(),
  slug               text unique,                      title              text        not null,
  client_name        text,
  notes              text,
  must_have          text[]      not null default '{}',     min_must_have      integer,                                nice_to_have       text[]      not null default '{}',
  min_seniority      text check (min_seniority in
                       ('cxo','chef','lead','senior','mid','junior')),
  min_experience_years integer,
  required_location  text,
  accepted_locations text[]      not null default '{}',     required_languages text[]      not null default '{}',
  available_by       date,                                 weights            jsonb       not null default '{}'::jsonb,
  created_at         timestamptz not null default now(),
  updated_at         timestamptz not null default now()
);

create type pipeline_stage as enum ('sourced','teams_check','review','contacted','lunch','paper','hired','dropped');

create type pipeline_voter_role as enum ('employee','founder');

create type pipeline_source as enum ('linkedin','arbetsforrmedlingen','boolag','myndighet', 'it_bolag_sundsvall','soulmate_kontakt','annat');

create table if not exists pipeline_voter (
  id         uuid primary key default gen_random_uuid(),
  name       text not null unique,
  role       pipeline_voter_role not null default 'employee',
  active     boolean not null default true,
  created_at timestamptz not null default now()
);

create table if not exists candidate_pipeline (
  id               uuid primary key default gen_random_uuid(),
  person_id        uuid not null references person(id) on delete cascade,
  role_label       text not null default 'Okand roll',
  stage            pipeline_stage not null default 'sourced',
  source           pipeline_source not null default 'annat',
  source_note      text,
  owner_id         uuid references pipeline_voter(id) on delete set null,
  note             text,
  drop_reason      text,
  teams_ref        text,                   entered_stage_at timestamptz not null default now(),
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  constraint candidate_pipeline_unique unique (person_id, role_label)
);

create index if not exists pipeline_stage_idx  on candidate_pipeline (stage);

create index if not exists pipeline_person_idx on candidate_pipeline (person_id);

create table if not exists pipeline_event (
  id         bigserial primary key,
  pipeline_id uuid not null references candidate_pipeline(id) on delete cascade,
  from_stage pipeline_stage,
  to_stage   pipeline_stage not null,
  actor      text,
  note       text,
  at         timestamptz not null default now()
);

create index if not exists pipeline_event_pipeline on pipeline_event (pipeline_id, at desc);

create table if not exists pipeline_vote (
  id          uuid primary key default gen_random_uuid(),
  pipeline_id uuid not null references candidate_pipeline(id) on delete cascade,
  voter_id    uuid not null references pipeline_voter(id) on delete cascade,
  voter_role  pipeline_voter_role not null,
  approved    boolean not null,
  note        text,
  at          timestamptz not null default now(),
  constraint pipeline_vote_unique unique (pipeline_id, voter_role)
);

create table if not exists planner_card (
  id            uuid primary key default gen_random_uuid(),
  external_id   text not null unique,
  title         text not null,
  bucket        text,
  description   text,
  organization  text,                         linkedin_slug text,
  raw           jsonb not null default '{}'::jsonb,
  person_id     uuid references person(id) on delete set null,
  match_score   real,
  match_kind    text,
  imported_at   timestamptz not null default now()
);

create index if not exists planner_card_person on planner_card (person_id);

create table if not exists kameo_interest_payment (
  id             uuid primary key default gen_random_uuid(),
  loan_number    integer not null,
  amount         numeric(12, 2) not null,
  currency       text not null default 'SEK',
  classification text not null,               account        text not null,               file_name      text not null,
  mail_account   text not null,
  mail_folder    text not null,
  mail_uid       integer not null,
  subject        text not null,
  email_date     timestamptz,
  kameo_withdrawal_id integer,
  kameo_account_id    integer,
  pdf            bytea,                       created_at     timestamptz not null default now(),
  unique (mail_account, mail_folder, mail_uid)
);

create index if not exists kameo_interest_payment_loan
  on kameo_interest_payment (loan_number);

create index if not exists kameo_interest_payment_created
  on kameo_interest_payment (created_at desc);

create table if not exists person_relation (
  id                uuid primary key default gen_random_uuid(),
  person_id         uuid not null references person(id) on delete cascade,
  related_person_id uuid not null references person(id) on delete cascade,
  strength          int  not null check (strength between 1 and 10),
  relation_type     text,                       note              text,                       created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now(),
  owner_name        text,
  updated_by        text,
  constraint person_relation_pair_unique unique (person_id, related_person_id),
  constraint person_relation_not_self    check (person_id <> related_person_id),
  constraint person_relation_canonical   check (person_id < related_person_id)
);

create index if not exists person_relation_person_idx  on person_relation (person_id);

create index if not exists person_relation_related_idx on person_relation (related_person_id);

create type relation_editor_role as enum ('editor','lead');

create table if not exists relation_editor (
  id         uuid primary key default gen_random_uuid(),
  name       text not null unique,
  role       relation_editor_role not null default 'editor',
  active     boolean not null default true,
  person_id  uuid references person(id) on delete set null,
  created_at timestamptz not null default now()
);

create index if not exists relation_editor_person_idx on relation_editor (person_id);

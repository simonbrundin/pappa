export interface Person {
  id: string
  external_id: string
  full_name: string
  title: string | null
  seniority: string | null
  organization: string | null
  organization_kind: string | null
  location: string | null
  location_confidence: string | null
  data_confidence: string | null
  email: string | null
  phone: string | null
  contact_published: boolean
  contact_state: string | null
  do_not_contact: boolean
  retention_until: string | null
  /** Minsta antal år personen varit i IT. null = okänt. */
  it_experience_years: number | null
  /** Grund för it_experience_years: explicit | documented | notes | seniority | null. */
  it_experience_basis: 'explicit' | 'documented' | 'notes' | 'seniority' | null
  /** När personen kan börja på nytt uppdrag. null = okänt. */
  available_from: string | null
  /** Talade språk. Tom = okänt. */
  spoken_languages: string[]
  /** Dokumenterad erfarenhet i månader, beräknad ur anställningshistoriken. */
  documented_months: number
  /** Antal anställningsrader (CV-poster). */
  employment_count: number
  competences: string[]
  source_count: number
  source_urls: string[]
  linkedin_slug: string | null
  /** Sant om kandidaten är i den aktiva rekryteringspoolen just nu. */
  is_potential: boolean
  /** Sant om granskningsdatumet har passerat - kandidaten är tillbaka i poolen. */
  review_passed: boolean
  /** Skäl till varför kandidaten inte är aktuell. */
  not_relevant_reason: string | null
  /** Datum för nästa genomgång. */
  potential_review_at: string | null
  /** Pipeline-steg personen är aktuell för (tom = inte i pipen). */
  pipeline_stages: string[]
  /** Roller personen är aktuell för i pipen. */
  pipeline_roles: string[]
  /** Anställningshistorik: var, vad, hur länge. */
  cv: CvEntry[]
  /** Personer som kandidaten känner. Symmetriska par - 1-10 i styrka. */
  relations: PersonRelation[]
}

/**
 * En relation mellan två kandidater - de känner varandra.
 *
 * Relationen är symmetrisk: samma rad gäller åt båda hållen, så en person
 * har samma lista oavsett om man tittar på "den ena" eller "den andra".
 */
export interface PersonRelation {
  /** Relationens id - används vid ändring och borttagning. */
  id?: string
  /** Den ena personen i paret. */
  person_id: string
  /** Den andra personen i paret. */
  related_person_id: string
  /** Namnet på den andra personen. */
  related_full_name: string
  /** Organisationen den andra personen sitter i. */
  related_organization: string | null
  /** Titel på den andra personen. */
  related_title: string | null
  /** Hur väl de känner varandra, 1-10. */
  strength: number
  /** Typ av relation, t.ex. kollega. */
  relation_type: string | null
  /** Fri text: varför de känner varandra. */
  note: string | null
  /** Vem som lade in relationen. null = gemensam (skapad via CLI). */
  owner_name: string | null
  /** Vem som senast ändrade styrkan eller anteckningen. */
  updated_by: string | null
  /** När relationen senast ändrades. */
  updated_at: string | null
}

/** En person som får redigera relationer. */
export interface RelationEditor {
  id: string
  name: string
  /** 'editor' = bara sina egna relationer, 'lead' = alla. */
  role: 'editor' | 'lead'
  active: boolean
  /** Person-noden som redigeraren representerar, om den finns. */
  person_id?: string | null
}

/** Svaret från /api/relation-editors. */
export interface RelationEditorsResponse {
  editors: RelationEditor[]
}

/** En länk från en kontakt till en kandidat - "kontakten känner kandidaten". */
export interface MyContactLink {
  id: string
  person_id: string
  person_full_name: string
  person_organization: string | null
  strength: number
  note: string | null
}

/** En person jag känner - min egen nod i grafen. */
export interface MyContact {
  id: string
  /** Om kontakten finns i kandidatregistret - då är det samma person. */
  person_id: string | null
  name: string
  organization: string | null
  title: string | null
  /** Hur väl jag känner kontakten (1-10). */
  strength: number
  relation_type: string | null
  note: string | null
  owner_name: string | null
  updated_by: string | null
  updated_at: string | null
  /** Kandidater som kontakten känner. */
  links: MyContactLink[]
}


/** En rad i CV:t - en anställning. */
export interface CvEntry {
  person_id: string
  ref: string | null
  title: string | null
  organization: string | null
  organization_kind: string | null
  valid_from: string | null
  valid_to: string | null
  is_current: boolean
  employment_type: string | null
  confidence: 'high' | 'medium' | 'low' | null
  stack: string[]
  note: string | null
  /** Längd i månader. null = perioden är inte daterad. */
  months: number | null
  source_url: string | null
  competences: string[] | null
}

export interface PeopleFacets {
  organizations: string[]
  competences: string[]
  locations: string[]
  seniorities: string[]
  spokenLanguages: string[]
  /** Kompetenser grupperade efter kategori. */
  competenceGroups: Record<string, string[]>
}

export interface PeopleResponse {
  people: Person[]
  facets: PeopleFacets
  count: number
}

/** Så här uppdateras en kandidatens potential. */
export interface PotentialUpdate {
  person_id: string
  /** true = tillbaka i rekryteringspoolen, false = parkrad. */
  is_potential: boolean
  /** Skäl till varför kandidaten inte är aktuell nu. */
  not_relevant_reason?: string | null
  /** Datum då kandidaten ska ses över igen (yyyy-mm-dd). */
  potential_review_at?: string | null
}

/** Svaret efter en potentialuppdatering. */
export interface PotentialResult {
  id: string
  is_potential: boolean
  not_relevant_reason: string | null
  potential_review_at: string | null
}

/**
 * Så här uppdateras flera kandidater samtidigt.
 *
 * Samma skäl och samma genomgångsdatum till alla - det är poängen med
 * flerval: man markerar en grupp och parkar hela gruppen på en gång.
 */
export interface PotentialBulkUpdate {
  /** Personerna som ska uppdateras. */
  person_ids: string[]
  /** true = tillbaka i rekryteringspoolen, false = parkade. */
  is_potential: boolean
  /** Skäl till varför kandidaten inte är aktuell nu. */
  not_relevant_reason?: string | null
  /** Datum då kandidaten ska ses över igen (yyyy-mm-dd). */
  potential_review_at?: string | null
}

/** Svaret efter en flervalsuppdatering. */
export interface PotentialBulkResult {
  /** Antal personer som faktiskt uppdaterades. */
  updated: number
  /** Id:n på de personer som uppdaterades. */
  ids: string[]
}

/** En sida i ett dubblettpar. */
export interface DuplicateSide {
  id: string
  name: string
  organization: string | null
  title: string | null
  email: string | null
  phone: string | null
  employments: number
  sources: number
}

/**
 * Ett par som bör granskas. Är ett FÖRSLAG - aldrig ett svar.
 * Signaler: 'samma e-post', 'samma telefon', 'samma namn',
 * 'samma namn, utökad form', 'samma namn, 1-3 tecken fel',
 * 'gemensamt förnamn', 'gemensamt efternamn', 'liknande förnamn',
 * 'liknande efternamn'.
 */
export interface DuplicateCandidate {
  id_a: string
  id_b: string
  name_a: string
  name_b: string
  org_a: string | null
  org_b: string | null
  title_a: string | null
  title_b: string | null
  email_a: string | null
  email_b: string | null
  phone_a: string | null
  phone_b: string | null
  similarity: number
  same_org: boolean
  same_email: boolean
  same_phone: boolean
  shared_competences: number
  signal: string
  score: number
  /** Hur förnamnen matchar: exact | prefix | near | none. */
  given_kind: string
  /** Hur efternamnen matchar: exact | prefix | near | none. */
  family_kind: string
  /** true = bara en namndel stämmer - nästan alltid olika personer. */
  weak: boolean
  a: DuplicateSide
  b: DuplicateSide
}

export interface DuplicatesResponse {
  /** Starka kandidater - kan slås ihop. */
  candidates: DuplicateCandidate[]
  /** Svagare par - bara ett gemensamt förnamn/efternamn. */
  weak: DuplicateCandidate[]
  count: number
  weakCount: number
}

/** Kravprofil för ett uppdrag. Vikterna styr hur delpoängen vägs samman. */
export interface JobProfile {
  id: string
  slug: string | null
  title: string
  client_name: string | null
  notes: string | null
  must_have: string[]
  /** Hur många must-have som minst krävs. Null = alla. */
  min_must_have: number | null
  nice_to_have: string[]
  min_seniority: string | null
  min_experience_years: number | null
  required_location: string | null
  accepted_locations: string[]
  required_languages: string[]
  available_by: string | null
  weights: Record<string, number>
}

export interface ProfilesResponse {
  profiles: JobProfile[]
}

/**
 * En rangordnad kandidat. Poängen är alltid delpoäng + förklaring -
 * beslutet ska kunna motiveras och ifrågasättas.
 */
export interface MatchCandidate {
  person_id: string
  full_name: string
  title: string | null
  organization: string | null
  /** Viktad poäng 0-100. */
  score: number | null
  /** False om kandidaten inte täcker must-have-kravet. */
  eligible: boolean
  must_score: number | null
  nice_score: number | null
  experience_score: number | null
  seniority_score: number | null
  location_score: number | null
  language_score: number | null
  availability_score: number | null
  confidence_score: number | null
  documented_months: number
  experience_years: number | null
  /** documented | explicit | notes | seniority | unknown */
  experience_basis: string
  seniority: string | null
  location: string | null
  must_covered: number
  must_total: number
  must_missing: string[]
  nice_covered: number
  nice_total: number
  explanation: string[]
}

export interface MatchesResponse {
  profile: JobProfile
  candidates: MatchCandidate[]
  eligibleCount: number
}

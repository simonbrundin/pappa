/**
 * Marknadsläge för IT-personer.
 *
 * Två sidor möts: en uppskattning av hur stor populationen är (SCB) och
 * vad som faktiskt finns i masterdatabasen.
 */

/** Ett område i SCB-statistiken. */
export interface MarknadRegion {
  /** Nyckel som används i koden ("Sundsvall"). */
  id: string
  /** Visningsnamn ("Sundsvalls kommun"). */
  label: string
  /** Anställda i IT-chefer (SSYK 131). */
  it_chefer: number
  /** Anställda i IT-specialister (SSYK 251). */
  it_specialister: number
  /** Anställda i drift/support/nätverk (SSYK 351). */
  drift_support: number
  /** Summan av de tre ovan. */
  total: number
}

/** SCB-siffrorna, med ursprung och år. */
export interface ScbMarknad {
  /** Vilket statistikår siffrorna gäller. */
  year: string
  /** När statistiken hämtades. */
  retrieved: string
  /** Vad siffrorna faktiskt mäter. */
  definition: string
  /** Kort om hur siffrorna får läsas. */
  caveat: string
  /** Regioner, med Sundsvall först. */
  regioner: MarknadRegion[]
  /** Historik för Sundsvall (år -> totalt antal i IT-yrken). */
  sundsvall_history: { year: string; total: number }[]
  /**
   * Anställda i SNI 62 "företagstjänster (inkl. IT-konsult)" i Sundsvalls
   * kommun - en avgränsad konsultnäring, men alla branscher inom
   * företagstjänster räknas här, inte bara IT.
   */
  foretagstjanster_sundsvall: number
  /**
   * Näringsgrenfördelning för Sundsvalls kommun (SNI 2007, grov nivå).
   * Används för att dela populationen i "konsultnära verksamheter" och
   * "anställda i övriga sektorer" - offentlig förvaltning, finans,
   * tillverkning och handel.
   */
  naring_sundsvall: {
    information_komunikation: number
    foretagstjanster: number
    offentlig_forvaltning: number
    finans_forsakring: number
    tillverkning: number
    handel: number
  }
  /** Sektorfördelning för Sundsvalls kommun 2024. */
  sektor_sundsvall: {
    naringslivet: number
    staten: number
    kommun: number
    region: number
  }
  /**
   * Antal registrerade IT-företag (SNI K) i Sundsvalls kommun.
   * Källa: SCB:s företagsregister via oppnabolag.se (2025).
   */
  it_bolag_sundsvall: number
  /**
   * Telia Sverige AB i Sundsvall - en av de anställda i information och
   * kommunikation. Anställda enligt bolagets egna uppgifter (ST 2026-10-12).
   * Används för att bortförstora telekomdelen ur "information och
   * kommunikation" när man räknar på IT-konsulter.
   */
  telia_sundsvall_anstallda: number
  /**
   * Egenföretagare i IT-yrken i Mellersta Norrland (Västernorrlands och
   * Jämtlands län) 2024. SCB räknar inte in egenföretagare i "anställda",
   * så dessa ligger UTANFÖR de 3 469 - de är de som driver eget bolag, alltså
   * de klassiska konsulterna.
   */
  egenforetagare_mellersta_norrland: {
    year: string
    it_chefer: number
    it_specialister: number
    drift_support: number
    total: number
  }
}

/** Antal personer i databasen per ort. */
export interface OrtCount {
  location: string
  total: number
  /** Personer som ligger i den aktiva rekryteringspoolen. */
  potential: number
}

/** Antal personer per organisationstyp. */
export interface OrgKindCount {
  /** organisation.kind - null när organisationen saknas. */
  kind: string | null
  count: number
}

/** Vad databasen innehåller. */
export interface MarknadDb {
  /** Alla personer i databasen. */
  total: number
  /** Personer per ort, sorterade efter antal (störst först). */
  by_location: OrtCount[]
  /** Personer i Sundsvall per organisationstyp (konsultbolag, offentlig sektor...). */
  sundsvall_by_org_kind: OrgKindCount[]
}

/** Svaret från /api/marknad. */
export interface MarknadResponse {
  scb: ScbMarknad
  db: MarknadDb
}

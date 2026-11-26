import type { ScbMarknad } from '#shared/types/marknad'

/**
 * SCB-statistiken för IT-yrken i Sundsvall-området.
 *
 * Källa: Statistiska centralbyrån, Yrkesregistret (BAS), tabellerna
 * AM0208D/YREG58BAS (anställda efter region och yrke).
 * Originalet med rådata och tabell-id ligger i
 * `data/scb-it-statistik-sundsvall.json` i repot - den filen är original,
 * det här är en handplockad koppling av den som appen läser.
 *
 * VIKTIGT - vad siffrorna är och inte är:
 *   Det är ANSTÄLLDA i IT-yrken (SSYK 2012: 131, 251, 351) med arbetsplats
 *   i regionen, dagbefolkning, folkbokförda 16+. Egenföretagare ingår
 *   INTE, och det är många IT-konsulter - särskilt de som driver eget
 *   bolag. Den verkliga populationen av IT-konsulter är därför högre
 *   än siffran nedan.
 */
export const SCB_MARKNAD: ScbMarknad = {
  year: '2024',
  retrieved: '2026-10-27',
  definition:
    'Anställda i IT-yrken (SSYK 2012) med arbetsplats i regionen, dagbefolkning, folkbokförda 16+',
  caveat:
    'Räknar anställda - egenföretagande konsulter (de som driver eget bolag) ingår inte. Näringsgrenen per kommun finns bara på grov nivå, så antalet IT-konsulter går inte att mäta utan antaganden.',
  regioner: [
    {
      id: 'Sundsvall',
      label: 'Sundsvalls kommun',
      it_chefer: 189,
      it_specialister: 2576,
      drift_support: 704,
      total: 3469,
    },
    {
      id: 'Västernorrland',
      label: 'Västernorrlands län',
      it_chefer: 275,
      it_specialister: 3349,
      drift_support: 1050,
      total: 4674,
    },
    {
      id: 'Riket',
      label: 'Riket',
      it_chefer: 16182,
      it_specialister: 182732,
      drift_support: 49503,
      total: 248417,
    },
  ],
  sundsvall_history: [
    { year: '2020', total: 3109 },
    { year: '2021', total: 3209 },
    { year: '2022', total: 3344 },
    { year: '2023', total: 3495 },
    { year: '2024', total: 3469 },
  ],
  foretagstjanster_sundsvall: 172,
  /**
   * Näringsgrenfördelning för Sundsvalls kommun 2024 (SNI 2007).
   *
   * Det här är det som gör det möjligt att skilja konsulter från
   * "anställda": "information och kommunikation" (1 562) är i praktiken
   * IT-/teleföretagen, där de flesta jobbar som konsulter. "Företagstjänster
   * (inkl. IT-konsult)" (172) är alla konsultnäringsgrenar - IT är en delmängd.
   * Resten (offentlig förvaltning, finans, tillverkning, handel) är anställda
   * i andra sektorer.
   */
  naring_sundsvall: {
    information_komunikation: 1562,
    foretagstjanster: 172,
    offentlig_forvaltning: 1145,
    finans_forsakring: 278,
    tillverkning: 141,
    handel: 54,
  },
  sektor_sundsvall: {
    naringslivet: 2112,
    staten: 1245,
    kommun: 88,
    region: 9,
  },
  it_bolag_sundsvall: 370,
  telia_sundsvall_anstallda: 390,
  egenforetagare_mellersta_norrland: {
    year: '2024',
    it_chefer: 3,
    it_specialister: 88,
    drift_support: 16,
    total: 107,
  },
}

/** Regionen som gäller för appens primära marknad. */
export const PRIMARY_REGION_ID = 'Sundsvall'

/** Hitta en region i SCB-statistiken. */
export function findRegion(id: string): ScbMarknad['regioner'][number] | undefined {
  return SCB_MARKNAD.regioner.find(r => r.id === id)
}

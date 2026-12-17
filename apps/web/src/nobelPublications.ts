export type NobelPublication = {
  title: string
  authors: string
  publicationDate: string
  doi: string
  sourceUrl: string
  sourceDescription: string
  freeUrl?: string
  freeLabel?: string
}

const publications: Record<string, NobelPublication[]> = {
  'Physiology or Medicine:2023': [{
    title: 'Suppression of RNA Recognition by Toll-like Receptors: The Impact of Nucleoside Modification and the Evolutionary Origin of RNA',
    authors: 'Katalin Karikó, Michael Buckstein, Houping Ni, Drew Weissman',
    publicationDate: 'August 2005',
    doi: '10.1016/j.immuni.2005.06.008',
    sourceUrl: 'https://www.nobelprize.org/prizes/medicine/2023/advanced-information/',
    sourceDescription: 'The Nobel scientific background describes this 2005 study as a breakthrough.',
  }],
  'Physics:2017': [{
    title: 'Observation of Gravitational Waves from a Binary Black Hole Merger',
    authors: 'B. P. Abbott et al. (LIGO Scientific Collaboration and Virgo Collaboration)',
    publicationDate: '11 February 2016',
    doi: '10.1103/PhysRevLett.116.061102',
    sourceUrl: 'https://www.nobelprize.org/prizes/physics/2017/popular-information/',
    sourceDescription: 'The Nobel background cites this report of the first observation.',
    freeUrl: 'https://arxiv.org/abs/1602.03837',
    freeLabel: 'Read free on arXiv',
  }],
}

export function publicationsForAward(category: string, year: number): readonly NobelPublication[] {
  return publications[`${category}:${year}`] ?? []
}

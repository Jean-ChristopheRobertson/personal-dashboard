import { useEffect, useMemo, useState } from 'react'
import { libraryRequest } from './libraryApi'
import { paginateItems } from './libraryFilters'
import { publicationsForAward } from './nobelPublications'

type Laureate = {
  id: string
  name: string
  year: number
  category: string
  contribution: string
  prizeUrl: string
}

type Catalog = {
  startYear: number
  endYear: number
  fetchedAt: string
  stale: boolean
  laureates: Laureate[]
}

const categories = ['Physics', 'Chemistry', 'Physiology or Medicine', 'Economic Sciences']

function NobelLibrary() {
  const [catalog, setCatalog] = useState<Catalog | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [attempt, setAttempt] = useState(0)
  const [category, setCategory] = useState('')
  const [year, setYear] = useState('')
  const [page, setPage] = useState(0)

  useEffect(() => {
    let active = true
    setLoading(true)
    setError('')
    libraryRequest<Catalog>('/library-api/api/v1/nobel/laureates')
      .then((result) => { if (active) setCatalog(result) })
      .catch((err: unknown) => { if (active) setError(err instanceof Error ? err.message : 'Could not load Nobel Prize data.') })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [attempt])

  const laureates = useMemo(() => catalog?.laureates.filter((laureate) =>
    (!category || laureate.category === category) && (!year || laureate.year === Number(year)),
  ) ?? [], [catalog, category, year])
  const paginated = paginateItems(laureates, page, 12)

  return (
    <div className="nobel-library">
      <div className="panel-header">
        <div><div className="eyebrow">DISCOVER RESEARCH</div><h2>The Nobel Library</h2></div>
      </div>
      <p className="nobel-intro">Explore laureates and their recognized contributions across the latest 15 award years. Prizes recognize discoveries and contributions, not individual papers.</p>
      <p className="nobel-intro">A small selection of award-related publications has been curated from Nobel Prize background materials. More will be added over time.</p>
      <p className="nobel-source">Data: <a href="https://www.nobelprize.org/about/developer-zone-2/" target="_blank" rel="noreferrer">Nobel Prize API</a> · Not affiliated with or endorsed by Nobel Prize Outreach.</p>
      {loading && <p className="library-empty" role="status">Loading laureates...</p>}
      {error && <div className="library-error" role="alert">{error} <button type="button" className="text-button" onClick={() => setAttempt((value) => value + 1)}>Retry</button></div>}
      {!loading && !error && catalog && <>
        {catalog.stale && <p className="nobel-warning" role="status">Showing cached data from {new Date(catalog.fetchedAt).toLocaleString()} because the Nobel Prize API is unavailable.</p>}
        <div className="nobel-filters" aria-label="Filter Nobel laureates">
          <label>Category
            <select value={category} onChange={(event) => { setCategory(event.target.value); setPage(0) }}>
              <option value="">All categories</option>
              {categories.map((name) => <option key={name} value={name}>{name}</option>)}
            </select>
          </label>
          <label>Award year
            <select value={year} onChange={(event) => { setYear(event.target.value); setPage(0) }}>
              <option value="">All years</option>
              {Array.from({ length: catalog.endYear - catalog.startYear + 1 }, (_, index) => catalog.endYear - index).map((value) => <option key={value} value={value}>{value}</option>)}
            </select>
          </label>
        </div>
        <p className="nobel-count">{laureates.length} laureates · {catalog.startYear}–{catalog.endYear}</p>
        {laureates.length === 0 ? <p className="library-empty">No laureates match these filters.</p> : <div className="nobel-grid">
          {paginated.items.map((laureate) => <article className="nobel-card" key={`${laureate.id}-${laureate.year}-${laureate.category}`}>
            <div className="nobel-card-meta"><span>{laureate.category}</span><span>{laureate.year}</span></div>
            <h3>{laureate.name}</h3>
            <p>{laureate.contribution || 'Contribution unavailable from the Nobel Prize API.'}</p>
            <a href={laureate.prizeUrl} target="_blank" rel="noreferrer">Official prize details ↗</a>
            <details className="nobel-publications">
              <summary>Related publications</summary>
              {publicationsForAward(laureate.category, laureate.year).length === 0
                ? <p>No publications have been curated for this award yet.</p>
                : <ul>{publicationsForAward(laureate.category, laureate.year).map((publication) => <li key={publication.doi}>
                  <h4>{publication.title}</h4>
                  <p>{publication.authors} · {publication.publicationDate}</p>
                  <p>{publication.sourceDescription} <a href={publication.sourceUrl} target="_blank" rel="noreferrer">View source ↗</a></p>
                  <div className="nobel-publication-links">
                    <a href={`https://doi.org/${publication.doi}`} target="_blank" rel="noreferrer">DOI: {publication.doi} ↗</a>
                    {publication.freeUrl && <a href={publication.freeUrl} target="_blank" rel="noreferrer">{publication.freeLabel} ↗</a>}
                  </div>
                  {!publication.freeUrl && <p>No free-to-read link has been verified; the publisher may require a subscription.</p>}
                </li>)}</ul>}
            </details>
          </article>)}
        </div>}
        {paginated.pageCount > 1 && <nav className="library-pagination" aria-label="Nobel laureate pages">
          <button type="button" className="text-button" disabled={paginated.page === 0} onClick={() => setPage(paginated.page - 1)}>Previous</button>
          <span aria-live="polite">Page {paginated.page + 1} of {paginated.pageCount}</span>
          <button type="button" className="text-button" disabled={paginated.page + 1 >= paginated.pageCount} onClick={() => setPage(paginated.page + 1)}>Next</button>
        </nav>}
      </>}
    </div>
  )
}

export default NobelLibrary

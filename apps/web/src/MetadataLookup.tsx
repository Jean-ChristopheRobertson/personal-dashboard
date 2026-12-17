import { useEffect, useRef, useState } from 'react'
import { libraryRequest } from './libraryApi'

export type MetadataResult = {
  title: string
  authors: string
  publisher: string
  publicationDate: string
  publicationLabel: string
  isbn: string
  doi: string
  url: string
  pageCount: number
  coverImageUrl: string
  description: string
  editionKey: string
  workKey: string
  source: string
}

type Props = {
  onApply: (result: MetadataResult) => void
}

function MetadataLookup({ onApply }: Props) {
  const [mode, setMode] = useState<'title' | 'isbn' | 'doi'>('title')
  const [query, setQuery] = useState('')
  const [author, setAuthor] = useState('')
  const [results, setResults] = useState<MetadataResult[] | null>(null)
  const [work, setWork] = useState<{ key: string; authors: string; offset: number } | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const active = useRef(true)

  useEffect(() => {
    active.current = true
    return () => { active.current = false }
  }, [])

  async function lookup(params: URLSearchParams) {
    return libraryRequest<MetadataResult[]>(`/library-api/api/v1/metadata?${params}`)
  }

  async function search() {
    if (!query.trim()) {
      setError('Enter a title, ISBN, or DOI to search.')
      return
    }
    setLoading(true)
    setError('')
    setResults(null)
    setWork(null)
    try {
      setResults(await lookup(new URLSearchParams({ mode, q: query.trim(), author: mode === 'title' ? author.trim() : '' })))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Metadata lookup failed.')
    } finally {
      setLoading(false)
    }
  }

  async function browseEditions(key: string, authors: string, offset: number) {
    setLoading(true)
    setError('')
    try {
      const found = await lookup(new URLSearchParams({ mode: 'editions', q: key, offset: String(offset) }))
      setResults(found)
      setWork({ key, authors, offset })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load editions.')
    } finally {
      setLoading(false)
    }
  }

  async function useResult(result: MetadataResult) {
    setLoading(true)
    setError('')
    try {
      let chosen = result
      if (result.editionKey && result.source === 'Open Library') {
        const editions = await lookup(new URLSearchParams({ mode: 'edition', q: result.editionKey }))
        if (!editions[0]) throw new Error('Edition details are unavailable. Please try another result.')
        chosen = { ...editions[0], authors: result.authors || work?.authors || '' }
      }
      if (active.current) onApply(chosen)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load edition details.')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="metadata-lookup">
      <div className="metadata-heading">
        <strong>Find metadata</strong>
        <span>Searches are sent to Open Library or Crossref. Partial publication dates are not filled in.</span>
      </div>
      <div className="metadata-search">
        <label>Search by
          <select value={mode} onChange={(event) => setMode(event.target.value as typeof mode)}>
            <option value="title">Title</option>
            <option value="isbn">ISBN</option>
            <option value="doi">DOI</option>
          </select>
        </label>
        <label>{mode === 'title' ? 'Title' : mode.toUpperCase()}
          <input value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); void search() } }} />
        </label>
        {mode === 'title' && (
          <label>Author (optional)
            <input value={author} onChange={(event) => setAuthor(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); void search() } }} />
          </label>
        )}
        <button type="button" className="primary-button" disabled={loading} onClick={() => void search()}>{loading ? 'Searching...' : 'Search'}</button>
      </div>
      {error && <p className="metadata-error" role="alert">{error}</p>}
      {results && (
        <div className="metadata-results" aria-live="polite">
          {work && <button type="button" className="text-button" disabled={loading} onClick={() => void search()}>← Search results</button>}
          {results.length === 0 ? <p>No results found. You can enter the details manually.</p> : results.map((result, index) => (
            <div className="metadata-result" key={`${result.editionKey || result.doi}-${index}`}>
              <div>
                <strong>{result.title || 'Untitled edition'}</strong>
                <span>{[result.authors || work?.authors, result.publisher, result.publicationLabel, result.isbn && `ISBN ${result.isbn}`, result.pageCount > 0 && `${result.pageCount} pages`].filter(Boolean).join(' · ')}</span>
                <small>{result.source}</small>
              </div>
              <div className="metadata-actions">
                {!work && result.workKey && <button type="button" className="text-button" disabled={loading} onClick={() => void browseEditions(result.workKey, result.authors, 0)}>Browse editions</button>}
                <button type="button" className="text-button" disabled={loading} onClick={() => void useResult(result)}>Use this result</button>
              </div>
            </div>
          ))}
          {work && (
            <div className="metadata-actions">
              {work.offset > 0 && <button type="button" className="text-button" disabled={loading} onClick={() => void browseEditions(work.key, work.authors, Math.max(0, work.offset - 20))}>Previous editions</button>}
              {results.length === 20 && <button type="button" className="text-button" disabled={loading} onClick={() => void browseEditions(work.key, work.authors, work.offset + 20)}>More editions</button>}
            </div>
          )}
        </div>
      )}
    </div>
  )
}

export default MetadataLookup

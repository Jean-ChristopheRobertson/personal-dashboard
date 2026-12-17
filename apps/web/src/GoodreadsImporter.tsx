import { useEffect, useState } from 'react'
import { libraryRequest } from './libraryApi'

type ImportRow = {
  row: number
  title: string
  authors: string
  status: string
  outcome: 'ready' | 'imported' | 'skipped' | 'error'
  reason?: string
  item: {
    isbn: string | null
    publisher: string | null
    pageCount: number | null
    rating: number | null
    dateStarted: string | null
    dateCompleted: string | null
    tags: string[] | null
    review: string | null
    notes: string | null
  }
}

type Report = { total: number; imported: number; skipped: number; errors: number; rows: ImportRow[] }
type History = { fileName: string; total: number; imported: number; skipped: number; errors: number; date: string }

function GoodreadsImporter({ onImported, onClose }: { onImported: () => Promise<void>; onClose: () => void }) {
  const [file, setFile] = useState<File | null>(null)
  const [report, setReport] = useState<Report | null>(null)
  const [committed, setCommitted] = useState(false)
  const [history, setHistory] = useState<History[]>([])
  const [historyError, setHistoryError] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [page, setPage] = useState(0)
  const [customShelf, setCustomShelf] = useState('')
  const [customStatus, setCustomStatus] = useState('')

  async function loadHistory() {
    try {
      setHistory(await libraryRequest<History[]>('/library-api/api/v1/goodreads/imports'))
      setHistoryError('')
    } catch (err) {
      setHistoryError(err instanceof Error ? err.message : 'Could not load import history.')
    }
  }

  useEffect(() => { void loadHistory() }, [])

  async function upload(commit: boolean) {
    if (!file) return
    setBusy(true)
    setError('')
    try {
      const params = new URLSearchParams()
      if (commit) params.set('filename', file.name)
      if (customShelf.trim()) {
        params.set('shelf', customShelf.trim())
        params.set('shelfStatus', customStatus)
      }
      const endpoint = commit ? 'import' : 'import-preview'
      const result = await libraryRequest<Report>(`/library-api/api/v1/goodreads/${endpoint}?${params}`, {
        method: 'POST',
        headers: { 'Content-Type': 'text/csv' },
        body: file,
      })
      setReport(result)
      setPage(0)
      setCommitted(commit)
      if (commit) {
        await Promise.all([onImported(), loadHistory()])
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not process Goodreads import.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="goodreads-import" aria-label="Goodreads import">
      <div className="goodreads-heading">
        <div><strong>Import from Goodreads</strong><p>Choose your Goodreads CSV export. Matching Goodreads IDs or ISBNs are skipped; existing items are never changed.</p></div>
        <button type="button" className="text-button" onClick={onClose} disabled={busy}>Close</button>
      </div>
      <p>Custom bookshelves become tags. Publication years and half-star ratings are kept in notes; half-star ratings are left unset. The file is sent only to your dashboard. Covers are loaded from Open Library using each displayed book's ISBN; Open Library also receives your IP address. Covers may not be available.</p>
      <div className="goodreads-controls">
        <label>Goodreads CSV (maximum 5 MB)
          <input type="file" accept=".csv,text/csv" disabled={busy} onChange={(event) => {
            setFile(event.target.files?.[0] ?? null)
            setReport(null)
            setCommitted(false)
            setError('')
          }} />
        </label>
        <label>Custom exclusive shelf (optional)
          <input type="text" maxLength={100} value={customShelf} disabled={busy} onChange={(event) => {
            setCustomShelf(event.target.value)
            setReport(null)
          }} placeholder="e.g. paused" />
        </label>
        {customShelf.trim() && <label>Map custom shelf to
          <select value={customStatus} disabled={busy} onChange={(event) => {
            setCustomStatus(event.target.value)
            setReport(null)
          }}>
            <option value="">Choose status</option>
            <option value="want_to_read">Want to Read</option>
            <option value="currently_reading">Currently Reading</option>
            <option value="completed">Completed</option>
            <option value="abandoned">Abandoned</option>
          </select>
        </label>}
        <button type="button" className="primary-button" disabled={!file || busy || (!!customShelf.trim() && !customStatus)} onClick={() => void upload(false)}>Preview import</button>
      </div>
      {error && <p className="metadata-error" role="alert">{error}</p>}
      {busy && <p role="status">Processing...</p>}
      {report && (
        <div className="goodreads-report" aria-live="polite">
          <strong>{committed ? 'Import complete' : 'Import preview'}</strong>
          <p>{report.total} rows · {report.imported} {committed ? 'imported' : 'ready'} · {report.skipped} skipped · {report.errors} errors</p>
          {!committed && <p>Duplicates are checked again when importing. Rows with errors will not be imported.</p>}
          <div className="goodreads-rows">
            {report.rows.slice(page * 50, (page + 1) * 50).map((row, index) => (
              <article className="goodreads-row" key={`${row.row}-${index}`}>
                <strong>Row {row.row}: {row.title || 'Untitled'} <span>· {row.outcome}</span></strong>
                <div>{[row.authors, row.status.replaceAll('_', ' '), row.item.isbn && `ISBN ${row.item.isbn}`, row.item.publisher, row.item.pageCount && `${row.item.pageCount} pages`, row.item.rating && `${row.item.rating}/5`, row.item.dateStarted && `Started ${row.item.dateStarted}`, row.item.dateCompleted && `Read ${row.item.dateCompleted}`, row.item.tags?.length && `Tags: ${row.item.tags.join(', ')}`].filter(Boolean).join(' · ')}</div>
                {row.reason && <div>{row.reason}</div>}
                {(row.item.review || row.item.notes) && <details><summary>Review and notes</summary>
                  {row.item.review && <p className="goodreads-text">Review: {row.item.review}</p>}
                  {row.item.notes && <p className="goodreads-text">Notes: {row.item.notes}</p>}
                </details>}
              </article>
            ))}
          </div>
          {report.rows.length > 50 && <div className="metadata-actions">
            <button type="button" className="text-button" disabled={page === 0} onClick={() => setPage(page - 1)}>Previous</button>
            <span>Page {page + 1} of {Math.ceil(report.rows.length / 50)}</span>
            <button type="button" className="text-button" disabled={(page + 1) * 50 >= report.rows.length} onClick={() => setPage(page + 1)}>Next</button>
          </div>}
          {!committed && <button type="button" className="primary-button" disabled={busy || report.imported === 0} onClick={() => void upload(true)}>Import {report.imported} items</button>}
        </div>
      )}
      <details className="goodreads-history">
        <summary>Recent import history</summary>
        {historyError ? <p role="alert">{historyError}</p> : history.length === 0 ? <p>No previous imports.</p> : history.map((entry, index) => (
          <p key={`${entry.date}-${index}`}>{entry.fileName} · {new Date(entry.date).toLocaleString()} · {entry.imported} imported, {entry.skipped} skipped, {entry.errors} errors</p>
        ))}
      </details>
    </div>
  )
}

export default GoodreadsImporter

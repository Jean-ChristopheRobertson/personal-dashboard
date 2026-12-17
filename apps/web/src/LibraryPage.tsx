import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import MetadataLookup, { type MetadataResult } from './MetadataLookup'
import GoodreadsImporter from './GoodreadsImporter'
import NobelLibrary from './NobelLibrary'
import { libraryRequest as request } from './libraryApi'
import { filterReadingItems, paginateItems } from './libraryFilters'

type ItemType = 'book' | 'article' | 'paper'
type ReadingStatus = 'want_to_read' | 'currently_reading' | 'completed' | 'abandoned'

type ReadingItem = {
  id: string
  itemType: ItemType
  title: string
  authors: string
  description: string
  publisher: string | null
  publicationDate: string | null
  isbn: string | null
  doi: string | null
  url: string | null
  pageCount: number | null
  pagesRead: number
  coverImageUrl: string | null
  status: ReadingStatus
  dateStarted: string | null
  dateCompleted: string | null
  rating: number | null
  review: string | null
  notes: string | null
  goodreadsId: string | null
  openalexId: string | null
  categories: string[]
  tags: string[]
  createdAt: string
  updatedAt: string
}

type ReadingCategory = {
  id: string
  name: string
  displayOrder: number | null
  createdAt: string
  updatedAt: string
}

type ReadingTag = {
  id: string
  name: string
  createdAt: string
}

type ReadingItemStats = {
  totalItems: number
  wantToRead: number
  currentlyReading: number
  completed: number
  abandoned: number
  averageRating: number | null
}

type ReadingItemDraft = {
  itemType: ItemType
  title: string
  authors: string
  description: string
  publisher: string
  publicationDate: string
  isbn: string
  doi: string
  url: string
  pageCount: string
  coverImageUrl: string
  pagesRead: string
  status: ReadingStatus
  dateStarted: string
  dateCompleted: string
  rating: string
  review: string
  notes: string
  categories: string[]
  tags: string[]
}

const emptyReadingItemDraft: ReadingItemDraft = {
  itemType: 'book',
  title: '',
  authors: '',
  description: '',
  publisher: '',
  publicationDate: '',
  isbn: '',
  doi: '',
  url: '',
  pageCount: '',
  coverImageUrl: '',
  pagesRead: '',
  status: 'want_to_read',
  dateStarted: '',
  dateCompleted: '',
  rating: '',
  review: '',
  notes: '',
  categories: [],
  tags: [],
}

function statusBadgeColor(status: ReadingStatus): string {
  switch (status) {
    case 'want_to_read': return 'badge-blue'
    case 'currently_reading': return 'badge-orange'
    case 'completed': return 'badge-green'
    case 'abandoned': return 'badge-red'
    default: return 'badge-gray'
  }
}

function statusLabel(status: ReadingStatus): string {
  switch (status) {
    case 'want_to_read': return 'Want to Read'
    case 'currently_reading': return 'Currently Reading'
    case 'completed': return 'Completed'
    case 'abandoned': return 'Abandoned'
  }
}

function itemTypeLabel(type: ItemType): string {
  switch (type) {
    case 'book': return 'Book'
    case 'article': return 'Article'
    case 'paper': return 'Paper'
  }
}

type LibraryPageProps = {
  onItemCountChange?: (count: number) => void
}

function LibraryPage({ onItemCountChange }: LibraryPageProps) {
  const [items, setItems] = useState<ReadingItem[]>([])
  const [categories, setCategories] = useState<ReadingCategory[]>([])
  const [tags, setTags] = useState<ReadingTag[]>([])
  const [stats, setStats] = useState<ReadingItemStats | null>(null)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [successMessage, setSuccessMessage] = useState('')
  const [itemDraft, setItemDraft] = useState<ReadingItemDraft | null>(null)
  const itemDraftRef = useRef(itemDraft)
  const [draftSession, setDraftSession] = useState(0)
  const [editingItemId, setEditingItemId] = useState<string | null>(null)
  const [categoryDraft, setCategoryDraft] = useState('')
  const [tagDraft, setTagDraft] = useState('')
  const [showCategoryForm, setShowCategoryForm] = useState(false)
  const [showTagForm, setShowTagForm] = useState(false)
  const [showImport, setShowImport] = useState(false)
  const [loaded, setLoaded] = useState(false)
  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [ratingFilter, setRatingFilter] = useState('')
  const [authorFilter, setAuthorFilter] = useState('')
  const [categoryFilter, setCategoryFilter] = useState('')
  const [tagFilter, setTagFilter] = useState('')
  const [completedFrom, setCompletedFrom] = useState('')
  const [completedTo, setCompletedTo] = useState('')
  const [sort, setSort] = useState('recent')
  const [page, setPage] = useState(0)
  const [tagPage, setTagPage] = useState(0)
  const [libraryView, setLibraryView] = useState<'personal' | 'nobel'>('personal')

  const visibleItems = useMemo(() => filterReadingItems(items, {
    search, author: authorFilter, status: statusFilter, rating: ratingFilter,
    category: categoryFilter, tag: tagFilter, completedFrom, completedTo, sort,
  }), [items, search, authorFilter, statusFilter, ratingFilter, categoryFilter, tagFilter, completedFrom, completedTo, sort])
  const paginated = paginateItems(visibleItems, page, 24)
  const paginatedTags = paginateItems(tags, tagPage, 10)

  useEffect(() => {
    setPage(0)
  }, [search, authorFilter, statusFilter, ratingFilter, categoryFilter, tagFilter, completedFrom, completedTo, sort])

  async function loadLibrary(silent = false) {
    if (!silent) setLoading(true)
    setError('')
    try {
      const [loadedItems, loadedCategories, loadedTags, loadedStats] = await Promise.all([
        request<ReadingItem[]>('/library-api/api/v1/reading-items'),
        request<ReadingCategory[]>('/library-api/api/v1/reading-categories'),
        request<ReadingTag[]>('/library-api/api/v1/reading-tags'),
        request<ReadingItemStats>('/library-api/api/v1/reading-items/stats/summary'),
      ])
      setItems(loadedItems)
      setCategories(loadedCategories)
      setTags(loadedTags)
      setStats(loadedStats)
      setLoaded(true)
      onItemCountChange?.(loadedItems.length)
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : 'Could not load library')
      setLoaded(false)
      onItemCountChange?.(0)
    } finally {
      if (!silent) setLoading(false)
    }
  }

  useEffect(() => {
    void loadLibrary()
  }, [])

  useEffect(() => {
    itemDraftRef.current = itemDraft
  }, [itemDraft])

  function openCreateItem() {
    setDraftSession((session) => session + 1)
    setEditingItemId(null)
    setItemDraft({ ...emptyReadingItemDraft })
    setError('')
    setSuccessMessage('')
  }

  function openEditItem(item: ReadingItem) {
    setDraftSession((session) => session + 1)
    setEditingItemId(item.id)
    setItemDraft({
      itemType: item.itemType,
      title: item.title,
      authors: item.authors,
      description: item.description,
      publisher: item.publisher ?? '',
      publicationDate: item.publicationDate ?? '',
      isbn: item.isbn ?? '',
      doi: item.doi ?? '',
      url: item.url ?? '',
      pageCount: item.pageCount?.toString() ?? '',
      coverImageUrl: item.coverImageUrl ?? '',
      pagesRead: item.pagesRead.toString(),
      status: item.status,
      dateStarted: item.dateStarted ?? '',
      dateCompleted: item.dateCompleted ?? '',
      rating: item.rating?.toString() ?? '',
      review: item.review ?? '',
      notes: item.notes ?? '',
      categories: item.categories,
      tags: item.tags,
    })
    setError('')
    setSuccessMessage('')
  }

  function applyMetadata(result: MetadataResult) {
    const draft = itemDraftRef.current
    if (!draft) return
    const fields = {
      title: result.title,
      authors: result.authors,
      publisher: result.publisher,
      publicationDate: result.publicationDate,
      isbn: result.isbn,
      doi: result.doi,
      url: result.url,
      pageCount: result.pageCount > 0 ? String(result.pageCount) : '',
      coverImageUrl: result.coverImageUrl,
      description: result.description.length <= 5000 ? result.description : '',
    }
    const changes = Object.entries(fields).filter(([, value]) => value !== '')
    const conflicts = changes.filter(([key, value]) => {
      const current = draft[key as keyof typeof fields]
      return current !== '' && current !== value
    })
    if (conflicts.length > 0 && !window.confirm(`Replace existing values for ${conflicts.map(([key]) => key).join(', ')}?`)) return
    setItemDraft({ ...draft, ...Object.fromEntries(changes) })
    setSuccessMessage(result.description.length > 5000
      ? 'Metadata applied. The provider description was too long and was not copied.'
      : 'Metadata applied. Review and edit the fields before saving.')
  }

  async function saveItem(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!itemDraft) return
    setSaving(true)
    setError('')
    setSuccessMessage('')
    try {
      const payload = {
        itemType: itemDraft.itemType,
        title: itemDraft.title,
        authors: itemDraft.authors,
        description: itemDraft.description,
        publisher: itemDraft.publisher || null,
        publicationDate: itemDraft.publicationDate || null,
        isbn: itemDraft.isbn || null,
        doi: itemDraft.doi || null,
        url: itemDraft.url || null,
        pageCount: itemDraft.pageCount ? parseInt(itemDraft.pageCount, 10) : null,
        coverImageUrl: itemDraft.coverImageUrl || null,
        pagesRead: parseInt(itemDraft.pagesRead, 10) || 0,
        status: itemDraft.status,
        dateStarted: itemDraft.dateStarted || null,
        dateCompleted: itemDraft.dateCompleted || null,
        rating: itemDraft.rating ? parseInt(itemDraft.rating, 10) : null,
        review: itemDraft.review || null,
        notes: itemDraft.notes || null,
        categories: itemDraft.categories,
        tags: itemDraft.tags,
      }
      await request<ReadingItem>(
        editingItemId
          ? `/library-api/api/v1/reading-items/${editingItemId}`
          : '/library-api/api/v1/reading-items',
        {
          method: editingItemId ? 'PUT' : 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        },
      )
      setSuccessMessage(editingItemId ? 'Reading item updated!' : 'Reading item created!')
      setItemDraft(null)
      await loadLibrary()
    } catch (saveError) {
      setError(saveError instanceof Error ? saveError.message : 'Could not save reading item')
    } finally {
      setSaving(false)
    }
  }

  async function deleteItem(id: string) {
    if (!window.confirm('Are you sure you want to delete this reading item?')) return
    setSaving(true)
    setError('')
    try {
      await request<void>(`/library-api/api/v1/reading-items/${id}`, { method: 'DELETE' })
      setSuccessMessage('Reading item deleted!')
      await loadLibrary()
    } catch (deleteError) {
      setError(deleteError instanceof Error ? deleteError.message : 'Could not delete reading item')
    } finally {
      setSaving(false)
    }
  }

  async function addCategory() {
    if (!categoryDraft.trim()) return
    setSaving(true)
    setError('')
    try {
      await request<ReadingCategory>('/library-api/api/v1/reading-categories', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: categoryDraft.trim() }),
      })
      setCategoryDraft('')
      setShowCategoryForm(false)
      await loadLibrary()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not add category')
    } finally {
      setSaving(false)
    }
  }

  async function addTag() {
    if (!tagDraft.trim()) return
    setSaving(true)
    setError('')
    try {
      await request<ReadingTag>('/library-api/api/v1/reading-tags', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: tagDraft.trim() }),
      })
      setTagDraft('')
      setShowTagForm(false)
      await loadLibrary()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not add tag')
    } finally {
      setSaving(false)
    }
  }

  if (loading) {
    return (
      <section className="panel library-panel" id="library" aria-label="Reading library">
        <p className="library-empty">Loading library...</p>
      </section>
    )
  }

  return (
    <section className="panel library-panel" id="library" aria-label="Reading library">
      <div className="library-view-switch" role="group" aria-label="Library views">
        <button type="button" aria-pressed={libraryView === 'personal'} onClick={() => setLibraryView('personal')}>My Library</button>
        <button type="button" aria-pressed={libraryView === 'nobel'} onClick={() => setLibraryView('nobel')}>Nobel Library</button>
      </div>
      {libraryView === 'nobel' ? <NobelLibrary /> : <>
      <div className="panel-header">
        <div>
          <div className="eyebrow">YOUR LIBRARY</div>
          <h2>Reading List</h2>
        </div>
        <div className="metadata-actions">
          <button type="button" className="text-button" onClick={() => setShowImport(!showImport)}>Import Goodreads</button>
          <button className="primary-button library-add-button" onClick={openCreateItem}>
            <span>+</span> Add Item
          </button>
        </div>
      </div>

      {stats && (
        <div className="library-stats">
          <div className="stat-mini">
            <span className="stat-mini-label">Total Items</span>
            <strong>{stats.totalItems}</strong>
          </div>
          <div className="stat-mini">
            <span className="stat-mini-label">Currently Reading</span>
            <strong>{stats.currentlyReading}</strong>
          </div>
          <div className="stat-mini">
            <span className="stat-mini-label">Completed</span>
            <strong>{stats.completed}</strong>
          </div>
          <div className="stat-mini">
            <span className="stat-mini-label">Avg Rating</span>
            <strong>{stats.averageRating ? stats.averageRating.toFixed(1) : '—'}</strong>
          </div>
        </div>
      )}

      {error && <div className="library-error">{error}</div>}
      {successMessage && <div className="library-success">{successMessage}</div>}

      {showImport && <GoodreadsImporter onImported={() => loadLibrary(true)} onClose={() => setShowImport(false)} />}

      {itemDraft && (
        <form className="library-form" onSubmit={saveItem}>
          <MetadataLookup key={draftSession} onApply={applyMetadata} />
          <div className="form-row">
            <div className="form-field">
              <label>Item Type</label>
              <select
                value={itemDraft.itemType}
                onChange={(e) => setItemDraft({ ...itemDraft, itemType: e.target.value as ItemType })}
              >
                <option value="book">Book</option>
                <option value="article">Article</option>
                <option value="paper">Paper</option>
              </select>
            </div>
            <div className="form-field">
              <label>Status</label>
              <select
                value={itemDraft.status}
                onChange={(e) => setItemDraft({ ...itemDraft, status: e.target.value as ReadingStatus })}
              >
                <option value="want_to_read">Want to Read</option>
                <option value="currently_reading">Currently Reading</option>
                <option value="completed">Completed</option>
                <option value="abandoned">Abandoned</option>
              </select>
            </div>
          </div>

          <div className="form-field full-width">
            <label>Title *</label>
            <input
              type="text"
              value={itemDraft.title}
              onChange={(e) => setItemDraft({ ...itemDraft, title: e.target.value })}
              required
            />
          </div>

          <div className="form-field full-width">
            <label>Authors *</label>
            <input
              type="text"
              value={itemDraft.authors}
              onChange={(e) => setItemDraft({ ...itemDraft, authors: e.target.value })}
              required
            />
          </div>

          <div className="form-field full-width">
            <label>Description</label>
            <textarea
              value={itemDraft.description}
              onChange={(e) => setItemDraft({ ...itemDraft, description: e.target.value })}
              rows={3}
            />
          </div>

          <div className="form-row">
            <div className="form-field">
              <label>Publisher</label>
              <input
                type="text"
                value={itemDraft.publisher}
                onChange={(e) => setItemDraft({ ...itemDraft, publisher: e.target.value })}
              />
            </div>
            <div className="form-field">
              <label>Publication Date</label>
              <input
                type="date"
                value={itemDraft.publicationDate}
                onChange={(e) => setItemDraft({ ...itemDraft, publicationDate: e.target.value })}
              />
            </div>
          </div>

          <div className="form-row">
            <div className="form-field">
              <label>ISBN</label>
              <input
                type="text"
                value={itemDraft.isbn}
                onChange={(e) => setItemDraft({ ...itemDraft, isbn: e.target.value })}
              />
            </div>
            <div className="form-field">
              <label>DOI</label>
              <input
                type="text"
                value={itemDraft.doi}
                onChange={(e) => setItemDraft({ ...itemDraft, doi: e.target.value })}
              />
            </div>
          </div>

          <div className="form-field full-width">
            <label>URL</label>
            <input
              type="url"
              value={itemDraft.url}
              onChange={(e) => setItemDraft({ ...itemDraft, url: e.target.value })}
            />
          </div>

          <div className="form-field full-width">
            <label htmlFor="library-cover-url">Cover image URL</label>
            <input
              id="library-cover-url"
              type="url"
              value={itemDraft.coverImageUrl}
              onChange={(e) => setItemDraft({ ...itemDraft, coverImageUrl: e.target.value })}
            />
          </div>

          <div className="form-row">
            <div className="form-field">
              <label>Page Count</label>
              <input
                type="number"
                min="0"
                value={itemDraft.pageCount}
                onChange={(e) => setItemDraft({ ...itemDraft, pageCount: e.target.value })}
              />
            </div>
            <div className="form-field">
              <label>Pages Read</label>
              <input
                type="number"
                min="0"
                value={itemDraft.pagesRead}
                onChange={(e) => setItemDraft({ ...itemDraft, pagesRead: e.target.value })}
              />
            </div>
            <div className="form-field">
              <label>Rating (1–5)</label>
              <select
                value={itemDraft.rating}
                onChange={(e) => setItemDraft({ ...itemDraft, rating: e.target.value })}
              >
                <option value="">None</option>
                <option value="1">1 ★</option>
                <option value="2">2 ★★</option>
                <option value="3">3 ★★★</option>
                <option value="4">4 ★★★★</option>
                <option value="5">5 ★★★★★</option>
              </select>
            </div>
          </div>

          <div className="form-row">
            <div className="form-field">
              <label>Date Started</label>
              <input
                type="date"
                value={itemDraft.dateStarted}
                onChange={(e) => setItemDraft({ ...itemDraft, dateStarted: e.target.value })}
              />
            </div>
            <div className="form-field">
              <label>Date Completed</label>
              <input
                type="date"
                value={itemDraft.dateCompleted}
                onChange={(e) => setItemDraft({ ...itemDraft, dateCompleted: e.target.value })}
              />
            </div>
          </div>

          <div className="form-field full-width">
            <label>Review</label>
            <textarea
              value={itemDraft.review}
              onChange={(e) => setItemDraft({ ...itemDraft, review: e.target.value })}
              rows={3}
            />
          </div>

          <div className="form-field full-width">
            <label>Notes</label>
            <textarea
              value={itemDraft.notes}
              onChange={(e) => setItemDraft({ ...itemDraft, notes: e.target.value })}
              rows={2}
            />
          </div>

          <fieldset className="library-assignments">
            <legend>Categories</legend>
            {categories.length === 0 && <span>Create a category below to assign one.</span>}
            {categories.map((category) => (
              <label key={category.id}>
                <input type="checkbox" checked={itemDraft.categories.includes(category.name)} onChange={(event) => setItemDraft({
                  ...itemDraft,
                  categories: event.target.checked
                    ? [...itemDraft.categories, category.name]
                    : itemDraft.categories.filter((name) => name !== category.name),
                })} />
                {category.name}
              </label>
            ))}
          </fieldset>
          <fieldset className="library-assignments">
            <legend>Tags</legend>
            {tags.length === 0 && <span>Create a tag below to assign one.</span>}
            {tags.map((tag) => (
              <label key={tag.id}>
                <input type="checkbox" checked={itemDraft.tags.includes(tag.name)} onChange={(event) => setItemDraft({
                  ...itemDraft,
                  tags: event.target.checked
                    ? [...itemDraft.tags, tag.name]
                    : itemDraft.tags.filter((name) => name !== tag.name),
                })} />
                {tag.name}
              </label>
            ))}
          </fieldset>

          <div className="form-actions">
            <button type="submit" className="primary-button" disabled={saving}>
              {saving ? 'Saving...' : editingItemId ? 'Update Item' : 'Create Item'}
            </button>
            <button
              type="button"
              className="text-button"
              onClick={() => setItemDraft(null)}
              disabled={saving}
            >
              Cancel
            </button>
          </div>
        </form>
      )}

      {loaded && items.length > 0 && (
        <div className="library-filters" aria-label="Filter and sort reading items">
          <label>Search
            <input type="search" placeholder="Title, author, or notes" value={search} onChange={(event) => setSearch(event.target.value)} />
          </label>
          <label>Status
            <select value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)}>
              <option value="">All statuses</option>
              <option value="want_to_read">Want to Read</option>
              <option value="currently_reading">Currently Reading</option>
              <option value="completed">Completed</option>
              <option value="abandoned">Abandoned</option>
            </select>
          </label>
          <label>Rating
            <select value={ratingFilter} onChange={(event) => setRatingFilter(event.target.value)}>
              <option value="">All ratings</option>
              {[1, 2, 3, 4, 5].map((rating) => <option key={rating} value={rating}>{rating} stars</option>)}
            </select>
          </label>
          <label>Author
            <input value={authorFilter} onChange={(event) => setAuthorFilter(event.target.value)} placeholder="Any author" />
          </label>
          <label>Category
            <select value={categoryFilter} onChange={(event) => setCategoryFilter(event.target.value)}>
              <option value="">All categories</option>
              {categories.map((category) => <option key={category.id} value={category.name}>{category.name}</option>)}
            </select>
          </label>
          <label>Tag
            <select value={tagFilter} onChange={(event) => setTagFilter(event.target.value)}>
              <option value="">All tags</option>
              {tags.map((tag) => <option key={tag.id} value={tag.name}>{tag.name}</option>)}
            </select>
          </label>
          <label>Completed from
            <input type="date" value={completedFrom} max={completedTo || undefined} onChange={(event) => setCompletedFrom(event.target.value)} />
          </label>
          <label>Completed to
            <input type="date" value={completedTo} min={completedFrom || undefined} onChange={(event) => setCompletedTo(event.target.value)} />
          </label>
          <label>Sort by
            <select value={sort} onChange={(event) => setSort(event.target.value)}>
              <option value="recent">Recently added</option>
              <option value="title">Title</option>
              <option value="author">Author</option>
              <option value="status">Status</option>
              <option value="rating">Highest rating</option>
              <option value="category">Category</option>
              <option value="tag">Tag</option>
              <option value="completed">Recently completed</option>
            </select>
          </label>
        </div>
      )}

      {!loaded ? null : items.length === 0 ? (
        <p className="library-empty">No reading items yet. {itemDraft === null && 'Click "Add Item" to get started!'}</p>
      ) : visibleItems.length === 0 ? (
        <p className="library-empty">No reading items match these filters.</p>
      ) : (
        <>
        <div className="library-items">
          {paginated.items.map((item) => (
            <article key={item.id} className="library-card">
              {item.coverImageUrl && <img key={item.coverImageUrl} className="library-cover" src={item.coverImageUrl} alt={`Cover of ${item.title}`} loading="lazy" referrerPolicy="no-referrer" onError={(event) => { event.currentTarget.hidden = true }} />}
              <div className="library-card-header">
                <div className="library-card-title">
                  <h3>{item.title}</h3>
                  <span className={`badge ${statusBadgeColor(item.status)}`}>{statusLabel(item.status)}</span>
                </div>
                <div className="library-card-actions">
                  <button
                    className="text-button"
                    onClick={() => openEditItem(item)}
                    disabled={saving}
                  >
                    Edit
                  </button>
                  <button
                    className="text-button delete-action"
                    onClick={() => deleteItem(item.id)}
                    disabled={saving}
                  >
                    Delete
                  </button>
                </div>
              </div>
              <div className="library-card-meta">
                <span className="library-type">{itemTypeLabel(item.itemType)}</span>
                <span className="library-authors">{item.authors}</span>
              </div>
              {item.description && <p className="library-card-description">{item.description}</p>}
              {item.rating && <div className="library-rating">★ {item.rating}/5</div>}
              {item.pageCount !== null && item.pageCount > 0 && (
                <div className="library-progress">
                  <span>{item.pagesRead} / {item.pageCount} pages</span>
                  <progress max={item.pageCount} value={Math.min(item.pagesRead, item.pageCount)} aria-label={`Reading progress for ${item.title}`} />
                </div>
              )}
              {item.pageCount === null && item.pagesRead > 0 && <div className="library-progress"><span>{item.pagesRead} pages read</span></div>}
              {item.categories.length > 0 && (
                <div className="library-categories">
                  {item.categories.map((cat) => (
                    <span key={cat} className="library-tag category-tag">
                      {cat}
                    </span>
                  ))}
                </div>
              )}
              {item.tags.length > 0 && (
                <div className="library-tags">
                  {item.tags.map((tag) => (
                    <span key={tag} className="library-tag tag-tag">
                      {tag}
                    </span>
                  ))}
                </div>
              )}
              <details className="library-details">
                <summary>Details</summary>
                <dl>
                  {item.publisher && <><dt>Publisher</dt><dd>{item.publisher}</dd></>}
                  {item.publicationDate && <><dt>Published</dt><dd>{item.publicationDate}</dd></>}
                  {item.isbn && <><dt>ISBN</dt><dd>{item.isbn}</dd></>}
                  {item.doi && <><dt>DOI</dt><dd>{item.doi}</dd></>}
                  {item.url && <><dt>URL</dt><dd>{item.url}</dd></>}
                  {item.dateStarted && <><dt>Started</dt><dd>{item.dateStarted}</dd></>}
                  {item.dateCompleted && <><dt>Completed</dt><dd>{item.dateCompleted}</dd></>}
                  {item.review && <><dt>Review</dt><dd>{item.review}</dd></>}
                  {item.notes && <><dt>Notes</dt><dd>{item.notes}</dd></>}
                </dl>
              </details>
            </article>
          ))}
        </div>
        {paginated.pageCount > 1 && <nav className="library-pagination" aria-label="Reading items pages">
          <button type="button" className="text-button" disabled={paginated.page === 0} onClick={() => setPage(paginated.page - 1)}>Previous</button>
          <span aria-live="polite">Page {paginated.page + 1} of {paginated.pageCount} · {visibleItems.length} items</span>
          <button type="button" className="text-button" disabled={paginated.page + 1 >= paginated.pageCount} onClick={() => setPage(paginated.page + 1)}>Next</button>
        </nav>}
        </>
      )}

      <div className="library-manage-section">
        <div className="manage-row">
          <div className="manage-panel">
            <h4>Categories ({categories.length})</h4>
            {showCategoryForm ? (
              <div className="manage-form">
                <input
                  type="text"
                  placeholder="New category"
                  value={categoryDraft}
                  onChange={(e) => setCategoryDraft(e.target.value)}
                />
                <button className="text-button" onClick={addCategory} disabled={saving}>
                  Add
                </button>
                <button
                  className="text-button"
                  onClick={() => { setShowCategoryForm(false); setCategoryDraft(''); }}
                  disabled={saving}
                >
                  Cancel
                </button>
              </div>
            ) : (
              <button className="text-button" onClick={() => setShowCategoryForm(true)}>
                + Add Category
              </button>
            )}
            {categories.length > 0 && (
              <ul className="manage-list">
                {categories.map((cat) => (
                  <li key={cat.id}>{cat.name}</li>
                ))}
              </ul>
            )}
          </div>

          <div className="manage-panel">
            <h4>Tags ({tags.length})</h4>
            {showTagForm ? (
              <div className="manage-form">
                <input
                  type="text"
                  placeholder="New tag"
                  value={tagDraft}
                  onChange={(e) => setTagDraft(e.target.value)}
                />
                <button className="text-button" onClick={addTag} disabled={saving}>
                  Add
                </button>
                <button
                  className="text-button"
                  onClick={() => { setShowTagForm(false); setTagDraft(''); }}
                  disabled={saving}
                >
                  Cancel
                </button>
              </div>
            ) : (
              <button className="text-button" onClick={() => setShowTagForm(true)}>
                + Add Tag
              </button>
            )}
            {tags.length > 0 && (
              <ul className="manage-list">
                {paginatedTags.items.map((tag) => (
                  <li key={tag.id}>{tag.name}</li>
                ))}
              </ul>
            )}
            {paginatedTags.pageCount > 1 && <nav className="library-pagination" aria-label="Tag pages">
              <button type="button" className="text-button" disabled={paginatedTags.page === 0} onClick={() => setTagPage(paginatedTags.page - 1)}>Previous</button>
              <span aria-live="polite">Page {paginatedTags.page + 1} of {paginatedTags.pageCount}</span>
              <button type="button" className="text-button" disabled={paginatedTags.page + 1 >= paginatedTags.pageCount} onClick={() => setTagPage(paginatedTags.page + 1)}>Next</button>
            </nav>}
          </div>
        </div>
      </div>
      </>}
    </section>
  )
}

export default LibraryPage

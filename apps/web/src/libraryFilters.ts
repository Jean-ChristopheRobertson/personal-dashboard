type FilterableItem = {
  title: string
  authors: string
  notes: string | null
  status: string
  rating: number | null
  categories: string[]
  tags: string[]
  dateCompleted: string | null
  createdAt: string
}

export type LibraryFilters = {
  search: string
  author: string
  status: string
  rating: string
  category: string
  tag: string
  completedFrom: string
  completedTo: string
  sort: string
}

export function paginateItems<T>(items: T[], page: number, pageSize: number) {
  const lastPage = Math.max(0, Math.ceil(items.length / pageSize) - 1)
  const currentPage = Math.min(Math.max(0, page), lastPage)
  return {
    page: currentPage,
    pageCount: lastPage + 1,
    items: items.slice(currentPage * pageSize, (currentPage + 1) * pageSize),
  }
}

function compareOptionalText(a: string | undefined, b: string | undefined) {
  if (!a) return b ? 1 : 0
  if (!b) return -1
  return a.localeCompare(b)
}

export function filterReadingItems<T extends FilterableItem>(items: T[], filters: LibraryFilters): T[] {
  const text = filters.search.trim().toLocaleLowerCase()
  const author = filters.author.trim().toLocaleLowerCase()
  const filtered = items.filter((item) =>
    (!text || [item.title, item.authors, item.notes ?? ''].some((value) => value.toLocaleLowerCase().includes(text))) &&
    (!author || item.authors.toLocaleLowerCase().includes(author)) &&
    (!filters.status || item.status === filters.status) &&
    (!filters.rating || item.rating === Number(filters.rating)) &&
    (!filters.category || item.categories.includes(filters.category)) &&
    (!filters.tag || item.tags.includes(filters.tag)) &&
    (!filters.completedFrom || (item.dateCompleted !== null && item.dateCompleted >= filters.completedFrom)) &&
    (!filters.completedTo || (item.dateCompleted !== null && item.dateCompleted <= filters.completedTo)),
  )
  return filtered.sort((a, b) => {
    switch (filters.sort) {
      case 'title': return a.title.localeCompare(b.title)
      case 'author': return a.authors.localeCompare(b.authors)
      case 'status': return a.status.localeCompare(b.status)
      case 'rating': return (b.rating ?? 0) - (a.rating ?? 0)
      case 'category': return compareOptionalText(a.categories[0], b.categories[0])
      case 'tag': return compareOptionalText(a.tags[0], b.tags[0])
      case 'completed': return (b.dateCompleted ?? '').localeCompare(a.dateCompleted ?? '')
      default: return b.createdAt.localeCompare(a.createdAt)
    }
  })
}

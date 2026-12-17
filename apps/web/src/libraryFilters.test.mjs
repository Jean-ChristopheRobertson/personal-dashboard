import assert from 'node:assert/strict'
import test from 'node:test'
import { filterReadingItems, paginateItems } from './libraryFilters.ts'
import { publicationsForAward } from './nobelPublications.ts'

const filters = { search: '', author: '', status: '', rating: '', category: '', tag: '', completedFrom: '', completedTo: '', sort: 'recent' }
const items = [
  { title: 'Alpha', authors: 'Ada', notes: 'Quantum notes', status: 'currently_reading', rating: 5, categories: ['Science'], tags: ['Research'], dateCompleted: null, createdAt: '2026-01-02' },
  { title: 'Beta', authors: 'Bob', notes: null, status: 'completed', rating: 3, categories: ['History'], tags: [], dateCompleted: '2025-02-01', createdAt: '2026-01-01' },
]

test('combines case-insensitive search with reading filters', () => {
  assert.deepEqual(filterReadingItems(items, { ...filters, search: 'QUANTUM', author: 'ad', status: 'currently_reading', rating: '5', category: 'Science', tag: 'Research' }).map((item) => item.title), ['Alpha'])
  assert.deepEqual(filterReadingItems(items, { ...filters, search: 'quantum', tag: 'missing' }), [])
})

test('paginates filtered results and clamps a page after deletion', () => {
  const entries = Array.from({ length: 49 }, (_, index) => index)
  assert.deepEqual(paginateItems(entries, 1, 24).items, entries.slice(24, 48))
  assert.deepEqual(paginateItems(entries.slice(0, 25), 2, 24), { page: 1, pageCount: 2, items: [24] })
  assert.deepEqual(paginateItems([], 3, 24), { page: 0, pageCount: 1, items: [] })
})

test('paginates tags separately in groups of ten', () => {
  const tags = Array.from({ length: 21 }, (_, index) => `Tag ${index + 1}`)
  assert.deepEqual(paginateItems(tags, 1, 10), { page: 1, pageCount: 3, items: tags.slice(10, 20) })
  assert.deepEqual(paginateItems(tags.slice(0, 10), 2, 10), { page: 0, pageCount: 1, items: tags.slice(0, 10) })
})

test('date bounds exclude undated items and sorting keeps missing tags last', () => {
  assert.deepEqual(filterReadingItems(items, { ...filters, completedFrom: '2025-02-01', completedTo: '2025-02-01' }).map((item) => item.title), ['Beta'])
  assert.deepEqual(filterReadingItems([...items].reverse(), { ...filters, sort: 'tag' }).map((item) => item.title), ['Alpha', 'Beta'])
  assert.deepEqual(items.map((item) => item.title), ['Alpha', 'Beta'])
})

test('finds curated publications only for the matching award', () => {
  const physics = publicationsForAward('Physics', 2017)
  assert.equal(physics.length, 1)
  assert.equal(physics[0].doi, '10.1103/PhysRevLett.116.061102')
  assert.ok(physics[0].sourceUrl.startsWith('https://www.nobelprize.org/'))
  assert.ok(physics[0].freeUrl)
  assert.equal(publicationsForAward('Physiology or Medicine', 2023).length, 1)
  assert.deepEqual(publicationsForAward('Chemistry', 2017), [])
  assert.deepEqual(publicationsForAward('Physics', 2023), [])
})

# Personal Reading Library Feature - Architecture & Implementation Plan

## Executive Summary

This document outlines the architecture, data model, and phased implementation approach for the Personal Reading Library feature. The feature will integrate seamlessly with your existing personal dashboard while maintaining architectural consistency.

---

## 1. Architecture Analysis

### Current System Overview
- **Frontend**: React 19 + TypeScript + Vite (responsive, dark-mode enabled)
- **Backend**: Go microservices (task-service, weather-service, nhl-service)
- **Database**: PostgreSQL 17
- **API Pattern**: REST endpoints with `/api/v1/` prefix
- **Styling**: Custom CSS with dark-mode support (CSS variables)
- **Authentication**: None (local/trusted environment)

### Key Architectural Patterns
1. **Microservices**: Each feature has its own Go service with independent database schema
2. **Database**: Single PostgreSQL instance, shared across services
3. **Frontend Components**: Modular React components (HabitTracker, TaskTracker, App)
4. **API Routing**: Vite proxy routes services (e.g., `/tasks-api/`, `/nhl-api/`)
5. **Styling**: Component-scoped CSS with global variables
6. **Error Handling**: JSON error responses with `error` field

---

## 2. Proposed Data Model

### Core Tables

#### `book_covers` (Optional, if storing locally)
```sql
CREATE TABLE book_covers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    book_id UUID NOT NULL,
    image_url TEXT,
    local_path TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```
**Note**: Recommend using external URLs (Google Books API, OpenLibrary) instead of local storage for simplicity.

#### `books`
```sql
CREATE TABLE books (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL,
    author TEXT NOT NULL,
    isbn TEXT,
    publisher TEXT,
    publication_date DATE,
    page_count INT,
    cover_image_url TEXT,
    description TEXT,
    
    -- Reading lifecycle
    status TEXT NOT NULL DEFAULT 'want_to_read' 
        CHECK (status IN ('want_to_read', 'currently_reading', 'completed', 'abandoned')),
    date_started DATE,
    date_completed DATE,
    pages_read INT DEFAULT 0,
    
    -- Metadata
    rating INT CHECK (rating >= 1 AND rating <= 5),
    review TEXT,
    notes TEXT,
    
    -- Goodreads
    goodreads_id TEXT,
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX books_status_idx ON books(status);
CREATE INDEX books_isbn_idx ON books(isbn);
CREATE INDEX books_goodreads_idx ON books(goodreads_id);
CREATE UNIQUE INDEX books_isbn_unique_idx ON books(isbn) WHERE isbn IS NOT NULL;
```

#### `book_categories`
```sql
CREATE TABLE book_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    display_order INT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

#### `book_tags`
```sql
CREATE TABLE book_tags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

#### `book_book_categories` (many-to-many)
```sql
CREATE TABLE book_book_categories (
    book_id UUID NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES book_categories(id) ON DELETE CASCADE,
    PRIMARY KEY (book_id, category_id)
);

CREATE INDEX book_categories_category_idx ON book_book_categories(category_id);
```

#### `book_book_tags` (many-to-many)
```sql
CREATE TABLE book_book_tags (
    book_id UUID NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    tag_id UUID NOT NULL REFERENCES book_tags(id) ON DELETE CASCADE,
    PRIMARY KEY (book_id, tag_id)
);

CREATE INDEX book_tags_tag_idx ON book_book_tags(tag_id);
```

#### `nobel_laureates`
```sql
CREATE TABLE nobel_laureates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    year INT NOT NULL,
    category TEXT NOT NULL 
        CHECK (category IN ('Physics', 'Chemistry', 'Physiology or Medicine', 'Economic Sciences')),
    contribution TEXT NOT NULL,
    wikipedia_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX nobel_year_idx ON nobel_laureates(year);
CREATE INDEX nobel_category_idx ON nobel_laureates(category);
CREATE UNIQUE INDEX nobel_unique_idx ON nobel_laureates(name, year, category);
```

#### `nobel_publications`
```sql
CREATE TABLE nobel_publications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    laureate_id UUID NOT NULL REFERENCES nobel_laureates(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    authors TEXT,
    publication_date DATE,
    doi TEXT,
    url TEXT,
    abstract TEXT,
    source TEXT DEFAULT 'manual' CHECK (source IN ('manual', 'openalex', 'crossref')),
    relevance_note TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX nobel_publications_laureate_idx ON nobel_publications(laureate_id);
CREATE INDEX nobel_publications_doi_idx ON nobel_publications(doi);
```

#### `nobel_reading_list` (links nobel publications to main book list)
```sql
CREATE TABLE nobel_reading_list (
    publication_id UUID NOT NULL REFERENCES nobel_publications(id) ON DELETE CASCADE,
    book_id UUID REFERENCES books(id) ON DELETE SET NULL,
    added_to_library_at TIMESTAMPTZ,
    status TEXT DEFAULT 'not_started'
        CHECK (status IN ('not_started', 'reading', 'completed')),
    rating INT CHECK (rating >= 1 AND rating <= 5),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (publication_id, book_id) -- Allow one entry per publication
);
```

#### `goodreads_imports`
```sql
CREATE TABLE goodreads_imports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    file_name TEXT NOT NULL,
    total_records INT,
    imported_records INT,
    skipped_records INT,
    error_records INT,
    errors_json JSONB,
    imported_by TEXT,
    imported_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

## 3. API Design

### Library Service (New Go Microservice: `library-service`)

#### Books
- `GET /api/v1/books` - List books (with filtering/sorting)
- `POST /api/v1/books` - Create book
- `GET /api/v1/books/{id}` - Get book details
- `PUT /api/v1/books/{id}` - Update book
- `DELETE /api/v1/books/{id}` - Delete book
- `POST /api/v1/books/{id}/rating` - Update rating
- `POST /api/v1/books/{id}/progress` - Update reading progress

#### Stats
- `GET /api/v1/books/stats/summary` - Get overview stats
- `GET /api/v1/books/stats/by-status` - Books by status
- `GET /api/v1/books/stats/by-category` - Books by category

#### Categories & Tags
- `GET /api/v1/book-categories` - List categories
- `POST /api/v1/book-categories` - Create category
- `GET /api/v1/book-tags` - List tags
- `POST /api/v1/book-tags` - Create tag

#### Goodreads Import
- `POST /api/v1/goodreads/import-preview` - Preview import (upload CSV)
- `POST /api/v1/goodreads/import` - Execute import
- `GET /api/v1/goodreads/imports` - List import history

#### Nobel Library
- `GET /api/v1/nobel/laureates` - List Nobel laureates (filterable by year/category)
- `GET /api/v1/nobel/laureates/{id}` - Get laureate details
- `GET /api/v1/nobel/publications` - List publications
- `GET /api/v1/nobel/publications/{id}` - Get publication details
- `POST /api/v1/nobel/publications/{id}/add-to-library` - Add publication to reading list

---

## 4. Frontend Components

### New Components
1. **LibraryPage** - Main library overview
2. **BookGrid** - Display books as grid with covers
3. **BookCard** - Individual book card
4. **BookDetail** - Detailed book view
5. **BookForm** - Create/edit book
6. **GoodreadsImporter** - Upload and preview CSV
7. **NobelLibrary** - Nobel laureates browser
8. **NobelLaureateCard** - Display laureate info
9. **SearchAndFilter** - Search/filter interface

### Integration
- Add "Library" link to main navigation in `App.tsx`
- Reuse existing styling patterns (cards, forms, buttons)
- Maintain dark-mode support

---

## 5. Implementation Phases

### Phase 1: Foundation (Week 1-2)
- Create `library-service` Go microservice
- Implement database schema (books, categories, tags)
- Implement CRUD endpoints for books
- Implement category and tag management
- Create basic React components for book listing

**Deliverable**: Functional book management (add, edit, delete, view)

### Phase 2: Reading Tracking & Organization (Week 2-3)
- Add reading status tracking
- Add rating and review functionality
- Implement search and filtering
- Create statistics/overview component
- Add book lookup and metadata autofill to the reading item form:
  - Search by ISBN, DOI, or title and author; show matching editions for selection.
  - Prefill available title, authors, ISBN, DOI, page count, publication date, publisher, description, and cover URL.
  - Let the user review and edit the result before saving. Do not silently overwrite existing values; ask before replacing them.
  - Leave unavailable fields blank, and do not invent missing identifiers or a precise date when only a year is available.
  - Handle no results, partial metadata, provider errors, and rate limits; retain manual entry.
- Integrate metadata providers through `library-service`, with timeouts and caching; reuse publication lookup infrastructure where practical.

**Deliverable**: Full reading lifecycle management with organization and optional book metadata lookup

### Phase 3: Goodreads Import (Week 3-4)
- Implement CSV parsing
- Build import preview UI
- Handle duplicate detection (ISBN-based)
- Implement import logic with error handling
- Create import history

**Deliverable**: One-click Goodreads library import

Implementation: Upload a Goodreads CSV for a row-level preview before importing. Existing Goodreads ID or ISBN matches are skipped without changing library items; matches are rechecked at commit. Custom bookshelves become tags, partial publication years are retained in notes, and import summaries are recorded. Rows without identifiers cannot be reliably deduplicated.

### Phase 4: Nobel Library Foundation (Week 4-5)
- Create Nobel prize data model
- Fetch Nobel data via API (nobelprize.org)
- Create laureate browser UI
- Implement category and year filtering

**Deliverable**: Browse Nobel Prize winners and their contributions

Implementation: The Nobel Library is a separate view within Library. It fetches laureates and official motivations from the Nobel Prize API for the latest 15 award years, caches the catalogue in memory, and leaves personal reading statistics unchanged.

### Phase 5: Nobel Library Publications (Week 5-6)
- Started with a small manually curated, source-linked selection and verified free-reading links where available. Expand coverage incrementally; uncurated awards are explicitly marked.
- Integrate OpenAlex API for publication fetching
- Implement Crossref API fallback
- Create publication browser
- Link publications to reading list
- Implement reading tracking for publications
- Design reading challenges for a future phase; define goals and progress tracking before implementation.

**Deliverable**: Full Nobel Library with publication discovery and reading tracking

### Phase 6: Polish & Optimization (Week 6+)
- UI/UX refinement
- Performance optimization
- Error handling and edge cases
- Mobile responsiveness
- Caching strategies

**Deliverable**: Production-ready feature

---

## 6. External API Integrations

### Nobel Prize API
- **Endpoint**: https://www.nobelprize.org/about/developer-zone-2/
- **Data**: Laureates, years, categories, contributions
- **Rate Limit**: Generous (not publicly specified)
- **Cost**: Free

### OpenAlex API
- **Endpoint**: https://api.openalex.org/
- **Data**: Publications, DOIs, authors, citations
- **Rate Limit**: 10,000 requests/day for anonymous users
- **Cost**: Free

### Crossref API
- **Endpoint**: https://www.crossref.org/documentation/retrieve-metadata/rest-api/
- **Data**: Publication metadata, DOIs
- **Rate Limit**: Polite user-agent can make unlimited requests
- **Cost**: Free

### Book metadata lookup
- **Candidates**: Open Library and Google Books for book editions and covers; Crossref for DOI-based publication metadata.
- **Provider selection**: Verify current access requirements, quotas, and metadata coverage during implementation.
- **Data quality**: ISBN, publisher, page count, and publication date can vary by edition; DOI and other fields may be unavailable.

---

## 7. Key Design Decisions

### 1. External Image URLs vs Local Storage
**Decision**: Use external URLs (Google Books, OpenLibrary)
- **Reason**: Simplifies storage, avoids large image files in DB
- **Trade-off**: Dependency on external services

### 2. Single Service vs Multiple Services
**Decision**: Single `library-service` for all reading-related features
- **Reason**: Cohesive domain, easier to maintain
- **Trade-off**: Nobel Library could be separate, but coupling is minimal

### 3. Goodreads CSV Import Strategy
**Decision**: Use ISBN for duplicate detection, preserve all metadata
- **Reason**: Most reliable deduplication method
- **Trade-off**: Some books may lack ISBNs

### 4. Nobel Publication Fetching
**Decision**: Semi-automated via OpenAlex/Crossref with manual curation
- **Reason**: Automated fetching is imperfect; manual review ensures quality
- **Trade-off**: Requires initial data entry effort

### 5. Reading Status for Nobel Publications
**Decision**: Store separately from books; allow saving to main library
- **Reason**: Maintains separation of concerns, allows flexible workflow
- **Trade-off**: Some denormalization, but clearer semantics

---

## 8. Tech Stack Summary

| Layer | Technology | Rationale |
|-------|-----------|-----------|
| Frontend | React 19 + TypeScript | Existing stack |
| Styling | CSS + variables | Existing pattern |
| Backend | Go | Existing stack |
| Database | PostgreSQL | Existing database |
| APIs | REST | Existing pattern |
| External APIs | nobelprize.org, OpenAlex, Crossref | Public, free, reliable |
| Image Storage | External URLs | Simplicity, cost |

---

## 9. Success Criteria

✅ **Phase 1**: Can add, edit, delete, view books with metadata
✅ **Phase 2**: Can track reading status, rate, search, filter
✅ **Phase 3**: Can import Goodreads CSV with duplicate handling
✅ **Phase 4**: Can browse Nobel Prize winners by category/year
✅ **Phase 5**: Can discover and save publications to reading list
✅ **Phase 6**: Mobile-responsive, performant, polished UI

---

## 10. Testing Strategy

- **Unit Tests**: Go service handlers and database queries
- **Integration Tests**: API endpoints with database
- **Component Tests**: React component rendering and interactions
- **E2E Tests**: Full feature workflows (import, search, tracking)

---

## 11. Next Steps

1. **Review this plan** with feedback
2. **Begin Phase 1**: Create library-service skeleton
3. **Implement book schema and CRUD endpoints**
4. **Build frontend components for book listing**
5. **Iterate through phases incrementally**


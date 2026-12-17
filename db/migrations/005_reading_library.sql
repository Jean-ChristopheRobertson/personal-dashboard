-- Reading library tables supporting books, articles, and papers

CREATE TABLE IF NOT EXISTS reading_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Type: book, article, paper, etc.
    item_type TEXT NOT NULL CHECK (item_type IN ('book', 'article', 'paper')),
    
    -- Core metadata
    title TEXT NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 500),
    authors TEXT NOT NULL CHECK (length(trim(authors)) >= 1),
    description TEXT DEFAULT '' CHECK (length(description) <= 5000),
    
    -- Publication info
    publisher TEXT,
    publication_date DATE,
    isbn TEXT,
    doi TEXT,
    url TEXT,
    
    -- Physical properties (pages for books, relevant for articles/papers)
    page_count INT,
    pages_read INT DEFAULT 0 CHECK (pages_read >= 0),
    
    -- Imagery
    cover_image_url TEXT,
    
    -- Reading lifecycle
    status TEXT NOT NULL DEFAULT 'want_to_read' 
        CHECK (status IN ('want_to_read', 'currently_reading', 'completed', 'abandoned')),
    date_started DATE,
    date_completed DATE,
    
    -- Personal metadata
    rating INT CHECK (rating IS NULL OR (rating >= 1 AND rating <= 5)),
    review TEXT CHECK (length(review) <= 10000),
    notes TEXT CHECK (length(notes) <= 10000),
    
    -- External references
    goodreads_id TEXT,
    openalex_id TEXT,
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS reading_items_status_idx
    ON reading_items(status);
CREATE INDEX IF NOT EXISTS reading_items_item_type_idx
    ON reading_items(item_type);
CREATE INDEX IF NOT EXISTS reading_items_isbn_idx
    ON reading_items(isbn) WHERE isbn IS NOT NULL;
CREATE INDEX IF NOT EXISTS reading_items_doi_idx
    ON reading_items(doi) WHERE doi IS NOT NULL;
CREATE INDEX IF NOT EXISTS reading_items_goodreads_idx
    ON reading_items(goodreads_id) WHERE goodreads_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS reading_items_openalex_idx
    ON reading_items(openalex_id) WHERE openalex_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS reading_items_created_at_idx
    ON reading_items(created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS reading_items_isbn_unique_idx
    ON reading_items(isbn) WHERE isbn IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS reading_items_doi_unique_idx
    ON reading_items(doi) WHERE doi IS NOT NULL;

-- Categories (e.g., Science, Fiction, Philosophy)
CREATE TABLE IF NOT EXISTS reading_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE CHECK (length(trim(name)) BETWEEN 1 AND 100),
    display_order INT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS reading_categories_name_idx
    ON reading_categories(lower(name));

-- Tags (user-defined, e.g., "favorite", "research", "technical")
CREATE TABLE IF NOT EXISTS reading_tags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE CHECK (length(trim(name)) BETWEEN 1 AND 100),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS reading_tags_name_idx
    ON reading_tags(lower(name));

-- Many-to-many: reading items to categories
CREATE TABLE IF NOT EXISTS reading_item_categories (
    reading_item_id UUID NOT NULL REFERENCES reading_items(id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES reading_categories(id) ON DELETE CASCADE,
    PRIMARY KEY (reading_item_id, category_id)
);

CREATE INDEX IF NOT EXISTS reading_item_categories_category_idx
    ON reading_item_categories(category_id);

-- Many-to-many: reading items to tags
CREATE TABLE IF NOT EXISTS reading_item_tags (
    reading_item_id UUID NOT NULL REFERENCES reading_items(id) ON DELETE CASCADE,
    tag_id UUID NOT NULL REFERENCES reading_tags(id) ON DELETE CASCADE,
    PRIMARY KEY (reading_item_id, tag_id)
);

CREATE INDEX IF NOT EXISTS reading_item_tags_tag_idx
    ON reading_item_tags(tag_id);

-- Nobel Prize infrastructure (for phase 4-5)
CREATE TABLE IF NOT EXISTS nobel_laureates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    year INT NOT NULL,
    category TEXT NOT NULL 
        CHECK (category IN ('Physics', 'Chemistry', 'Physiology or Medicine', 'Economic Sciences')),
    contribution TEXT NOT NULL,
    wikipedia_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS nobel_laureates_year_idx
    ON nobel_laureates(year);
CREATE INDEX IF NOT EXISTS nobel_laureates_category_idx
    ON nobel_laureates(category);
CREATE UNIQUE INDEX IF NOT EXISTS nobel_laureates_unique_idx
    ON nobel_laureates(name, year, category);

-- Nobel publications (papers associated with laureates)
CREATE TABLE IF NOT EXISTS nobel_publications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    laureate_id UUID NOT NULL REFERENCES nobel_laureates(id) ON DELETE CASCADE,
    reading_item_id UUID REFERENCES reading_items(id) ON DELETE SET NULL,
    title TEXT NOT NULL,
    authors TEXT,
    publication_date DATE,
    doi TEXT,
    url TEXT,
    abstract TEXT CHECK (length(abstract) <= 10000),
    source TEXT DEFAULT 'manual' CHECK (source IN ('manual', 'openalex', 'crossref')),
    relevance_note TEXT CHECK (length(relevance_note) <= 1000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS nobel_publications_laureate_idx
    ON nobel_publications(laureate_id);
CREATE INDEX IF NOT EXISTS nobel_publications_reading_item_idx
    ON nobel_publications(reading_item_id);
CREATE INDEX IF NOT EXISTS nobel_publications_doi_idx
    ON nobel_publications(doi) WHERE doi IS NOT NULL;

-- Goodreads import history
CREATE TABLE IF NOT EXISTS goodreads_imports (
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

CREATE INDEX IF NOT EXISTS goodreads_imports_imported_at_idx
    ON goodreads_imports(imported_at DESC);

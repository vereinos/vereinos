-- S1c: imports of money donations from a CSV file. Only the SHA-256 of
-- the raw file is kept, to refuse the same file twice; the file itself is
-- never stored. A row goes with the last donation that names it
-- (donations.import_id; the daily run, store.PurgeImports).
CREATE TABLE imports (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	file_sha256 TEXT NOT NULL UNIQUE CHECK (length(file_sha256) = 64 AND file_sha256 NOT GLOB '*[^0-9a-f]*'),
	row_count INTEGER NOT NULL CHECK (row_count BETWEEN 1 AND 5000),
	created_by_sub TEXT,
	created_at TEXT NOT NULL
) STRICT;
CREATE INDEX imports_created_by_sub ON imports (created_by_sub) WHERE created_by_sub IS NOT NULL;

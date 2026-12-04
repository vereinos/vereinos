-- F1c: imports of old records from a CSV file. Only the SHA-256 of the
-- raw file and counts are kept, to refuse the same file twice in a year
-- and to prove who imported when; the file itself is never stored. A row
-- never changes; the purge run deletes it after retain_until (31.12. of
-- the year + 10, as its entries) once no entry names it
-- (entries.import_id, store.PurgeRecords).
CREATE TABLE imports (
	id TEXT PRIMARY KEY CHECK (length(id) = 36),
	year INTEGER NOT NULL REFERENCES fiscal_years (year),
	file_sha256 TEXT NOT NULL CHECK (length(file_sha256) = 64 AND file_sha256 NOT GLOB '*[^0-9a-f]*'),
	row_count INTEGER NOT NULL CHECK (row_count BETWEEN 1 AND 5000),
	entry_count INTEGER NOT NULL CHECK (entry_count BETWEEN 1 AND 10000),
	skipped_count INTEGER NOT NULL CHECK (skipped_count BETWEEN 0 AND row_count),
	created_by_sub TEXT,
	created_at TEXT NOT NULL,
	retain_until TEXT NOT NULL CHECK (date(retain_until) IS retain_until),
	UNIQUE (year, file_sha256)
) STRICT;
CREATE INDEX imports_created_by_sub ON imports (created_by_sub) WHERE created_by_sub IS NOT NULL;

CREATE TRIGGER imports_immutable BEFORE UPDATE ON imports
BEGIN
	SELECT RAISE(ABORT, 'imports are immutable');
END;

CREATE TRIGGER imports_retained BEFORE DELETE ON imports
WHEN OLD.retain_until >= date('now') OR EXISTS (SELECT 1 FROM entries WHERE import_id = OLD.id)
BEGIN
	SELECT RAISE(ABORT, 'import is retained');
END;

-- Second line behind Go: no import into a year that is not open.
CREATE TRIGGER imports_year_open BEFORE INSERT ON imports
WHEN (SELECT state FROM fiscal_years WHERE year = NEW.year) IS NOT 'OPEN'
BEGIN
	SELECT RAISE(ABORT, 'the fiscal year is not open');
END;


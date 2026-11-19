-- Containers (Gebinde): a jar type is now any container honey is filled
-- into: jar, bucket, hobbock, plastic bottle or other, up to 40 kg.
-- jar type = container (Gebinde); tables, routes and JSON keep the
-- names of Stockkarte.
--
-- SQLite cannot change a CHECK, so jar_types is rebuilt by the
-- twelve-step procedure (sqlite.org/lang_altertable.html, section 7).
-- The migration runs with foreign keys off (store.migrate), so dropping
-- the old table neither deletes jar_type_parts nor sets the jar type of
-- finished goods to NULL; foreign_key_check runs before the commit. Ids
-- stay, existing rows become jars.
CREATE TABLE jar_types_new (
	id            TEXT PRIMARY KEY,
	owner_sub     TEXT NOT NULL,
	name          TEXT NOT NULL,
	fill_weight_g INTEGER NOT NULL CHECK (fill_weight_g BETWEEN 10 AND 40000),
	archived      INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
	created_at    TEXT NOT NULL,
	updated_at    TEXT NOT NULL,
	kind          TEXT NOT NULL DEFAULT 'jar' CHECK (kind IN ('jar', 'bucket', 'hobbock', 'bottle', 'other')),
	UNIQUE (owner_sub, name)
) STRICT;

INSERT INTO jar_types_new (id, owner_sub, name, fill_weight_g, archived, created_at, updated_at, kind)
	SELECT id, owner_sub, name, fill_weight_g, archived, created_at, updated_at, 'jar' FROM jar_types;

DROP TABLE jar_types;

ALTER TABLE jar_types_new RENAME TO jar_types;

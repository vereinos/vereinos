-- Batch inspections (Sammel-Durchsichten) and quick checks
-- (Schnellkontrollen), modelled on BatchInspection, BatchInspectionHive and
-- QuickCheck of Stockkarte.
--
-- A batch inspection is a queue of hives of one apiary to inspect in one
-- go. It has no creator, as in Stockkarte; its name is free text.
CREATE TABLE batch_inspections (
	id           TEXT PRIMARY KEY,
	apiary_id    TEXT NOT NULL REFERENCES apiaries (id) ON DELETE CASCADE,
	name         TEXT NOT NULL,
	status       TEXT NOT NULL CHECK (status IN ('DRAFT', 'IN_PROGRESS', 'COMPLETED', 'CANCELLED')),
	started_at   TEXT,
	completed_at TEXT,
	created_at   TEXT NOT NULL,
	updated_at   TEXT NOT NULL
) STRICT;

CREATE INDEX batch_inspections_apiary_status ON batch_inspections (apiary_id, status);

-- One hive in the queue of a batch inspection. inspection_id is the
-- inspection made for it; deleting that inspection leaves the entry.
CREATE TABLE batch_inspection_hives (
	id                  TEXT PRIMARY KEY,
	batch_inspection_id TEXT NOT NULL REFERENCES batch_inspections (id) ON DELETE CASCADE,
	hive_id             TEXT NOT NULL REFERENCES hives (id) ON DELETE CASCADE,
	order_index         INTEGER NOT NULL CHECK (order_index >= 0),
	status              TEXT NOT NULL CHECK (status IN ('PENDING', 'COMPLETED', 'CANCELLED')),
	inspection_id       TEXT UNIQUE REFERENCES inspections (id) ON DELETE SET NULL,
	completed_at        TEXT,
	skipped_count       INTEGER NOT NULL DEFAULT 0 CHECK (skipped_count >= 0),
	UNIQUE (batch_inspection_id, hive_id)
) STRICT;

CREATE INDEX batch_inspection_hives_queue ON batch_inspection_hives (batch_inspection_id, status, order_index);
-- For the cascade from hives and the move of a hive.
CREATE INDEX batch_inspection_hives_hive ON batch_inspection_hives (hive_id);

-- A short observation in passing, at an apiary or one of its hives.
-- apiary_id is that of the hive while it has one. tags is a JSON list of
-- observation codes. created_by_sub is the pairwise subject of whoever
-- created it, never a name; it is set to NULL as for inspections.
CREATE TABLE quick_checks (
	id             TEXT PRIMARY KEY,
	apiary_id      TEXT NOT NULL REFERENCES apiaries (id) ON DELETE CASCADE,
	hive_id        TEXT REFERENCES hives (id) ON DELETE CASCADE,
	date           TEXT NOT NULL,
	note           TEXT,
	tags           TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(tags)),
	created_by_sub TEXT,
	created_at     TEXT NOT NULL,
	updated_at     TEXT NOT NULL
) STRICT;

CREATE INDEX quick_checks_hive_date ON quick_checks (hive_id, date);
CREATE INDEX quick_checks_apiary_date ON quick_checks (apiary_id, date);
CREATE INDEX quick_checks_created_by ON quick_checks (created_by_sub);

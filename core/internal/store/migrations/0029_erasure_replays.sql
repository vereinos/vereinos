-- Erasures to carry out again after a restore of the core
-- (docs/datenschutz/loeschung.md, docs/backup.md): `vos-core backup
-- restore` copies every member.erase and account.delete that the replaced
-- database recorded after the backup was made. The core works the table
-- off at its next start, before the erasure worker runs; a row goes as
-- soon as its target is erased (erasure.Service.EnqueueTx) or found gone.
-- Purpose: enforcement of the erasure; kept until it is done. Only kind
-- and id, no names.

CREATE TABLE erasure_replays (
	target_type TEXT NOT NULL CHECK (target_type IN ('account', 'member')),
	target_id   TEXT NOT NULL CHECK (length(target_id) BETWEEN 1 AND 64),
	-- RFC 3339, UTC: when the replaced database recorded the deletion.
	deleted_at  TEXT NOT NULL CHECK (deleted_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z'),
	PRIMARY KEY (target_type, target_id)
) STRICT;

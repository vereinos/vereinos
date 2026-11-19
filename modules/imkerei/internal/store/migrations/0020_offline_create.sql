-- Actions of their own and harvest drafts made without network
-- (offline queue): the client_id the browser gave the entry, so a repeat
-- finds the record written then, and client_hash, the fingerprint of the
-- request, to tell a repeat from other content under the same client_id.
-- An action's client_id is unique per author, a harvest's per apiary: a
-- harvest stores no author. Both go with their record.
ALTER TABLE actions ADD COLUMN client_id TEXT;
ALTER TABLE actions ADD COLUMN client_hash TEXT CHECK ((client_id IS NULL) = (client_hash IS NULL));

CREATE UNIQUE INDEX actions_client ON actions (created_by_sub, client_id) WHERE client_id IS NOT NULL;

ALTER TABLE harvests ADD COLUMN client_id TEXT;
ALTER TABLE harvests ADD COLUMN client_hash TEXT CHECK ((client_id IS NULL) = (client_hash IS NULL));

CREATE UNIQUE INDEX harvests_client ON harvests (apiary_id, client_id) WHERE client_id IS NOT NULL;

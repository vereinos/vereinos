-- Helpers of an apiary (ApiaryMember of Stockkarte). member_sub is the
-- pairwise subject of the helper, never a display name: names come from
-- the member directory of the core at run time and are not stored.
-- missing_since is set when the subject is no longer in the directory; the
-- share stops counting at once and the row goes 30 days later.
CREATE TABLE apiary_members (
	id            TEXT PRIMARY KEY,
	apiary_id     TEXT NOT NULL REFERENCES apiaries (id) ON DELETE CASCADE,
	member_sub    TEXT NOT NULL,
	role          TEXT NOT NULL CHECK (role IN ('EDITOR', 'VIEWER')),
	-- Always ACTIVE: helpers are added from the directory, there are no
	-- invitations to accept. The column keeps the form of Stockkarte.
	status        TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status = 'ACTIVE'),
	joined_at     TEXT NOT NULL,
	missing_since TEXT,
	UNIQUE (apiary_id, member_sub)
) STRICT;

CREATE INDEX apiary_members_member ON apiary_members (member_sub);

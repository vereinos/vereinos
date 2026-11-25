-- S4b-iii: the state of the setup wizard for the whole club
-- (provides.setup, vos-setup.v1). One row at most; without it the state is
-- open. No account, no personal data. The progress of the wizard is not
-- stored: it comes from the data (Store.Setup).
CREATE TABLE setup (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	state TEXT NOT NULL CHECK (state IN ('open', 'later', 'dismissed', 'done')),
	updated_at TEXT NOT NULL
) STRICT;

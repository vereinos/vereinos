-- B4b-ii: the state of the setup wizard for the whole club (provides.setup,
-- vos-setup.v1). One row at most; without it the state is open. No account,
-- no personal data. The progress of the wizard is not stored: it comes
-- from the data (Store.Setup).
CREATE TABLE setup (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	state TEXT NOT NULL CHECK (state IN ('open', 'later', 'dismissed', 'done')),
	updated_at TEXT NOT NULL
) STRICT;

-- When PUT /api/settings saved the settings last: the row of settings also
-- appears with the defaults when the data key is checked or the creditor
-- saved, so its presence does not tell that someone chose them. Settings
-- that differ from the defaults or have a prefix were saved before.
ALTER TABLE settings ADD COLUMN saved_at TEXT;
UPDATE settings SET saved_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
	WHERE mandate_prefix IS NOT NULL OR proration <> 'MONTHS' OR lead_days <> 2 OR prenotice_days <> 14;

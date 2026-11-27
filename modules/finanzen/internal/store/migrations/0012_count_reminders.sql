-- F3a-ii: reminders to count a cash box (docs/finanzen-verfahren.md,
-- section 11, R3-h). A row means the core took the reminder of the
-- account for the occasion and day (every role answered 202); the daily
-- run sends nothing for it again. No person: only the account, the
-- occasion and days. The daily run deletes a row one year after sent_at.
CREATE TABLE count_reminders (
	account_id TEXT NOT NULL REFERENCES accounts (id),
	-- LEDGER: 31 days without a count; TILL: an open till with entries on
	-- an uncounted day; YEAR_END: count by December 31st.
	occasion TEXT NOT NULL CHECK (occasion IN ('LEDGER', 'TILL', 'YEAR_END')),
	-- The day the reminder is for (the 31st day, the uncounted day, the
	-- 31st of December).
	due_on TEXT NOT NULL CHECK (date(due_on) IS due_on),
	sent_at TEXT NOT NULL,
	PRIMARY KEY (account_id, occasion, due_on)
) STRICT, WITHOUT ROWID;
CREATE INDEX count_reminders_sent_at ON count_reminders (sent_at);

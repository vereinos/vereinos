-- Member details, part 1 (docs/mitglieder.md, "Angaben zu Mitgliedern"):
-- optional fields of a member. Every field is off until the administration
-- turns it on (member_field_config); turning it off empties the column of
-- every member at once. All are NULL while not given and are erased with
-- the member (member_retention_years after the year of leaving, or on
-- request). Purpose and legal basis are in docs/datenschutz/mitglieder-angaben.md.

-- Membership number the club gives (1–20 letters, digits, "-", ".", "/"),
-- to find the member in lists and on paper.
ALTER TABLE members ADD COLUMN member_number TEXT
	CHECK (member_number IS NULL OR (length(member_number) BETWEEN 1 AND 20 AND member_number NOT GLOB '*[^A-Za-z0-9./-]*'));
-- E-mail address, to invite the member and to send club mail. Exactly one
-- "@", no white space or control characters, domain in lower case.
ALTER TABLE members ADD COLUMN email TEXT
	CHECK (email IS NULL OR (length(email) BETWEEN 3 AND 254
		AND instr(email, '@') > 1 AND instr(email, '@') < length(email)
		AND instr(substr(email, instr(email, '@') + 1), '@') = 0
		AND email NOT GLOB ('*[' || char(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 127) || ']*')
		AND substr(email, instr(email, '@') + 1) = lower(substr(email, instr(email, '@') + 1))));
-- Phone number, to reach the member (digits, spaces, "+-/()").
ALTER TABLE members ADD COLUMN phone TEXT
	CHECK (phone IS NULL OR (length(phone) BETWEEN 1 AND 30 AND phone GLOB '*[0-9]*' AND phone NOT GLOB '*[^0-9 +/()-]*'));
-- Postal address: street with house number, postal code, city and country
-- (ISO 3166-1 alpha-2), for letters to the member.
ALTER TABLE members ADD COLUMN street TEXT
	CHECK (street IS NULL OR length(street) BETWEEN 1 AND 100);
ALTER TABLE members ADD COLUMN postal_code TEXT
	CHECK (postal_code IS NULL OR (length(postal_code) BETWEEN 1 AND 10 AND postal_code NOT GLOB '*[^A-Za-z0-9 -]*'));
ALTER TABLE members ADD COLUMN city TEXT
	CHECK (city IS NULL OR length(city) BETWEEN 1 AND 100);
ALTER TABLE members ADD COLUMN country TEXT
	CHECK (country IS NULL OR country GLOB '[A-Z][A-Z]');
-- Date of birth (YYYY-MM-DD), not after the joining date: youth groups and
-- honours. Only with the right core.members.birthdate.
ALTER TABLE members ADD COLUMN birth_date TEXT
	CHECK (birth_date IS NULL OR (birth_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]' AND birth_date <= joined_on));

-- A membership number belongs to one member; "a-1" and "A-1" are the same.
CREATE UNIQUE INDEX members_member_number ON members (member_number COLLATE NOCASE) WHERE member_number IS NOT NULL;

-- Which optional fields the club uses, and the state of the hint "Which
-- details does your club need?" on the member list. One row.
CREATE TABLE member_field_config (
	id         INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
	-- Turned-on fields, sorted and separated by commas; empty: none.
	fields     TEXT NOT NULL DEFAULT '' CHECK (length(fields) <= 200 AND fields NOT GLOB '*[^a-z_,]*'),
	wizard     TEXT NOT NULL DEFAULT 'open' CHECK (wizard IN ('open', 'later', 'dismissed', 'done')),
	-- Last change (RFC 3339, UTC); NULL while never changed.
	updated_at TEXT
) STRICT;

INSERT INTO member_field_config (id) VALUES (1);

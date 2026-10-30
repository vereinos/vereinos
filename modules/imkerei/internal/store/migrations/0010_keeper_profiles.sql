-- Keeper data of a person for the head of its medicine record (Art. 108
-- Regulation (EU) 2019/6): name, address and registration number, each
-- optional. A row with no value is deleted, so a row always holds one.
-- The data is not held with the medicine record: Art. 108(2) does not ask
-- for it as an entry.
CREATE TABLE keeper_profiles (
	owner_sub           TEXT PRIMARY KEY,
	name                TEXT CHECK (name IS NULL OR length(name) BETWEEN 1 AND 200),
	address             TEXT CHECK (address IS NULL OR length(address) BETWEEN 1 AND 500),
	registration_number TEXT CHECK (registration_number IS NULL OR length(registration_number) BETWEEN 1 AND 50),
	updated_at          TEXT NOT NULL,
	CHECK (name IS NOT NULL OR address IS NOT NULL OR registration_number IS NOT NULL)
) STRICT;

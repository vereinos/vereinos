-- The accounts of the DATEV export of a keeper (3e-iii). Without a row the
-- defaults of SKR03 hold, unconfirmed. Accounts are 4 digits (Sachkonten-
-- länge 4); advisor and client number go into the header of the file.
CREATE TABLE datev_settings (
	owner_sub      TEXT PRIMARY KEY,
	chart          TEXT NOT NULL CHECK (chart IN ('SKR03', 'SKR04')),
	cash           TEXT NOT NULL CHECK (length(cash) = 4 AND cash NOT GLOB '*[^0-9]*'),
	bank           TEXT NOT NULL CHECK (length(bank) = 4 AND bank NOT GLOB '*[^0-9]*'),
	revenue_0      TEXT NOT NULL CHECK (length(revenue_0) = 4 AND revenue_0 NOT GLOB '*[^0-9]*'),
	revenue_7      TEXT NOT NULL CHECK (length(revenue_7) = 4 AND revenue_7 NOT GLOB '*[^0-9]*'),
	revenue_19     TEXT NOT NULL CHECK (length(revenue_19) = 4 AND revenue_19 NOT GLOB '*[^0-9]*'),
	advisor_number INTEGER CHECK (advisor_number BETWEEN 1001 AND 9999999),
	client_number  INTEGER CHECK (client_number BETWEEN 1 AND 99999),
	confirmed      INTEGER NOT NULL DEFAULT 0 CHECK (confirmed IN (0, 1)),
	updated_at     TEXT NOT NULL
) STRICT;

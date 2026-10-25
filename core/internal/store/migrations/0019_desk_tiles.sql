-- Tiles of the desk (start page) per account: which module tiles an
-- account hides and in which order it sees them (docs/schreibtisch.md).
-- A personal display setting: only the account UUID, module IDs, the
-- order and the hidden flag; gone with the account
-- (docs/datenschutz/anmeldung.md).

CREATE TABLE desk_tiles (
	account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
	-- ID of the tile, for now the module ID; the pattern of desk.Item.ID.
	tile_id    TEXT NOT NULL CHECK (length(tile_id) BETWEEN 1 AND 64
		AND tile_id NOT GLOB '*[^a-z0-9.-]*'
		AND substr(tile_id, 1, 1) GLOB '[a-z0-9]'),
	-- Place in the list of the account, from 0.
	position   INTEGER NOT NULL CHECK (position >= 0),
	hidden     INTEGER NOT NULL CHECK (hidden IN (0, 1)),
	PRIMARY KEY (account_id, tile_id)
) STRICT;

-- Creators of inspections at apiaries of others who are missing from the
-- member directory. missing_since is when that was first seen; 30 days
-- later, once no share of the subject is left, its link to those
-- inspections goes (created_by_sub = NULL). The row goes when the subject
-- is back, has nothing left to unlink or is erased.
CREATE TABLE missing_authors (
	sub           TEXT PRIMARY KEY,
	missing_since TEXT NOT NULL
) STRICT;

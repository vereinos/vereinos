-- The action id of the last skip of an entry of a batch inspection, given
-- by the client, so that a repeated skip changes nothing. Only the last one
-- is kept: the offline queue sends in order and repeats only commands that
-- were not answered. A random id without a person behind it.
ALTER TABLE batch_inspection_hives ADD COLUMN last_skip_id TEXT;

-- A skip looks its action id up among all entries.
CREATE UNIQUE INDEX batch_inspection_hives_last_skip ON batch_inspection_hives (last_skip_id) WHERE last_skip_id IS NOT NULL;

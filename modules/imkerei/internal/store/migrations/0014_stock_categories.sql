-- Working material next to veterinary medicines (FEED, SUPPLIES,
-- PACKAGING, OTHER). A FEED item may count one feed type of its person:
-- feedings of that type book their amount on it. feed_type_id names a
-- built-in id or a row of user_feed_types, like feeding_actions.feed_type_id,
-- so it has no foreign key: the module sets it to NULL when the feed type
-- is deleted and when the item is archived.
ALTER TABLE stock_items ADD COLUMN feed_type_id TEXT;

CREATE INDEX stock_items_feed_type ON stock_items (feed_type_id);
CREATE UNIQUE INDEX stock_items_owner_feed_type ON stock_items (owner_sub, feed_type_id) WHERE feed_type_id IS NOT NULL;

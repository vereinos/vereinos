-- S3-i: gifts in kind from private assets (Sachspende, § 10b Abs. 3 EStG,
-- § 50 EStDV; docs/konzept-spenden.md, Prüfpunkt R7). Only additions:
-- donations.kind knows IN_KIND since 0002, receipts.kind SINGLE_IN_KIND
-- since 0004; donations.method of a gift in kind is always OTHER.

-- The details of a gift in kind (one row per donation of kind IN_KIND
-- that is not a cancellation). details_enc is AES-256-GCM of the JSON
-- {description, age, condition, valuation_note} (HKDF purpose "spenden in
-- kind enc v1", additional data "in_kind_details.details:" ||
-- donation_id). The answers stay in plain text: they decide whether a
-- receipt goes. retain_until is that of the donation and grows with it.
CREATE TABLE in_kind_details (
	donation_id TEXT PRIMARY KEY REFERENCES donations (id),
	details_enc BLOB NOT NULL CHECK (length(details_enc) BETWEEN 29 AND 8192),
	business_assets INTEGER NOT NULL CHECK (business_assets IN (0, 1)),
	held_under_year INTEGER NOT NULL CHECK (held_under_year IN (0, 1)),
	purchase_price_cents INTEGER CHECK (purchase_price_cents IS NULL OR purchase_price_cents BETWEEN 1 AND 999999999),
	valuation_basis TEXT NOT NULL CHECK (valuation_basis IN ('INVOICE', 'COMPARISON', 'APPRAISAL', 'OTHER')),
	valuation_present INTEGER NOT NULL CHECK (valuation_present IN (0, 1)),
	-- Time and use are no donation (§ 10b Abs. 3 S. 1 EStG): only 1.
	not_service INTEGER NOT NULL CHECK (not_service = 1),
	retain_until TEXT NOT NULL CHECK (retain_until GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]' AND date(retain_until) = retain_until),
	CHECK (held_under_year = 0 OR purchase_price_cents IS NOT NULL)
) STRICT;
CREATE INDEX in_kind_details_retain_until ON in_kind_details (retain_until);

-- Details go with an original gift in kind of the same period; held less
-- than a year, its value is at most the purchase price (R7-d).
CREATE TRIGGER in_kind_details_donation BEFORE INSERT ON in_kind_details
WHEN NOT EXISTS (SELECT 1 FROM donations d WHERE d.id = NEW.donation_id AND d.kind = 'IN_KIND' AND d.cancels_id IS NULL
	AND d.retain_until = NEW.retain_until AND (NEW.held_under_year = 0 OR d.amount_cents <= NEW.purchase_price_cents))
BEGIN
	SELECT RAISE(ABORT, 'in kind details do not match their donation');
END;

-- Only retain_until may be extended, never shortened (§ 50 Abs. 7 EStDV).
CREATE TRIGGER in_kind_details_immutable BEFORE UPDATE ON in_kind_details
WHEN NEW.donation_id IS NOT OLD.donation_id OR NEW.details_enc IS NOT OLD.details_enc OR NEW.business_assets IS NOT OLD.business_assets
	OR NEW.held_under_year IS NOT OLD.held_under_year OR NEW.purchase_price_cents IS NOT OLD.purchase_price_cents
	OR NEW.valuation_basis IS NOT OLD.valuation_basis OR NEW.valuation_present IS NOT OLD.valuation_present
	OR NEW.not_service IS NOT OLD.not_service OR NEW.retain_until < OLD.retain_until
BEGIN
	SELECT RAISE(ABORT, 'in kind details are immutable');
END;

-- By the clock of the database (UTC), as donations_retained.
CREATE TRIGGER in_kind_details_retained BEFORE DELETE ON in_kind_details
WHEN OLD.retain_until >= date('now')
BEGIN
	SELECT RAISE(ABORT, 'in kind details are retained');
END;

-- A donation goes only after its details (store.PurgeDonations).
CREATE TRIGGER donations_in_use BEFORE DELETE ON donations
WHEN EXISTS (SELECT 1 FROM in_kind_details WHERE donation_id = OLD.id)
BEGIN
	SELECT RAISE(ABORT, 'donation has in kind details');
END;

-- A receipt extends the period of its donation: the details follow.
CREATE TRIGGER in_kind_details_period AFTER UPDATE OF retain_until ON donations
WHEN NEW.retain_until > OLD.retain_until
BEGIN
	UPDATE in_kind_details SET retain_until = NEW.retain_until WHERE donation_id = NEW.id AND retain_until < NEW.retain_until;
END;

-- The simplified proof needs a payment through a bank (§ 50 Abs. 4 S. 1
-- Nr. 2 EStDV): money only (R7-f).
CREATE TRIGGER simple_proofs_money BEFORE INSERT ON simple_proofs
WHEN NOT EXISTS (SELECT 1 FROM donations WHERE id = NEW.donation_id AND kind = 'MONEY')
BEGIN
	SELECT RAISE(ABORT, 'simple proofs are for money');
END;

-- A receipt over a gift in kind names only that, every other receipt no
-- gift in kind (R7-f: never in a collective receipt).
CREATE TRIGGER receipt_items_kind BEFORE INSERT ON receipt_items
WHEN NOT EXISTS (SELECT 1 FROM receipts r, donations d WHERE r.id = NEW.receipt_id AND d.id = NEW.donation_id
	AND (r.kind = 'SINGLE_IN_KIND') = (d.kind = 'IN_KIND'))
BEGIN
	SELECT RAISE(ABORT, 'receipt kind does not match its donation');
END;

-- Tamper-evident audit log (package core/internal/audit, chain.go).
-- Every entry carries an HMAC over its content and the MAC of its
-- predecessor; the key is derived from core.key and never stored here.
-- Entries from before this migration keep mac = '': UPDATE is blocked and
-- SQL does not know the key. They leave with the retention.
ALTER TABLE audit_log ADD COLUMN mac TEXT NOT NULL DEFAULT ''
	CHECK (mac = '' OR (length(mac) = 64 AND mac NOT GLOB '*[^0-9a-f]*'));

-- Access requests (GDPR Art. 15) ask actor_id = ? OR target_id = ?; the
-- composite index (target_type, target_id) cannot serve target_id alone.
CREATE INDEX audit_log_target_id ON audit_log (target_id);

-- Once the chain has begun, an entry without MAC would be a gap nobody
-- could verify.
CREATE TRIGGER audit_log_mac_required
BEFORE INSERT ON audit_log
WHEN NEW.mac = '' AND EXISTS (SELECT 1 FROM audit_log WHERE mac <> '')
BEGIN
	SELECT RAISE(ABORT, 'audit_log entries need a mac');
END;

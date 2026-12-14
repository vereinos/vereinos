# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Builder); selbst geprüft: go test -count=1 broadcast, access, topbar, vos-core grün; vitest admin-broadcast und unsubscribe (--testTimeout=60000) 10/10 grün. Keine Konfliktmarker im Baum.
## Befunde
1. [niedrig] core/internal/broadcast/http.go (unsubscribe) – Gültige Tokens über 10/min je Mitglied bekommen 429, obwohl die Aktion idempotent ist; ein Mailanbieter, der wiederholt, kann so ein Retry sehen. Unkritisch (erster Aufruf wirkt immer) → keine Änderung nötig, ggf. in der Doku erwähnt lassen.
2. [niedrig] core/internal/broadcast/ratelimit.go – `openFull` lässt bei vollem Limiter neue Mitglieder ungezählt durch; der Speicher bleibt auf 10.000 Schlüssel begrenzt, Mitglieder-IDs sind nicht fälschbar (HMAC vorher geprüft). Korrekt, kein Handlungsbedarf.
## Bewertung
- Konfliktauflösung: main.go behält `moduleDataKey` und `broadcast` im `core`-Literal; docs/rollen.md enthält Text von main plus `core.mail.broadcast`/Migration 0047 stimmig (Zeilen 37, 145, 351, 366).
- Abmeldung: HMAC vor Limit, ungültig je Adresse, gültig je Mitglied, 204 ohne Orakel; Fehlerpfad 500 ohne Token im Log. Passt zu Security 1.
- Worker: `check` vor `pace`, Prüfung nach tatsächlichem Warten wiederholt; Abbruch über ctx bleibt Fehlerpfad. Tests (TestPaceSkipsAndRechecks, TestLimiterFull, TestUnsubscribe*, TestCreateRateLimitedNamesLimit) prüfen Verhalten.
- RateLimitError: `errors.Is(ErrRateLimited)` bleibt wahr, `fields.limit` wird im Handler gesetzt.
- 4-ii: ScopedAdminRights und SCOPED_ADMIN_RIGHTS gleich (Test), Topbar- und vitest-Fall vorhanden; Server prüft weiterhin selbst.
- Nicht übernommene Punkte UI 1/UI 2 sind begründet und kein Blocker.
Urteil: OK

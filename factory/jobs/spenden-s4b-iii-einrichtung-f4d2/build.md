# Build: spenden-s4b-iii-einrichtung-f4d2

## Runde 1
Status: FERTIG
Commits: 81199ed1 spenden: setup wizard, plain key texts (S4b-iii)
Geändert:
- `modules/spenden/module.json` – `provides.setup {"path":"/setup","right":"spenden.einrichten"}`, Version 2026.11.9.
- `modules/spenden/internal/store/migrations/0006_setup.sql` – Tabelle `setup` (genau `id = 1`, `state` mit CHECK der vier Zustände, `updated_at`), ohne Konto.
- `modules/spenden/internal/store/setup.go` – `Setup` (Zustand, ohne Zeile `open`; Schritte `club`/`fee`/`backup`/`exemption` aus Settings und `exemption.Status` am Tag in Europe/Berlin, ohne Kern) und `PutSetupState` (nur `later|dismissed|done`, idempotent, `updated_at` bleibt bei gleichem Zustand).
- `modules/spenden/internal/api/setup.go`, `server.go` – `GET /vos/setup` (405 mit `Allow: GET`), `GET`/`PUT /api/setup` mit `spenden.einrichten`; Store-Interface erweitert.
- Go-Tests: `store/setup_test.go` (Schritte einzeln und zusammen, ohne Steuernummer offen, abgelaufener/auslaufender Bescheid, Tageswechsel Berlin, CHECKs, Migration von 0005 mit Spender/Zuwendung/Bestätigung), `api/setup_test.go` (`conformtest.Setup` mit `Raw`, Schritte über die API, PUT-Tabelle, Rechte/401/Origin), `api_test.go`/`vos_test.go`/`webui_test.go` ergänzt; Versionsprüfungen der älteren Migrationstests 5 → 6, `TestSchema` 13 Tabellen.
- `web/spenden/src/pages/setup.tsx` – Assistent mit `SetupWizard` (5 Schritte, `?step=n`, „Später“/„Jetzt nicht“/„Fertig“, alle Knöpfe und Felder während eines Aufrufs gesperrt, Fehler am Feld mit Fokus).
- `web/spenden/src/pages/settings.tsx` – `ClubFields`, `FeeClause`, `BackupBox`, `Exemptions` (`canDelete`) als wiederverwendbare Teile exportiert statt kopiert; Knopf „Einrichtungs-Assistent“ nur mit `spenden.einrichten`; Mutationen frischen auch `keys.setup` auf.
- `web/spenden/src/pages/donations.tsx` – Meldung nach dem Schließen des Assistenten (`location.state`), Link „Zur Einrichtung“ statt „Zu den Einstellungen“ mit dem Recht (Empty und Hinweis „setupOpen“).
- `app.tsx`, `lib/nav.ts`, `lib/setup.ts`, `lib/api.ts`, `api/hooks.ts`, `types.ts` – Route `/setup`, Menüeintrag „Einrichtung“ (`needs: 'setup'`, Symbol `info`), Schritte/Typen/Aufrufe.
- `locales/{de,en}.json` – `setup.*`, `nav.setup`, `action.back/next`, `settings.wizard`, `donations.toSetup`; entschärft: `error.code.key_unavailable|key_changed|backup_unconfirmed`, `banner.key.*`, `donations.setupText`, `settings.backup.*` (Vorbild `lock.key_*`).
- vitest: `setup.test.tsx` neu (AK 7/8), `rights.test.tsx` (Rechte-Tabelle für Menü/Knopf/Seite, `/setup` ohne `spenden.lesen`), `i18n.test.tsx` (kein „Kern“/`core`/`core.key` in den genannten Schlüsseln de/en; README-Tabelle), `donations.test.tsx`, `settings.test.tsx`, `test/fake-server.ts` (`/api/setup`).
- `modules/spenden/README.md` – Stand S4b-iii, Abschnitt „Einrichtung“, Routen, Rechtetabelle, Codetabelle und Häkchen-Satz angeglichen; Abschnitt „Datenschlüssel“ nennt `core.key` weiter.
- `docs/hilfe/{de,en}/spenden.md` – neuer Abschnitt `#einrichtung`, Häkchen-Satz angeglichen, je 60 Zeilen (zwei Absätze zusammengelegt).
- `web/e2e/flows/spenden/einrichtung.spec.ts`, `steps.ts` – Ablauf um den Assistenten erweitert (Menü → alle fünf Schritte, Fokus auf der Überschrift, „Fertig“ → Meldung); `openMenuEntry` kann jetzt „Mehr“ (sechs Einträge), wie in beitraege. `docs/browserpruefung.md` – Zeile `spenden/einrichtung`.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“); `./scripts/go-run go run ./core/cmd/vos module validate modules/spenden/module.json` grün; `./scripts/browsercheck --module spenden` – grün, 28/28 (alle sieben Abläufe in 4 Ansichten, Exit 0).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **AK 12 nicht umgesetzt (abgetrennt, Vorgabe des Auftrags):** `packaging/` ist unverändert, `spenden` bleibt in `packaging/unreleased-modules`; kein Release-Notes-Eintrag im Backlog. Das wird der eigene Eintrag „Spenden Freigabe“.
- Kern-Karte → Assistent ist im Browserablauf nicht geprüft: das Testbild hat keinen echten Kern mit Modulkarte; geprüft ist der Weg über das Menü (wie in beitraege).
- Schritt 1 zeigt ein `400 invalid` am Feld „Name des Vereins“ (der Server nennt das Feld nicht), `422 unknown_role` an der Rolle. Schritt 2 speichert nur, wenn die Antwort neu oder geändert ist, und schickt dabei die gespeicherten Vereinsdaten mit (PUT immer mit allen Feldern).
- Schritt 3 nutzt `BackupBox` mit dem `call` des Assistenten, damit auch hier alle Knöpfe gesperrt sind; ohne Häkchen geht „Weiter“ ohne Aufruf.
- Mit `spenden.einrichten` hat das Menü sechs Einträge; `<vos-nav>` legt „Einstellungen“ und „Einrichtung“ unter „Mehr“.
- `donations.setupOpen` (Hinweis bei nicht-leerer Liste) verlinkt mit dem Recht ebenfalls den Assistenten – über die Spec hinaus, aus Konsistenz mit `setupText`.

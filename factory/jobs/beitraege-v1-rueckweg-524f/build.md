## Runde 1
Status: FERTIG
Commits: e5f13a7 core: departments, memberships and register for modules (V1-1)
Geändert:
- `core/internal/oidc/pseudonym.go` (neu), `provider.go`: `Provider.MemberPseudonym`; Schlüssel `memberKey = deriveKey(core.key, "vereinos member pseudonym v1")` einmal in `New`, HMAC wie `pairwise` (43 Zeichen base64url). `keys.go` ist **unverändert** (Label-Konstante steht in `pseudonym.go`), damit V3a dort konfliktfrei ergänzen kann.
- `core/internal/oidc/pseudonym_test.go`: Tabellentest mit Golden-Werten (gegen unabhängige HKDF/HMAC-Rechnung in Python geprüft), ≠ Subject, anderer core.key, Trennbyte; Provider aus `New` liefert denselben Wert.
- `core/internal/moduledir/moduledir.go`: `Authorize(..., params ...string)`; ohne Liste wie bisher keine Query, mit Liste nur diese Parameter je einmal (sonst `400 invalid_request`, Log `reason=query`). Bestehende Tests unverändert, neuer `TestAuthorizeParams`.
- `core/internal/structdir/` (neu): ein Handler für `/api/v1/module/departments`, `/memberships`, `/register` (Weiche nach Pfad); Pseudonym-Sortierung, Seiten à 1 000, Cursor = base64url(Pseudonym~Abteilungs-ID~Datum), strenge Prüfung → `400 invalid`; wirksames Ende per `coalesce(min(ended_on, left_on), ended_on, left_on)`; unbekannte Abteilung `404 not_found`; Logs nur Modul/Grund/Anzahl/Status.
- `core/internal/structdir/structdir_test.go`: AK 2–8 (Ablehnungen je Pfad, Baum+ETag/304, wirksames Ende, gelöschtes Mitglied, Filter, Register-Schlüssel ohne Kontaktdaten, `sub` nur mit Konto, 2 500 Mitglieder × 2 seitenweise, Cursor ohne IDs, manipulierte Cursor, Pseudonym gleich in memberships/register und verschieden je Modul, Log-Test, Cursor-Tabellentest). Antworten werden mit `vosconform.Validate` gegen die Verträge geprüft.
- `core/cmd/vos-core/structdir_wiring.go` (+Test), `backchannel.go`, `main.go`: nur auf dem Rückweg verdrahtet; Test über Socket und TCP: departments 200/304, memberships/register 403, Haupthandler 404.
- `core/internal/manifest/manifest.go`: `DepartmentsRead` in `CorePermissions`; `MembershipsRead`/`RegisterRead` nur als Konstanten. `structure_test.go` prüft das mit den Dateien aus `sdk/testdata/permissions/{ok,refused}`.
- `sdk/module.schema.json`: Enum um `core.departments.read` (bestehender Test vergleicht Schema-Enum mit `CorePermissions`).
- `scripts/check`: `vos module validate` auf `sdk/testdata/permissions/ok/*.json` muss grün sein, jede Datei in `refused/` muss abgelehnt werden (AK 9).
- `sdk/contracts/vos-{departments,memberships,register}.v1.json` (neu); `sdk/vosconform/validate_test.go`: `TestSchemas` lädt auch diese drei und `vos-helpers.v1`.
- `sdk/kern-erreichen.md`: Tabelle + Abschnitte „Abteilungen und Beitragsarten“, „Zugehörigkeiten“, „Mitgliederregister“ (beide letzteren mit „Ab V1-2 erteilbar“).
- `web/app/src/lib/modules.ts`, `locales/de.json`/`en.json`, `modules.test.ts`: `core.departments.read` mit „Abteilungen und Beitragsarten lesen“ / „Read departments and fee types“; Test, dass memberships/register keinen Text haben und jede Berechtigung in de und en einen Text hat.
Prüfungen: ./scripts/check – grün (Go-Tests, Fuzz, Manifeste inkl. sdk/testdata/permissions, i18n, shellcheck, web: typecheck + vitest alle grün; e2e-Unit pass 59 / fail 0 / skipped 0). `web/node_modules` im Worktree per `pnpm install --frozen-lockfile` angelegt.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Cache-Control:** Die Spec nennt `no-store`. Ich folge exakt dem Muster von `memberdir`/`roledir`/`helperdir`: `no-store` wird gesetzt, `moduledir.WriteJSON` überschreibt bei 200/304 mit `private, no-cache` (nötig, damit ETag/304 sinnvoll sind). Fehlerantworten tragen `no-store`. So dokumentiert in `kern-erreichen.md`. `WriteJSON` habe ich nicht geändert, weil die bestehenden Tests unverändert grün bleiben sollen.
- **Fehlercodes:** unbekannter/doppelter Parameter `400 invalid_request` (wie Authorize heute), ungültiger Cursor `400 invalid` (wie in der Spec).
- **Leere Werte:** `?cursor=` und `?department=` gelten als nicht gesetzt (erste Seite bzw. ohne Filter).
- **Cursor-Manipulation:** Ein Cursor, der formal gültig ist (43 Zeichen base64url, Abteilungs-ID aus `[A-Za-z0-9-]`, gültiges Datum), wird akzeptiert und setzt dort fort; abgelehnt wird alles andere (falsches base64, Padding, falsche Teilzahl, Mitglieds-ID statt Pseudonym, ungültiges Datum, Cursor des anderen Pfads). Eine Signatur hielt ich für unnötig: der Cursor gibt nichts preis, was das Modul nicht ohnehin liest.
- `sub` im Register: jedes über `accounts.member_id` verknüpfte Konto, auch gesperrt (Gäste können keine `member_id` haben, Migration 0042).
- Je Seite werden alle Zeilen gelesen und Pseudonyme berechnet (HMAC, Cache je Mitglied); bei Vereinsgrößen unkritisch, aber O(n) je Seite.
- Keine Migration; 0048 ist frei für V1-2.

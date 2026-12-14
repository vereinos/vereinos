# Security-Review Runde 1
## Befunde
1. [niedrig] web/app/src/pages/account-data.tsx:33-41 – Die Seite lädt die vollständige Kontenliste (`listAccounts`), nur um Name und Art eines Kontos anzuzeigen. Kein Zugriffsproblem (Server prüft `core.accounts.read`, Fehler werden still verworfen, Name landet nicht im `document.title`), aber mehr Daten als nötig im Browser → später einen Einzelabruf `GET /api/v1/accounts/{id}` nutzen oder den Namen beim Link aus *Konten* mitgeben (State, nicht URL).
2. [niedrig] core/internal/access/access.go:48-52 – Doc-Kommentar zu `PrivacyManage` spricht weiter nur von „members“, obwohl das Recht jetzt die Auskunft jedes Kontos (auch Konten ohne Mitglied, z. B. Admin-Konten) herausgibt. Für spätere Rollenentscheidungen (Datenschutzbeauftragte als eigene Rolle) sollte die Tragweite dort stehen → Kommentar um „or of any account (guests, locked, without member)“ ergänzen.

## Ohne Befund geprüft
- Zugriff: alle fünf neuen Routen `accounts/{id}` laufen über `other()` mit `authz.Authorize(r, Manage)`; `POST`, `download`, `download/check` verlangen `pr.Fresh` (403 `reauth_required`), `GET`/`DELETE` nicht – wie bei `members/{id}`. Prüfung serverseitig; UI-Sperre (`RequireRight`, `Forbidden`, Knopf nur mit Recht) ist nur Zusatz.
- IDOR: `jobKey` = Auslöser + `principal/<id>`, ein anderer Auslöser sieht `null` (Test vorhanden). Konto mit Mitglied ergibt über beide Pfade dieselbe Person → `409 exists`, kein Doppelauftrag, Zähler je Auslöser und Person unverändert.
- Gäste ausgeschlossen: `auth.GuestRoutes` unverändert; Wiring-Test zeigt 401/403 für eine Gast-Sitzung auf allen fünf Routen, Gast bleibt angemeldet.
- Eingaben: `{id}` geht parametrisiert in `auth.Service.Account` (`WHERE id = ?`); unbekannt → `ErrNotFound` → 404. Fehlerpfad loggt nur `r.Pattern`, nicht Pfad/ID; Antworten ohne Interna (`internal`).
- Download-Schutz: `Cache-Control: no-store`, `Content-Disposition` mit Datum statt Name, `nosniff`, CSP `sandbox`; Download nur für den Auslöser und frisch.
- Keine Namen in Titel/Logs: `PageHeading` mit `documentTitle` generisch, URL enthält nur die Konto-ID; Prüfprotokoll nur `principal/<id>`.
- Inhalt der Auskunft: `CoreData` ohne Schlüsselmaterial (Passkeys nur Name/Zeiten, Sitzungen ohne Token); Module nur mit paarweisem `sub`.
- Löschung Gast: Backend unverändert (`core.accounts.manage`, frisch, nicht eigenes Konto); neue Tests belegen `helper.remove`/`account_deleted` je Gastgeber, `account.delete`, `erasure.start … modules=2 reason=admin`, keine Beziehungen übrig – auch gesperrt in der 7-Tage-Frist. Gast-Rückfrage nennt Geräte/Passkeys, alle Gastgeber, Module.
- DSGVO-Texte (`docs/datenschutz/auskunft.md`, `gaeste.md`, `loeschung.md`, Hilfe de/en, Schalter-Hinweis): entsprechen dem Verhalten; Schalter bleibt ab Werk aus; Löschfristen (ZIP 24 h, 7 Tage) unverändert.
- Lieferkette: keine neuen Abhängigkeiten (Go wie Web). Keine Migration, keine Container-Änderung.
- Tests: `go test ./core/internal/dataexport/ ./core/cmd/vos-core/` grün.

Urteil: OK

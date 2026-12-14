# Kern: Mitglieder anlegen, ändern, auflisten, austreten lassen (#3)

## Ziel
Jeder Verein braucht ein Mitgliederverzeichnis, VereinOS hat noch keins. Danach gibt es im Kern Mitglieder mit wenigen Pflichtfeldern, eine REST-API dafür (die ohne Anmeldung alles verweigert) und eine Löschfrist nach dem Austritt, die der Kern selbst durchsetzt. Rollen (#4), Anmeldung (#5), CLI (#8) und Oberfläche (#11) bauen darauf auf.

## Umfang
- **Migration `core/internal/store/migrations/0002_members.sql`**: Tabelle `members` (STRICT): `id TEXT PRIMARY KEY` (UUIDv4 aus `crypto/rand`, nicht erratbar, dient später als `subject` für Module), `given_name`, `family_name` (TEXT NOT NULL), `joined_on` (TEXT NOT NULL, `YYYY-MM-DD`), `left_on` (TEXT, NULL = kein Austritt), `created_at`, `updated_at` (RFC 3339 UTC). Index auf `left_on` und auf (`family_name`, `given_name`). Je Spalte ein SQL-Kommentar mit Zweck.
- **Felder und Zweck** (nur, was jeder Verein braucht): Vor- und Nachname zum Erkennen der Person (Mitgliederliste, Versammlung); Eintritt und Austritt zum Nachweis der Mitgliedschaft (Stimmrecht, Beitragspflicht, Fristen). Keine Kontaktdaten, kein Geburtsdatum, keine Bankdaten (siehe „Später“).
- **Paket `core/internal/members`**: Service auf `*store.Store` mit `Create`, `Get`, `List`, `Update`, `Leave`, `PurgeExpired`; Uhr per `now func() time.Time` injizierbar. Prüfung: Namen getrimmt, 1–100 Zeichen (Runen), keine Steuerzeichen; Daten gültig im Format `YYYY-MM-DD`; `left_on >= joined_on`. `left_on` darf in der Zukunft liegen (Kündigung zum Jahresende, wie OpenJVerein). Status wird abgeleitet: `active`, solange `left_on` fehlt oder nach heute liegt, sonst `left`.
- **Paket `core/internal/access`**: `type Right string` mit `MembersRead = "core.members.read"` und `MembersWrite = "core.members.write"` (Benennung wie Manifest-`permissions`); `type Principal struct{ ID string }`; `type Authorizer interface { Authorize(r *http.Request, right Right) (Principal, error) }`; `ErrUnauthenticated`, `ErrForbidden`; `DenyAll` liefert immer `ErrUnauthenticated`.
  *Begründung:* Die Handler hängen nur an der Schnittstelle. #5 (Sitzungen) und #4 (Rechte je Aufruf) liefern später eine echte Implementierung, ohne die Handler anzufassen. Bis dahin verdrahtet `main` `DenyAll`, damit kann kein Weg personenbezogene Daten ohne Anmeldung ausliefern, auch wenn der Kern im Netz erreichbar ist (Security by Default). Der Handler-Konstruktor lehnt einen `nil`-Authorizer ab, ein vergessener Authorizer öffnet also nichts. Tests ersetzen ihn durch eine Fake-Implementierung in `_test.go`. `Principal` braucht das Prüfprotokoll später für „wer“.
- **HTTP** (`members/http.go`, eingehängt unter `/api/v1/members`); JSON, Body max. 16 KiB, unbekannte Felder abgelehnt:
  - `GET /api/v1/members?status=active|left|all&limit=&offset=` (Standard `active`, `limit` 100, max. 500; sortiert nach Nachname, Vorname, id) – Recht `read`
  - `GET /api/v1/members/{id}` – `read`
  - `POST /api/v1/members` `{given_name, family_name, joined_on}` → 201 – `write`
  - `PATCH /api/v1/members/{id}` (Teilmenge der drei Felder) – `write`
  - `POST /api/v1/members/{id}/leave` `{left_on}` → 200; erneuter Aufruf ändert das Datum – `write`
  - Antwort je Mitglied: `id, given_name, family_name, joined_on, left_on, status, erase_after` (`erase_after` nur bei Austritt).
  - Fehler: 400 `{"error":"invalid","fields":{"<feld>":"<code>"}}` mit festen Codes (`required`, `too_long`, `invalid_date`, `before_joined`) und ohne die eingegebenen Werte; 401/403 aus dem Authorizer; 404 unbekannte id.
- **`server.go` nur additiv**: Der bestehende Aufruf `NewHandler(version)` kompiliert weiter. Eine variadische Option (z. B. `server.WithAPI(pattern string, h http.Handler)`) hängt die Mitglieder-Routen ein. Keine Änderung an `/vos/health` oder `securityHeaders`.
- **Löschfrist** – neuer Schlüssel `member_retention_years` / `VOS_MEMBER_RETENTION_YEARS` in `core/internal/config`, ganze Zahl 0–10, **Standard 3**. Gelöscht wird, wenn `Jahr(left_on) + N < aktuelles Jahr` gilt, also nach Ablauf von N vollen Kalenderjahren nach dem Austrittsjahr. Die Regel wird beim Löschen aus der aktuellen Einstellung berechnet; eine kürzere Frist wirkt sofort.
  *Begründung für 3:* Nach dem Austritt entfällt der Zweck der Mitgliederverwaltung (Art. 5 Abs. 1 lit. b, e DSGVO). Bleiben dürfen die Daten, solange gegenseitige Ansprüche möglich sind (Beitragsrückstände, Nachweis der Mitgliedschaft). Dafür gilt die regelmäßige Verjährung von 3 Jahren ab Jahresende (§§ 195, 199 BGB). Steuerliche Fristen nach § 147 AO (10 Jahre für Bücher, 8 Jahre für Buchungsbelege) betreffen Buchhaltungsunterlagen. Die führt später das Modul Beiträge getrennt und mit eigener Frist; die Datenschutzbehörden raten, die Zwecke so zu trennen. Wer länger braucht, stellt bis 10 Jahre ein.
- **Löschen ist Teil dieses Jobs**: `PurgeExpired(ctx)` löscht abgelaufene Zeilen in einer Transaktion und ruft danach `PRAGMA wal_checkpoint(TRUNCATE)` auf (siehe `store/doc.go`). Begründung: Eine Frist, die niemand durchsetzt, ist nur ein Versprechen. Der Mechanismus ist klein, und es gibt noch keine Altdaten, die er gefährden könnte.
- **`core/cmd/vos-core/main.go`**: Store unter `filepath.Join(cfg.DataDir, "core.db")` öffnen (Migrationen laufen dabei). Bei Fehler Exit 1 mit Meldung ohne Inhalte. Löschlauf einmal beim Start und danach alle 24 h, endet mit dem Kontext. Nach dem Shutdown des Servers `store.Close()`. Den Handler baut eine testbare Funktion (z. B. `newHandler(cfg, st)`) mit `access.DenyAll{}`.
- **Doku**: `docs/konfiguration.md` um den neuen Schlüssel ergänzen. Neu `docs/mitglieder.md` (deutsch): Felder, Zweck, Löschfrist mit Begründung, Hinweis, dass die API bis zur Anmeldung alles verweigert.

## Nicht im Umfang
Anmeldung, Sitzungen, Rollen-Prüfung (#4/#5); Prüfprotokoll-Einträge (Paket `core/internal/audit` wird nicht angefasst); Ereignisse `member.created/left`; Kontakt-, Adress-, Geburts- und Bankdaten; Gruppen; sofortiges Löschen auf Antrag (Art. 17) und Export (Art. 15/20); CLI; Oberfläche; Austritt zurücknehmen; Suche/Filter über den Status hinaus; Vertrag `sdk/contracts/member.v1`.

## Akzeptanzkriterien
1. `store.Open` auf leerer Datei ergibt `SchemaVersion() == 2`; `members` ist STRICT (Test).
2. Service-Tests (tabellengetrieben): Anlegen mit gültigen Daten; leere oder zu lange Namen, Steuerzeichen, ungültiges Datum und `left_on < joined_on` werden mit dem passenden Feldcode abgelehnt; `Update` ändert nur übergebene Felder und `updated_at`; `Leave` setzt das Datum, Status ist danach `left` bzw. bei Zukunftsdatum noch `active`.
3. `List` filtert nach `active|left|all`, sortiert stabil und begrenzt `limit` auf 500.
4. `PurgeExpired` mit fester Uhr: Bei N=3 bleibt ein Austritt vom 2023-06-30 am 2026-12-31 erhalten und ist am 2027-01-01 gelöscht; Mitglieder ohne Austritt oder mit Austritt in der Zukunft bleiben immer erhalten; N=0 löscht ab dem 1.1. des Folgejahres.
5. HTTP-Tests mit Fake-Authorizer: alle fünf Endpunkte mit Erfolgs- und Fehlerfall; unbekannte JSON-Felder und Bodys über 16 KiB ergeben 400 bzw. 413; Fehlerantworten enthalten keine eingegebenen Werte.
6. Mit `access.DenyAll` liefern **alle** Mitglieder-Endpunkte 401 – auch bei unbekannter id und ungültigem Body (kein Hinweis, ob es eine id gibt). Der Test nutzt dieselbe Funktion, mit der `main` den Handler baut.
7. Fehlt das Recht (Fake gibt `ErrForbidden` zurück), folgt 403; der Fake bekommt bei GET `core.members.read`, bei POST/PATCH `core.members.write` (Test).
8. Der Handler-Konstruktor mit `nil`-Authorizer schlägt fehl (Test).
9. Konfiguration: Standard 3; Werte −1, 11 und `"drei"` werden aus Datei und Umgebung mit Schlüssel und Quelle abgelehnt (Tests in `config_test.go`).
10. Log-Test: Ein `slog`-Handler, der während Anlegen, Ändern, Austritt, Fehlern und Löschlauf mitschreibt, enthält keinen der Testnamen. Der Löschlauf protokolliert nur die Anzahl.
11. `GET /vos/health` verhält sich unverändert; `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Default deny bis #4/#5. Die Rechte-Prüfung kommt vor Pfad-Parsing und Body-Lesen.
- Personenbezogene Felder (Namen, Daten) nie in Logs oder Fehlermeldungen; die id ist pseudonym und darf in Fehlerlogs stehen.
- Löschfrist wie oben. Das Löschen ist endgültig (`secure_delete`, WAL-Checkpoint); Backups folgen ihren eigenen Fristen (späterer Job).
- Modulgrenzen: Module greifen nie auf `members` zu, nur später über die Kern-API mit `core.members.read`. Keine Fremdschlüssel nach außen.
- `id` aus `crypto/rand`, damit nichts aufzählbar ist. Zeitlimits des Servers bleiben, Body-Limit je Endpunkt.

## Vorbild
- **OpenJVerein**: Mitglied mit Eintritts- und Austrittsdatum; der Status ergibt sich aus dem Austrittsdatum, ein Austritt in der Zukunft (Kündigung zum Termin) ist erlaubt. Die vielen Stammdatenfelder übernehmen wir bewusst nicht.
- **hitobito**: Die Person ist getrennt von Gruppen und Rollen; Rollen und Gruppen kommen später als eigene Tabellen dazu, nicht als Spalten an `members`. Ehemalige Personen werden zeitgesteuert bereinigt statt von Hand.

## Später
Kontaktdaten (E-Mail/Anschrift) mit eigenem Zweck, je nach Satzung für Einladungen; Geburtsdatum (Jugendabteilungen); Mitgliedsnummer; Gruppen (#4ff.); Prüfprotokoll-Einträge für alle Schreibzugriffe und Löschläufe (Verbindung mit `audit`); Ereignisse `member.created/left/erased`; Art.-17-Löschung sofort und Art.-15/20-Export; Austritt zurücknehmen; Vertrag `member.v1` im SDK; CLI `vos members` (#8); Oberfläche (#11).

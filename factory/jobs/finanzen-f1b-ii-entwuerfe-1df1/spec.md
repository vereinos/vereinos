# Finanzen F1b-ii: Entwürfe mit Fristen, Nachbuchung, Barkasse nie negativ, Restore-Sperre, Fristlauf und Monatsanker

## Ziel
Nach F1b-i kann der Kassenwart buchen, aber die GoBD-Regeln zur Zeitgerechtigkeit gelten noch nicht. Außerdem kann eine Barkasse rückdatiert ins Minus gehen, nach einem Restore würden Belegnummern doppelt vergeben, und die Hash-Kette hat keinen Anker außerhalb der Datei. Nach diesem Job gibt es Entwürfe mit Verfallsfrist. Verspätete Buchungen werden als Nachbuchung markiert, eine Barkasse ist an keinem Tag negativ, und nach einem Restore ist das Buchen gesperrt, bis jemand die Lage bestätigt und die nächsten Belegnummern gesetzt hat. Ein täglicher Lauf löscht Daten nach Ablauf ihrer Frist und schickt einmal im Monat den Kopf der Kette an die Benachrichtigungsrolle. Nur Backend, Modulversion **2026.11.4**. Voraussetzung ist F1b-i (Migration 0003); dieser Job nutzt nur dessen Spec-Schnittstelle.

## Umfang
- **Migration `0004_drafts_floors.sql`** (die Nummer ist reserviert):
  - `entries.late INTEGER NOT NULL DEFAULT 0 CHECK IN (0,1)` per `ALTER TABLE`.
  - `settings.anchor_month TEXT NULL` (`YYYY-MM`, der zuletzt verankerte Monat).
  - `drafts` (`id`, `account_id` REF accounts, `payload` TEXT JSON ≤ 16 KiB, `created_by_sub`, `created_at`, `updated_at`, `retain_until`), `STRICT`, Index auf `created_by_sub`.
  - `number_floors` wie in spenden 0004, aber je Konto und Jahr: `id`, `account_id` REF accounts, `year` REF fiscal_years, `floor`, `prev_next`, `restored_at`, `set_by_sub`, `set_at`, `retain_until` (= `RecordRetainUntil(year)`). Trigger `number_floors_immutable` (nur `set_by_sub` darf geleert werden) und `number_floors_retained`.
- **Nachbuchung (`late`)**: Wird beim Einfügen gesetzt, wenn der Tag von `created_at` (Europe/Berlin) minus `booked_on` bei `CASH` mehr als 1 Tag und bei `BANK` mehr als 10 Tage beträgt. Das gilt auch für Storno und Umbuchung (je Hälfte nach eigenem Konto). Bei `source=IMPORT` ist `late` immer 0. Die Konstanten `LateCashDays=1` und `LateBankDays=10` stehen in `retention`. `late` kommt in die Antwort von `Entry` (JSON `late`). Es steht **nicht** in `chainRecord` (v1 bleibt), weil es sich aus `created_at`, `booked_on`, `source` und der Kontoart ableiten lässt, die alle fest sind.
- **Barkasse nie negativ** (in `checkBooking` bzw. am Ende von `BookEntries`/`ReverseEntry` in derselben Transaktion): Für jedes betroffene `CASH`-Konto wird der Tagesendbestand im Jahr der Buchung geprüft, ab ihrem `booked_on` bis zum letzten Buchungstag des Jahres. Der Bestand ist der Anfangsbestand des Jahres (fehlt er: 0) plus IN/TRANSFER_IN minus OUT/TRANSFER_OUT. Liegt er an einem Tag unter 0, folgt `409 {"error":"cash_negative","day":"YYYY-MM-DD"}` mit dem ersten solchen Tag, und nichts wird geschrieben. `BANK` darf negativ werden. Folgejahre prüft der Job nicht, weil ihr Anfangsbestand eigenständig ist. Im Stapel ist der Fehler `*EntryError{Index}`; `Index` ist die erste Eingabe dieses Kontos mit `booked_on` ≤ Tag.
- **Restore-Sperre** (Muster beitraege/spenden, `readMarker`/`pending` gibt es schon in `keys.go`): Ist die Sperre aktiv (auch bei kaputter Markierung), lehnen `BookEntries`, `ReverseEntry` und `BookDraft` mit `409 restore_unconfirmed` ab. Entwürfe speichern geht weiter.
  - `GET /api/restore` (`finanzen.lesen`) liefert `{restored_at, acknowledged_at, locked, next_numbers:[{account_id, code, year, next}]}`, Vorschlag `next` = `nextNumber`.
  - `POST /api/restore/ack` (`finanzen.abschliessen`) nimmt `{restored_at, confirm:true, next_numbers:[{account_id, year, next}]}` an. Die Liste muss genau jedes Konto (auch inaktive) × jedes eröffnete Jahr von Jahr(`restored_at`, Berlin) bis heute abdecken. Jedes `next` liegt bei mindestens dem aktuellen `nextNumber` und höchstens bei der Obergrenze von `number` aus 0003, sonst `400 invalid`.
  - Weitere Fehler: `restored_at` ≠ Markierung → `400 invalid`; ohne `confirm` → `400 unconfirmed` (wie spenden); keine Sperre → `409 restore_not_pending`.
  - In einer Transaktion entstehen je Paar eine Zeile `number_floors`, `settings.restore_ack` und eine Zeile Prüfprotokoll `RESTORE_ACK` (Objekt settings, Detail `CONFIRMED`).
  - `nextNumber` wird zu `max(MAX(number)+1, MAX(floor))`. `VerifyChain` markiert Lücken, die eine Zeile in `number_floors` erklärt, als `after_restore: true`.
- **Entwürfe** (`finanzen.buchen`, Fehlerform, Origin, 64 KiB, `415` wie in F1b-i):
  - `POST /api/drafts` `{account_id, payload}` → `201`. `payload` hat die Form des Body von `POST /api/entries`; unbekannte Felder ergeben `400`. Fachlich prüft der Server nichts, ein Entwurf darf unvollständig sein. Er prüft nur: Konto existiert (`422 unknown_account`), höchstens 200 offene Entwürfe (`409 too_many_drafts`).
  - `PUT /api/drafts/{id}` ändert `account_id`/`payload` und setzt `updated_at`. Die Frist bleibt am Tag von `created_at` hängen und wird nur nach der Art des Kontos neu berechnet.
  - `GET /api/drafts` (alle offenen, nach `created_at`, mit `expires_on` und `reminder` = ab dem 3. Tag nach Anlage bei `BANK`), `GET /api/drafts/{id}`, `DELETE /api/drafts/{id}` → `204`.
  - Frist: `retain_until = retention.DraftRetainUntil(Tag von created_at, CASH)`. Abgelaufene Entwürfe (`retain_until` < heute) sind schon vor dem Fristlauf für alle Routen `404 draft_not_found`.
  - Buchen aus einem Entwurf: `POST /api/entries` mit zusätzlichem `draft_id`. `BookDraft` bucht und löscht den Entwurf in **derselben** Transaktion. Scheitert die Buchung, bleibt der Entwurf.
  - Kein Prüfprotokoll für Entwürfe, weil sie keine Aufzeichnung sind.
- **Täglicher Lauf** `internal/daily` (Muster spenden `daily`, beim Start und alle 24 h; Logs nur Anzahlen):
  - Fristlauf: löscht abgelaufene Entwürfe; Buchungen samt Positionen eines Jahres, wenn deren `retain_until` vorbei ist (Grenze `min(heute Berlin, date('now'))`, ganzes Jahr in einer Transaktion, Positionen zuerst); `number_floors` nach Frist; `audit_log` nach `AuditRetainUntil`. Je gelöschtem Jahr gibt es eine Zeile `RECORDS_PURGED` (Objekt Jahr, Detail `DELETED`). `fiscal_years` bleibt.
  - Monatsanker: Ist der Monat (Berlin) ≠ `anchor_month`, ruft der Lauf `VerifyChain` für jedes eröffnete Jahr mit Buchungen auf. Daraus geht **eine** Benachrichtigung `finanzen.anchor` an `settings.notify_role` mit `key` `finanzen-anchor-<YYYY-MM des abgelaufenen Monats>`. Titel „Monatsanker der Kasse <Monat>“; Text je Jahr `<Jahr>: <count> Buchungen, Kopf <head 64 hex>`; bei `broken` Importance `high` und „Kette unterbrochen ab Nr. <broken_at>“ (de/en). Nur nach `202` setzt der Lauf `anchor_month` und schreibt `ANCHOR_SENT` (Objekt `YYYY-MM`, Detail `SENT`). Sonst versucht er es beim nächsten Lauf neu. Ohne Buchungen sendet er nichts und setzt `anchor_month`. Ohne Anmeldung (Sender nil) tut er nichts.
  - `internal/notify` ist eine Kopie von spenden `notify` (Module importieren einander nicht).
- **Manifest**: `version` 2026.11.4, `permissions` zusätzlich `core.notifications.send`, `provides.notifications` `[{kind:"finanzen.anchor", name:{de:"Monatsanker der Kasse", en:"Monthly anchor of the books"}}]`.
- **Pflicht-Endpunkte**:
  - `/vos/export` nennt zusätzlich eigene Entwürfe (`id`, `created_at`) und gesetzte Untergrenzen.
  - `/vos/erase` löscht die Entwürfe der Person und leert `number_floors.set_by_sub`.
  - `/vos/records` bekommt die Datenarten `drafts` (Erfassung vor dem Buchen; bar bis Tagesende, sonst 10 Tage) und `number_floors` (wie Buchungen); die Maßnahmen nennen den Monatsanker.
- **Doku**: In `docs/finanzen-verfahren.md` werden Zeitgerechtigkeit (jetzt durchgesetzt), Unveränderbarkeit (Monatsanker), Datensicherung (Restore-Sperre, Untergrenzen, „Lücke nach Wiederherstellung“), Aufbewahrung (Fristlauf) und das Änderungsverzeichnis ergänzt. Dazu README (API Stand F1b-ii) und `docs/datenschutz/finanzen.md`.

## Nicht im Umfang
Oberfläche (F2a), darin auch die Warnung „Folgemonat abgelaufen“ vor dem Buchen, die F2a aus `booked_on` berechnet. Benachrichtigung zu einzelnen Entwürfen. Speichern der Anker im Modul und Vergleich auf der Prüfseite (F4b). `chain_head` beim Abschluss (F4a). Sperre für Zählen, Abschluss und Prüfvermerk, weil es diese Abläufe noch nicht gibt (F3a/F4a/F4b übernehmen `checkRestore`). Kontoauszugsfelder im Fristlauf (F7a).

## Akzeptanzkriterien
1. Eine F1b-i-Datenbank mit Buchungen wird auf 0004 migriert. Danach ist `late` 0, die Kette bleibt `complete` und die Trigger von `number_floors` greifen (`store_test`).
2. `late`, Tabellentest: BANK mit 10/11 Tagen Abstand → 0/1, CASH mit 1/2 Tagen → 0/1, `IMPORT` mit 30 Tagen → 0, Storno nach 11 Tagen auf BANK → 1. Die Tage werden in Berlin gerechnet (Uhr um 23:30 UTC). `GET /api/entries` zeigt `late`.
3. `cash_negative`: Ein Fall mit Anfangsbestand 50 €, +100 € am 10.3., −120 € am 12.3. → `201`. Eine rückdatierte Ausgabe von −40 € am 11.3. → `409 cash_negative` mit `day` 2026-03-12, obwohl der Bestand am 11.3. noch positiv wäre. Ebenso für eine Umbuchung aus der Kasse und das Storno einer Bar-Einnahme. Ein BANK-Konto darf ins Minus. Nach dem Fehler sind keine Zeile und keine Nummer verbraucht.
4. `BookEntries` mit 4 Eingaben, deren Summe eine Kasse am Tag der zweiten ins Minus bringt, ergibt `*EntryError{Index:1}` mit `errors.Is(err, ErrCashNegative)`, und nichts ist geschrieben. Ein Race-Test (`-race`) mit 20 parallelen Ausgaben auf eine Kasse mit 10 × Betrag bucht genau 10.
5. Restore-Sperre: Mit einer Markierung neuer als `restore_ack` und mit kaputter Markierung lehnen Buchen, Storno, Buchen aus Entwurf und `BookEntries` mit `409 restore_unconfirmed` ab. Entwurf speichern → `201`. Ohne Markierung ist nichts gesperrt.
6. `POST /api/restore/ack`, Tabellentest: fehlendes oder überzähliges Paar, `next` kleiner als `nextNumber`, falsches `restored_at`, ohne `confirm`, ohne Sperre (`409 restore_not_pending`), nur `finanzen.buchen` (`403`). Erfolg: `number_floors`, `restore_ack` und genau eine Zeile `RESTORE_ACK` sind geschrieben. Die nächste Buchung trägt die Nummer `next`, und `VerifyChain` meldet die Lücke mit `after_restore: true`.
7. Entwürfe: Anlegen, Ändern, Liste, Lesen und Löschen mit `finanzen.buchen` (`finanzen.lesen` → `403`). Unbekanntes Feld im `payload` → `400`, `too_many_drafts` bei 201, `unknown_account`. `PUT` verschiebt die Frist nicht.
8. Fristen der Entwürfe (Uhr im Test): Ein CASH-Entwurf ist am Folgetag `404 draft_not_found`. Ein BANK-Entwurf hat `reminder` ab Tag 3, `expires_on` = Tag + 10 und ist an Tag 11 `404`. `POST /api/entries` mit `draft_id` bucht und löscht den Entwurf. Mit fehlerhafter Buchung bleibt er, mit abgelaufenem gibt es `404`.
9. Fristlauf (Uhr im Test auf 2037-01-01): Buchungen, Positionen und Untergrenzen von 2026 sind gelöscht, die von 2027 bleiben. `RECORDS_PURGED` ist geschrieben, abgelaufene Entwürfe und `audit_log`-Zeilen sind weg. Ein zweiter Lauf löscht nichts mehr. Das Log enthält nur Anzahlen.
10. Monatsanker mit `fakecore`: Der erste Lauf im Dezember sendet genau eine Benachrichtigung `finanzen.anchor` an `vorstand` mit `key` `finanzen-anchor-2026-11` und dem `head` aus `VerifyChain` im Text. Ein zweiter Lauf im selben Monat sendet nichts. Antwortet der Kern mit `500`, bleibt `anchor_month` ungesetzt und der nächste Lauf sendet erneut. Ist die Kette `broken`, ist die Importance `high`. Ohne Buchungen wird nichts gesendet.
11. `/vos/export`, `/vos/erase` (Entwürfe der Person gelöscht, `set_by_sub` geleert, Buchungen unverändert) und `/vos/records` wie unter „Umfang“. Ein Log-Test zeigt: Kein Buchungs- oder Entwurfstext, kein Betrag, keine Belegnummer und kein Hash stehen im Log.
12. Das Manifest hat Version 2026.11.4, `core.notifications.send` und die Art `finanzen.anchor`, und `vos module validate` ist grün. Verfahrensdoku, README und Datenschutz-Doku sind ergänzt. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Rechte**: Entwürfe mit `finanzen.buchen`, Restore bestätigen nur mit `finanzen.abschliessen` plus `confirm`, Status mit `finanzen.lesen`.
- **Entwürfe**: Sie können Namen im Text enthalten. Zweck ist die Erfassung vor dem Buchen (lit. c/f). Sie werden kurz gehalten (bar bis Tagesende, sonst 10 Tage) und bei `/vos/erase` gelöscht.
- **Monatsanker**: Er enthält nur Jahr, Anzahl und Hash, keine Personen; der Kern bewahrt ihn 90 Tage auf. Der `key` enthält keine Personendaten.
- **Sperre**: Fail-closed bei kaputter Markierung.
- **Fristlauf**: Er löscht nur nach `retain_until`, die Trigger bleiben die zweite Linie.
- **Modulgrenze**: Neu ist nur `POST /api/v1/module/notifications`.
- **Prüfpunkte** (Mensch hakt vor dem Merge ab; fachliche Annahmen):
  - [ ] R4-g Fristen für Entwürfe und `late` (bar > 1 Tag, unbar > 10 Tage, Import ausgenommen).
  - [ ] R4-h Barkasse an keinem Tag negativ, auch rückdatiert.
  - [ ] R4-i Monatsanker als Anker außerhalb der Datei, dazu der ehrliche Hinweis auf seine Grenzen.
  - [ ] R2-c Löschen erst nach Ablauf von 31.12. + 10 Jahre und dann für das ganze Jahr.

## Schnittstelle für F1c (additiv zu F1b-i, Paket `store`)
```go
type Entry struct { /* … wie F1b-i */ Late bool `json:"late"` }
type CashNegativeError struct { AccountID, Day string } // Is(ErrCashNegative)
var ErrCashNegative, ErrRestoreUnconfirmed, ErrRestoreNotPending, ErrDraftNotFound error
func (s *Store) BookDraft(ctx context.Context, draftID string, in NewEntry, sub string) ([]Entry, error)
// BookEntries: unchanged signature; now ErrRestoreUnconfirmed (no EntryError), *EntryError{Err: *CashNegativeError},
// late=false for Source IMPORT; nextNumber honours number_floors. ChainResult gaps gain AfterRestore bool.
```

## Vorbild
spenden S2a (`AckRestore`, `number_floors`, `daily` mit `notify`) und beitraege (`checkRestore`). Übernommen werden Untergrenzen mit `prev_next`, Bestätigung mit `confirm`, der Lauf beim Start und alle 24 h sowie das Merken des Benachrichtigungsschlüssels erst nach `202`. Der Unterschied: Untergrenzen gelten je Konto und Jahr statt je Jahr.

## Später
Warnung „Folgemonat abgelaufen“ und Entwurfs-Hinweis in der Oberfläche (F2a). Benachrichtigung an den Ersteller eines Entwurfs. Anker-Historie und Vergleich auf der Prüfseite, Anzeige „Nachbuchung“ (F4b). Restore-Sperre für Zählen, Import-Vorschau, Abschluss und Prüfvermerk (F3a, F1c, F4a, F4b).

## Nachtrag Orchestrator (2026-11-25, aus Reviews F1b-i)
- Migration 0004 ergänzt einen Trigger, der `INSERT INTO entry_lines` für eine schon bestehende Buchung abbricht (Positionen nur zusammen mit der Buchung in derselben Transaktion; z. B. Prüfung, dass die Summe der Positionen den Betrag nicht übersteigt bzw. Zeilen nur zu Buchungen ohne vorhandene Positionen), mit Test – damit Positionen nicht nachträglich angehängt werden können.
- Anfangsbestand eines Kontos/Jahres ist gesperrt, sobald in diesem Jahr auf dem Konto gebucht wurde (`409 opening_locked`), weil `cash_negative` darauf rechnet; Test.

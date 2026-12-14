# Finanzen F4d-i: Vier-Augen optional – Datenmodell, Schalter, Freigabe für Storno

## Ziel
Vereine, die Stornos nicht einer Person allein überlassen wollen, haben bisher nur frische Bestätigung und Prüfprotokoll. Danach kann `finanzen.einrichten` Vier-Augen einschalten (Standard aus); ein Storno wirkt dann erst, wenn eine zweite Person genau diesen Inhalt bestätigt. Datenmodell und Ablauf sind so gebaut, dass F4d-ii die übrigen Aktionen nur noch anhängt.

## Umfang
- **Migration 0017** (`modules/finanzen/internal/store/migrations/0017_approvals.sql`): `settings.four_eyes INTEGER NOT NULL DEFAULT 0 CHECK (four_eyes IN (0,1))`; Tabelle `approvals` (id, action CHECK IN ('REVERSE'), object_id, payload TEXT (JSON), payload_sha256 (64 hex), requested_by_sub, requested_at, expires_at, state PENDING|CONFIRMED|DECLINED|WITHDRAWN|EXPIRED, decided_by_sub, decided_at, retain_until) STRICT. Zustände, Trigger und CHECKs wie `year_reopenings` (0010): Start nur PENDING, genau ein Wechsel aus PENDING, `CHECK (state <> 'CONFIRMED' OR decided_by_sub <> requested_by_sub)`, `*_sub` nur auf NULL setzbar (Erase), DELETE erst nach `retain_until`. `UNIQUE (action, object_id) WHERE state = 'PENDING'`.
- **Store** `internal/store/approvals.go`: Ablauf, Entscheiden und „auf schwebendem Antrag arbeiten“ aus `reopening.go` (`expireDue`, `decide`, `onPending`) werden in kleine gemeinsame Helfer gezogen, die beide Tabellen nutzen – kein zweites Verfahren. `RequestReverse`, `ConfirmApproval`, `CancelApproval`, `ExpireApprovals`, `Approvals`, `ApprovalsBy`, `eraseApprovals`. Die Wirkung ruft den bestehenden Kern von `ReverseEntry` in derselben Transaktion auf (alle Prüfungen laufen bei der Bestätigung erneut).
- **Payload** REVERSE: `{"action":"REVERSE","entry_id","booked_on","reason"}`, kanonisch serialisiert (feste Feldfolge, `encoding/json`); `payload_sha256` = SHA-256 dieser Bytes, beim Anlegen gespeichert.
- **API** (`internal/api/approvals.go`, Routen in `server.go`):
  - `PUT /api/settings`: neues optionales Feld `four_eyes` (fehlt = unverändert); `GET /api/settings` zeigt es.
  - `POST /api/entries/{id}/reverse`: bei `four_eyes = 0` unverändert `201`; bei `1` `202 {"approval": …}`, keine Buchung.
  - `GET /api/approvals?state=` und `GET /api/approvals/{id}` – `finanzen.buchen` oder `finanzen.bestaetigen`; Teilkasse gefiltert auf ihre Konten.
  - `POST /api/approvals/{id}/confirm {"confirm":true,"payload_sha256"}` – anyRight `finanzen.bestaetigen`, `finanzen.buchen`; nicht für `finanzen.teilkasse` allein.
  - `POST /api/approvals/{id}/cancel {"confirm":true}` – WITHDRAWN für die anfragende Person (auch Teilkasse, eigenes Konto), DECLINED für andere mit Bestätigungsrecht.
  - Fehler: `403 same_person`, `409 payload_mismatch`, `409 approval_pending`, `409 approval_closed`, `409 expired` (wie Wiederöffnen), sonst die Fehler von `ReverseEntry`.
- **Prüfprotokoll** `audit_log`: `APPROVAL` mit REQUESTED, CONFIRMED, DECLINED, WITHDRAWN, EXPIRED (object = Freigabe-ID); `SETTINGS_CHANGED` mit FOUR_EYES_ON/FOUR_EYES_OFF. Die Gegenbuchung läuft wie bisher in die Hash-Kette des Jahres (Format unverändert) mit `ENTRY_REVERSED`.
- **Tagelauf** `internal/daily`: ruft `ExpireApprovals` wie `ExpireReopenings`.
- `/vos/export`, `/vos/erase`, `/vos/records` (`records.go`), Fristlauf `purge.go`; Doku `docs/finanzen-verfahren.md` neuer Abschnitt „15. Vier-Augen“ + Änderungsverzeichnis, `docs/datenschutz/finanzen.md`.

## Nicht im Umfang
Differenz, Jahresabschluss, Kontoänderung als Freigabe; Ausschalten selbst als Freigabe; Oberfläche (Schalter, Seite „Freigaben“); Benachrichtigung „Freigabe wartet“; Abschnitt auf der Prüfseite; Umbau von `year_reopenings` in `approvals`.

## Akzeptanzkriterien
1. Nach Migration 0017 ist `four_eyes` 0; mit 0 liefert `POST /api/entries/{id}/reverse` wie bisher `201` mit Gegenbuchung, es entsteht keine Zeile in `approvals` (Tabellentest; bestehende Storno-Tests bleiben unverändert grün).
2. `PUT /api/settings` mit `four_eyes` braucht `finanzen.einrichten` (sonst `403`), ohne das Feld bleibt der Wert; jede Änderung schreibt `SETTINGS_CHANGED`/`FOUR_EYES_ON` bzw. `FOUR_EYES_OFF`.
3. Mit `four_eyes = 1` liefert Storno `202` mit PENDING-Freigabe, `expires_at` = +7 Tage, `payload_sha256` = SHA-256 der gespeicherten Payload; keine Buchung, keine Belegnummer verbraucht; `APPROVAL`/`REQUESTED`. Offensichtlich unzulässige Anträge (Eintrag unbekannt, schon storniert, Jahr geschlossen, `booked_on` ungültig, Restore offen) scheitern sofort mit denselben Fehlern wie ohne Vier-Augen.
4. Ein zweiter Storno-Antrag auf dieselbe Buchung (auch die andere Hälfte einer Umbuchung) während einer PENDING-Freigabe → `409 approval_pending`.
5. Bestätigung durch ein anderes Konto mit `finanzen.bestaetigen` (ohne `buchen`) oder `finanzen.buchen` und passendem `payload_sha256` bucht die Gegenbuchung(en) in derselben Transaktion (`created_by_sub` = anfragende Person, Umbuchung beide Hälften), Freigabe CONFIRMED, `ENTRY_REVERSED` und `APPROVAL`/`CONFIRMED` (sub = bestätigende Person); Kette prüft danach grün.
6. Fehlendes oder abweichendes `payload_sha256` → `409 payload_mismatch`; nichts ändert sich, Freigabe bleibt PENDING.
7. Bestätigt die anfragende Person → `403 same_person`, auch wenn sie inzwischen `finanzen.bestaetigen` hat (Test mit Rollenwechsel); ein direktes UPDATE auf CONFIRMED mit gleichem sub scheitert am CHECK (Store-Test).
8. Nach 7 Tagen (Testuhr) → `409 expired`, Zustand EXPIRED, `APPROVAL`/`EXPIRED` ohne sub; der Tagelauf setzt fällige Freigaben auf EXPIRED.
9. Ändert sich die Lage bis zur Bestätigung (Jahr geschlossen, Tag gezählt, Kasse würde negativ, Restore offen), antwortet die Bestätigung mit dem Fehler von `ReverseEntry`, rollt zurück und lässt die Freigabe PENDING; `cancel` setzt WITHDRAWN (anfragende Person) bzw. DECLINED (andere) mit Protokollzeile.
10. Rechtetabelle: nur `finanzen.lesen` → `403` auf confirm/cancel; `finanzen.teilkasse` allein → `403` auf confirm, Antrag auf fremdem Konto → `404`, `GET /api/approvals` zeigt nur eigene Konten.
11. `/vos/export` liefert eigene Freigaben (beantragt oder entschieden, mit Payload); `/vos/erase` setzt eigene PENDING auf WITHDRAWN, löscht sub aus nicht wirksamen und meldet wirksame als `retained`; `/vos/records` führt `approvals` (Zweck, Frist 1 Jahr); der Fristlauf löscht nach `retain_until`; Logs enthalten weder Payload noch Grund (Test auf Log-Ausgabe).
12. `docs/finanzen-verfahren.md` Abschnitt 15 und `docs/datenschutz/finanzen.md` beschreiben Schalter, Ablauf, Frist; `./scripts/check` grün.

## Sicherheit & Datenschutz
- Bindung an den Inhalt: Die Wirkung nutzt ausschließlich die gespeicherte Payload, nie Eingaben der Bestätigung; `payload_sha256` muss übereinstimmen.
- `same_person` über den sub (nicht die Rolle), doppelt: Go und CHECK. Die zweite Person ist nie Buchende im Sinne von `auditor_is_bookkeeper` (wie der Zeuge).
- Rechte: keine neuen Rechte; bestehende `finanzen.bestaetigen`, `finanzen.buchen`, `finanzen.einrichten`.
- Datenart „Freigaben“ (wer, wann, Payload mit Storno-Grund, der Namen enthalten kann): Zweck Vier-Augen-Kontrolle, lit. f; Frist 1 Jahr ab Antrag (`retention.ApprovalRetainUntil`, besteht schon). Der dauerhafte Nachweis liegt im `audit_log` (10 Jahre, ohne Texte/Beträge/Namen) und in der Buchung selbst.
- Modulgrenzen: nur Modul-eigene Tabellen; kein Kernzugriff neu.

## Bedienung
Keine Oberfläche in diesem Teil. Der Schalter erscheint erst mit F4d-iii zusammen mit der Seite „Freigaben“, damit niemand Vier-Augen einschaltet, ohne bestätigen zu können.

## Vorbild
Eigenes Muster F4a-ii (Wiederöffnen mit zweiter Person, `year_reopenings`): gleiche Zustände, Trigger, 7-Tage-Ablauf, Fehlercodes, Erase-Verhalten. Konzept `factory/jobs/konzept-finanzen/konzept-finanzen.md` Abschnitte 4, 6, 9 (E6).

## Festlegungen (nach Empfehlung)
- Eigene Tabelle `approvals`, `year_reopenings` bleibt: Wiederöffnen braucht immer zwei Personen (E6, E15) und hat eigene Prüfpunkte; der Code wird geteilt, nicht die Tabelle.
- Zustandsnamen wie bei Wiederöffnen (CONFIRMED/DECLINED/WITHDRAWN statt APPROVED/REJECTED aus dem Konzept), damit F4d-iii beide gleich zeigt.
- Antrag prüft vorab, Bestätigung prüft erneut; ein Fehler bei der Bestätigung lässt die Freigabe offen statt sie zu verwerfen.
- `created_by_sub` der Gegenbuchung = anfragende Person; `booked_on` bleibt der beantragte Tag (eine spät bestätigte Barbuchung kann `late` werden – gewollt sichtbar).
- Ausschalten mit offenen Freigaben lässt diese bestehen; sie laufen normal ab oder werden entschieden.
- Frist 1 Jahr ab Antrag gemäß Konzept, auch für wirksame Freigaben.

## Entscheidungen für den Maintainer
1. **Wer darf einen Storno freigeben?** (a) nur `finanzen.bestaetigen`; (b) jedes andere Konto mit `finanzen.bestaetigen` oder `finanzen.buchen` (Teilkasse allein nie); (c) wie E15 zusätzlich `finanzen.abschliessen`. Empfehlung (b): Vereine mit zwei Kassierern kommen ohne Vorstand aus, Teilkassen prüfen sich nicht gegenseitig. Bau kann mit (b) beginnen.
2. **Ausschalten von Vier-Augen** durch eine Person mit `finanzen.einrichten` kann die Kontrolle umgehen. (a) frei, nur protokolliert; (b) Ausschalten selbst als Freigabe. Empfehlung: (a) in F4d-i (keine UI, also nicht erreichbar für Nutzer), (b) in F4d-ii. Bau kann beginnen.
3. **Vereine mit nur einer berechtigten Person:** (a) Einschalten nur mit Hinweis, Rückziehen/Ausschalten jederzeit; (b) Einschalten sperren (bräuchte Mitgliederzählung im Kern). Empfehlung (a). Bau kann beginnen.
4. **Zeuge der Zählung (F3a-iii) und Differenz-Freigabe:** (a) unabhängig – Zeuge bestätigt die Zählung, Freigabe die Differenzbuchung; (b) Zeugenbestätigung gilt als Freigabe, wenn der Zeuge ein Bestätigungsrecht hat. Empfehlung (a), betrifft erst F4d-ii. Bau von F4d-i unabhängig.

## Später
- Finanzen F4d-ii: Vier-Augen für Differenzbuchung, Jahresabschluss und Kontoänderung (CASH_DIFF, CLOSE_YEAR, ACCOUNT_CHANGE) auf `approvals` mit Payload je Aktion, Ausschalten von Vier-Augen selbst als Freigabe – nach F4d-i (≤ 12 AK)
- Finanzen F4d-iii: Oberfläche „Freigaben“ (offene und entschiedene Freigaben samt Wiederöffnungen, Inhalt vor Bestätigung, Bestätigen/Ablehnen/Zurückziehen), Schalter in den Einstellungen mit Hinweis für Ein-Personen-Vereine, Storno-Dialog mit „wartet auf Freigabe“, Benachrichtigung „Freigabe wartet“ (neue Art → Zustimmung) – nach F4d-ii (≤ 12 AK)
- Finanzen F4d-iv: Prüfseite und Prüfbericht zeigen Freigaben und Vier-Augen-Schaltzeiten des Jahres – nach F4d-iii (≤ 8 AK)

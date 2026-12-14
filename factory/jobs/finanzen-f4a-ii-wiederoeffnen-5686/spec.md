# Finanzen F4a-ii: Jahr wiederöffnen mit Antrag und zweiter Person (Backend)

## Ziel
Ein abgeschlossenes Jahr kann der Kassenwart heute nicht mehr öffnen, auch wenn vor der Kassenprüfung ein Fehler auffällt. Danach stellt jemand mit `finanzen.abschliessen` einen Antrag mit Grund. Das Jahr ist erst wieder offen, wenn ein anderes Konto ihn bestätigt (R4-q/r, E15). Antrag, Bestätigung und alter Abschluss bleiben nachvollziehbar, und ab dem Prüfvermerk geht nichts mehr.

## Umfang
- **Migration 0010** (`store/migrations/0010_year_reopenings.sql`), Modulversion **2026.11.21**:
  - `year_reopenings` (id, year, closing_id → letzte `year_closings`-Zeile, reason 1–140 Zeichen, requested_by_sub, requested_at, expires_at = requested_at + 7 Tage, state `PENDING|CONFIRMED|DECLINED|WITHDRAWN|EXPIRED`, decided_by_sub, decided_at, discarded_draft_id?, retain_until). CHECK: bei `CONFIRMED` ist `decided_by_sub <> requested_by_sub`. Teil-Unique-Index: höchstens ein `PENDING` je Jahr und höchstens ein `CONFIRMED` je `closing_id`. Trigger: Nur `PENDING` → anderer Zustand (einmal, zusammen mit `decided_*`) und `*_sub` → NULL sind erlaubt. DELETE erst nach `retain_until`.
  - Trigger `fiscal_years_state` wird ersetzt: `OPEN`→`CLOSED` wie bisher. `CLOSED`→`OPEN` geht nur, wenn kein `audits` für das Jahr existiert, year+1 nicht `CLOSED` ist und für die letzte `year_closings`-Zeile ein `CONFIRMED`-Antrag existiert.
- **Store** (`store/reopening.go`): `RequestReopen(ctx, year, reason, closingID, sub)`, `ConfirmReopen(ctx, id, sub)`, `CancelReopen(ctx, id, sub)` und `ExpireReopenings(ctx)`. Jede dieser Funktionen läuft in einer Transaktion mit `_txlock=immediate` und lässt zuerst fällige Anträge verfallen. `ReopenYear(ctx, year, reopeningID)` ist die reine Wirkung ohne Rechteprüfung (für F4d). Sie setzt `CONFIRMED`, verwirft einen offenen Prüfentwurf (`DISCARDED`, Unterschriften bleiben) und setzt danach `fiscal_years.state = OPEN`. Diese Reihenfolge braucht der Trigger. Die Nebenläufigkeit regelt `Audited` (F4b) innerhalb derselben Transaktion.
- **Was beim Wiederöffnen bleibt** [Annahme, neu vorzulegen als R4-s…v]: Die `year_closings`-Zeile bleibt unverändert, und der Wiederabschluss legt eine neue Zeile an (F4a erlaubt das schon). Die `CARRIED`-Anfangsbestände von year+1 bleiben stehen und gesperrt (`409 opening_carried`). `CloseYear` überträgt sie beim Wiederabschluss neu, ein Konflikt sperrt wie R4-m. Wiederöffnen geht nur für das jüngste abgeschlossene Jahr.
- **API** (`api/reopening.go`, Routentabelle, nicht `partial`): Die Route bekommt das Feld `anyRight []string` (ODER, fail-closed, bei leerer Liste gilt `right`). F4d übernimmt es.
  - `POST /api/years/{year}/reopenings` (`abschliessen`): `{confirm, reason, closing_id}` → `201`.
  - `POST /api/reopenings/{id}/confirm` (`anyRight`: `abschliessen`, `bestaetigen`): `{confirm}` → `200`, Jahr `OPEN`.
  - `POST /api/reopenings/{id}/cancel` (`anyRight` wie oben): `{confirm}`. Ruft die antragstellende Person auf, wird der Antrag `WITHDRAWN`, sonst `DECLINED`.
  - `GET /api/years/{year}/closing` (F4a) bekommt `reopenings[]` (id, state, reason, requested_at, expires_at, decided_at, `mine`) und `reopen_blocked` (`null` oder ein Schlüssel `year_open|audited|next_year_closed|pending`). `sub` gibt die Antwort nie aus.
  - Fehlercodes: `400 unconfirmed|invalid`, `403 same_person`, `404`, `409 year_open`, `409 audited`, `409 next_year_closed`, `409 reopening_pending`, `409 closing_changed` (`closing_id` ist nicht der letzte Abschluss), `409 reopening_closed` (Antrag nicht `PENDING`), `409 expired`, `409 restore_unconfirmed`.
- `audit_log`: `REOPEN_REQUEST` (object: Antrag, detail `REQUESTED|WITHDRAWN|DECLINED|EXPIRED`), `YEAR_REOPENED` (object: Jahr, detail `OPEN`) und gegebenenfalls `AUDIT_DRAFT` `DISCARDED`. Gründe stehen nicht im Protokoll.
- **Prüfseite (F4b)**: `reopenings` bekommt `requests[]` mit allen `CONFIRMED`-Anträgen (Zeit, Grund, Zeit der Bestätigung, ohne `sub`). Der Prüfbericht zählt sie unter „Wiederöffnungen“.
- Daily-Lauf: `ExpireReopenings`. Export, Löschen, Fristlauf, Records siehe unten. Doku: `docs/finanzen-verfahren.md` mit dem Abschnitt „Wiederöffnen“ und dem Änderungsverzeichnis, `docs/datenschutz/finanzen.md` mit der Datenart und R4-s…w.

## Nicht im Umfang
Oberfläche (F4c), Benachrichtigung an mögliche Bestätiger, allgemeine `approvals` und Vier-Augen-Schalter (F4d), Ausweg bei Übernahme-Konflikt (eigener Job F4a-iii, siehe R4-w), Wiederöffnen älterer Jahre in einem Schritt.

## Akzeptanzkriterien
1. Migration 0010 läuft auf 0001–0009 mit Daten. `module.json` hat 2026.11.21, `vos module validate` ist grün. Direktes SQL scheitert in diesen Fällen: `CLOSED`→`OPEN` ohne `CONFIRMED`-Antrag, mit Vermerk oder bei geschlossenem year+1, ein zweiter `PENDING` je Jahr, `CONFIRMED` mit gleichem `sub`, ein Zustandswechsel von einem entschiedenen Antrag aus, Änderung von reason/year/closing_id.
2. Antrag auf `CLOSED`: `201` mit `expires_at` = +7 Tage. Abgelehnt werden: Grund leer oder > 140 Zeichen (`400 invalid`), fehlendes `confirm` (`400 unconfirmed`), offenes Jahr (`409 year_open`), Vermerk (`409 audited`), year+1 `CLOSED` (`409 next_year_closed`), offener Antrag (`409 reopening_pending`), falsche `closing_id` (`409 closing_changed`), offener Restore (`409 restore_unconfirmed`).
3. Bestätigung durch ein anderes Konto mit `abschliessen` oder nur `bestaetigen`: Das Jahr ist `OPEN`, der Antrag `CONFIRMED`, die alte `year_closings`-Zeile unverändert, die `CARRIED`-Bestände von year+1 sind unverändert und weiter gesperrt. Das Protokoll enthält `YEAR_REOPENED`.
4. Bestätigung durch dieselbe Person → `403 same_person`, auch wenn sie beide Rechte hat. Nach Ablauf (Uhr im Test +7 Tage) → `409 expired`, der Antrag ist `EXPIRED`, und ein neuer Antrag ist möglich. Nach `cancel` oder einer Entscheidung → `409 reopening_closed`. In keinem Fall ändert sich das Jahr.
5. Prüfvermerk zwischen Antrag und Bestätigung → `409 audited`. Ein offener Prüfentwurf wird mit der Bestätigung `DISCARDED`, seine Unterschriften bleiben, und Unterschreiben gibt danach `409 draft_closed`.
6. `cancel`: Die antragstellende Person erhält `WITHDRAWN`, ein anderes berechtigtes Konto `DECLINED`. Ohne `abschliessen` und `bestaetigen` gibt es `403`.
7. Nach dem Wiederöffnen gehen Buchen, Storno, Zählen und Entwurf im Jahr wieder. Der Wiederabschluss über `POST …/close` legt eine zweite `year_closings`-Zeile an und überträgt die Bestände neu (`OPENING_SET CARRIED` nur bei geändertem Wert). Ein Konflikt nach R4-m liefert `409 checklist_failed`.
8. `ExpireReopenings` im Daily-Lauf setzt fällige Anträge auf `EXPIRED` und schreibt `REOPEN_REQUEST EXPIRED`. Ein zweiter Lauf ändert nichts.
9. Rechte (Tabellentest): Antrag nur mit `abschliessen` (mit `bestaetigen`, `buchen`, `einrichten` oder `pruefen` → `403`). Bestätigen und `cancel` mit `abschliessen` oder `bestaetigen`, sonst `403`. Nur `teilkasse` → `403` auf allen neuen Routen. `anyRight` ist in `server_test` fail-closed getestet.
10. `GET …/closing` zeigt `reopenings[]` und `reopen_blocked` für jeden Sperrgrund. Die Prüfseite zeigt bestätigte Anträge mit Grund, `facts_sha256` ändert sich dadurch. Der Prüfbericht nennt die Zahl (Golden-Test).
11. `/vos/export` listet die eigenen Anträge und Entscheidungen. `/vos/erase` meldet `CONFIRMED` `retained`, setzt eigene `PENDING`-Anträge auf `WITHDRAWN` und leert die `sub` nicht wirksamer Anträge. Der Fristlauf löscht `CONFIRMED` mit dem Jahr und andere ein Jahr nach der Entscheidung, nicht früher. `/vos/records` nennt die Datenart.
12. Logs enthalten keine Gründe, Beträge oder `sub` (Log-Puffer-Test bei Antrag, Bestätigung und Ablehnung). Doku und R4-s…w sind geschrieben, `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die zweite Person ist zweifach gesichert: in Go (`403 same_person`) und per CHECK. Das Wiederöffnen sperren Go (`409 audited`) und der Trigger. Teilkassen bleiben fail-closed. Es gibt keinen Kern-Aufruf.
- Personenbezogene Daten sind `requested_by_sub`, `decided_by_sub` (pseudonym) und `reason` (Freitext, kann Namen enthalten). F4c weist im Formular darauf hin. Zweck ist der Nachweis von Änderungen an einem abgeschlossenen Jahr, Rechtsgrundlage lit. c/f. Fristen: `CONFIRMED` 31.12.year + 10 Jahre wie der Abschluss (E4), andere 1 Jahr nach Entscheidung (wie `approvals`).

### Mensch-Prüfpunkt R4 – neu vorzulegen (R4-q/r sind freigegeben)
- **R4-s Kette:** Wiederöffnen geht nur für das jüngste abgeschlossene Jahr. Ist auch das Folgejahr abgeschlossen, wird zuerst dieses wiedergeöffnet, mit eigenem Antrag. Sonst stünde ein abgeschlossenes Jahr auf Beständen, die sich noch ändern können.
- **R4-t Übernommene Bestände:** Die übernommenen Anfangsbestände des Folgejahres bleiben während der Öffnung stehen und von Hand gesperrt. Beim Wiederabschluss werden sie neu übertragen. Ein Konflikt sperrt wie R4-m.
- **R4-u Alter Abschluss:** Der alte Abschluss bleibt unverändert erhalten, der Wiederabschluss bekommt einen eigenen Datensatz. Die Prüfseite zeigt beide und jeden bestätigten Antrag mit Grund.
- **R4-v Offener Prüfentwurf und Anträge:** Ein offener Prüfentwurf wird mit der Bestätigung automatisch verworfen. Geleistete Unterschriften bleiben gespeichert, die Prüfer legen später neu an. Ein Antrag kann zurückgezogen (antragstellende Person) oder abgelehnt (andere berechtigte Person) werden. Es gibt höchstens einen offenen Antrag je Jahr. Nicht wirksame Anträge werden nach 1 Jahr gelöscht.
- **R4-w Ausweg bei Konflikt (R4-m) als eigener Job F4a-iii:** Ein Konflikt betrifft nur Barkassen. Deren Endbestand ist durch die Zählung am 31.12. festgelegt (R4-j). Eine Abweichung heißt deshalb: Der von Hand gesetzte Anfangsbestand des Folgejahres oder die Zählung am 31.12. war falsch, und spätere Zählungen haben das schon als Differenz gebucht. Den Anfangsbestand einfach zu überschreiben, würde gespeicherte Zählungen rückwirkend falsch machen. Vorschlag für F4a-iii: eine „Übertragskorrektur“ als eigene Buchung am 1.1. des Folgejahres (Kategorie „Kassendifferenz“, Grund Pflicht, nur bei Konflikt) und eine neue Zählung danach. Erst zur Freigabe vorlegen, nicht hier bauen.

## Schnittstelle für F4d/F4c
- F4d: Die Zustände `PENDING|CONFIRMED|DECLINED|WITHDRAWN|EXPIRED`, `expires_at`, `403 same_person`, `409 expired|reopening_closed`, `ExpireReopenings` im Daily-Lauf und `anyRight` in der Routentabelle entsprechen `approvals`. `ReopenYear` ist die reine Wirkung. Das Wiederöffnen bleibt in `year_reopenings`, weil es immer zwei Personen braucht, auch wenn Vier-Augen ausgeschaltet ist. Die Liste „Freigaben“ von F4d zeigt die Einträge mit.
- F4c: `reopenings[]`, `reopen_blocked` und `mine` im `GET …/closing`, die drei POST-Routen und die Fehlercodes als i18n-Schlüssel.

## Vorbild
Konzept D2/`approvals` (schwebender Auftrag, Wirkung bei zweiter Bestätigung in derselben Transaktion). OpenJVerein erlaubt das Löschen eines Abschlusses durch eine Person. Wir übernehmen das bewusst nicht.

## Später
F4a-iii Übertragskorrektur (R4-w). Benachrichtigung „Wiederöffnung beantragt“ an Konten mit `abschliessen`/`bestaetigen`. Anzeige offener Anträge in `GET /api/years`.

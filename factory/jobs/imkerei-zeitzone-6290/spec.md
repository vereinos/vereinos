# Imkerei: Tagesgrenzen in der Zeitzone des Vereins

## Ziel
Das Imkerei-Backend rechnet „heute“, „überfällig“ und das Kalenderjahr des Bestandsbuchs in UTC, die Geräte in Ortszeit. Zwischen 00:00 und 01:00/02:00 MEZ/MESZ zeigt der Server deshalb noch den Vortag: kein „erledigen“, die Runde kennt die heute geplante Durchsicht nicht, und ein Bestandsbuch-Eintrag aus der Silvesternacht landet im falschen Jahr. Danach rechnen alle Tagesgrenzen in `VOS_TIMEZONE` (Standard `Europe/Berlin`), also derselben Zone wie die Bestandsbuch-Frist seit bdabbd1.

## Umfang
- `modules/imkerei/internal/store/store.go`: neue Methode `func (s *Store) Location() *time.Location` (gibt `s.loc` zurück). Die Zone gibt es schon als `Options.Location`, nur der Getter fehlt noch.
- `internal/store/inspections.go`: aus `startOfDay(t)` wird `startOfDay(t, loc)`, also `time.Date(y, m, d, 0, 0, 0, 0, loc)` aus `t.In(loc).Date()`. Kein `Truncate(24h)`. Für „morgen“ immer `AddDate(0, 0, 1)` in `loc`, damit Tage mit 23 oder 25 Stunden stimmen. Das Ergebnis wird wie bisher mit `FormatTime` als UTC verglichen. Betroffen sind `markOverdue`, `DueToday` in `Inspections` und Doc-Kommentare (die „UTC“ dort streichen).
- `internal/store/round.go`: `round(...)` bekommt `loc`. Damit stehen `today` und `tomorrow` für `OpenInspection`/`DoneInspection` und für „letzte Durchsicht vor heute“ in der Vereinszone.
- `internal/api/server.go`: Das Interface `Store` bekommt `Location() *time.Location`.
- `internal/api/medicinerecord.go`: `recordYear` nimmt `s.Now().In(loc).Year()`. `from` ist der 1. Januar 00:00 in `loc`, `to` ist `from.AddDate(1,0,0)` minus 1 ms (Annahme: `MedicineRecords` filtert weiter inklusive, so wie heute). Doc-Kommentare „(UTC)“ ändern.
- `internal/ui/medicinerecord.go`: `MedicineRecord` bekommt das Feld `Location *time.Location` (nil = UTC). Daten im Ausdruck und im CSV (`date`, Zeile 153, und Zeile 330) sowie „erstellt“ werden in dieser Zone formatiert. So steht ein Eintrag von 00:30 am 1. Januar Ortszeit auch als 1. Januar im Bestandsbuch des neuen Jahres. Annahme: Ablaufdaten (Mitternacht UTC als Kalendertag) bleiben UTC-formatiert.
- `web/imkerei/src/pages/medicine-records.tsx`: Das Jahr kommt aus `getFullYear()` (Ortszeit des Geräts, Annahme: entspricht der Vereinszone) statt `getUTCFullYear()`, mit Test. Den Kommentar in `src/types/index.ts` zu `openInspectionId`/`doneInspectionId` von „UTC day“ auf „day in the club time zone“ ändern.
- `modules/imkerei/README.md`: „Tagesgrenze“ (Z. 85), Runde (Z. 59, 454), `due-today` (Z. 196), Status (Z. 272), Bestandsbuch Druck/CSV/Formate (Z. 368, 376, 384), Auswahl „Jahr“ (Z. 56) und `VOS_TIMEZONE` (Z. 122: gilt jetzt auch für Tagesgrenzen und das Jahr der Ausgabe). Den Absatz zur Mitternachts-Lücke durch die neue Regel ersetzen. Die Oberfläche teilt weiter nach dem lokalen Tag ein, das bleibt so.
- Keine Migration: Gespeicherte Zeitpunkte bleiben UTC. Ganztägige Planungen liegen auf lokalem Mittag und fallen in jeder europäischen Zone auf denselben Tag. `vos.go` bleibt unberührt, denn die `/vos/records`-Texte nennen für Durchsichten kein UTC und die Bestandsbuch-Frist schon die Vereinszone.

Backlog-Einträge, die der Job erledigt (Teilpunkte):
- Z. 282 (dieser Job), Teil Zeitzone und Jahresgrenze.
- Z. 276: „Tagesgrenze UTC des Servers gegenüber Ortszeit“.
- Z. 281/346: „kein ‚erledigen‘ kurz nach Mitternacht (Zeitzone im Backend)“.
- Z. 305/328: „‚Heute‘ im Stand-Modus ist der UTC-Tag des Servers“.

## Nicht im Umfang
- Planen mit Client-UUID: Das gibt es schon. `planCreateCommand` (`web/imkerei/src/lib/save.ts`) schickt `id: newId()`, und `createInspection` antwortet bei Wiederholung mit 200. Hier ist nichts zu tun.
- Erinnerungen per Kern-Benachrichtigung, Tageswechsel als Hintergrundjob.
- Zeiten, die keine Tagesgrenze sind: Fortschritt der Sammel-Durchsicht, `FormatTime`, API-Ausgabe (bleibt ISO 8601 UTC).
- `GET /api/inventory/medicine-records?from&to`: Grenzen vom Client, unverändert.
- `vos.go`, `/vos/export`.

## Akzeptanzkriterien
1. Store-Test mit `Location` = `Europe/Berlin` und fester Uhr `2026-07-14T22:30:00Z` (00:30 MESZ am 15.07.): Eine `SCHEDULED`-Durchsicht am 14.07. 12:00 lokal ist nach dem nächsten Lesen `OVERDUE`. Eine am 15.07. 12:00 lokal steht in `DueToday`. Mit `Location` = UTC bleibt das alte Verhalten (Gegenprobe).
2. Tabellentest `startOfDay` bzw. `DueToday` an den Sommerzeitwechseln: 2026-10-25 (25-Stunden-Tag) und 2027-03-28 (23-Stunden-Tag). Eine Durchsicht um 23:30 lokal gehört zu diesem Tag, eine um 00:30 lokal am Folgetag nicht. Grenzen sind `2026-10-24T22:00Z`–`2026-10-25T23:00Z` bzw. `2027-03-27T23:00Z`–`2027-03-28T22:00Z`.
3. Round-Test, Uhr 00:30 lokal: `openInspectionId` ist die heute (lokal) geplante Durchsicht, `doneInspectionId` eine heute nach 00:00 lokal erledigte. Eine vor 00:00 lokal erledigte zählt als `last`.
4. API-Test Bestandsbuch, Uhr `2026-12-31T23:30:00Z` (00:30 am 1.1.2027 in Berlin): `…/2027/csv` ist `200`, nicht `400`. Eine Behandlung zu diesem Zeitpunkt steht im CSV für 2027 mit Datum `2027-01-01` und fehlt in 2026.
5. Oberfläche: Test der Jahresauswahl mit gefälschter Uhr in der Silvesternacht (lokal schon neues Jahr) wählt das neue Jahr vor.
6. Keine neue SQL-Datei unter `migrations/`. `vos.go` ist unverändert. README nennt nirgends mehr UTC als Tagesgrenze für Durchsichten, Runde oder Bestandsbuch-Jahr.

## Sicherheit & Datenschutz
Keine neuen Daten, Rechte oder Endpunkte. Die Zone ist Konfiguration, kein Personenbezug, und darf wie bisher in der Log-Zeile `listening` stehen. Die Löschfristen bleiben unverändert (die Sperre rechnet schon in `loc`). Modulgrenze: nur Code in `modules/imkerei` und `web/imkerei`, kein Kern-Paket.

## Vorbild
Stockkarte rechnet „heute“ in der Ortszeit des Servers. Wir übernehmen die Idee, nehmen aber die ausdrücklich konfigurierte Vereinszone (wie `calendar.DefaultZone` im Kern) statt `TZ`.

## Später
- Erinnerungen über Kern-Benachrichtigung, die zur Tagesgrenze in `loc` auslösen.
- Die Zone vom Kern beziehen statt aus `VOS_TIMEZONE`, sobald der Kern-Vertrag sie anbietet. Die Oberfläche könnte sie dann für die Jahresauswahl ebenfalls nutzen.
- Bei Geräten in anderer Zone als der Verein: Hinweis in der Oberfläche.

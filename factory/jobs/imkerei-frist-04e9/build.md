# Build: imkerei-frist-04e9

## Runde 1
Status: FERTIG
Commits: f52b36f imkerei: medicine record hold ends five years after year of last entry
Geändert:
- `modules/imkerei/internal/store/holds.go`: `holdEnd` rechnet je Halterin das Fristende (1. Januar Y+6 UTC, Y = Jahr des jüngsten Eintrags aus Behandlungen, Erwerb/Korrekturen und gesperrten Einträgen); `holdAdministrations`/`holdAcquisitions` sperren alle Einträge, solange das Buch läuft, sonst nichts, und ziehen `held_until` der schon gesperrten Einträge nach; `PurgeHolds` rechnet je Person neu, verlängert `held_until` und löscht nur abgelaufene Bücher ganz.
- `modules/imkerei/internal/store/hives.go`, `apiaries.go`, `split.go`, `members.go`: Aufrufer geben die Halterin (`actor.Sub` bzw. `sub`) mit; Erase-Kommentar angepasst.
- `modules/imkerei/internal/store/holds_test.go`: `TestHolds` auf die neue Frist (3 statt 2 gesperrte Einträge, Ende 2031-01-01); neu `TestHoldEnd` (Kriterien 1–3 mit festen Daten, inkl. Jahresgrenze 2020-12-31T23:59:59Z) und `TestHoldExtends` (Kriterium 4).
- `modules/imkerei/internal/api/inventory_test.go`: `TestHoldOnErase` auf 3 gesperrte Einträge und Löschung am 2031-01-01.
- `modules/imkerei/internal/api/vos.go`: `/vos/records`-Texte de/en zur Frist (Behandlungen, Bewegungen, `medicine_record_holds`), Erase-Kommentar.
- `modules/imkerei/cmd/imkerei/main.go`: Kommentar am Ticker.
- `modules/imkerei/README.md`: Einleitung, Abschnitt „Sperre“ (Rechtsfrage-Notiz ersetzt durch die Maintainer-Vorgabe), `/vos/erase`, Datenarten-Tabelle.
Prüfungen: `./scripts/check` – grün; `go test -race ./modules/imkerei/...` in Docker `golang:1` mit `CGO_ENABLED=1` – grün.
Review-Punkte: keine (Runde 1).
Entscheidung zur Variante (Spec „Wähle die einfachere korrekte Variante“): Die Frist wird beim Löschen (`PurgeHolds`) ermittelt, nicht fest gespeichert. Grund: Neue Einträge entstehen über viele Pfade (Aktion einzeln, an Durchsichten per PATCH, Sammel-Durchsichten, Lagerbewegungen); `held_until` bei jedem davon nachzuziehen wäre fehleranfällig. Stattdessen rechnet eine Stelle (`holdEnd`) das Ende aus allen Einträgen, beim Sperren und beim stündlichen Aufräumen. `held_until` bleibt als Spalte (Migration 0008 unverändert, keine 0010 nötig) und wird beim Sperren und beim Aufräumen nachgezogen; es ist also höchstens eine Stunde alt und wirkt nie zu früh, weil das Aufräumen vor dem Löschen neu rechnet. `/vos/export` zeigt damit weiter ein brauchbares `heldUntil`.
Hinweise für Reviewer:
- Das Löschen eines einzelnen Eintrags (Korrektur) kann den jüngsten Eintrag entfernen und damit das Fristende verkürzen – wie bisher sperrt eine Korrektur nichts; das Ende folgt dann dem verbleibenden jüngsten Eintrag.
- Wer löscht, ist stets die Halterin (DeleteHive/DeleteApiary/UndoSplit mit `force` verlangen `OWNER`), deshalb reicht `actor.Sub` als Halterin für `holdAdministrations`.
- Jahr in UTC: `holdEnd` nutzt `t.UTC().Year()`; Test „record ended“ prüft 2020-12-31T23:59:59Z → Ende 2026-01-01.
- `PurgeHolds` läuft jetzt in einer Transaktion mit einer Abfrage je Halterin mit Sperren; bei Modulgröße unkritisch.

Status: OK

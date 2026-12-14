# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff: Die Rechte prüft weiter der Server. `PATCH`/`POST /api/hives` validiert `positionRow`/`positionCol` über `position()` mit `maxPosition` in `modules/imkerei/internal/api/hives.go` und kann `null` über `opt[int]` setzen. Das Formular bleibt hinter `editHives`/`ForbiddenPage` und braucht Netz (`useOnline`). Im Diff gibt es keinen neuen Weg zum Schreiben. Der Lageplan verlinkt nur auf `/hives/{id}`, die der Server wie bisher autorisiert. Neue Fremd-IDs kommen nicht hinzu.
- Offline-Schnappschuss `hives:`: `saveHives` (`web/imkerei/src/lib/offline.ts`) speichert genau 7 Felder, zusätzlich nur die zwei Ganzzahlen. Es bleibt bei `ownStore()` (Kontobindung, Löschen bei Kontowechsel), bei `putSnapshot` mit der vorhandenen Frist und bei `useKeepHives`/`useKeepable`, also nur bei Schreibrecht. Ohne Netz wird nichts bearbeitet: `OfflineHives` zeigt nur Links und keinen Weg zum Bearbeiten.
- React-`style`: Das sind nur Zahlen (`gridRow`/`gridColumn` aus Indizes, `repeat(${cols.length}, …)`). Es fließt kein Nutzertext in CSS. React setzt die Werte über das CSSOM, ohne `style`-Attribut im HTML. Das verträgt sich mit der CSP, und browsercheck ist laut build.md grün.
- Injection: Die Namen stehen als React-Textknoten (`{h.name}`), ohne `dangerouslySetInnerHTML`. Die Link-Ziele baut der Code aus Server-IDs als Router-Pfad. `?view` wird nur mit `=== 'plan'` verglichen und nicht ausgegeben. i18n-Interpolation gibt es nur für Zahlen (`row+1`, `col+1`, `count`).
- Eingaben: zod (`/^\d{1,4}$/`, 1–1001, beide oder keins) prüft nur zur Bequemlichkeit, maßgeblich ist die Prüfung auf dem Server. `hiveLayout` filtert mit `Number.isInteger`. Die Rastergröße ist durch den Bereich 0–1000 je Achse begrenzt.
- DSGVO: Reihe und Platz sind keine personenbezogenen Daten. Es gibt keine neuen Logs, keine Speicherung in `localStorage`, die Ansicht steht nur in der URL. `/vos/export` und `/vos/erase` enthalten die Felder schon (`vos.go`).
- Modulgrenzen, Lieferkette und Härtung: kein Go-Code, keine neue Abhängigkeit (`lucide-react` gab es schon), keine Änderung an Container oder Headern.
Urteil: OK

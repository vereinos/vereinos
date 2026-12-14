## Runde 1
Status: FERTIG
Commits: b308d28 dataexport: answer 200 null without a report, check records page
Geändert:
- `core/internal/dataexport/http.go`: `status` gibt bei `ErrNotFound` aus `Manager.Get` jetzt `200` mit `null` zurück (`no-store` kommt weiter aus `ServeHTTP`). Ein unbekanntes Mitglied scheitert vorher in `member()` und bleibt `404`.
- `core/internal/dataexport/http_test.go`: neuer Helfer `wantNull` (200, Body `null`, `Cache-Control: no-store`) für die drei bisherigen 404-Erwartungen; neuer Fall `GET …/members/unknown` → `404 not_found`.
- `web/app/src/lib/api.ts`: neue Funktion `apiGetOrNull`, die JSON-`null` als `null` zurückgibt. Antworten, die kein JSON sind, ergeben weiter `invalid_response`. `apiCall` bleibt unverändert (siehe Hinweise).
- `web/app/src/lib/api.test.ts` (neu): Tests für `apiGetOrNull` (null, kein JSON, Fehlercode) und dafür, dass `apiCall` JSON-`null` weiter ablehnt.
- `web/app/src/lib/data-export.ts`: `getExport` liest über `apiGetOrNull` und gibt bei `null` direkt `null` zurück; der 404-Zweig bleibt für ältere Kerne.
- `web/app/src/pages/my-data.test.tsx`: „keine Auskunft“ heißt in den Tests jetzt `200 null` (`none`). Neue parametrisierte Tests prüfen für `200 null` und für das alte `404 not_found` den leeren Zustand mit dem Button „Auskunft anfordern“ und dass `getExport` (eigene Auskunft und Auskunft eines Mitglieds) `null` liefert.
- `web/e2e/allow.ts`: Liste leer (`[]`), Kommentar angepasst.
- `web/e2e/src/allow.test.ts`: erwartet die leere Liste. Der Test für die Enge des Eintrags ist ersetzt durch „the 404 of the access report is no longer left out“.
- `web/e2e/src/report.test.ts`: neuer Test: ohne ausgenommene Befunde steht in `report.md` kein „Ausgenommen“, und in `report.json` hat jeder Lauf `allowed: []`.
- `web/e2e/flows/core/verarbeitungsverzeichnis.spec.ts` (neu): h1 `records.title`, Region `records.core` mit mindestens einem Listeneintrag, Region `records.toms.title`, `vos.check('Verarbeitungsverzeichnis')`. Der Ablauf druckt nicht und lädt nichts herunter.
- `docs/browserpruefung.md`: „Derzeit ist kein Befund eingetragen.“; Ablauf `core/verarbeitungsverzeichnis` in die Tabelle der Abläufe aufgenommen.
- `docs/datenschutz/auskunft.md`: `GET` antwortet ohne eigenen Auftrag mit `200` und `null`; Zeile 80 (unbekanntes Mitglied → `404`) unverändert.
- `factory/backlog.md`: auf Anweisung des Orchestrators nicht geändert.
Prüfungen:
- `./scripts/check`: grün. Vorher musste im WT einmal `cd web && pnpm install --frozen-lockfile` laufen, weil `tsc` für e2e fehlte.
- `./scripts/browsercheck --core`: Exit 0, 28/28 grün, `core/verarbeitungsverzeichnis` in allen 4 Projekten grün. `report.json` enthält 0 `allowed` und 0 `findings`; kein „Ausgenommen“ in `report.md`. Bericht in `.cache/browsercheck/20261104T143040Z`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Abweichung von der Spec, nur in der Umsetzung: `apiCall` warf bei einem JSON-Body `null` immer `invalid_response`. Die neuen vitest-Tests haben das sofort gezeigt. `apiCall` selbst habe ich bewusst nicht geändert: Mehrere Aufrufer casten das Ergebnis ohne Prüfung (`erasures.ts`, `accounts.ts`). Ein `null` würde dort zum Absturz statt zur Fehlermeldung. Deshalb gibt es `apiGetOrNull` nur für diesen Fall, mit Freigabe nur für tatsächlich geparstes `null`.
- `writeJSON(w, 200, nil)` kodiert zu `null\n`; der Test vergleicht nach `TrimSpace`.
- Die Sicherheitslage ist unverändert: Der fremde Auftrag ist für den Admin jetzt `200 null` statt `404`, also genauso unsichtbar.

## Runde 1
Status: FERTIG
Commits: 1685a5e e2e: report.md flow x project table over all flows
Geändert:
- `web/e2e/src/report.ts`: neue reine Funktion `flowTable(runs)` (gibt `{ head, rows: {flow, line, green}[], sum }` zurück; Abläufe und Projekte per `localeCompare` sortiert, ohne `selftest`, Zellen `grün` / `rot (n)` / `–`, Summenzeile). `markdown()` baut zuerst die ganze Tabelle. Passt sie nicht zusammen mit mindestens 5 Befundzeilen und dem Fuß in 40 Zeilen, kommt die kompakte Form: nur Zeilen mit mindestens einer nicht grünen Zelle plus Summe, darunter (nach einer Leerzeile, damit GFM sie nicht als Tabellenzeile liest) `Grün in allen Projekten (N): …` mit allen Namen. Platz für Befunde = 40 − (Kopf + Überschrift + Tabelle + Fuß), mindestens 5. Hilfsfunktion `join()` entfernt doppelte Leerzeilen; das abschließende `slice(0, MAX_LINES)` bleibt. `slice(0, 12)` ist weg.
- `web/e2e/src/report.test.ts`: 6 neue Tests (Akzeptanzkriterien 1–5, dazu ein Fall mit 40 Abläufen, der die Zusammenfassungszeile erzwingt). Bestehende Tests unverändert und grün.
- `docs/browserpruefung.md`: im Abschnitt „Ergebnis“, Punkt `report.md`, ein Satz zur Tabelle (Ablauf × Projekt, Zellen, Summenzeile, „Grün in allen Projekten“).
Prüfungen: ./scripts/check – grün. Der erste Lauf scheiterte unter Last (Load ~26) an einem fremden Test, der in die Zeitgrenze lief (`web/app` admin-modules-manage.test.tsx, „Test timed out in 5000ms“); die einmalige Wiederholung war komplett grün. Außerdem fehlten im Worktree `web/ui/node_modules`; dafür einmal `pnpm install --frozen-lockfile` (Lockfile unverändert).
`./scripts/browsercheck` (alle Abläufe, `--out .cache/browsercheck/build-r1`): Exit 0, 76 Läufe / 19 Abläufe in report.json, alle 19 in report.md genannt, 30 Zeilen:

```
# Browserprüfung imkerei: grün (Exit 0)

| Ablauf | desktop-dunkel | desktop-hell | mobile-dunkel | mobile-hell |
| --- | --- | --- | --- | --- |
| imkerei/am-stand | grün | grün | grün | grün |
| imkerei/bearbeiten-offline | grün | grün | grün | grün |
| imkerei/behandlungen | grün | grün | grün | grün |
| imkerei/bestandsbuch | grün | grün | grün | grün |
| imkerei/freigaben | grün | grün | grün | grün |
| imkerei/grundablauf | grün | grün | grün | grün |
| imkerei/karte | grün | grün | grün | grün |
| imkerei/karte-uebersicht | grün | grün | grün | grün |
| imkerei/lageplan | grün | grün | grün | grün |
| imkerei/lager | grün | grün | grün | grün |
| imkerei/loeschen-offline | grün | grün | grün | grün |
| imkerei/offline | grün | grün | grün | grün |
| imkerei/planung | grün | grün | grün | grün |
| imkerei/planung-offline | grün | grün | grün | grün |
| imkerei/sammel-offline | grün | grün | grün | grün |
| imkerei/uebersicht | grün | grün | grün | grün |
| imkerei/verlauf | grün | grün | grün | grün |
| imkerei/volk-offline | grün | grün | grün | grün |
| sdk/nav | grün | grün | grün | grün |
| **Summe** 76/76 grün | 19/19 | 19/19 | 19/19 | 19/19 |

Selbsttest: erkannt axe, console, csp, overflow.
CSP des Moduls: `default-src 'self'; script-src 'self' http://localhost:8399; connect-src 'self' http://localhost:8399; frame-ancestors 'none'`
Hinweise, kein Fehler: axe ungeprüft 60, Ziele < 48 px (mobil) 50; siehe hints in report.json.
Ordner: .cache/browsercheck/build-r1 (Pfade oben relativ dazu)
Dauer: 267 s
```

Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Die ganze Tabelle hat Vorrang, solange sie mit mindestens 5 Befundzeilen und dem vollständigen Fuß passt. Bei 21 × 4 mit einem roten Lauf (Kriterium 2) passt das noch (40 Zeilen, 8 Befundzeilen). Erst darüber (Test mit 40 Abläufen) greift die Zeile „Grün in allen Projekten“.
- Ein Ablauf, der in einem Projekt fehlt (`–`), gilt nicht als „grün in allen Projekten“ und bleibt als Tabellenzeile stehen.
- Ein gescheiterter Lauf ohne Befunde zeigt `rot (0)`, das folgt der Spec (n = Zahl der Befunde).
- Grenzfall, nicht abgedeckt: Gibt es so viele nicht grüne Zeilen, dass auch die kompakte Tabelle nicht passt, schneidet das abschließende `slice` am Ende ab. Dann fällt der Fuß zuerst weg, danach Summe und rote Zeilen. Das ist erst ab rund 25 roten Abläufen möglich.
- `flowTable` gibt statt des Beispiel-Typs `{ rows, greenFlows }` `{ head, rows: {flow, line, green}[], sum }` zurück, weil `markdown()` zwischen ganzer und kompakter Tabelle wählen muss. Die Funktion ist weiterhin rein und ohne Browser getestet.

## Runde 2
Status: FERTIG
Commits: f1abafd e2e: explain findings room estimate in report.md
Geändert: `web/e2e/src/report.ts` – der Platzhalter `['## Befunde']` für die `room`-Schätzung heißt jetzt `headingOnly`, ein kurzer Kommentar erklärt, warum nur die Überschrift eingesetzt wird (join() fasst Leerzeilen genau wie im fertigen Bericht zusammen; Abweichungen fängt das abschließende `slice` ab). Keine Verhaltensänderung.
Prüfungen: `pnpm --filter @vereinos/e2e unit` und `typecheck` grün; `./scripts/check` – erster Lauf rot durch Timeout in einem fremden App-Test unter Last (`admin-modules-manage.test.tsx`, 5000 ms), Wiederholung grün.
Review-Punkte:
- review-code-1 Befund 1 (niedrig, room-Schätzung unoffensichtlich): behoben.
- review-code-1 Befund 2 (niedrig, ungetesteter Grenzfall ab ~25 roten Abläufen): auf Anweisung nicht übernommen, der Orchestrator trägt ihn ins Backlog.
Hinweise für Reviewer: reine Lesbarkeitsänderung, Ausdruck unverändert.

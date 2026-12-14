# Build: Finanzen Sammeljob vor dem Release

## Runde 1
Status: FERTIG
Commits: f670d10d finanzen: no share of a negative basis, mark stale four-eyes sentence
Geändert:
- `web/finanzen/src/lib/share.ts`: `sharePercent` gibt bei negativer Grundlage `null` zurück. Da die Grundlage nicht negativ ist, entfällt das Abrunden ins Negative, es bleibt die ganzzahlige BigInt-Division. Der Kommentar ist angepasst.
- `modules/finanzen/internal/printout/overview.go`: `sharePercent` gibt bei negativer Grundlage `ok=false` zurück, die Zelle „Anteil“ bleibt damit leer. Die Korrektur fürs Abrunden negativer Werte ist entfallen.
- `web/finanzen/src/lib/balance.test.ts` (AK 1): −1, −30 und −1 000 000 ct ergeben `null`, 0 ergibt `0n`, 4 999 999/5 000 000 ergibt `99n`. Die übrigen Fälle sind unverändert.
- `web/finanzen/src/overview.test.tsx` (AK 2): neuer Fall „green with a negative basis“ (−30 ct). Geprüft wird: keine Zeile „Anteil“, Zustand „Grün“, Grenze vorhanden, Grundlage „-0,30 €“ hinter ihrem Label.
- `modules/finanzen/internal/printout/overview_test.go` (AK 3): `TestSharePercent` mit den Fällen aus AK 1 und 4 999 999 → 99. `math.MinInt64` ergibt jetzt `ok=false`. `TestLightRows` hat eine neue Zeile „green with a negative basis“ mit leerem Anteil. Die gedruckte Seite enthält die vollständige `<tr>` mit leerer Anteil-Zelle und kein „-1 %“.
- `docs/finanzen-verfahren.md` (AK 4):
  - Abschnitt 16, „Oberfläche (F4d-ii)“: Der Satz ist als *überholt seit F4d-v* gekennzeichnet und verweist auf **Benachrichtigung (F4d-v)**. Der Satz selbst bleibt stehen.
  - Abschnitt 10, Druck: „Anteil (abgerundet; bei negativer Grundlage leer)“.
  - Änderungsverzeichnis: neue Zeile 2026.11.78 und unter der Tabelle ein „Vermerk zu 2026.11.43“. Bestehende Zeilen sind unverändert.
- `modules/finanzen/module.json`, `modules/finanzen/README.md` (AK 5): Version 2026.11.78, Stand-Zeile mit Eintrag „Sammeljob Finanzen“. Der Oberflächen-Abschnitt sagt jetzt „Anteil … bei negativer Grundlage weggelassen“.

Prüfungen:
- `./scripts/check` grün. Gelaufen ist es auf dem Stand, der unverändert committet wurde. Vorher wurde im Worktree `pnpm install --frozen-lockfile` ausgeführt, damit die Web-Prüfungen nicht übersprungen werden. finanzen vitest: 1620 Tests bestanden.
- `./scripts/browsercheck --module finanzen` auf f670d10d: grün, Exit 0. 108/108 Abläufe grün, Vorjahr grün, 243 Tests. Bericht unter `WT/.cache/browsercheck/sammeljob-aff0-f670d10d/report.md`.
- Es gibt keine Datei `0032_*.sql`, die letzte Migration bleibt `0031_imports.sql`.

Review-Punkte: keine (Runde 1).

Hinweise für Reviewer:
- Vermerk zu 2026.11.43: Laut `git log -S` hat der Job „Stand-Schutz Haushaltsplan“ (d9dc3796) auf seinem Branch 2026.11.43 gesetzt und ist als 2026.11.46 nach `main` gekommen. Der Vermerk sagt das so. Die Spec schreibt nur „(aus F4d-i)“: Bemerkt wurde die Lücke im Review von F4d-i.
- Die Hilfeseite `docs/hilfe/de/finanzen-auswertung.md` („den Anteil (abgerundet)“) ist nicht geändert. Laut Spec gibt es keine Hilfe-Seite und keine Wortlaut-Glättungen. Der Satz ist weiter richtig, nur unvollständig.
- Ampelzustand, Grundlage und Grenze sind nicht angefasst. Geändert ist nur der Anteil.

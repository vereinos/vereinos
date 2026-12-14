# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Exit 0, auf f670d10d; finanzen vitest 49 Dateien, 1620 Tests)

Geprüft: Diff `main...HEAD` (ein Commit, f670d10d), Browserbericht `.cache/browsercheck/sammeljob-aff0-f670d10d/report.md` (grün, Exit 0, 108/108 Abläufe, 243 Tests).

Akzeptanzkriterien:
- AK 1: erfüllt. `share.ts` gibt bei negativer Grundlage `null` zurück, die Fälle stehen in `balance.test.ts`. Ohne negative Werte ist die BigInt-Division gleich dem bisherigen Abrunden.
- AK 2: erfüllt. Der neue Fall in `overview.test.tsx` prüft Zustand, Grundlage und Grenze und dass die Zeile „Anteil“ fehlt.
- AK 3: erfüllt. `TestSharePercent` ist tabellengetrieben, die gedruckte Zeile hat eine leere Zelle „Anteil“ und die Seite kein „-1 %“. Außer Übersicht und Druck gibt es keine weitere Aufrufstelle von `sharePercent`.
- AK 4: erfüllt. Der Satz ist als überholt gekennzeichnet und verweist auf „Benachrichtigung (F4d-v)“. Vermerk und Zeile 2026.11.78 mit dem geforderten Wortlaut sind vorhanden.
- AK 5: erfüllt. `module.json` und README nennen 2026.11.78, es gibt keine Datei `0032_*.sql`.

Vermerk 2026.11.43 gegen die Git-Historie: Die Aussagen treffen zu.
- d9dc3796 (Stand-Schutz) setzt auf dem Job-Branch 2026.11.43.
- Die Version auf `main` (First-Parent) springt von 2026.11.42 (39e63440) auf 2026.11.44 (2237f702, Plan Folgejahr), dann folgt .45 (F6-i).
- Der Stand-Schutz kam mit bfc72fc0 als 2026.11.46 nach `main`.
- Die Lücke ist in `factory/jobs/finanzen-f4d-vier-augen-c255/review-code-2.md` (F4d-i) vermerkt.
- Unter den vorhandenen Tags trägt der letzte nicht 2026.11.43; auf `main` gab es diese Modulversion nie.

## Befunde
1. [niedrig] docs/hilfe/de/finanzen-auswertung.md:23 (ebenso en) – „den Anteil (abgerundet)“ sagt nicht, dass der Anteil bei negativer Grundlage fehlt. Der Satz ist nicht falsch, und die Spec schließt eine Änderung der Hilfe-Seite aus. → Keine Änderung in diesem Job nötig.

Urteil: OK

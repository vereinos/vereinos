# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (eigener Lauf auf 1bf5b82e, Exit 0, „✓ all checks passed“, `# skipped 0`; Vitest spenden 22 Dateien/475 Tests, beitraege 535; Worktree danach unverändert). Browsercheck nicht neu gestartet.

## Befunde
1. [niedrig] `factory/jobs/sammeljob-spenden-release-0105/build.md:43` – Die Angabe „spenden 534 Tests“ aus Runde 1 ist falsch. 534 ist die Zahl von `web/beitraege` auf f5567748 (nachgezählt: 18 Dateien/534 Tests). spenden hatte dort 474. Es sind keine Tests verschwunden (Zählung unten). → Zeile bei Gelegenheit berichtigen, kein Codebefund.
2. [niedrig] `web/spenden/src/pages/setup.tsx:162-166` – `clubRefused` wird nur in `go` und `call` zurückgesetzt. Bricht ein zweites „Weiter“ in Schritt 1 schon an `clubProblems` ab (etwa nach dem Leeren eines Pflichtfelds), bleibt der allgemeine Hinweis neben den Feldfehlern stehen. → Bei Gelegenheit in `next` mit zurücksetzen.

## Testzahl spenden (534 gegen 475)
Selbst gezählt mit `vitest run` (JSON-Bericht) in Kopien (`git archive`) im Scratchpad:

| Stand | Dateien | Tests | übersprungen/todo | rot |
|---|---|---|---|---|
| main 3a397f3d | 22 | 472 | 0 | 0 |
| f5567748 | 22 | 474 | 0 | 0 |
| HEAD 1bf5b82e | 22 | 475 | 0 | 0 |

- Namensvergleich main → f5567748: nichts entfernt, 2 neu (AK 5, AK 6).
- f5567748 → HEAD: 2 neu (`it.each` ohne `field` und mit unbekanntem `field`), 1 entfernt: „step 1 keeps a 400 at the field and stays“. Er verlangte den Rückfall auf den Vereinsnamen, also das in Runde 2 bewusst geänderte Verhalten; der Ersatz prüft Verbleib in Schritt 1 und zusätzlich, dass kein Feld markiert ist.
- Kein `.skip`, `.only`, `.todo`, `skipIf` oder `runIf` in `web/spenden/src` auf 2706686e, main, f5567748 und HEAD; überall 22 Testdateien; Vitest-Konfiguration unverändert.

## Geprüft ohne Befund
- Befund 1 [hoch] aus Runde 1 ist behoben. Am echten Handler in einer Kopie nachgestellt: `tax_office: null` → `400 {"error":"invalid","field":"tax_office"}`, `club_address: null` → `field: "club_address"`, Nullbreite im Finanzamt → `field: "tax_office"`; falscher Typ → `400` ohne `field`; unbekannte Rolle weiter `422 unknown_role`. `Validate` liefert genau die neun Namen, die `SERVER_FIELDS` kennt, jeder zeigt auf ein Feld von `ClubDraft`; das README nennt dieselben neun. `TestSettings` prüft `field` je Fall am echten Server, auch dessen Fehlen. `errors.Is(err, ErrInvalid)` bleibt wahr.
- Unbekanntes oder fehlendes `field`: allgemeiner Hinweis `setup.club.refusedAll` (`role="alert"`, de und en), kein `aria-invalid`, alte Feldfehler werden geleert, Schritt 1 bleibt. Schritt 2–5 unverändert mit Weg zu den Vereinsdaten. Damit ist AK 6 samt Rückfall sinngemäß erfüllt; die Spec nannte als Rückfall `club_name`, die Abweichung folgt aus dem Befund und beschuldigt kein falsches Feld.
- Anschriftblock: Start nur vor `deadline − runBlockTime` (3 s + 10 s = 13 s). `runDonors` macht je Block höchstens eine Adressanfrage (`runBatch` ≤ `MaxAddressBatch`) und einen Registerabruf, die Schranke passt. Die Auswahl endet damit spätestens bei 7 s plus laufendem Block und lässt Zeit zum Ausstellen (entschärft auch Befund 2 aus Runde 1). Fortschrittsregel (`issuable > 0`) unverändert, `TestRunBudgetProgress` grün.
- `TestRunBudgetSlowCore`: injizierte Uhr, keine echten Wartezeiten; prüft zwei Blöcke, Ende innerhalb des Budgets, `remaining` und den Folgeaufruf. `TestRunBudget`, `…Addresses`, `…Progress` grün.
- Merge 6be9bff7: ohne Konfliktauflösung, bringt nur den Stand von main (Beiträge, Backlog).

Urteil: OK

## Runde 1
Status: FERTIG
Commits: 33cadfd Count every test in the browser check, not one per flow
Geändert:
- `web/e2e/src/report.ts`: der Reporter sammelt je Test (Schlüssel Projekt + `test.id`, letzter Versuch zählt) und fasst erst in `onEnd` über die reine Funktion `mergeRuns` zusammen (schlechtester Status failed > interrupted > skipped > passed, Befunde/Hinweise/allowed zusammengeführt und entdoppelt, Screenshots entdoppelt, Trace des ersten roten Tests in Dateireihenfolge aus `suite.allTests()`). Neu: `Run.status` mit vier Werten, `Run.tests[]`, `onBegin` (angekündigte Tests), `onError`. Hat ein gescheiterter Test keinen Befund `step`, ergänzt `mergeRuns` einen aus der Fehlermeldung, außer der Test scheiterte nur an seinen eigenen Befunden („N Befund(e), siehe report.md“, dann erklären die Befunde schon die rote Zelle). `summarize` hat neue Exit-2-Fälle (Playwright unterbrochen, Fehler außerhalb von Tests, abgebrochener Test, gemeldet, aber nie beendet; alle mit „Prüfung abgebrochen, nicht alle Abläufe liefen.“), übersprungen ergibt Exit 1, und die Selbsttest-Bedingung wurde erweitert (`failed_test_detected`, `tests`). `flowTable` hat die neuen Zellen `abgebrochen` und `übersprungen`. `markdown` hat die Zeile `Tests: …` (`testLine`), und wenn selbst die verkleinerte Tabelle nicht passt, steht dort eine Zeile „… und N weitere nicht grüne Abläufe“, damit `report.md` auch bei 100 × 4 gemischten Läufen höchstens 40 Zeilen hat und Summe, `Tests:` und `Dauer` behält.
- `web/e2e/src/findings.ts`: Konstanten `SELFTEST_FAILING` (Titel des absichtlich scheiternden Tests) und `FINDINGS_ERROR`.
- `web/e2e/src/check.ts`: wirft die Meldung zu den Befunden über `FINDINGS_ERROR`, sonst unverändert.
- `web/e2e/flows/selftest.spec.ts`: Tests `Selbsttest: absichtlich gescheitert` (vos, `vos.check`, dann `expect(1).toBe(2)`) und `Selbsttest: danach grün`.
- `web/e2e/src/report.test.ts`: Hilfsfunktionen an das neue `Run` angepasst, 11 neue Tests für die Akzeptanzkriterien 1 bis 6 und für die Schwärzung von `tests[].error`. Der alte Test, der `rot (0)` erwartete, prüft jetzt über `mergeRuns` `rot (1)`.
- `scripts/browsercheck`: Kopfkommentar und Hilfetext (Exit-Zeilen, `--selftest` mit dem gescheiterten Test).
- `docs/browserpruefung.md`: Exit-Tabelle, Absatz „Jeder Test zählt“, Ergebnis (neue Zellen, Zeile `Tests:`, `status`-Werte, `tests[]`, `failed_test_detected`), Trace des ersten roten Tests, Selbsttest-Absatz, Hinweis zu `übersprungen` bei Exit 1, neue Zeilen unter „Fehler verstehen“.

Prüfungen: `./scripts/check` grün (Exit 0, e2e-Unit `# pass 41`, `# fail 0`, `# skipped 0`). Ein erster Lauf war rot, weil `web/app` `src/pages/admin-terminal.test.tsx` („no intro“) scheiterte, während parallel die Images der Browserprüfung gebaut wurden. Einzeln lief der Test 3 × grün und im zweiten Gesamtlauf ebenfalls. Er hat mit diesem Job nichts zu tun und ist vermutlich unter Last wackelig.

Browserläufe (Ausgabe unter `WT/.cache/bc/`):
- AK 7: `./scripts/browsercheck --selftest`: **Exit 1**. `report.md` meldet axe, Waagrechtes Scrollen, Konsole und CSP sowie **Schritt** „nach „Prüfseite“: Error: scheitert absichtlich expect(received).toBe(expected)“, dazu `Tests: 2 bestanden, 1 gescheitert` und „Selbsttest: erkannt axe, console, csp, overflow und der absichtlich gescheiterte Test.“
- AK 7: `./scripts/browsercheck --flow planung`: **Exit 0**, `imkerei/planung` grün in allen 4 Projekten, `Tests: 4 bestanden`, Selbsttest erkannt. Der absichtliche Fehlschlag färbt den Modullauf nicht rot.
- AK 8, Gegenprobe (lokal, nicht committet, danach mit `git checkout` zurückgesetzt, Arbeitsbaum sauber): `expect(1).toBe(2);` im ersten Test von `web/e2e/flows/core/module-update.spec.ts` („Modul mit Zustimmung aktualisieren“), direkt nach `page.goto`. `./scripts/browsercheck --core --flow core/module-update` ergab **Exit 1**, `| core/module-update | rot (1) | rot (1) | rot (1) | rot (1) |`, `Summe 0/4 grün`, `Tests: 12 bestanden, 4 gescheitert`. Vor dem Job hätten die später fertigen grünen Tests das überdeckt. Ohne die Änderung ist die Zeile grün (siehe `--core` unten).

Nachlauf (AK 11):
| Befehl | Exit | Ergebnis |
| --- | --- | --- |
| `./scripts/browsercheck --core` | 0 | 64/64 grün (16 Abläufe × 4 Projekte), `Tests: 76 bestanden`, `core/module-update` grün in allen Projekten |
| `./scripts/browsercheck` (Imkerei) | 0 | 80/80 grün (20 × 4), `Tests: 108 bestanden`, Selbsttest erkannt |
| `./scripts/browsercheck --module chat` | 0 | 20/20 grün (5 × 4), `Tests: 20 bestanden`, Selbsttest erkannt |

Mit der strengeren Zählung ist kein Ablauf neu rot geworden. Die Folgejobs für reparierte Abläufe entfallen deshalb.

Review-Punkte: keine (Runde 1).

Hinweise für Reviewer:
- Reihenfolge in `summarize`: Zeitlimit, Playwright unterbrochen, Einrichtung des Kerns (`--core`), `onError`, abgebrochene Tests, nie beendete Tests, dann der Selbsttest. Die Einrichtung steht vor den Abbruchfällen, damit es bei gescheiterter Einrichtung bei deren Meldung bleibt (AK 3), auch wenn danach Tests nie endeten.
- Übersprungene Abläufe nach gescheiterter Einrichtung lässt der Reporter jetzt in `runs` stehen (Zelle `übersprungen`), statt sie wie bisher wegzulassen. Exit und Meldung bleiben bei der Einrichtung.
- Für die vier Befundarten des Selbsttests zählen nur Befunde außer `step`, weil der absichtliche Test einen `step`-Befund bringt. Zusätzlich muss jeder andere Test der Datei bestanden haben, sonst Exit 2 mit „Selbsttest: „…“ nicht bestanden“. Die alte Bedingung „Selbsttest bestanden“ gilt damit weiter für den Haupttest.
- Die Zeile `Tests:` zählt die Tests der Abläufe ohne Selbsttest und Einrichtung, mit `--selftest` allein die Tests des Selbsttests.
- `report.json` behält `result: setup_failed` auch für die neuen Abbruchfälle (Exit 2). Einen neuen `result`-Wert gibt es nicht, damit Leser von `report.json` unverändert funktionieren.

Vorschlag Folgejob (nicht behoben, nicht im Umfang): Mehrere Tests in einer Spec-Datei schreiben ihre Screenshots in denselben Ordner `screenshots/<ablauf>/<projekt>/` und zählen dort jeweils ab `01-` (`Vos.n` je Test). Sie überschreiben sich also gegenseitig, beobachtet beim Selbsttest (`01-prufseite.png` aus zwei Tests), und betroffen ist auch `core/module-update`. Ein Befund kann so auf das Bild eines anderen Tests zeigen. Vorschlag: Unterordner oder Präfix je Test, etwa `NN-<test-slug>-…`.

## Runde 2
Status: FERTIG
Commits: 4ee8623 Black out secrets before cutting, strip all escapes
Geändert:
- `web/e2e/src/redact.ts`: `runSecrets()` (aus `report.ts` hierher verschoben, damit auch `check.ts` im Worker es nutzt) und neu `clean(text, secrets, max)` = `plain(redact(strip(text), secrets), max)`: erst Steuerfolgen entfernen (damit kein Farbcode ein Geheimnis zerteilt), dann schwärzen, erst danach kürzen.
- `web/e2e/src/report.ts`: `onTestEnd` holt `runSecrets()` (nicht in `onBegin`, weil die Passkey-Schlüssel erst während der Einrichtung entstehen), schwärzt den Anhang `vos-findings` als JSON-Text vor `JSON.parse` und die Fehlermeldung über `clean`; `onError` nutzt `clean(…, 240)`. Damit sind alle Texte geschwärzt, bevor `mergeRuns`, `summarize` (`why`, `errors`) und `line` (160) kürzen. Die Schwärzung von `report.json`/`report.md` in `onEnd` bleibt als zweite Stufe.
- `web/e2e/src/check.ts`: Befund `step` sowie Konsolen- und Seitenfehler über `clean(…, runSecrets())` statt `plain` – hier kürzte schon der Worker auf 300 Zeichen, bevor der Reporter etwas sah.
- `web/e2e/src/findings.ts`: neue Funktion `strip` entfernt CSI-Folgen, OSC-Folgen (mit BEL, ST oder unbeendet), kurze ESC-Folgen (z. B. `ESC c`, `ESC ( B`) und alle C0-Steuerzeichen außer `\n`/`\t`, dazu DEL und C1. `plain` = `strip`, trimmen, kürzen.
- `web/e2e/src/report.test.ts`: Test „clean blacks out a secret across the cut before it cuts“ (Einrichtungscode mit Bindestrichen über Kante 300, ohne Bindestriche über Kante 240, Passkey-Schlüssel über Kante 160; prüft jeweils, dass „erst kürzen“ den Anfang stehen ließe und `clean` ihn schwärzt, plus `report.md` über `line`). Tabellengetriebener Test für `strip` (Farbe, `ESC[2J`/Cursor, OSC-Titel mit BEL, OSC-Link mit ST, kurze ESC-Formen, BEL/BS/CR/DEL/C1-CSI, `\n`/`\t` bleiben).
- `scripts/browsercheck`: lange Kommentarzeile im Kopf umbrochen.

Prüfungen: `./scripts/check` – grün (Exit 0, e2e-Unit `# tests 43`, `# pass 43`, `# fail 0`, `# skipped 0`; Protokoll `WT/.cache/check-r2.log`). `./scripts/browsercheck --selftest`: **Exit 1** wie erwartet (absichtliche Befunde, `Tests: 2 bestanden, 1 gescheitert`, „Selbsttest: erkannt axe, console, csp, overflow und der absichtlich gescheiterte Test.“; Protokoll `WT/.cache/selftest-r2.log`).

Review-Punkte:
- Security 1 (erst schwärzen, dann kürzen): behoben, über die Empfehlung hinaus auch in `check.ts` (Worker), wo der `step`-Befund bereits gekürzt wurde. `runSecrets()` wird in `onTestEnd`/`onError` statt einmal in `onBegin` geholt, weil die Passkey-Dateien beim Start noch nicht existieren.
- Security 2 (`plain` entfernt alle Steuerfolgen): behoben über `strip`, Unit-Test.
- Code 1 (Kommentarzeile umbrechen): behoben.

Hinweise für Reviewer:
- `strip` entfernt auch `\r`; CRLF-Meldungen werden damit zu LF, was für Markdown keinen Unterschied macht.
- `runSecrets()` liest bei jedem Testende und jedem Konsolen-/Seitenfehler das kleine Verzeichnis `/tmp/vos-e2e-core`; das ist billig und hält den Code ohne Zwischenspeicher.

# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Exit 0, `✓ all checks passed`, 78 Skript-Tests, 0 übersprungen, 2 min 18 s). `./scripts/browsercheck --module finanzen` – Exit 0, Zeile `Tests: 135 bestanden`, kein „bekannte Fehler“ in der Ausgabe, Dauer 195 s.

## Befunde
1. [niedrig] web/e2e/flows/finanzen-vorjahr/known.ts – Die Datei wird nach diesem Job von keinem Test benutzt (`grep`: nur Doku und web/e2e/src/report.ts, der das Wort erwähnt). Toter Code bis F10-iii. Vertretbar, weil F10-iii dieselbe Datei anlegen soll und die Spec sie verlangt → so lassen, im Backlog bei F10-iii vermerken, dass die Datei schon da ist.
2. [niedrig] printout/report.css – Das CSS der anderen vier Druckseiten ist nur durch `TestAuditNarrow` (Textvergleich der Regeln) und die CSP-Hash-Tests (rechnen nach, prüfen nicht das Aussehen) abgedeckt. Der Golden-Vergleich schneidet das CSS heraus, das ist so gewollt. Die Messung bei 360 px stammt aus dem Bericht, nicht aus einem Test → akzeptabel, kein Layout-Test im Repo vorgesehen.
3. [niedrig] audit.tsx `focusFirstError`/`sign` – `window.setTimeout(…, 0)` ohne Aufräumen. Folgenlos, weil nur nach Nutzeraktion und ein ungültiges Element nur `undefined?.focus()` ergibt. Kein Handlungsbedarf.

## Zu den Prüfpunkten
1. Fokus: Meldung mit `focus` wird erst nach `await refresh()` gesetzt, nur in `run` (also nach Nutzeraktion). `close(false)` bei Erfolg, „Abbrechen“ und RELOAD-Ablehnung behalten `restore`. Fokus bei Feldfehlern nutzt `aria-invalid`, bei Optionsgruppen die gewählte oder erste Option. Leerer Name geht ans Namensfeld. Die letzte Unterschrift wird durch die Meldung abgedeckt, weil sie nach dem Neuladen gesetzt wird. Die Tests halten den Reload mit `server.hold` an, das ist aussagekräftig. Laut Bericht scheitern sie gegen die alte Datei.
2. Go: `plural` gibt bei 1 den Singular, bei 0, 2 und mehr den Plural. Alle Stellen sind geändert (Prüfbericht, Entwurf, Kassenbericht, Jahresübersicht) und in `TestAuditPlural` mit 0/1/2/412 getestet. `germanList` liefert „A, B und C“ und „keine“. `TestAuditRightNames` vergleicht mit de.json und `store.AuditorRights`: Ein neues Recht ohne Namen oder ohne UI-Text macht den Test rot (Anzahl und Name je Recht).
3. Abweichungen: Die Regel `.facts th` nur für die Prüfseite ist sinngemäß AK 6, denn dort bricht kein `th` mehr „anywhere“. Das globale Ändern hätte Kassenbericht und Jahresübersicht verschlechtert, und das ist gemessen belegt. `break-word` statt `anywhere` bei `.val` ist begründet. Goldens: Nur zwei ändern sich, weil die anderen kein geändertes HTML haben (Fixture mit 412 Buchungen). Das ist plausibel.
4. /closing: `reopenBlock` prüft „geprüft“ vor „Folgejahr geschlossen“, also steht `reopen_blocked === 'audited'` verlässlich. Der Abschnitt erscheint weiter nur mit `may.audit`. de und en sind vorhanden (Zeile 1103), Tests dazu sind da.
5. E2E: Keine `knownBug`/`test.fail` mehr in pruefung.spec.ts, @fokus nur in hellen Projekten. Der Lauf ist grün mit 135 Tests.
6. Version 2026.11.31 und Doku (browserpruefung.md, finanzen-verfahren.md, README) passen.

Urteil: OK

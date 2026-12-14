## Runde 1
Status: FERTIG
Commits:
- 3cd3a092 finanzen: pin the import previews the wizard builds on
- bea9644d finanzen: import wizard for old Excel records (F2b-ii), first stand
- da571fa1 finanzen: import wizard tests, e2e flow and docs (F2b-ii)
- 12a395cd finanzen: import errors of the target as the server names them
- b44d33f0 finanzen: keep the error count of the preview out of JSX text

**Backend: keine Änderung am Produktionscode.** Die Annahme der Spec trägt. Neu ist nur ein Go-Test, `modules/finanzen/internal/api/imports_ui_test.go` (`TestImportUIProbes`), der gegen den echten Handler und `kassenbuch-2025.csv` festhält:
(a) Eine Vorschau mit Spalten, die keine Datei hat (`vos:date` usw.), antwortet `422 invalid_file`/`column_missing` mit `columns`. Das gilt für Kopfzeile 1 (Titelzeile) und 2. `field` nennt eine der fehlenden Spalten, welche, ist nicht festgelegt, weil die Map-Reihenfolge in `Apply` zufällig ist.
(b) Eine Vorschau mit Kontospalte und nur dem Platzhalter `accounts: {"": <Konto>}` antwortet `200` mit `values.accounts` = Bank/Kasse und 12 Kategorien. Der Platzhalter passt nur auf leere Zellen.
Beide Vorschauen schreiben nichts. Weil eine Go-Testdatei dazukommt, ist AK 1 („kein Go-Code geändert“) für Produktionscode erfüllt, für Tests bewusst nicht. Dazu kommt `docs/hilfe/hilfe_test.go`, das die zwei neuen Hilfeseiten in seine Listen aufnimmt.

Geändert:
- `web/finanzen/src/pages/import.tsx`: Seite `/import?year=` mit der Erklärkarte bei fehlenden Rechten, dem Hinweis ohne offenes Jahr und dem Assistenten (7 Schritte, Später/Jetzt nicht, Prüfung pro Schritt, Übernahme, Antwortcodes).
- `components/import-steps.tsx` (Datei, Spalten, Konten, Kategorien und Muster), `import-target.tsx` (Ziel: Kategorie mit Bereich und Kostenstelle, Umbuchung mit Gegenkonto, Überspringen), `import-preview.tsx` (Zahlen, Fehlerliste, Filter, Sammelzuordnung, Karten oder Tabelle), `import-balances.tsx` (Endbestände, Zusammenfassung, R16).
- `lib/import.ts`: Zuordnung für die API (immer ohne 400, Probe und Platzhalter), Vorschläge für Spaltenköpfe, Zählung, Fehlertexte, Hook `useImportPreview` (entprellt 800 ms, eine Anfrage zugleich, veraltete Antworten verworfen, 429 mit Retry-After und höchstens 3 Versuchen).
- `lib/import-draft.ts`: Entwurf in `sessionStorage` (`finanzen.import.draft.<Jahr>`), beim Laden bereinigt. Schlüssel aus der Datei liegen als Paare vor, nie als Objektschlüssel.
- `lib/sha256.ts`: SHA-256 im Browser, weil `crypto.subtle` auf HTTP-Testhosts fehlt. Damit erkennt der Assistent die gleiche Datei wieder.
- `lib/api.ts`: `ApiError.body` (rein ergänzend), dazu `importPreview`, `importCommit`, `imports`. `types.ts`: Typen und Code-Listen.
- `app.tsx` (Route), `lib/nav.ts` (`/import` in `also` von Kassenbuch), `pages/ledger.tsx` (Link nur bei lesen + buchen für die ganze Kasse und offenem Jahr; Meldung nach Später/Jetzt nicht).
- `locales/de.json` und `en.json`: Block `import`, deckungsgleich.
- `web/ui/src/components/setup-wizard.tsx` und Test: optionales `finishDisabled`, nur „Fertig“ gesperrt. Rückwärtskompatibel.
- Tests: `import.test.tsx`, `test/import-fake.ts` (Fake-Server des Imports), `test/import-steps.ts`, `test/kassenbuch-2025.csv` und `kassenbuch-fehler.csv` (UTF-8-Kopien der Go-Musterdateien), `no-fixed-colors.test.ts` (Speicher-Whitelist um `import-draft.ts` erweitert).
- E2E: `web/e2e/flows/finanzen/import.spec.ts`.
- Doku: `docs/hilfe/{de,en}/finanzen-import.md` (53 Zeilen) und `finanzen-import-zuordnen.md` (56 Zeilen); README (Stand-Zeile, Seite `/import`), `docs/finanzen-verfahren.md` §18 und Änderungsverzeichnis, `docs/browserpruefung.md` (Ablauf `finanzen/import`); `module.json` auf 2026.11.77. Keine Migration.

Prüfungen (auf b44d33f0, nacheinander):
- `./scripts/check`: grün, „✓ all checks passed“, `# skipped 0`; finanzen 1600 Tests, ui 92. Kein wackliger Test aufgefallen.
- `./scripts/browsercheck --module finanzen`: Exit 0, 108/108 grün, 243 Tests. Ordner `.cache/browsercheck/20261204T192202Z`.
- Fotos des neuen Ablaufs: `screenshots/finanzen/import/<projekt>/import-altbestand/04…14-*.png`.
- `core/cmd/vos-testcore` ist unverändert, deshalb lief kein Lauf für spenden oder beitraege.

AK:
1. Version 2026.11.77, keine Migration, kein Produktions-Go-Code; Check und Browsercheck grün, siehe oben.
2. Rechte: `ImportPage`/`ImportNoRight` in `pages/import.tsx`, Link in `ledger.tsx`. Tests: `import.test.tsx` › „rights (AK 2)“ (lesen + buchen, nur lesen, Teilkasse, lesen mit Teilkasse, ohne offenes Jahr). „Nur buchen“: siehe Entscheidungen.
3. Ablauf: Test „leads from the file to exactly one import …“. Er prüft genau ein POST mit `file`, Spalten, Konten, 12 Kategorien, Muster, `lines`, `end_balances` und dem `digest` der letzten Vorschau. Die Meldung zeigt „53 Buchungen, davon 3 Umbuchungen“.
4. Fehlerliste: Test „lists every error of the error file …“ prüft alle 8 Zeilentexte. README-Codes: „name every code of the README in de and en“ liest die Codes aus dem README-Abschnitt. Sperre von „Übernehmen“: „keeps "Übernehmen" locked …“ (nicht `ready`, `already_imported`) über `finishDisabled`.
5. Muster und Sammelzuordnung: „solves line 27 with the pattern "Rücklastschrift" …“ prüft Reihenfolge, Umsortieren und `lines`.
6. Entprellen und veraltete Antworten: „runs one preview for five quick changes …“ (fake timers, `holdNext`).
7. Antwortcodes: „answers (AK 7)“ mit 429 + Retry-After 5 inklusive Stopp nach 3 Versuchen, 409 preview_stale, 422 end_balance_mismatch → Schritt 6, 409 already_imported, 503 import_timeout, 413, invalid_file column_missing mit Spaltenwahl, invalid_file mit Zeile.
8. Zellinhalte nur als Text: „shows the cells of the file as text only“ (`<img onerror>`, `=HYPERLINK`, U+202E). Prüft: kein `img`, kein Link, Inhalt in `<bdi>`, in Optionen und Labels FSI/PDI.
9. Zustand: „state (AK 9)“ – Später, Neuladen mit Hinweis, gleiche Datei geht zum gemerkten Schritt, andere Datei verwirft `lines`, Jetzt nicht, Prüfung der 1-MiB-Grenze im Browser. `sessionStorage` enthält weder die Datei noch Zeilentexte noch Beträge; `localStorage` ist leer.
10. R16: „shows the notice R16 …“ prüft den sichtbaren Text mit Jahr und dass de/en keine Zusage enthalten.
11. Oberfläche: Browsercheck grün bei 360 px und Desktop, hell und dunkel (axe, Überlauf, Touch-Ziele). Bestehende Tests für Tokens und i18n sind grün.
12. E2E `finanzen/import` in allen vier Projekten grün, unter der Sperre `finanzen-import`, nur Vorschauen. Am Ende ist `GET …/imports` unverändert, und auf K1 gibt es keine Buchung mit dem Text der Datei. Hilfeseiten bestehen `hilfe_test.go`.

Entscheidungen:
- **Nur `finanzen.buchen` ohne lesen:** Hier greift schon die app-weite Seite „Freigaben warten auf dich“ (`MissingReadPage`). Sie nennt das fehlende Leserecht; `/import` wird nie erreicht. Ich habe das bestehende Gate nicht für eine Route aufgeweicht. Der Test belegt: kein Dateifeld, kein Import-Aufruf.
- **429 bei der Übernahme:** Die Wartezeit wird angezeigt, aber der Assistent bucht nicht von selbst neu. Automatisch wiederholt wird nur die Vorschau. Ein Klick soll nicht unbemerkt später buchen.
- **Kopfzeile:** Finden sich in Zeile 1 kein Datum und kein Text, probiert der Assistent die Zeilen 2 bis 5, bis die Person die Zeile selbst ändert.
- **Fehlerfeld:** Der Server meldet `category_direction` mit `field: "target"`. Die Liste zeigt deshalb „Zeile 27 · Ziel: …“, nicht „Kategorie:“ wie im Beispiel der Spec. Hilfe und README sind angepasst.
- **„Weiter“:** Schritt 3 verlangt ein Konto für jeden Wert. Schritt 5 lässt nur ohne Zeilenfehler weiter. Schritt 6 verlangt Pflicht-Endbestände ohne Differenz und keinen fehlenden Anfangsbestand. Unbelegte Kategorien sperren Schritt 4 nicht; sie erscheinen in Schritt 5 als „Kein Ziel“.
- **Bereich:** Der Bereich wird immer ausdrücklich gesendet, vorbelegt aus `default_area` der Kategorie.
- **Entwurf:** Er wird erst gespeichert, wenn eine Datei gewählt ist oder schon ein Entwurf besteht; Endbestände bleiben dabei so, wie getippt. Ein erster Besuch hinterlässt also nichts.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `useImportPreview` in `lib/import.ts`: Reihenfolge von Timer, `running` und `again` und das Flag `settled`. Es verhindert, dass die automatische Kopfzeilenwahl mit Spalten einer älteren Antwort arbeitet.
- `apiMapping`: Probe und Platzhalter. Deren Fehler zeigt erst Schritt 5; `isProbeAnswer` blendet die gewollte 422 aus.
- `ApiError.body` macht den ganzen Fehler-Body verfügbar; gelesen wird er nur in `lib/import.ts`.
- E2E: Weil andere Projekte gleichzeitig auf K1 buchen, versucht der Ablauf den Endbestand mit `toPass` notfalls erneut. Die erste Vorschau antwortet gewollt mit 422; das ist per `vos.expectAnswer` erklärt.

## Runde 2
Status: FERTIG
Commits:
- c1f1f767 finanzen: import wizard fixes after review (F2b-ii round 2)
- c7eaa6f0 e2e: import flow checks the difference text and the warning of step 7
- f3d137ce docs: import wizard after review (help, README, procedure)
- 1ccce5ef e2e: own photo of the notice R16 in the import flow

Geändert:
- `web/finanzen/src/lib/import.ts`: `placeholderProblem`/`accountsProblem` (kein Platzhalterkonto), `withColumnsOf`/`headerHits` (Spalten wie die Datei, Kopfzeilensuche), `isTransient`, `isolate()` ohne Bidi-Steuerzeichen; Hook: Fehler fällt bei neuer Eingabe weg, 429 wartet immer `Retry-After`, nach Verlassen kein Aufruf mehr; totes `differenceText` entfernt.
- `pages/import.tsx`: Übernahme-Fehler gelten nur bis zur neuen Vorschau (`commitFail` mit Antwort), `RECHECK` startet sie, 429 der Übernahme mit Wartezeit und „Erneut versuchen“, gemerkter Schritt ohne Datei bleibt, Rücksprung auf Schritt 3 ohne echtes Konto, Kopfzeile/Spalten, Liste von Schritt 5 bleibt beim Neuberechnen, `role="alert"`, „Erneut versuchen“ bei vorübergehenden Fehlern, Endbestand mit Tausenderpunkt, Statuszeile „Wird übernommen …“.
- `components/import-steps.tsx`: Kopfzeile leerbar, Feld zeigt immer den Entwurf, Hinweis bei fehlender Spalte, leere Kontospalte, Hilfe-Links beim jeweiligen Text.
- `components/import-preview.tsx`: Fokus auf Überschrift und Live-Meldung nach Sammelzuordnung, Filter springt zurück, wenn keine Fehler mehr, Zeilenhinweis, „Erst Zeilen markieren“, `aria-label` der Tabelle.
- `components/import-balances.tsx`: Differenz mit Richtung und Prüfliste, Hinweis am Feld, R16 `flex-col`, Warnung vor dem Knopf mit Link `#korrigieren`, Hinweis bei „Zur Kontenseite“.
- `locales/de.json`, `en.json`: neue und berichtigte Texte (Fehlertexte mit nächstem Schritt, `category_direction`), `balances.difference` und `help.step.commit` entfernt.
- Tests: `import.test.tsx` (bestehende angepasst, 13 neue), `test/import-steps.ts` (`chooseFile` mit Runden), `test/import-fake.ts` (Differenz wie der Server: Bestand danach − Excel; vorher umgekehrt).
- `web/e2e/flows/finanzen/import.spec.ts`: Differenztext, Warnung Schritt 7, eigenes Foto des R16-Hinweises.
- Doku: Hilfe de/en (`#endbestand`, `#fehler`, 429), README Abschnitt Oberfläche, `docs/finanzen-verfahren.md` §18, `docs/browserpruefung.md`.

Prüfungen (nacheinander auf 1ccce5ef):
- `./scripts/check`: grün („✓ all checks passed“), finanzen 1616 Tests (Runde 1: 1600), Log `scratchpad/check-f2bii-r2-1ccce5ef.log`.
- `./scripts/browsercheck --module finanzen`: Exit 0 im ersten Lauf, 108/108 grün, 243 Tests, Ordner `.cache/browsercheck/20261205T200017Z` (ein früherer Lauf auf f3d137ce ebenso grün: `20261205T194543Z`). Keine Lastschwäche aufgetreten, keine Wiederholung nötig.
- Neue Fotos (360 px, mobile-hell, `screenshots/finanzen/import/mobile-hell/import-altbestand/`): `07-import-6-endbestand-mit-differenz.png` (Differenz mit Richtung und Prüfliste), `08-import-7-ubernehmen-mit-hinweis.png` (Warnung „Danach nicht mehr löschbar“ mit Knöpfen), `09-import-7-vorlaufiger-hinweis.png` (R16 einspaltig, Text volle Breite; der Titel liegt knapp über dem Bildrand), `02-…` ohne roten Probe-Fehler.
- Gegenprobe: Die 13 neuen Tests und die geänderten Erwartungen scheitern alle mit dem Quellstand von Runde 1 (Quelldateien vorübergehend auf b44d33f0 gesetzt, wieder zurück).

Review-Punkte:

| Befund | Behebung | Test |
| --- | --- | --- |
| Code 1 / (a) Platzhalterkonto bei leerer Kontospalte, Sprung auf gemerkten Schritt | `placeholderProblem`: Schritt 3 verlangt echte Wahl, leere Spalte eigener Hinweis; Effekt führt jeden Schritt > 3 ohne echtes Konto zurück; `ready` sperrt mit Platzhalter | „never books on a placeholder …“, „never jumps past the accounts …“ |
| Code 2 / (b) nach `end_balance_mismatch`/`import_invalid`/`already_imported` keine neue Vorschau | `RECHECK` → `preview.retry()`; Differenz/Fehler der Übernahme gelten bis zur neuen Antwort, dann deren Stand; „Weiter“/„Übernehmen“ während `pending` gesperrt | „422 end_balance_mismatch …“ (echte Differenz über geänderten Anfangsbestand), „422 import_invalid …“, „409 already_imported from the import …“ |
| UX 1, Code 4 / (c) gemerkter Schritt überschrieben | ohne Datei wird `draft.step` gespeichert (Effekt und „Später“) | „keeps the step of the draft while no file is chosen …“ |
| UX 2 / (d) keine Warnung vor dem Knopf | Alert „Danach nicht mehr löschbar“ mit Link `#korrigieren` | R16-Test (AK 10) erweitert |
| Code 3 / (e) 429 der Übernahme verspricht Versuch | eigener Text, Knopf „Erneut versuchen“ erst nach `Retry-After`, nie automatisch | „429 import_busy from the import …“ |
| Code 6 / (f) fehlende freiwillige Spalte | `withColumnsOf` beim neuen Kopf: fehlt → „keine“ mit Hinweis, Groß-/Kleinschreibung wie Datei; Feld zeigt immer den Entwurf | „another file without a column of the draft …“, column_missing-Test angepasst |
| Code 5, UI 6 / (g) Datenzellen als Köpfe, Kopfzeile nicht leerbar | ohne Treffer bis Zeile 5 die Zeile mit den meisten bekannten Köpfen; neue Datei mit nicht selbst gesetzter Kopfzeile ab 1; Feld hält Text lokal | „without a header found in lines 1 to 5 …“ |
| UX 3, UI 3 / (h) veralteter Probe-Fehler | Hook setzt `error: null` bei neuer Eingabe | „drops the error of the probe at once …“ |
| UI 2, Code 9 / (h) Vorschau ausgehängt | `shown = answer ?? last` während `pending`, Statuszeile, Fokus auf `#import-marked`, Live-Meldung | „keeps the list of step 5 while the new preview runs …“ |
| UI 5 / (h) kein Wiederholen | „Erneut versuchen“ bei offline/5xx/`import_timeout` | „offers "Erneut versuchen" after 500/503 …“; `bad_quotes` ohne Knopf |
| UI 4 / (h) `role="alert"` | an Vorschau-, Übernahme-, 3-Versuche- und Dateifehlern | geprüft in den 429-, 500- und `bad_quotes`-Tests |
| UX 7, UI 1, Code 7 / (i) R16 zweispaltig | `className="flex-col"` | AK-10-Test prüft Klasse; Foto 09 |
| UX 4 / (j) Differenz ohne Richtung | „Die Kasse käme auf … mehr/weniger als dein Excel“ + Prüfliste, Feldhinweis welche Zahl, Hilfe `#endbestand` | mismatch-Test, e2e |
| UX 5 / (j) Fehlerzeilen ohne Inhalt | Hinweis über der Liste und in Hilfe `#fehler` (Zeilennummer in Excel, Zeilenumbruch-Vorbehalt geprüft: Server zählt physische Zeilen über `FieldPos`) | AK-5-Test |
| UX 6 / (j) Fehlertexte ohne nächsten Schritt, `category_direction` | Texte de/en | AK-5-Test, `bad_quotes`-Test |
| Code 8 (niedrig) Tausenderpunkt | `withoutGrouping` (nur Dreiergruppen) | „takes an end balance with thousands points …“ |
| Code 10 (niedrig) 429 nach Verlassen | `alive`-Ref; nach 429 immer Timer | „asks no more previews after the page is left …“ |
| Code 11 (niedrig) falsche Meldung bei Dateifehler | `shownError` vor fehlenden Spalten | – (in Spalten-Logik, kein eigener Test) |
| Security 1 (niedrig) PDI im Zellwert | `isolate()` entfernt U+202A–202E, U+2066–2069 | „isolates a cell without its own bidi controls“, AK 8 angepasst |
| Security 2 (niedrig) Entwurf nach Abmeldung | **Offen für später**: es gibt in `web/finanzen` keinen Abmelde-Haken (Abmeldung läuft in der Kern-Leiste) | – |
| UX 8 (niedrig) „Ziel für 0 Zeilen“ | „Erst Zeilen markieren“; Leiste unten nicht übernommen (Layout, Folgezeile) | im Liste-bleibt-Test |
| UX 9 (niedrig) Kontenseite/Später | Sätze „Datei wählst du danach noch einmal“ | – |
| UX 10 (niedrig) Hinweis ohne Datei | nur bei `file_sha256` | „"Später" before a file leaves no hint …“ |
| UX 11 (niedrig) andere Datei ohne Hinweis | immer Hinweis, mit „Prüf die Spalten und später die Endbestände“ | „another file without a column …“ |
| UX 12 (niedrig) Rückgängig für „Jetzt nicht“ | nicht übernommen: eigenes Verhalten, Folgezeile | – |
| UX 13 (niedrig) Statuszeile, „wird neu berechnet“ neben Fehler | „Wird übernommen …“; `blocked` leer bei Vorschaufehler | – |
| UX 14 (niedrig) „vorläufig“ | §18 sagt, der Wortlaut wird nach dem Merge geprüft → Satz ergänzt | AK-10-Test (Quelle ohne Zusage) |
| UI 7 (niedrig) Breite am Desktop | Bestandsliste `max-w-2xl`; übriger Assistent unverändert | – |
| UI 8 (niedrig) zwei Hilfe-Links untereinander | Schritt 4 Links beim jeweiligen Text; Schritt 7 allgemeiner Link entfernt, `#korrigieren` in der Warnung | – |
| UI 9 (niedrig) Tabelle ohne Namen | `aria-label`; doppelte Zeilennummer/`colSpan` nicht geändert | – |
| UI 10 (niedrig) `commitError` bei Zurück | wird gelöscht | – |

Hinweise für Reviewer:
- `commitFail.answer === answer` steuert, ob Differenz/Fehler der Übernahme noch gelten; `retry()` lässt `answer` stehen und setzt nur `pending`.
- Unbekannte Kontowerte (nicht alle gewählt) führen nicht zurück zu Schritt 3: sie kommen als `unknown_account` und buchen nichts (Fehlerdatei AK 4). Nur der Platzhalterfall springt zurück.
- `withColumnsOf` läuft nur, wenn die Zeile mindestens einen bekannten Kopf hat, sonst bleibt der Entwurf (falsche Kopfzeile löscht keine Zuordnung).
- Der Fake-Server rechnete `difference_cents` bisher als Excel − Bestand danach; der Server rechnet umgekehrt (`store/imports.go setDifference`). Jetzt gleich.
- Zellinhalt der Fehlerzeilen zeigt die API nicht (`ImportRowError` ohne Wert), daher nur der Hinweis auf Excel; Anzeige des Inhalts wäre Folge mit API-Änderung.

## Runde 3
Status: FERTIG
Commits: 3a242df6 Merge branch 'main' into factory/finanzen-f2b-ii-import-oberflaeche-f9a9 (ohne Konflikte) · 357de664 finanzen: closing balance adds booked entries missing in Excel
Geändert:
- `web/finanzen/src/locales/de.json`, `en.json`: `import.balances.statedHint` und `check.booked` sagen, dass schon Gebuchtes, das nicht im Excel steht, dazuzurechnen ist (Einnahmen plus, Ausgaben minus) und Gebuchtes, das auch im Excel steht, in der Vorschau zu überspringen ist; `import.code.day_counted` nennt den zweiten Fall (von Hand ab der letzten Zählung buchen).
- `docs/hilfe/de|en/finanzen-import.md` `#endbestand`: Regel mit Beispiel (Excel 1.000,00 €, gebucht +50,00/−20,00 → 1.030,00 € eintragen); Prüfliste angepasst.
- `modules/finanzen/internal/store/imports_test.go`: `TestImportStatedWithBooked` rechnet das Hilfe-Beispiel am Server nach (Bestand danach = Anfang + alle Buchungen des Jahres + Import).
- `web/finanzen/src/pages/import.tsx`: Kopfzeile gilt nur bei Entwurf mit Datei als „selbst gesetzt“; bei neuer Datei ohne eigene Kopfzeile werden `evaluated`/`hits` geleert.
- `web/finanzen/src/import.test.tsx`: zwei Tests zur Kopfzeilensuche (scheitern ohne die Änderung), ein Text-Test.
Prüfungen: ./scripts/check – grün (vitest 7917 gesamt, finanzen 1619); ./scripts/browsercheck --module finanzen – grün, Exit 0, 108/108, 243 Tests, keine Wiederholung nötig, Ordner `.cache/browsercheck/20261205T202308Z`.
Review-Punkte:
- UX 2/1 [mittel] Endbestand bei schon Gebuchtem: behoben (Texte, Hilfe mit Beispiel, Go- und Text-Test). Server geprüft: `importAccounts` zählt `ExistingCents` = alle Buchungen des Jahres auf dem Konto.
- UX 2/2, Code 2/1, Code 2/2 [niedrig] Kopfzeilensuche: behoben.
- UX 2/3 [niedrig] `day_counted`: behoben.
- Code 2/3, 2/4, UI 2/1–4 [niedrig]: nicht übernommen (Auftrag Runde 3: nur die genannten Punkte; kein reiner Text), bleiben Folgezeilen.
Hinweise für Reviewer: Wortlaute in de/en prüfen; der Rat „überspringe sie in der Vorschau, sonst zählen sie doppelt“ setzt voraus, dass Zeilen in Schritt 5 übersprungen werden können (ist so).

## Runde 4
Status: FERTIG
Commits: affb3c8f finanzen: take skipped uncounted lines out of the closing balance
Geändert:
- `web/finanzen/src/locales/de.json`, `en.json`: `import.code.day_counted` wörtlich nach Vorschlag review-ux-3 Befund 1 (übersprungene Zeile, die nicht in der Zählung steckt, auch aus dem Endbestand herausnehmen: Einnahme abziehen, Ausgabe dazurechnen; dann von Hand ab der letzten Zählung buchen).
- `docs/hilfe/de|en/finanzen-import.md` `#endbestand`: ein eigener kurzer Absatz nach dem Beispiel (Betrag einer übersprungenen, im Excel-Endbestand enthaltenen, noch nicht gebuchten Zeile herausnehmen); je 59 Zeilen.
- `web/finanzen/src/import.test.tsx`: Text-Test prüft die neue Regel samt Vorzeichen in de und en.
Gegen den Server geprüft: `store/imports.go` `importAccounts` rechnet Bestand danach = Anfang + Gebuchtes des Jahres + Import; eine übersprungene Zeile fehlt darin, steckt aber im Excel-Endbestand, also Einnahme abziehen, Ausgabe dazurechnen – stimmt. `checkDayCounted` (`counts.go`) sperrt nur Tage vor einer Zählung (`counted_on > day`), der Zähltag selbst geht – „ab der letzten Zählung“ stimmt. Keine Abweichung.
Prüfungen: ./scripts/check – grün auf affb3c8f (finanzen 1619 Tests, Log `scratchpad/check-r4-f9a9.log`); ./scripts/browsercheck --module finanzen – grün, Exit 0, 108/108, keine Wiederholung, Ordner `.cache/browsercheck/20261205T204306Z` (einziger „failed“ im Log ist der absichtliche Selbsttest).
Review-Punkte:
- UX 3/1 [mittel] `day_counted` führt in Differenz: behoben (Text de/en, Hilfe de/en, Text-Test).
- Code 3/1 [niedrig] Hilfe `#endbestand` übersprungene Zeilen: behoben (derselbe Absatz).
- UX 3/2, Code 3/2–3/4 [niedrig]: laut Auftrag Runde 4 nicht im Umfang, bleiben Folgezeilen.
Hinweise für Reviewer: Nur Texte und ein Test geändert; `day_counted` ist jetzt lang (ein Satz mehr in der Fehlerzeile der Vorschau).

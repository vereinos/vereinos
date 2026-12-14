## Runde 1
Status: FERTIG
Commits: 3226d4e2 Check the audit of a closed year in the browser (pass Vorjahr)
Geändert:
- `core/cmd/vos-testcore/testcore.go`, `oidc.go`, `main.go`: Ina Innig (`sub-ina-P6d`, Cookie `ina`, `-auditor-rights`) und Ole Ortmann (`sub-ole-V2s`, Cookie `ole`, `-co-auditor-rights`) in `Account`, `cookiePerson`, `HasRight`, ID-Token; Rechte gegen `provides.rights` geprüft (wie Lea), kein Mitglied, keine Rolle.
- `core/cmd/vos-testcore/testcore_test.go`: `TestPersonCookie` um Ina/Ole ohne Flag (`[]`, kein Modul in der Leiste), neu `TestAuditors` (genau die Flag-Rechte in Token und Leiste, keine Rolle, kein Mitglied, Anna unverändert), `TestRunAuditorRights` (`core.admin` bricht für beide Flags den Start ab); Hilfsfunktion `newCoreFrom`.
- `scripts/browsercheck` + `browsercheck_test.go`: Flags nur für finanzen (`finanzen.lesen,finanzen.pruefen` bzw. `…,finanzen.bestaetigen`), bei anderen Modulen leer; erwartete Kommandozeilen angepasst (finanzen und spenden).
- `web/e2e/flows/finanzen-vorjahr/setup.ts`, `years.ts`: Aufbau „drittes Vorjahr“ (Y-3 erstes Jahr, Anfangsbestand 990,00, Spende 10,00, Y-3 und Y-2 abgeschlossen, Vermerk Y-3 von Ina + Ole mit `vos.check` des Dialogs „letzte Unterschrift“); `signInAs`, `auditOf`, `auditedYear`, `INA`/`OLE`.
- `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` (neu): „Prüfentwurf Y-2“ (unter Sperre `finanzen-vorjahr-y2`), „Prüfvermerk Y-3“ (lesend), 9 kurze Tests mit `test.fail` (Finanzen F4c-iv).
- `web/e2e/src/check.ts`: `vos.watchWindow` / `vos.checkWindow` für ein zweites Fenster (Konsole, pageerror, Screenshot im Testordner); Konsolen-Hörer in `listen()` herausgezogen.
- `web/e2e/src/printout.ts` (neu): `printWindow` – Druckfenster nehmen, `opener === null`, CSP-Wächter läuft im Fenster, kein `sub-`, Screenshot, Text zurück.
- `docs/browserpruefung.md`: Ina/Ole, Jahre Y-3…Y, Begründung Y-3, Druckfenster, Ablauf-Tabelle `finanzen-vorjahr/pruefung`, bekannte Fehler, Laufzeit, Lücken.

`finanzen-vorjahr/abschluss.spec.ts` ist unverändert. Gegenüber der Basis des Branches (5487ec07) ist `git diff -- modules/ web/finanzen/src web/ui core/internal sdk/ packaging/` leer (main ist inzwischen weiter; `git diff main` zeigt deshalb fremde Commits, nicht meine).

Prüfungen:
- `./scripts/check` – grün (`# fail 0`, `# skipped 0`, „✓ all checks passed“), nach `cd web && pnpm install --frozen-lockfile --offline`.
- `./scripts/browsercheck --module finanzen`, zwei Läufe hintereinander mit dem Endstand (wörtlich):
  - Lauf 1: `# Browserprüfung finanzen: grün (Exit 0)` · `Tests: 121 bestanden, bekannte Fehler: 24` · `Durchgänge: Abläufe grün (Exit 0, 70 s) · Vorjahr grün (Exit 0, 86 s, vorjahr/report.md)` · `Aufbau Vorjahr (finanzen-vorjahr/setup, Projekt finanzen-vorjahr-setup): grün.` · `## Bekannte Fehler (9, test.fail, Exit bleibt 0; behoben → test.fail entfernen)` · `Ordner: .cache/browsercheck/20261127T131605Z` · `Dauer: 156 s`
  - Lauf 2: `# Browserprüfung finanzen: grün (Exit 0)` · `Tests: 121 bestanden, bekannte Fehler: 24` · `Durchgänge: Abläufe grün (Exit 0, 69 s) · Vorjahr grün (Exit 0, 86 s, vorjahr/report.md)` · `Aufbau Vorjahr (…): grün.` · `## Bekannte Fehler (9, …)` · `Ordner: .cache/browsercheck/20261127T131842Z` · `Dauer: 156 s`
  - Keine Wiederholungen (retries 0). Durchgang „Vorjahr“ warm 86 s (≤ 3 min); vorher 22–24 s. In `docs/browserpruefung.md` eingetragen.
  - Zwei frühere Läufe (vor dem 9. bekannten Fehler) ebenso grün: 171 s / 154 s, Vorjahr 89 s / 86 s, `bekannte Fehler: 20`.
- `./scripts/browsercheck --module spenden`: `# Browserprüfung spenden: grün (Exit 0)` · `Tests: 44 bestanden` · `Ordner: .cache/browsercheck/20261127T130946Z` · `Dauer: 181 s`.
- `--core` nicht gelaufen: dort ändert sich nichts (Testkern-Flags betreffen nur Module; `TestBrowsercheckCore` grün).

Annahmen der Spec bestätigt:
- Ein offener Prüfentwurf auf Y-2 ändert die Prüfliste von Y-1 nicht: `ClosingCheck` (`modules/finanzen/internal/store/closing.go`) liest für `no_drafts` nur Buchungsentwürfe (`queryDrafts`), keine Tabelle `audit_drafts`; `audit_drafts` kommt nur in `reopening.go` (Bestätigen verwirft ihn) vor. „Abschluss bereit“ läuft weiter ohne Sperre und ist grün.
- Die F10-i-Tests in `abschluss.spec.ts` sind Zeile für Zeile unverändert und in allen Läufen grün; Y-2 wird weiter mit 1.000,00 € übernommen (jetzt aus dem Abschluss Y-3).
- Die Prüfseite hat 9 Abschnitte; der Test prüft genau 9 `[data-section]` mit Zahl, „Übertragskorrekturen am 1.1. (0)“ mit „Keine“, „Nachbuchungen“ ≥ 1.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Fokus-Tests (5 der 9 bekannten Fehler) laufen nur in den hellen Projekten und enden in den dunklen sofort grün (frühes `return` vor `test.fail`): Fokus hängt nicht vom Schema ab, und so bleibt die Zeit unter der Sperre kurz (sonst ~160 s für den Durchgang). In den Doku-Abschnitten begründet. Wer das lieber in allen vier Projekten will: die Zeile `if (!checksFocus(info)) return;` entfernen und `test.fail(true, …)` lassen.
- Die kurzen Tests auf Y-2 räumen im `finally` per Oberfläche auf (Entwurf verwerfen), damit ein gescheiterter Fokus-Test keinen Entwurf liegen lässt. Ein liegengebliebener Entwurf (Abbruch mitten im Haupttest) würde die übrigen Projekte rot machen – das ist gewollt laut.
- „hold“ des Dialogs „anlegen“ wird belegt, indem der Test die Antwort auf `POST …/audit/drafts` per `page.route` anhält und prüft, dass „Abbrechen“ und „Anlegen“ aus sind.
- `printWindow` prüft zusätzlich, dass `window.__vosCsp` im Druckfenster existiert – sonst wäre die CSP-Prüfung dort blind gewesen. Dass der blob:-Druck trotz `default-src 'self'` keine CSP-Meldung hat, ist so gemessen (keine Befunde).
- Personenwechsel über `signInAs` (Cookies leeren, Cookie setzen, `/login`), wie in `teilkasse-lesen.spec.ts`.

## Im Produkt gefunden

Alle als eigener kleiner Test mit hartem `expect` und `test.fail(…, 'bekannter Fehler, Finanzen F4c-iv: …')` in `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts`. Screenshot-Pfade relativ zu `.cache/browsercheck/20261127T131842Z/` (Lauf 2) im Worktree.

1. **Fokus am ersten Feldfehler** (helle Projekte). Schritte: Ina, `/audit?year=Y-2`, „Mit Feststellungen“ ohne Text, Prüfungstag morgen, „Prüfentwurf anlegen“ → Fehler an beiden Feldern, aber der Fokus steht nicht im Feld „Prüfungstag“ (`CreateForm.submit` setzt nur `errors`). Bild des Zustands: `vorjahr/screenshots/finanzen-vorjahr/pruefung/mobile-hell/prufentwurf-y-2/04-prufentwurf-feldfehler.png`.
2. **Fokus nach dem Anlegen** (helle Projekte). „Anlegen und Stichprobe ziehen“ → Formular weg, `document.activeElement === body`. Ursache vermutlich `useSteps.run`: `close()` (Fokus zurück auf den noch vorhandenen, aber wegen `busy` deaktivierten Knopf) vor `refresh()`; danach ist der Knopf weg und die Rückfallüberschrift gehört zur ausgehängten Form. Bild: `…/mobile-hell/prufentwurf-y-2/06-prufentwurf-2024-stichprobe.png` (Zustand danach).
3. **Fokus nach der Unterschrift** (helle Projekte). Ina unterschreibt → „Unterschreiben“ verschwindet, Fokus auf `body`. Gleiche Ursache. Bild: `…/mobile-hell/prufentwurf-y-2/10-ina-hat-unterschrieben-1-von-2.png`.
4. **Fokus nach dem Verwerfen** (helle Projekte). „Entwurf verwerfen“ → Karte weg, Fokus auf `body`. Gleiche Ursache. Bild: `…/mobile-hell/prufentwurf-y-2/14-prufentwurf-verworfen-formular-wieder-da.png`.
5. **Fokus am leeren Namen** (helle Projekte). Unterschreiben-Dialog, „Verbindlich unterschreiben“ ohne Namen → Fehler „Bitte deinen Namen eintragen.“, aber kein Fokus im Namensfeld (`DraftCard.sign` setzt nur `nameErr`). Bild: `…/mobile-dunkel/prufentwurf-y-2/09-unterschreiben-name-fehlt.png`.
6. **Prüfbericht: Rechte ohne Umlaut** (alle Projekte). Prüfbericht Y-3 drucken → „Weitere Rechte im Modul beim Unterschreiben: bestaetigen.“ (`rightNames` in `modules/finanzen/internal/printout/audit.go`: „bestaetigen“, „abschliessen“). Die Seite selbst schreibt richtig „Bestätigen“. Bild: `…/desktop-dunkel/prufvermerk-y-3/03-druckfenster-prufbericht.png`.
7. **Prüfbericht: „1 Buchungen“** (alle Projekte). Prüfbericht/Entwurf mit einer Buchung → „…, 1 Buchungen, 0 Zählungen) …“ (`AuditScope` ohne Singular). Bild: wie 6, erster Absatz; ebenso `…/mobile-hell/prufentwurf-y-2/07-druckfenster-entwurf.png`.
8. **Prüfbericht bei 360 px breiter als das Fenster** (mobile Projekte). Druckfenster bei 360 px: `scrollWidth 560 px > 360 px`, der Kettenkopf bricht nicht um und ist abgeschnitten; die Zeilenköpfe der Tabelle brechen mitten im Wort („Buchung|skette“, „Kettenko|pf“). Auf Papier (A4) unkritisch, am Handy vor dem Drucken unschön. Bild: `…/mobile-hell/prufentwurf-y-2/07-druckfenster-entwurf.png`, `…/mobile-hell/prufvermerk-y-3/03-druckfenster-prufbericht.png`.
9. **Abschluss eines geprüften Jahres fordert weiter zur Prüfung auf** (alle Projekte). `/closing?year=Y-3` (Vermerk liegt vor): Abschnitt „Kassenprüfung“ sagt weiter „Die Kassenprüfer … tragen dort ihren Prüfvermerk ein.“, während „Wiederöffnen“ darunter richtig „Das Jahr ist geprüft …“ sagt. Bild: `…/mobile-hell/prufvermerk-y-3/04-wiederoffnen-2023-gesperrt-prufvermerk.png`.

Nicht als Fehler gewertet: Das Datumsfeld zeigt im Testbrowser „11/28/2026“ (Chromium-Oberflächensprache des Containers, nicht die Seite). Am Desktop liegen Leiste und Rail im ganzseitigen Screenshot mitten im Bild (Eigenheit von `fullPage` mit festen Elementen, auch in älteren Abläufen). Keine CSP-, Konsolen-, axe- oder Überlauf-Befunde auf den Modulseiten, auch nicht im Dunkelthema.

Vorschlag Backlog-Zeile:

- [ ] Finanzen F4c-iv (Fehler, gefunden von F10-ii): Kassenprüfung – Fokus: nach „Prüfentwurf anlegen“ mit Fehlern ans erste Feld, nach leerem Namen beim Unterschreiben ins Namensfeld, nach Anlegen/Unterschreiben/Verwerfen nicht auf body (useSteps.run schließt vor dem Neuladen; Fokus auf die Überschrift der neuen Karte bzw. des Formulars oder die Meldung mit `focus`); Prüfbericht: Rechte mit Umlaut („bestätigen“, „abschließen“), „1 Buchung“ statt „1 Buchungen“, bei 360 px kein Überlauf (Kettenkopf umbrechen, Tabellenköpfe nicht mitten im Wort); /closing eines geprüften Jahres: Abschnitt „Kassenprüfung“ ohne Aufforderung, den Vermerk einzutragen; die 9 `test.fail` in flows/finanzen-vorjahr/pruefung.spec.ts entfernen, Fokus-Tests dann in allen 4 Projekten (≤ 8 AK)

## Neue Screenshots (Lauf 2, `.cache/browsercheck/20261127T131842Z/vorjahr/screenshots/finanzen-vorjahr/`)
- `setup/finanzen-vorjahr-setup/vorjahr-aufbauen/`: `01-assistent-erstes-jahr-<Y-3>.png`, `02-einrichten-vier-jahre-offen.png`, `06-jahr-<Y-3>-abschliessen-bestatigung.png`, `07-jahr-<Y-2>-abschliessen-bestatigung.png`, `08-prufentwurf-<Y-3>-letzte-unterschrift.png`, `09-prufvermerk-<Y-3>-eingetragen.png`
- `pruefung/<projekt>/prufentwurf-y-2/` (je Projekt 14): `01-anna-prufung-2024-befangen-kein-formular`, `02-ina-prufseite-2024-neun-abschnitte`, `03-ubertragskorrekturen-aufgeklappt`, `04-prufentwurf-feldfehler`, `05-prufentwurf-2024-anlegen-bestatigung`, `06-prufentwurf-2024-stichprobe`, `07-druckfenster-entwurf`, `08-unterschreiben-noch-eine-fehlt`, `09-unterschreiben-name-fehlt`, `10-ina-hat-unterschrieben-1-von-2`, `11-anna-prufentwurf-ohne-unterschreiben-und-verwerf`, `12-ole-letzte-unterschrift-bestatigen`, `13-prufentwurf-verwerfen-bestatigung`, `14-prufentwurf-verworfen-formular-wieder-da` (.png)
- `pruefung/<projekt>/prufvermerk-y-3/`: `01-prufvermerk-2023`, `02-anna-prufvermerk-2023-befangen`, `03-druckfenster-prufbericht`, `04-wiederoffnen-2023-gesperrt-prufvermerk` (.png)
- `pruefung/<projekt>/prufbericht-*/`: je ein Screenshot des Druckfensters der kurzen Berichtstests.

## Runde 2
Status: FERTIG
Commits:
- bbd82c4a Merge branch 'main' into factory/finanzen-f10-ii-browser-pruefung-86aa (F3a-iv, nur Go im Modul finanzen und Migration 0013; ohne Konflikt)
- 434f9716 Mark known audit bugs only before their target expect

Geändert:
- `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts`: die Fokus-Tests mit Tag `@fokus`, ohne frühes `return`. Jedes `test.fail` steht jetzt über `knownBug` direkt vor dem Ziel-expect und nach einer Vorbedingung. Bei den Entwurfstests wird das Ziel mit `attempt` gemessen, ohne zu werfen, dann wird aufgeräumt, und erst danach folgt `knownBugWas` (markiert und wirft den gemessenen Fehler). `cleanUp` und `discardOpen` verwerfen einen offenen Entwurf, notfalls als Ina neu angemeldet. Ein Fehler beim Aufräumen nach einem roten Schritt landet als Annotation „Aufräumen gescheitert“ am Test und überdeckt den Schritt nicht. „Prüfentwurf Y-2“ räumt ab dem Anlegen auf und gibt dabei auch die angehaltene Route frei. Neue Vorbedingungen: „1 Buchung“, ein genanntes Recht, Breite > 0.
- `web/e2e/playwright.config.ts`: `grepInvert: /@fokus/` für `mobile-dunkel` und `desktop-dunkel`, sodass die Fokus-Tests dort gar nicht existieren.
- `web/e2e/src/report.ts` und `report.test.ts`: allgemeine Sicherung. Ein bestandener Test mit 0 ausgeführten `expect` (Playwright-Schritte der Kategorie `expect`, rekursiv über `countExpects`) gilt als gescheitert mit dem Befund `NO_EXPECT`. Dazu 2 Unit-Tests.
- `web/e2e/src/check.ts`: Der CSP-Hörer des Kontexts hängt jetzt an `window` statt an `document` (siehe Hinweise, das war eine echte Lücke).
- `web/e2e/flows/selftest.spec.ts`: neuer Test „Selbsttest: Fenster“. Er öffnet ein zweites Fenster mit einem `console.error` und einem CSP-Verstoß (`img` von `fenster.invalid`). Beide müssen als Befund am Schritt von `vos.checkWindow` ankommen, jeweils mit Screenshot.
- `docs/browserpruefung.md`: Die Regel für `test.fail` steht jetzt vor dem Ziel-expect, das Beispiel ist angepasst. Ergänzt sind: kein frühes `return`, stattdessen Tag mit `grepInvert`; Aufräumen; Gegenprobe; Test ohne `expect`; Selbsttest Fenster; die Lücke bei `watchWindow` (Hörer erst ab dem Ereignis `popup`); der CSP-Fix; die neue Laufzeit; der Satz zu den dunklen Projekten; die Tabellenzeile.

Prüfungen:
- `./scripts/check`: grün (`# pass 78`, `# fail 0`, `# skipped 0`, „✓ all checks passed“).
- `./scripts/browsercheck --module finanzen`, zwei Läufe hintereinander mit dem Endstand (wörtlich):
  - Lauf 1: `# Browserprüfung finanzen: grün (Exit 0)` · `Tests: 111 bestanden, bekannte Fehler: 24` · `Durchgänge: Abläufe grün (Exit 0, 72 s) · Vorjahr grün (Exit 0, 90 s, vorjahr/report.md)` · `Ordner: .cache/browsercheck/20261127T134952Z` · `Dauer: 162 s`
  - Lauf 2: `# Browserprüfung finanzen: grün (Exit 0)` · `Tests: 111 bestanden, bekannte Fehler: 24` · `Durchgänge: Abläufe grün (Exit 0, 68 s) · Vorjahr grün (Exit 0, 90 s, vorjahr/report.md)` · `Ordner: .cache/browsercheck/20261127T135241Z` · `Dauer: 158 s`
  - In Runde 1 waren es 121 bestanden. Der Unterschied von 10 sind genau die 5 Fokus-Tests × 2 dunkle Projekte, die bisher als Scheinbestanden zählten. Es gibt kein „übersprungen“. Die bekannten Fehler bleiben bei 24 (5 × 2 hell + 3 × 4 + 1 × 2 mobil).
- `./scripts/browsercheck --module spenden`: `# Browserprüfung spenden: grün (Exit 0)` · `Tests: 44 bestanden` · `Ordner: .cache/browsercheck/20261127T135523Z` · `Dauer: 181 s` (einschließlich des neuen „Selbsttest: Fenster“).
- Gegenproben (jeweils danach zurückgenommen, nicht committet):
  - Absichtlich falsche Vorbedingungen in „Prüfbericht: eine Buchung“ („7 Buchung“) und „Unterschreiben: Fokus am leeren Namen“ (`aria-invalid` „false“), dazu ein absichtlich scheiterndes `expect` nach Inas Unterschrift in „Prüfentwurf Y-2“. Ergebnis von `--flow finanzen-vorjahr/pruefung`: Exit 1, `Tests: 7 bestanden, bekannte Fehler: 18, 10 gescheitert`. Rot waren 4 + 4 + 2; keiner davon zählte als bekannter Fehler. Die übrigen Entwurfstests liefen danach weiter als bekannte Fehler, also ist kein Entwurf liegen geblieben (das Aufräumen greift).
  - Ein Test, der mit `if (…) return;` beginnt: Exit 1, `Tests: 11 bestanden, bekannte Fehler: 24, 4 gescheitert`, Befund „Test bestanden ohne ein einziges expect – er prüft nichts (frühes return?)“. Ein frühes `return` nach `signIn` (das selbst `expect` enthält) erkennt die Sicherung nicht; das ist in der Doku vermerkt.

Review-Punkte (review-code-1):
1. [mittel] Stilles Grün der Fokus-Tests: behoben über die Tag-Variante (`@fokus` mit `grepInvert`). Die Zählung ist geprüft (siehe oben): keine Scheinbestanden, kein „übersprungen“, und die Regel „übersprungen = Exit 1“ greift nicht. Alle frühen `return` vor einem expect in `pruefung.spec.ts` sind entfernt. Als allgemeine Sicherung kam die Reporter-Regel „bestanden ohne expect = rot“ dazu. Vorschlag für später, nicht umgesetzt: Eine Lint-Regel gegen `if (…) return;` in Testkörpern wäre nicht einfach, weil es fünf legitime Fälle nach Prüfungen gibt (`sdk/group`, `core/einrichtung`, `core/am-computer`, `finanzen/zaehlen` als Hilfsfunktion, `imkerei/steps`). Sie bräuchte eine Ausnahmeliste.
2. [mittel] Aufräumen im Fehlerfall: behoben (`cleanUp` und `discardOpen`). Das gilt für „Prüfentwurf Y-2“ ab dem Anlegen, für „Verwerfen: Fokus danach“ (Verwerfen und Messen jetzt im geschützten Block) und für alle Entwurfstests einschließlich `createDraft`. `test.fail` steht in allen neun Tests erst nach dem Vorlauf. Der Beleg ist die Gegenprobe oben.
3. [niedrig] Vorbedingung `/\b1 Buchung/` in „Prüfbericht: eine Buchung“: behoben. Dieselbe Trennung von Vorbedingung und Ziel gilt jetzt auch für „Rechte in Worten“, „ohne Überlauf“ und „Abschluss Y-3“.
4. [niedrig] Selbsttest für `watchWindow` und `checkWindow`: behoben („Selbsttest: Fenster“). Ein `pageerror` wird dort nicht ausgelöst, weil die Art nicht zu den fünf Arten des Selbsttests gehört. Die verbleibende Lücke (Hörer erst ab dem Ereignis `popup`) ist in der Doku unter `watchWindow` genannt.
5. [niedrig] Laufzeit neu gemessen, Doku korrigiert (162 s bzw. 158 s gesamt, „Vorjahr“ je 90 s, `--flow finanzen-vorjahr` 96 s). Der Satz zu den dunklen Projekten ist ersetzt.

Hinweise für Reviewer:
- **Echte Lücke der Prüfung gefunden und behoben:** Die CSP-Prüfung im Druckfenster war blind. Ein Pop-up, das eine Seite desselben Ursprungs lädt, behält das `window` seines ersten `about:blank`. Playwright führt das Init-Skript nur dort aus, und der Hörer hing am ersten `document`. Das ließ sich messen: `__dbgInit` im Pop-up war `about:blank`, ein CSP-Verstoß im Fenster kam nicht an, ein direkter Aufruf der Bindung schon. Die Prüfung `typeof __vosCsp === 'function'` in `printout.ts` belegte nur die Bindung, nicht den Hörer. Jetzt hängt der Hörer an `window`, und „Selbsttest: Fenster“ hält das fest. Mit der wirksamen Prüfung sind die Druckfenster ohne CSP-Befund (zwei grüne Läufe). Auf normalen Seiten ändert sich nichts: Das Ereignis erreicht das `window` über den Ereignispfad, und das zeigen der Selbsttest (Befund `script-src-elem` auf „Prüfseite“) und die grünen Läufe.
- Die Reporter-Regel „ohne expect = rot“ gilt für alle Module. Statisch hat jeder `test(`-Block in `web/e2e/flows` ein `expect`. Gelaufen sind finanzen, spenden und der Selbsttest, nicht core, chat, beitraege und imkerei.
- Kein Produktivcode: `git diff main HEAD -- modules web/finanzen/src web/ui core/internal sdk packaging` ist leer.

Im Produkt gefunden: nichts Neues. Die Liste aus Runde 1 (9 Punkte, F4c-iv) gilt unverändert.

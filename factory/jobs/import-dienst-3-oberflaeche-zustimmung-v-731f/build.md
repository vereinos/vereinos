## Runde 1
Status: FERTIG
Commits:
- 8e3b85381 Find members by two name columns, add list templates and access
- a9fc358c8 Add the wizard and the consent for imports into modules
- a4c22c05f Document the import into lists of modules and check it in the browser
- cb90a4da9 Move the help on import permissions to the page on module rights
- 83503a27c Check the import into lists of modules at 360 px and on a desktop
- 624b4d76c Say that import permissions stay usable on a phone

Geändert:
- `core/internal/clubimport/lists.go`, `lists_columns.go`: Vorname und Nachname in zwei Spalten, Vorschläge, Vorlage
- `core/internal/clubimport/lists_http.go`: `GET /access` und `GET …/template`
- `core/internal/clubimport/lists_wizard.go`, `desk.go`: vier Schritte, eigene Schreibtisch-Karte je Liste; die Karte des Mitgliederimports öffnet jetzt `?liste=mitglieder`, damit „Weiter“ nicht bei der Auswahl landet
- `core/internal/xlsx`: XLSX-Schreiber aus `clubexport` herausgelöst; ein Test hält die Bytes der Exporte fest
- `web/app/src/pages/import.tsx`, `components/list-import/`, `lib/list-import.ts`: Auswahl, Assistent, Zustimmung, Fehlertexte
- `web/app/src/components/module-access.tsx`, `import-access.tsx`, `export-access.tsx`: gemeinsamer Zugang für Export und Import
- `web/app/src/components/module-detail.tsx`, `pages/admin-modules.tsx`: Abschnitt „Mitglieder beim Einlesen“
- `web/app/src/locales/de.json`, `en.json`: Texte unter `listImport`
- `web/e2e/flows/core/import-liste.spec.ts`: Ablauf im Browser
- `docs/`, `docs/hilfe/{de,en}`, `CHANGELOG.md`: Doku laut Spec
- `JOB/spec.md`: Karte für die Verwaltung gestrichen und unter „Später“ eingetragen (auch Punkt 6, 8, Kriterium 8 und „Was sich ändert“)

Prüfungen:
- `./scripts/check` – grün auf 624b4d76c
- `./scripts/browsercheck --core` – grün auf 83503a27c: 408 Tests, 236/236 Abläufe, kein axe-Befund. Danach kam nur eine Zeile in `docs/nur-am-computer.md` dazu.
- „disk I/O error“ trat nicht auf.
- `TestContactsNotLogged` schlug beim Entwickeln einmal fehl (ein zufälliger Wert enthielt „1067“) und war dreimal danach grün. Der Test ist älter als dieser Job und nicht geändert.

Bilder des Assistenten bei 360 px (hell, dunkel daneben unter `mobile-dunkel`):
`WT/.cache/browsercheck/20261229T162527Z/screenshots/core/import-liste/mobile-hell/`
- `import-in-eine-liste/` (Auswahl bis Ergebnis; „Das geht hinaus“ sind 06 bis 08)
- `import-in-eine-liste-unklar-und-spater/`
- `erlaubnis-auf-der-seite-des-moduls/`

Der Ordner liegt nicht in Git und geht mit dem Worktree verloren.

Rechte, Daten, Abhängigkeiten: kein neues Recht, keine Migration, keine neue Abhängigkeit, nichts unter `sdk/` oder `.claude/`. `callModule` und `importgate` sind unverändert. Kein Stand eines anderen Kontos wird verwendet.

Review-Punkte: keine (Runde 1)

Hinweise für Reviewer:
- Nur `checkList` und `saveList` senden `mapping`. `pages/import.test.tsx` („what goes out“) prüft das nach „Später“, Blattwechsel und neuer Datei; `import-liste.spec.ts` prüft es im Browser nach „Später“ und neuer Datei.
- Nach `changed`, `consent_missing` und `403` lädt der Assistent die Liste neu und geht zurück; er sendet nichts von selbst.
- Im Browser ist der Ablauf mit gespielten Antworten geprüft (`page.route`), weil der Prüfkern weder Supervisor noch Module hat. Ein echtes Modul mit Liste gibt es erst mit Job 3b. Die frische Bestätigung vor dem Speichern prüft Vitest, nicht dieser Ablauf.
- Der Abschnitt „Mitglieder beim Einlesen“ ist auch am Handy bedienbar, obwohl oben „Ändern geht hier nur am Computer“ steht. Absicht: Zurücknehmen soll nicht warten. In `docs/nur-am-computer.md` vermerkt; bitte prüfen, ob das so verständlich ist.
- Die Hilfe zum Zurücknehmen steht auf der Seite `module-faehigkeiten` statt `module`: `module` hat die Höchstlänge von 60 Zeilen erreicht und verlinkt dorthin.
- `sdk/pflicht-endpunkte.md` sagt noch „Seine Oberfläche folgt.“ Der Satz stimmt nach dem Merge nicht mehr. `sdk/` sollte unverändert bleiben, also in Job 3b nachziehen.

## Runde 2
Status: FERTIG
Commits: 45037ef2b Never call an unclear import unsaved, fix the review findings

Geändert:
- `web/app/src/components/list-import/list-wizard.tsx`, `lib/list-import.ts`: offener Speicherstand, Fehlertexte, verspätete Antworten, Fokus
- `components/list-import/{consent,steps}.tsx`, `errors.ts`: Zustimmung, „Das geht hinaus“, Texte ohne Mitgliedsnummer
- `components/club-import/{file-step,mapping-step}.tsx`, `page-heading.tsx`: Hinweis, Gruppen und Beschreibung als Eigenschaften; der Mitgliederimport behält seine Texte
- `pages/import.tsx`, `pages/admin-modules.tsx`: Assistent bleibt nach dem Neuladen offen; Hinweis am Handy
- `core/internal/clubimport/lists_columns.go`, `desk.go`: Vorlage höchstens 50 Spalten; Text der Karte
- `locales/{de,en}.json`, `docs/`, Tests, `web/e2e/flows/core/import-liste.spec.ts`

Prüfungen (nacheinander, beide auf dem Stand von 45037ef2b):
- `./scripts/check` – grün
- `./scripts/browsercheck --core` – grün, 412 Tests, Ordner `.cache/browsercheck/20261229T170229Z`
- „disk I/O error“ trat in beiden Läufen nicht auf.

Review-Punkte:
- UX 1 (hoch): behoben. Kein Fehlertext sagt mehr selbst etwas über den Speicherstand; `failed` setzt den Satz davor. Nach einem unklaren Speichern heißt er immer „Ob gespeichert wurde, ist weiter offen.“, bis eine Prüfung derselben Datei mit denselben Spalten es zeigt. Das gilt auch nach „Zurück“ und mit anderer Datei. Test mit 27 Fällen: alle Codes der Listen und Dateien, dazu 400, 429, 500, unbekannter Code, Proxy, abgeschnittene Antwort, Verbindungsabbruch.
- Dabei gefunden und mit behoben: Die Vorschau sperrt nicht gegen ein laufendes Speichern. Klickt jemand sofort auf „Neu prüfen“, sind die Zeilen noch neu, obwohl das Speichern noch läuft. In der ersten Minute sagt der Assistent deshalb „Bisher ist nichts Neues angekommen … Warte eine Minute“ und bietet kein „Einlesen“ an.
- UX 2, 3, 5, 6, 7: behoben.
- UX 4: behoben, im Assistenten und auf der Modulseite, mit dem Satz, wer helfen kann (weicht auf Weisung von der Spec ab).
- Code 1: behoben (fünf Texte ohne Mitgliedsnummer, de und en).
- Code 2: behoben statt nur dokumentiert. Über 50 Spalten: ganzer Name statt Vorname und Nachname, reicht das nicht, ohne Mitgliedsnummer. Test über alle Aufteilungen von 30 Feldern.
- Code 3, 4, 5, 6, 7: behoben. Zu 4 auch der Randfall: Der Assistent behält seine Meldung, wenn die Liste verschwindet oder eine zweite dazukommt.
- Code 8: nicht übernommen, `sdk/pflicht-endpunkte.md` ändert Job 3b.
- Security 1: behoben, die Antwort zu einer inzwischen ersetzten Datei oder einem anderen Trennzeichen wird verworfen. Das Feld ist nicht gesperrt.
- UI 1 bis 7: behoben.

Hinweise für Reviewer:
- Textabweichungen von der Spec: „Markierte Spalten gehen so hinaus, …“, „Daraus wird nur eine Kennung. Weder Name noch Mitgliedsnummer gehen hinaus.“, die Vorschau sagt nicht mehr „Gespeichert ist noch nichts“.
- Fehlt nach „Neu prüfen“ die Erlaubnis, bleibt die Seite „Unklar“ stehen und zeigt dort, wer helfen kann. Haben sich die Felder geändert, führt der Weg weiter über „Das geht hinaus“.
- Grenze: „Später“ und Neuladen merken sich den offenen Speicherstand nicht; dafür müsste der Stand ein neues Feld bekommen. Wer in der ersten Minute zurückkommt und neu prüft, kann bei `busy` „Es wurde nichts gespeichert“ lesen, während das erste Speichern noch läuft. Doppelt angelegt wird nichts.
- `sdk/`, `.claude/`, Migrationen und Abhängigkeiten sind unverändert, keine Grenze oder Prüfung ist gelockert.

## Runde 3
Status: FERTIG
Commits: 82f02eaa7 Let import previews wait for a running save

Geändert:
- `core/internal/clubimport/modulecall.go`: Vorschau mit `mapping` endet mit `409 busy`, solange das Modul gesperrt ist; das Modul wird nicht gefragt
- `core/internal/clubimport/lists_test.go`, `core/cmd/vos-core/import_lists_wiring_test.go`: Tests dazu; der zweite prüfte noch die alte Reihenfolge
- `web/app/src/components/list-import/list-wizard.tsx`, `locales/{de,en}.json`, `pages/import.test.tsx`: Assistent, ein neuer Text, Tests
- `web/app/src/lib/list-import.ts`: nur der Kommentar zu `SETTLE_MS`
- `docs/import.md`: `409 busy` bei der Vorschau

Prüfungen (nacheinander, derselbe Inhalt wie in 82f02eaa7):
- `./scripts/check` – grün. Zwei Läufe davor waren rot, beide nur wegen `TestImportUnclear`: erst die alte Erwartung, dann ein Fehler in meiner Anpassung des Tests.
- `./scripts/browsercheck --core` – grün (Exit 0), Ordner `.cache/browsercheck/20261229T173014Z`
- „disk I/O error“ trat in keinem Lauf auf.

Review-Punkte:
- Code 1 (mittel): behoben wie vorgeschlagen, mit beiden genannten Tests und dem Satz in `docs/import.md`. Das Lesen der Datei ohne `mapping` geht auch während eines Speicherns (mit Test).
- `busy` im Assistenten: Ohne offenen Speicherstand steht nur „In ‚{Modul}‘ wird gerade schon etwas eingelesen. Warte eine Minute und klick noch einmal.“, der Knopf bleibt. Bei offenem Stand steht „Ob gespeichert wurde, ist weiter offen.“ davor. Auch beim Speichern sagt `busy` nicht mehr „Es wurde nichts gespeichert“, denn das laufende Speichern kann ein früheres derselben Person sein.
- Security 1: behoben. Scheitert das Lesen in Schritt 1 an Erlaubnis, Recht oder Änderung, bleibt der Assistent immer in Schritt 1, auch ohne Dateiwechsel. Knopf und Absenden in Schritt 3 gibt es nur mit der Übersicht. Vitest-Fall dazu.
- Security 2: behoben. Haben sich die Felder beim Erlauben geändert, geht es zu Schritt 1, gesendet wird nichts. Vitest-Fall dazu.
- UX 1: behoben. Der Hinweis bleibt auch bei der korrigierten Datei so stehen.
- UX 2: mit Code 1 erledigt; die „Grenze“ aus Runde 2 gilt bis auf den Rest unten nicht mehr.
- UX 3: behoben, normaler Hinweis mit `role="status"`.

Hinweise für Reviewer:
- Folge: Nach einem unklaren Ergebnis ist die Vorschau dieses Moduls bis zu 40 Sekunden `busy`, auch für andere Personen und Listen. In dieser Zeit kommt bei „Neu prüfen“ der `busy`-Text, wie andere Fehler in Fehlerfarbe. „Vielleicht läuft das Einlesen noch“ erscheint nur noch außerhalb der Sperre in der ersten Minute.
- Rest: Zwischen Hochladen und Setzen der Sperre (höchstens 15 Sekunden) zeigt die Vorschau Zeilen noch als neu. Dafür bleibt `SETTLE_MS`; nach „Später“ oder Neuladen greift es nicht. Doppelt angelegt wird nichts.
- Keine neuen gespeicherten Daten, kein Recht, keine Migration, keine Abhängigkeit; `sdk/` und `.claude/` unverändert.

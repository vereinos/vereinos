## Runde 1
Status: FERTIG
Commits:
- 1172978c Check the carry correction in the browser (pass Vorjahr)
- 7f325011 Document the run time of the pass Vorjahr with F10-iii

Geändert:
- `web/e2e/flows/finanzen-vorjahr/setup.ts`: B1 nach dem Abschluss Y-3 anlegen, Anfangsbestand Y-2 50,00 €, Zählung 31.12.Y-2, Anfangsbestand Y-1 80,00 € von Hand, Zählung 02.01.Y-1 (über das Datumsfeld von `/count`). Y-2 wird mit Vormerkung abgeschlossen: Karte, Dialog, Bestätigung mit Korrektur, Meldung und „Kasse bald zählen“ mit Link, jeweils mit `vos.check`. Danach Zählung 31.12.Y-1 und Anfangsbestand Y 150,00 €; Y-1 erfüllt danach alle acht Punkte (geprüft). Die Helfer `setOpening`, `count`, `openClosing` und `closeYear` sind herausgezogen, `expectChecksMet` entfällt nur bei Y-2.
- `web/e2e/flows/finanzen-vorjahr/years.ts`: Konstanten `CASH_BOX` und `SHOWN` (Beträge, Gründe, Stückelung). Neue Lesehelfer `accountId`, `carryPossible`, `carryCorrections` und `textOf` sowie `expectCarryCard` (Karte unter „Übertragskorrektur“).
- `web/e2e/flows/finanzen-vorjahr/uebertrag.spec.ts` (neu):
  - „Übertragskorrektur vormerken Y-1“ unter der Sperre `finanzen-vorjahr-y1`. Aufräumen über `withExpense`/`reverseExpense`: Storno mit dem Buchungstag der Ausgabe, auch wenn ein Schritt scheitert. Ein Fehler beim Aufräumen steht dann als Anmerkung „Aufräumen gescheitert“ am Test.
  - „Übertragskorrektur Y-1 sichtbar“, nur lesend.
  - Bekannter Fehler „Kassenbericht Y-1 ohne Überlauf“.
- `web/e2e/flows/finanzen-vorjahr/known.ts` (neu): Kopie von `knownBug`/`attempt`/`knownBugWas`. Das Ticket ist ein Parameter einer Fabrik `known(ticket)`. So bleiben die Signaturen `knownBug(what, when?)` und `knownBugWas(what, err)` unverändert; `attempt` ist unverändert exportiert.
- `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts`: nur die zwei Änderungen aus der Spec.
  - „Abschluss bereit“ läuft unter `withLock('finanzen-vorjahr-y1')`. Der Körper ist dadurch eingerückt, und das Zeitlimit steigt auf 300 s wegen der Wartezeit an der Sperre.
  - „übernommen aus dem Abschluss Y-2“ wird in der Zeile von K1 gesucht, gefunden über deren Screenreader-Text.
- `docs/browserpruefung.md`:
  - Absatz „Übertragskorrektur (B1)“: Regeln, Beträge je Jahr, warum der Konflikt zeitweilig ist und über „fiele ins Minus“ entsteht, Sperre `-y1`, Gegenprobe.
  - Lücke: der nicht korrigierbare Fall.
  - Tabelle „Aufbau der Jahre“, Ablauf-Tabelle (setup, abschluss, neue Zeile uebertrag), Laufzeit, bekannter Fehler F4a-iv, Lücken-Liste.

Annahmen der Spec geprüft:
1. Die Vorlage SPORT enthält `cash_difference` mit Richtung `DirBoth` (modules/finanzen/internal/store/templates.go:56,64). Das Setup muss deshalb keine Kategorie anlegen. Im Lauf bestätigt: Bereich IDEELL ist vorbelegt, und die Korrektur wird als Einnahme „Kassendifferenz“ gebucht.
2. Der Abschlussnachweis (`ProofCard` in closing.tsx) zeigt keine Korrekturen und damit keinen neuen Link oder Knopf. Der Hinweis „Kasse bald zählen“ erscheint nur direkt nach dem Abschluss auf derselben Seite. „Druckansicht ohne Link und Knopf“ bleibt in allen vier Projekten grün.

Prüfungen:
- `./scripts/check`: grün (`✓ all checks passed`, `# skipped 0`).
- `git diff main -- modules/ web/finanzen/src web/ui core/ sdk/ packaging/ web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts`: leer.
- `./scripts/browsercheck --module finanzen`, zweimal hintereinander, beide Exit 0, ohne Wiederholung:
  - Lauf 1 (`.cache/browsercheck/20261127T161627Z`):
    `Tests: 121 bestanden, bekannte Fehler: 26`
    `Durchgänge: Abläufe grün (Exit 0, 112 s) · Vorjahr grün (Exit 0, 110 s, vorjahr/report.md)`
    `Dauer: 223 s`
  - Lauf 2 (`.cache/browsercheck/20261127T162010Z`):
    `Tests: 121 bestanden, bekannte Fehler: 26`
    `Durchgänge: Abläufe grün (Exit 0, 72 s) · Vorjahr grün (Exit 0, 111 s, vorjahr/report.md)`
    `Dauer: 183 s`
- Laufzeit des Durchgangs „Vorjahr“: 110 bzw. 111 s statt bisher 90 s. Das liegt unter der Schwelle von ~165 s, deshalb wurde nicht geschnitten: Feldfehler, Ändern und Entfernen bleiben im Haupttest. Der F4c-iv-Builder lief parallel. Die 112 s des ersten Durchgangs in Lauf 1 kommen vermutlich daher, die Zahlen also mit Vorsicht lesen.
- Bekannte Fehler: 26 = die 24 aus F4c-iv (unverändert) + 2 neue (F4a-iv, die beiden mobilen Projekte).
- Gegenprobe AK 6 (danach zurückgenommen): ein absichtliches `expect(1, 'Gegenprobe').toBe(2)` direkt nach der Karte B1, Lauf `--flow finanzen-vorjahr`, Ordner `.cache/browsercheck/20261127T160944Z`.
  - Ergebnis: Exit 1 mit `Tests: 57 bestanden, bekannte Fehler: 26, 4 gescheitert`.
  - „vormerken Y-1“ war in allen vier Projekten rot, und zwar jedes Mal am absichtlichen `expect`. Die Vorbedingung „`carry_possible` vorher erfüllt“ hielt also auch im 2. bis 4. Projekt: Das Aufräumen nach dem roten Schritt hat gegriffen.
  - „Abschluss bereit“ war in allen vier Projekten grün, und es gab keine Anmerkung „Aufräumen gescheitert“.

Review-Punkte: – (Runde 1)

Im Produkt gefunden:
- **Kassenbericht bei 360 px breiter als das Fenster** (Test „Kassenbericht Y-1 ohne Überlauf“, bekannter Fehler in mobile-hell und mobile-dunkel). Am Desktop ist der Test grün.
  - Schritte: als Anna `/overview?year=Y-1` bei 360 px öffnen, dann „Kassenbericht (Entwurf)“ tippen. Im Druckfenster ist `scrollWidth` 534 px bei `clientWidth` 360 px.
  - In der Tabelle „Bestände der Konten“ brechen die Spalten Konto und Art Buchstabe für Buchstabe um, und die Spalten rechts von „Abgänge“ liegen außerhalb des Fensters.
  - Das liegt nicht an der Korrektur: Die Tabelle betrifft jeden Kassenbericht. Bisher hat kein Ablauf den Kassenbericht bei 360 px mit Screenshot geprüft.
  - Screenshots: `.cache/browsercheck/20261127T162010Z/vorjahr/screenshots/finanzen-vorjahr/uebertrag/mobile-hell/kassenbericht-y-1-ohne-uberlauf/01-kassenbericht-breite.png` und `…/mobile-dunkel/ubertragskorrektur-y-1-sichtbar/03-druckfenster-kassenbericht.png`.
  - Backlog-Vorschlag: `- [ ] Finanzen F4a-iv (niedrig): Kassenbericht (Entwurf) bei 360 px ohne Überlauf – Tabelle „Bestände der Konten“ bricht Konto/Art Buchstabe für Buchstabe um, scrollWidth 534 > 360 px; danach test.fail in flows/finanzen-vorjahr/uebertrag.spec.ts („Kassenbericht Y-1 ohne Überlauf“) entfernen`
- Sonst nichts Belegbares. Grün und mit `vos.check` geprüft (axe, Überlauf, Konsole, CSP) in allen vier Projekten:
  - Fokus nach Feldfehler, Abbrechen, Vormerken, Ändern und Entfernen
  - Texte, Beträge und Richtung
  - Chip und Grund im Kassenbuch (Desktop als Tabelle, mobil als Karte), dazu kein Storno-Knopf
  - Hinweissatz in Übersicht und Kassenbericht
  - Prüfseiten Y-1 und Y-2
  - Druckansicht Y-2

Neue Screenshots (Lauf 2, `.cache/browsercheck/20261127T162010Z/vorjahr/screenshots/finanzen-vorjahr/`):
- `setup/finanzen-vorjahr-setup/vorjahr-aufbauen/07-kasse-b1-zahlen-am-<Y-2>-12-31.png` bis `13-kasse-b1-zahlen-am-<Y-1>-12-31.png`: Zählungen, Karte, Vormerken, Bestätigung mit Korrektur, „Kasse bald zählen“.
- `uebertrag/<projekt>/ubertragskorrektur-vormerken-y-1/01…08-*.png`: Prüfliste rot, Karte, Feldfehler, abgebrochen, vorgemerkt, geändert, entfernt, Bestätigung.
- `uebertrag/<projekt>/ubertragskorrektur-y-1-sichtbar/01…05-*.png`: Kassenbuch, Jahresübersicht, Druckfenster Kassenbericht, Prüfseite Y-1, Prüfseite Y-2.
- `uebertrag/<projekt>/kassenbericht-y-1-ohne-uberlauf/01-kassenbericht-breite.png`

Hinweise für Reviewer:
- `known.ts` kollidiert absichtlich mit der gleichnamigen Datei aus F4c-iv. Beim Merge eine Fassung wählen: Hier nimmt `known(ticket)` das Ticket und gibt `knownBug`/`knownBugWas` mit den alten Signaturen zurück. `uebertrag.spec.ts` nutzt nur `known(…).knownBug`.
- Die Differenz zeigt die Oberfläche ohne Vorzeichen („70,00 €“, formatSigned), die Spec schreibt „+70,00“. Die Tests prüfen den Text der Oberfläche, die Richtung steht im Satz „… als Einnahme …“. Das ist kein Befund.
- Die Korrektur trägt im Kassenbuch zusätzlich den Chip „Nachbuchung“. Das ist gewollt, siehe `audit.facts.lateCarry`.
- Lesende Zugriffe auf die API (`/api/accounts`, `/api/entries`, `/api/years/…/closing`, `/api/years/…/audit`) dienen nur zum Prüfen und Finden. Geschrieben wird nur über die Oberfläche.

## Merge mit main
Status: FERTIG
Commits: f966fc3f Merge branch 'main' into factory/finanzen-f10-iii-browser-uebertrag-9cf7 · 116b3e41 Update browser check docs after merging F4c-iv
Konflikte:
- web/e2e/flows/finanzen-vorjahr/known.ts (beide hinzugefügt): Fassung von main (F4c-iv) übernommen, freie Funktionen `knownBug(ticket, what, when = true)`, `attempt`, `knownBugWas(ticket, what, err)`. uebertrag.spec.ts angepasst (wie in review-code-1.md verlangt): `known(...)` und `const { knownBug } = …` gestrichen, `import { knownBug } from './known.ts'`, Aufruf `knownBug('Finanzen F4a-iv', '…', !!info.project.use.hasTouch)` – bekannter Fehler nur in den mobilen Projekten, am Desktop harte Prüfung.
- docs/browserpruefung.md: Tabelle der Abläufe – setup, abschluss, uebertrag aus diesem Job, pruefung aus main. Abschnitt „Bekannte Fehler“: genau ein eingetragener Fehler (F4a-iv, Kassenbericht bei 360 px, mobile Projekte), danach der Text von main zu den neun behobenen Fehlern von F4c-iv; der veraltete Satz zur „Kopie der Helfer“ entfällt. Laufzeit neu gemessen.
Ohne Konflikt geprüft: uebertrag.spec.ts, years.ts und setup.ts erwarten nirgends „1 Buchungen“ oder alte Breiten; der Kassenbericht ist nach F4c-iv weiter zu breit (report.json: 6× „scrollWidth 534 px > 360 px“, nur mobile-hell/mobile-dunkel), die Markierung bleibt also richtig.
Prüfungen: ./scripts/check – grün (`# skipped 0`). ./scripts/browsercheck --module finanzen zweimal grün (Exit 0):
- Lauf 1: `Tests: 145 bestanden, bekannte Fehler: 2` · `Durchgänge: Abläufe grün (Exit 0, 73 s) · Vorjahr grün (Exit 0, 83 s, vorjahr/report.md)` · Dauer 156 s
- Lauf 2: `Tests: 145 bestanden, bekannte Fehler: 2` · `Durchgänge: Abläufe grün (Exit 0, 70 s) · Vorjahr grün (Exit 0, 82 s, vorjahr/report.md)` · Dauer 153 s
Hinweise für Reviewer: Kein Produktivcode geändert; nur Test-Helfer-Aufruf und Doku.

# Finanzen Kleinkram: Panik-Log, Druck, Hilfe, Testschritte (aus F11, F4c-v, F4a-iv, F9)

## Ziel
Aus den Reviews von F11, F4c-v, F4a-iv und F9 sind kleine Befunde übrig geblieben. Betrieb, Kassenwart und Entwickler profitieren davon gleichermaßen: Eine Panik im Rollenabruf lässt sich danach finden. Druckblatt und Hilfe sind einheitlicher, der Hinweis auf breite Tabellen passt auch für Maus und Tastatur, und Tests fangen stille Rückschritte ab. Daten, Routen, Rechte und Buchungsregeln bleiben gleich.

## Umfang
- `modules/finanzen/internal/coredir/coredir.go` (`refreshHolders`): Bei einer Panik steht im Log zusätzlich `"type", fmt.Sprintf("%T", p)` und `"stack", string(debug.Stack())`. Der Wert `p` wird weiter nicht geloggt. Der Kommentar nennt den Grund: Ein Stack enthält Funktionsnamen und Maschinenwörter, aber keine Inhalte. Test mit einem Logger, der in einen Puffer schreibt.
- `web/finanzen/src/pages/closing.tsx` (`ClubName`): Der Vereinsname bekommt Gewicht 600 (`font-semibold`), wie `.club` in `report.css`.
- Hilfe `docs/hilfe/{de,en}/finanzen-abschluss.md`, Absatz „Drucken“/„Print“: Er wird durch den Wortlaut unten ersetzt. „Name des Vereins oben“ steht dann nur noch einmal, und der Link zur Kassenprüfung folgt direkt auf den Satz über die Kassenprüfer.
- `web/finanzen/src/closing.test.tsx`: `server.callsTo('GET', '/api/years/<Jahr>/closing')` ist beim Öffnen eines abgeschlossenen Jahres genau 1.
- `web/finanzen/src/index.css`: Der Kommentar vor `@media print` wird gleichmäßig umbrochen (die Zeile „…Unlayered, so it wins…“). Am CSS ändert sich nichts.
- `modules/finanzen/internal/printout/{report.go,overview.go,report.css}`: Der Hinweistext lautet neu wie unten. Im Block `@media screen` steht zusätzlich `.wide { margin: 0.4rem 0 0.8rem; }` und `.wide > table { margin: 0; }`, damit unter der Tabelle im Rahmen keine leere Zeile bleibt. `@media print` bleibt byte-gleich.
- `modules/finanzen/internal/printout/narrow_test.go`: Die Konstante `wideHint` bekommt den neuen Text. Neu ist die Konstante `outsideScreen`: der Rest von `report.css` ohne die `@media screen`-Blöcke, wörtlich. `TestPrintoutNarrow` vergleicht `rest` byte-gleich damit und ersetzt so die bisherige Prüfung „nur `.wide-hint` ist neu“. Die Golden-Dateien in `testdata/` werden neu erzeugt.
- `web/e2e/flows/finanzen/steps.ts` (`menu()`): Das Menü wird über das Element `vos-nav[group="finanzen"]` und seine Rolle `navigation` gefunden, nicht über den Namen. Ein Kommentar sagt, dass ein Fehlschlag in allen Abläufen auf die Leiste oder die Gruppe hindeutet. `gruppe.spec.ts` prüft den Namen `GROUP` („Finanzen“) weiter ausdrücklich.
- Version `modules/finanzen/module.json` **2026.11.36**, README „Stand“ und eine Zeile im Änderungsverzeichnis von `docs/finanzen-verfahren.md` („nur Oberfläche, Hilfe, Log und Tests; keine Änderung an Daten, Routen oder Regeln“).

Neuer Wortlaut:
- Hinweis (nur de, die Server-Druckseiten sind deutsch): „Breite Tabelle: zum Weiterlesen seitlich scrollen oder wischen.“
- Hilfe de: „**Drucken** druckt den Nachweis ohne Menü, Knöpfe und Links, mit dem Namen des Vereins ganz oben und dem Datum des Ausdrucks („Gedruckt am …“), zum Beispiel für die Ablage oder die Mitgliederversammlung. Der Ausdruck hat unten Platz für Ort, Datum und Unterschrift der Person, die den Abschluss gemacht hat; die Kassenprüfer unterschreiben ihren Prüfbericht (siehe [Kassenprüfung](/hilfe/finanzen-pruefung)). Den Kassenbericht des Jahres findest du über **Zum Kassenbericht** in der Übersicht (siehe [Kassenbericht](/hilfe/finanzen-auswertung#bericht)). Nach dem Abschluss sehen sich die Kassenprüfer das Jahr an: Mit dem Recht **Kasse prüfen** steht darunter der Abschnitt **Kassenprüfung** mit dem Link zur Prüfseite. Fehlt der Name auf einem Ausdruck der Kasse, ist unter **Verwaltung → Verein → Verein einrichten** im Schritt **Dein Verein** (Feld **Name des Vereins**) noch keiner eingetragen oder VereinOS auf dem Server noch nicht aktualisiert – bitte die Administration, das zu prüfen.“
- Hilfe en: „**Print** prints the record without menu, buttons and links, with the name of the club at the top and the date of the printout ("Printed on …"), for example for the files or the general meeting. At the bottom the printout has room for the place, date and signature of the person who made the closing; the auditors sign their audit report (see [Cash audit](/hilfe/finanzen-pruefung)). The cash report of the year is under **To the cash report** in the overview (see [Cash report](/hilfe/finanzen-auswertung#bericht)). After the closing the auditors look at the year: with the right **Audit the books** the section **Cash audit** below links to the audit page. If the name is missing on a printout of the treasury, none has been entered under **Administration → Club → Set up the club** in the step **Your club** (field **Name of the club**) or VereinOS has not been updated on the server yet – ask the administration to check.“

## Nicht im Umfang
- `coreCheckLimit` in `modules/spenden`: Das ist die Zugriffslogik eines anderen Moduls und deshalb eine eigene Folgezeile (siehe Später).
- Hinweis nur bei echtem Überlauf: Die Server-Druckseiten laufen ohne Skript (CSP). CSS kann Überlauf nicht erkennen: Container Queries messen die Breite des Rahmens, nicht den Inhalt, und scroll-getriebene Animationen fehlen in Firefox. Wir lassen das begründet weg.
- Kartenansicht oder Spalte „Art“ ausblenden, hohe Kopfzeile der Ampel-Tabelle, stärkerer Scroll-Schatten: Das sind Gestaltungsentscheidungen (siehe Mensch-Prüfpunkte).
- Kopfzeile „Vereinskasse“ und Menü „Finanzen“: Es wird nichts umbenannt (siehe Mensch-Prüfpunkte).

## Akzeptanzkriterien
1. `coredir_test.go`: Ein Rollenabruf mit Panik (Wert enthält den Text `secret-holder`) loggt `type` mit dem Go-Typ und `stack` mit `refreshHolders`. `secret-holder` kommt im Log nicht vor, der Zustand ist wie bisher fail-closed.
2. `closing.tsx`: Das Element `[data-print-club]` hat die Klasse `font-semibold`. Ein Vitest in `closing.test.tsx` prüft das.
3. `docs/hilfe/{de,en}/finanzen-abschluss.md`: Der Absatz entspricht wörtlich dem Wortlaut oben. „Namen des Vereins“ bzw. „name of the club“ kommt darin genau einmal vor, `/hilfe/finanzen-pruefung` genau einmal, direkt nach dem Satz über die Kassenprüfer. Die Linkprüfung von `./scripts/check` ist grün.
4. `closing.test.tsx`: `GET /api/years/2025/closing` wird beim Öffnen eines abgeschlossenen Jahres genau einmal aufgerufen.
5. `web/finanzen/src/index.css`: Nur der Kommentar ändert sich (Diff), keine Zeile ist länger als die übrigen Kommentarzeilen.
6. Kassenbericht und Jahresübersicht enthalten den neuen Hinweistext, der alte („seitlich wischen.“) kommt in `modules/` und `web/` nicht mehr vor (grep).
7. `narrow_test.go`: `printBlock` ist unverändert und grün, `rest` außerhalb von `@media screen` ist byte-gleich `outsideScreen`. Eine geänderte Regel wie `.prior { color: GrayText; }` lässt den Test rot werden (einmal lokal ausprobiert, im Build-Bericht notiert).
8. `@media screen` enthält `.wide > table { margin: 0; }`. Browsercheck-Screenshot bei 360 px: Unter der Tabelle im Rahmen ist keine leere Zeile mehr, Abstand zum nächsten Element wie vorher.
9. Golden-Dateien neu erzeugt: Der Diff in `testdata/*.html` enthält nur den Hinweistext und die neuen Screen-Regeln.
10. `steps.ts`: `menu()` enthält keinen Namen mehr, `gruppe.spec.ts` prüft „Finanzen“ weiter. Alle Abläufe von `./scripts/browsercheck --module finanzen` sind grün (Stand main: „Tests: 163 bestanden“, die Zahl bleibt gleich).
11. Version 2026.11.36 in `module.json`, README und Verfahrensdokumentation. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Das Log enthält nie den Panikwert, nur Typ und Stack (keine Rolleninhaber, keine Namen). Kein neues Recht, keine neue Datenart, keine Löschfrist betroffen. Die Druckseiten bleiben ohne Skript, die CSP ändert sich nicht.

## Bedienung
Keine neue Oberfläche, nur Texte. Server-Druckseiten nur de (wie bisher), Hilfe de und en.

## Mensch-Prüfpunkte
- **Endbestand bei 360 px:** Empfehlung: die Spalte „Art“ in „Bestände der Konten“ bei `max-width: 40rem` am Bildschirm ausblenden (`@media screen`, Druck unverändert). Das ist wenig Aufwand und bringt den Endbestand näher. Eine Kartenansicht je Konto wäre eine zweite Darstellung mit eigenen Golden-Dateien und lohnt erst, wenn Kassenwarte am Handy klagen. Wird sie gewählt, ist das eine Folgezeile.
- **„Vereinskasse“ und „Finanzen“:** Empfehlung: nicht umbenennen. „Finanzen“ ist die Menügruppe des Kerns (`core/internal/menugroup`, de „Finanzen“, en „Finances“). Sie fasst Kasse, Beiträge und Spenden zusammen. „Vereinskasse“/„Club treasury“ ist der Name des Moduls: Kopfzeile, `<title>`, Hilfe-Titel „Vereinskasse“, „Vereinskasse auswerten“, „Vereinskasse einrichten“. Höchstens ein Satz in `docs/hilfe/{de,en}/finanzen.md`, falls gewünscht: „Im Menü steht die Vereinskasse unter **Finanzen**.“ / „In the menu the club treasury is under **Finances**.“ Das ist nicht Teil dieses Jobs.

## Später
- Backlog-Zeile: „Spenden: `coreCheckLimit` (modules/spenden) auf das Muster von finanzen/coredir umstellen – Zeitlimit im Client je Anfrage, ein gemeinsamer Abruf für wartende Anfragen, Panik mit Typ und Stack ohne Wert loggen, fail-closed (aus F11)“
- Backlog-Zeile: „Finanzen (aus F4a-iv, niedrig): Kopfzeile der Ampel-Tabelle bei 360 px niedriger; Scroll-Schatten etwas kräftiger (alpha 0,35); Hinweis auf breite Tabellen nur bei echtem Überlauf, sobald scroll-getriebene Animationen in allen Browsern gehen“
- Je nach Entscheidung oben: Spalte „Art“ schmal ausblenden oder Kartenansicht, Satz zu „Finanzen“ in der Hilfe.

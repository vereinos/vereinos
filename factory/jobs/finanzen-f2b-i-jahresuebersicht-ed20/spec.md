# Finanzen F2b-i: Jahresübersicht mit Ampeln, Kassenbericht, Druck/CSV und Bestand im Kassenbuch

## Ziel
Seit F1d und F1d-ii rechnet das Backend die Jahresübersicht, die Ampeln, den Kassenbericht-Entwurf, eine Druckseite und eine CSV. In der Oberfläche sieht der Kassenwart davon nichts, und das Kassenbuch zeigt keinen Bestand. Danach sieht er auf einer Seite Bereiche, Kostenstellen, Kontobestände und Ampeln (mit Wort, Grund, Grenze und Anteil) und kann Bericht und Arbeitsstand drucken oder als CSV laden. Das Kassenbuch zeigt den Endbestand und den Bestand nach jeder Buchung.

## Umfang
- **Neue Seite `/overview`** (`web/finanzen/src/pages/overview.tsx`, Recht `finanzen.lesen`): Jahr als `?year=`, gewählt über `pickYear` wie im Kassenbuch. Hook `useOverview(year)` auf `GET /api/years/{year}/overview`, Typen in `types.ts` genau nach der Schnittstelle in F1d. Die Seite zeigt diese Abschnitte:
  1. Kopf: Jahr und Zustand (offen/abgeschlossen), Stand `as_of`, Kette (Anzahl Buchungen, „intakt“ oder bei `broken_at` ein Fehlerhinweis „Kette unterbrochen ab Buchung {{n}}“).
  2. Ampeln: je Eintrag von `lights` eine Karte mit Name, Zustand als Wort und Farbe, Grundlage, Grenze, Anteil (abgerundet wie im Druck), Rechtsgrundlage und Grenzwert-Jahr. Bei `yellow` steht der Gelb-Satz dabei, bei `red` der Rot-Satz der Ampel, bei `reason` der Grund-Satz. Bei `grey` und `off` bleiben Grenze und Anteil leer.
  3. Bereiche (immer vier, feste Reihenfolge) mit Einnahmen, Ausgaben und Überschuss, darunter Gesamt und Umbuchungen. Die Kategorien je Bereich sind ausklappbar (`<details>`), der Name ist `name_en`, wenn die Sprache Englisch ist und der Name gesetzt ist, sonst `name_de`.
  4. Kostenstellen, „ohne Kostenstelle“ zuletzt.
  5. Konten mit Anfangs- und Endbestand, ein Hinweis bei `opening_missing`.
  6. Die Hinweise aus `notes`.
- **Aktionen** auf der Seite:
  - „Kassenbericht (Entwurf)“ öffnet `/report`, „Arbeitsstand drucken“ öffnet `/overview.html`. Beide laufen über `openPrintout` aus `@vereinos/ui/lib/printout` wie in spenden, mit Meldung bei blockiertem Pop-up.
  - „CSV herunterladen“ holt `/overview.csv` als Blob und lädt es als `finanzen-<jahr>.csv` herunter (Muster `web/beitraege/src/lib/files.ts`). Die Object-URL wird sofort danach freigegeben.
- **Texte:** Die Oberfläche bringt eigene i18n-Texte unter `overview.*` mit (de und en). Dazu gehören Namen der Ampeln, Zustände, Gründe, Rot-Sätze, Gelb-Satz und Hinweise. Die deutschen Texte sind wortgleich mit `printout/overview.go` (`lightNames`, `stateWords`, `reasonNotes`, `redNotes`, `yellowNote`) und `printout/report.go` (`NoTaxAdvice`, `Depreciation`, erster Satz von `vatNote`). Der Satz zu § 23a UStG mit seinem Jahresbetrag steht nur im Druck. Die englischen Texte sind inhaltsgleiche Übersetzungen. Die freigegebenen Sätze ändern wir nicht.
- **Kassenbuch** (`pages/ledger.tsx`, `components/entry-list.tsx`):
  - Der Kopf zeigt unter dem Anfangsbestand den Endbestand des gewählten Kontos aus `overview.accounts[].closing_cents`, mit Stand `as_of`.
  - Jede Zeile zeigt „Bestand danach“. Der Wert ist der Anfangsbestand (bei fehlendem Anfangsbestand 0 mit Hinweis) plus der laufenden Summe in Buchungsnummer-Reihenfolge, so wie `GET /api/entries` sortiert. `IN`, `TAKINGS` und `TRANSFER_IN` zählen positiv, `OUT` und `TRANSFER_OUT` negativ, gleiche Regel wie `balances` in `store/overview.go`. Nachgeladene Seiten führen die Summe fort. Dafür gibt es keine neue Route.
  - Fehlt die Übersicht, weil sie lädt oder einen Fehler hat, fehlt nur die Endbestand-Zeile, und das Kassenbuch bleibt bedienbar.
- **Menü** (`lib/nav.ts`): Neuer Eintrag `/overview`, `nav.overview` „Übersicht“/„Overview“, Symbol `chart`, zwischen „Buchen“ und „Einrichten“. Mit vier Einträgen braucht es noch kein „Mehr“ (`vos-nav` erlaubt 5).
- **Shell-CSP (kleine Backend-Änderung, ohne Route und ohne Migration):** `modules/finanzen/internal/webui.CSP(core, styles...)` nimmt Style-Hashes an, wie in spenden. `server.go` übergibt `printout.StyleSource`, damit die `blob:`-Druckseiten unter der Shell-CSP ihren Stil behalten.
- **Hilfe:** `finanzen.md` hat schon 60 Zeilen. Deshalb kommt eine neue Seite `docs/hilfe/{de,en}/finanzen-auswertung.md` mit den Abschnitten `#uebersicht`, `#ampeln`, `#bericht` und `#bestand`. Die Seite sagt, dass die Ampeln keine Steuerberatung sind und Gelb ab 80 % eine Wahl des Moduls ist. Dazu kommen HelpLinks von Übersicht und Kassenbuch. Modul-README ergänzen, `module.json` auf `2026.11.11`.

## Nicht im Umfang
- Import-Oberfläche (F1c/F2b-ii). Haushalt Soll-Ist (F5), Rücklagen (F6), Prüfvermerk und Abschluss (F4).
- Jede Änderung an Ampelregeln, Grenzwerten, Sätzen oder am JSON der Übersicht. Kassenbericht auf Englisch.
- Bestand zu einem Stichtag innerhalb des Jahres. Bestand nach Buchungsdatum statt Buchungsnummer. Teilkassen-Sperre (F3b).

## Akzeptanzkriterien
1. `/overview` mit Fake-Server-Daten zeigt alle sechs Abschnitte. Die Beträge sind über `formatCents` in de und en formatiert, die vier Bereiche stehen in fester Reihenfolge, „ohne Kostenstelle“ steht zuletzt. Bei Englisch steht `name_en`, bei `name_en: null` steht `name_de`.
2. Ampel-Tabellentest über alle Zustände: Das Wort ist immer sichtbar (nicht nur die Farbe), Rot zeigt den Rot-Satz der jeweiligen Ampel, Gelb den Gelb-Satz, `reason` den Grund-Satz mit Jahr. Bei `grey` und `off` sind Grenze und Anteil leer. 40.000 € von 50.000 € ergibt 80 %, und `basis_cents` nahe `Number.MAX_SAFE_INTEGER` bricht nicht ab.
3. Wortgleichheit: Ein Go-Test in `printout` liest `web/finanzen/src/locales/de.json` und vergleicht die `overview.*`-Sätze mit den Go-Konstanten. Ein vitest stellt sicher, dass jeder Schlüssel in de und en existiert (`i18n.test.tsx`).
4. Bei `chain.broken_at` erscheint ein Fehlerhinweis mit der Buchungsnummer und der Rolle `alert`. Bei `opening_missing` steht am Konto ein Hinweis.
5. Druck: „Kassenbericht (Entwurf)“ und „Arbeitsstand drucken“ rufen `openPrintout` mit `/report` bzw. `/overview.html` des gewählten Jahres. Ein blockiertes Pop-up zeigt eine Meldung, ein Serverfehler (z. B. `404 year_not_found`) zeigt eine Fehlermeldung, und kein Fenster bleibt offen (Test mit gemocktem `window.open`).
6. CSV: Der Knopf lädt `/overview.csv` und löst einen Download `finanzen-<jahr>.csv` aus. Die Object-URL wird freigegeben (Test).
7. Kassenbuch: Der Kopf zeigt den Endbestand aus der Übersicht. Tabellentest für „Bestand danach“ über alle fünf `kind`-Werte, Storno, fehlenden Anfangsbestand und zwei Seiten („Weitere laden“). Nach dem Laden aller Seiten ist der letzte Wert gleich `closing_cents`. Schlägt die Übersicht fehl, zeigt das Kassenbuch weiter alle Buchungen.
8. Menü: Mit `finanzen.lesen` allein gibt es die Einträge Kassenbuch und Übersicht. `/overview` ist dann aktiv (`aria-current`). Ohne `finanzen.lesen` ist die Seite wie die anderen gesperrt.
9. Shell-CSP: Ein Go-Test zeigt, dass die CSP der Shell `style-src 'self' <printout.StyleSource>` enthält, kein `unsafe-inline` und keinen fremden Host. Bisherige webui-Tests bleiben grün.
10. Leer- und Fehlerzustände: kein Geschäftsjahr (Verweis auf Einrichten wie im Kassenbuch), Laden, Fehler mit „Erneut versuchen“.
11. `./scripts/browsercheck` für `/overview` und `/` ist grün: 360 px ohne waagerechtes Scrollen, Desktop, hell und dunkel, keine CSP-Meldung, axe ohne Befund. `no-fixed-colors.test.ts` ist grün. Die Ampelfarben kommen aus Tokens: `error` für Rot, `warning` für Gelb, `primary` für Grün, `outline` für Grau und aus.
12. Die Hilfe-Seite de/en ist höchstens 60 Zeilen lang, `docs/hilfe/hilfe_test.go` ist grün, und die HelpLinks zeigen auf bestehende Anker. `module.json` hat `2026.11.11`, `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Seite liest nur. Es gibt keinen neuen Datenbestand, keine neue Frist und keine neue Route. Die Übersicht enthält keine Personen und keine Buchungstexte. Konto-, Kategorie- und Kostenstellennamen sind Vereinsdaten.
- Recht `finanzen.lesen` wie im Backend. Die Teilkassen-Sperre bleibt F3b.
- Der Druck läuft nur als `blob:` in einem eigenen Fenster mit `opener = null`, die URL wird freigegeben. Die CSV wird nicht zwischengespeichert. Die Shell-CSP erweitert sich nur um den einen Style-Hash.
- In Konsole und Logs stehen keine Beträge. Die Modulgrenze bleibt: nur Modul-Code und `@vereinos/ui`.

## Bedienung
Es gibt keinen Assistenten. Zuerst kommt die Ansicht für 360 px: Die Ampeln stehen als Karten untereinander, die Tabellen werden am Handy zu Listen mit Betrag rechts. Fokus und Überschrift folgen dem Muster der übrigen Seiten (`PageHeader`). Die Druckknöpfe stehen auch am Handy sichtbar unter dem Kopf. Alle Texte laufen über i18n (de und en), die Farben über Material-3-Tokens. Der Zustand der Ampel steht immer auch als Wort da.

## Vorbild
spenden S4b-i für `openPrintout`, Pop-up-Meldung und Style-Hash in der Shell-CSP. Den CSV-Download übernehmen wir aus beitraege `lib/files.ts`. Die Gliederung nach Bereich und Buchungsart ist die von OpenJVerein.

## Später
- Satz zu § 23a UStG mit Jahresbetrag in der Oberfläche (bräuchte den Betrag im JSON).
- Bestand nach Buchungsdatum oder zu einem Stichtag. Vorjahresspalte in der Übersicht.
- F2b-ii: Import-Oberfläche, danach Release Etappe 1.

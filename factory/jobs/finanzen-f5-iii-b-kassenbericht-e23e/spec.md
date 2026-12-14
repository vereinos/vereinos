# Finanzen F5-iii-b: Soll und Ist im Kassenbericht, in der Druck-Übersicht und als soll-ist.csv

## Ziel
Seit F5-iii-a zeigt die Jahresübersicht am Bildschirm Soll und Ist. Mitgliederversammlung, Vorstand und Kassenprüfung arbeiten aber mit Papier und Tabellen. Danach steht der Vergleich auch im Kassenbericht (je Kategorie), in der Jahresübersicht zum Drucken (je Bereich) und in einer eigenen CSV-Datei. Die bestehenden Ausgaben bleiben sonst unverändert.

## Umfang
- **Daten:** Die Ausgaben verwenden nur `Overview.Budget` aus F5-iii-a (zuletzt beschlossene Version, Jahressoll, Ist − Soll vom Server, „nicht geplant“ mit Soll 0). Es gibt keine neue Rechnung, keine Migration und kein neues JSON-Feld. Neue interne Felder bekommen `json:"-"`, damit die Antwort von `GET …/overview` byte-gleich bleibt.
- **`printout/report.go`:** neuer Abschnitt `<section>` „Soll und Ist {Jahr}“ **nach „Gesamt“ und vor „Buchungskette“**. Er erscheint, sobald `Budget != nil` ist, mit und ohne Prüfvermerk. Ohne beschlossenen Plan fehlt er ganz (Annahme, siehe Prüfpunkt 2).
  - Kopf: „Haushaltsplan Version {n}, beschlossen am {TT.MM.JJJJ} ({Gremium})“, das Gremium auf Deutsch wie in `de.json` `…body.*`. Dazu die Sätze zu Jahressoll und zuletzt beschlossener Fassung sowie der Satz aus Prüfpunkt 1.
  - Je Bereich eine `<h3>` und eine Tabelle mit 4 Spalten: Kategorie | Soll | Ist | Ist − Soll. Je Kategorie und Richtung, bei der Soll oder Ist ≠ 0 ist, eine Zeile „{Name} – Einnahmen“ bzw. „– Ausgaben“. Darunter die Zeilen Summe Einnahmen, Summe Ausgaben und Überschuss. Ein Bereich ohne Zeilen zeigt „Keine Planposition und keine Buchung.“. Danach folgt die Tabelle „Gesamt“ (Einnahmen, Ausgaben, Überschuss).
  - Abweichung: Vorzeichen (`+`, `−`; bei 0 ohne Vorzeichen) mit `Money` und dem Wort je Richtung, genau wie in `overview.plan.more|less|equal`. Ohne Plan steht „0,00 €, nicht geplant“. Keine Farbe, keine Prozente, keine Fundstelle, keine Personen.
- **`printout/overview.go` (`overview.html`):** derselbe Abschnitt nach „Einnahmen und Ausgaben nach Bereichen“, aber **nur Summen**: je Bereich und Gesamt je eine Zeile Einnahmen, Ausgaben und Überschuss (Bereich – Richtung | Soll | Ist | Ist − Soll). Keine Kategorien.
- **`report.css`:** Die Tabellen des Abschnitts tragen die Klasse `stack` und stehen nicht in einem `.wide`-Rahmen. Neue Regeln kommen nur in einen neuen Block `@media screen and (max-width: 37.5rem)`: `thead` wird visuell versteckt (bleibt aber für Screenreader erreichbar), jede Zeile wird ein Block, jede Zelle eine Zeile „Beschriftung: Wert“ über `data-label` und `::before`, Kategorie oben. Damit gibt es kein waagerechtes Scrollen. Der Druckblock und alle Regeln außerhalb von `@media screen` bleiben Zeichen für Zeichen gleich. Auf A4 erscheint der Abschnitt also als Tabelle, hell erzwungen (`color-scheme: light`, Druck schwarz). Andere Tabellen, auch „Bestände der Konten“, werden nicht angefasst.
- **`printout/budgetcsv.go`, Route `GET /api/years/{year}/soll-ist.csv`** (`RightRead`, Teilkasse `partialDeny`), Dateiname `soll-ist-{Jahr}.csv`, `Content-Security-Policy: default-src 'none'`.
  - Format wie `overview.csv`: BOM, `;`, CRLF, Dezimalkomma ohne Tausenderpunkt, `csvText` für Textzellen.
  - Kopf: `Abschnitt;Bereich;Schlüssel;Name;Soll Einnahmen;Ist Einnahmen;Abweichung Einnahmen;Soll Ausgaben;Ist Ausgaben;Abweichung Ausgaben;Soll Überschuss;Ist Überschuss;Abweichung Überschuss;Hinweis`.
  - Zeilen in dieser Reihenfolge: `Haushaltsplan` (Name „Version n, beschlossen am …“, Beträge leer), je `Kategorie`, je `Bereich`, `Summe`. Abweichung als Zahl mit `-` und ohne Wort. `Hinweis` ist „Einnahmen nicht geplant“, „Ausgaben nicht geplant“ oder leer.
  - Ohne beschlossenen Plan: `404 not_found`.
- **Oberfläche** (`web/finanzen/src/pages/overview.tsx`, `lib/api.ts`, `locales/{de,en}`): Aktion „Soll und Ist als CSV“ unter der bestehenden CSV. Sie erscheint nur, wenn `budget != null`, und speichert `finanzen-soll-ist-{Jahr}.csv`. Die Meldung kommt wie bei der CSV.
- **Doku:** `docs/finanzen-verfahren.md` Abschnitte 10 und 14 sowie Änderungsverzeichnis, Hilfe `docs/hilfe/{de,en}/finanzen-haushalt.md#soll-ist` und den Abschnitt zum Bericht. `modules/finanzen/module.json` **2026.11.40**.

## Nicht im Umfang
- Kartenansicht bzw. Umbau von „Bestände der Konten“ bei 360 px (offene Entscheidung, eigener Job).
- Soll-Spalten in `overview.csv`.
- Vorjahres-Soll, anteiliges Soll, Kostenstellen im Plan.
- Englischer Kassenbericht.
- Einfrieren der Planversion im Prüfvermerk mit Speicherung (bräuchte Migration).

## Akzeptanzkriterien
1. Golden-Test `testdata/report_budget.html`: Plan in zwei Bereichen, mit Kategorie nur im Plan, Kategorie nur im Ist („nicht geplant“), IN und OUT einer Kategorie und Storno. Kopf, Zeilen, Summen und „Gesamt“ stimmen centgenau mit `Budget` überein. Der Abschnitt steht zwischen „Gesamt“ und „Buchungskette“.
2. Der Abschnitt erscheint im Bericht ohne Prüfvermerk („Entwurf“) und mit Prüfvermerk. Ohne Plan und mit nur einem Entwurf ist der Bericht **außerhalb von `<style>`** byte-gleich zu `report_draft/audited/club.html`, und „Soll“ und „Haushaltsplan“ kommen nicht vor.
3. `overview.html` mit Plan zeigt nur Bereichs- und Gesamtsummen (keine Kategorie). Ohne Plan ist sie außerhalb von `<style>` byte-gleich zu heute.
4. CSS: `printBlock` und `outsideScreen` in `narrow_test.go` bleiben unverändert. Neue Regeln stehen nur im Block `max-width: 37.5rem`. Im neuen Abschnitt gibt es kein `.wide`, und jede Zelle hat `data-label`.
5. Browserprüfung (`./scripts/browsercheck`, E2E für Bericht und `overview.html` mit Plan): Bei 360 px hat der Abschnitt `scrollWidth − clientWidth = 0` und die Zellen stehen untereinander. Am Desktop und in der Druck-Emulation erscheint eine Tabelle mit 4 Spalten, hell auch bei dunklem System. axe meldet keine Fehler.
6. CSV-Test: Kopfzeile, BOM, `;`, CRLF und Zahlformat wie oben. Die Zeilenfolge Haushaltsplan → Kategorie → Bereich → Summe stimmt, Abweichungen centgenau, `Hinweis` bei nicht geplanten Kategorien. Ein Kategoriename `=SUM(A1)` wird zu `'=SUM(A1)`. `Content-Disposition` ist `soll-ist-{Jahr}.csv`.
7. Ohne beschlossenen Plan (auch mit Entwurf) liefert `soll-ist.csv` `404`. `overview.csv` und die JSON-Antwort von `…/overview` sind mit und ohne Plan byte-gleich zu heute.
8. Rechte: Teilkasse bekommt auf `soll-ist.csv` `403`. Mit `finanzen.lesen` und als Kassenprüfer kommt `200`. Bericht, Druck-Übersicht und CSV enthalten weder `adopted_ref` noch einen sub.
9. Prüfwerte: In einem abgeschlossenen und geprüften Jahr bleiben `facts_sha256`, Kettenkopf, Prüfvermerk und `checklist_sha256` gleich, auch nach dem Abruf von Bericht und CSV und nach dem Beschluss eines Nachtrags. Ins Prüfprotokoll wird nichts geschrieben. Der Bericht zeigt danach die neue Version mit dem Satz aus Prüfpunkt 1.
10. `wording_test.go`: Die deutschen Wörter im Druck (Soll, Ist, Ist − Soll, die Wörter je Richtung, „wie geplant“, „nicht geplant“, Gremien) stimmen wörtlich mit `de.json` überein.
11. vitest: Die CSV-Aktion fehlt ohne Plan und erscheint mit Plan. Sie ruft `soll-ist.csv` auf und speichert unter `finanzen-soll-ist-{Jahr}.csv`. Die Texte gibt es in de und en.
12. `./scripts/check` ist grün, die Modulversion ist 2026.11.40, Verfahrensdoku und Hilfe sind ergänzt.

## Sicherheit & Datenschutz
- Gleiche Zielgruppe wie Bericht und Übersicht: `finanzen.lesen`, reine Teilkasse `403`. Der Plan ist Vereinsdokumentation ohne personenbezogene Daten. Fundstelle und Konto des Eintragenden erscheinen in keiner Ausgabe.
- Es wird nichts gespeichert und nichts Neues geloggt, keine Löschfrist ist berührt. Die CSV wird gegen Formel-Injektion geschützt wie `overview.csv`.
- Tatsachenbasis: Der Kassenbericht wird bei jedem Abruf neu erzeugt und nicht gespeichert. `facts_sha256` hasht nur `AuditFacts` (ohne Plan und ohne HTML), Abschlussnachweis und Prüfvermerk speichern keinen Bericht. Das Soll gehört also nicht zur geprüften Tatsachenbasis, und Prüfwerte ändern sich nicht. Folge: Ein Nachtrag, der nach der Prüfung beschlossen wird (zulässig seit 2026-11-28), ändert den **Ausdruck** eines geprüften Berichts. Wie das sichtbar wird, regelt Prüfpunkt 1.

## Bedienung
Kein Assistent. Eine Aktion mehr in der Übersicht. Texte über i18n (de + en), Material-3-Tokens. Der Ausdruck ist fest deutsch wie der übrige Kassenbericht.

## Vorbild
OpenJVerein „Wirtschaftsplan“: Soll/Ist/Differenz je Buchungsklasse als Drucktabelle. Wir übernehmen die Tabelle für A4, nicht für das Handy. Das Stapeln unter 600 px ist das übliche „responsive table“-Muster (Zelle mit `data-label`).

## Mensch-Prüfpunkte
1. **Nachtrag nach der Kassenprüfung im Ausdruck:**
   - (A) Der Bericht vergleicht immer mit der zuletzt beschlossenen Version und nennt Version, Tag und Gremium. Dazu kommt fest der Satz „Das Soll ist nicht Gegenstand der Kassenprüfung.“
   - (B) wie A. Wurde die Version nach dem Prüfvermerk beschlossen (`budgets.adopted_at` > `audits.created_at`, beide vorhanden, keine Migration), steht zusätzlich „Version {n} wurde nach der Kassenprüfung beschlossen.“ *Empfehlung*: Der Ausdruck bleibt ehrlich, und die Regel „zuletzt beschlossene Fassung“ bleibt.
   - (C) Ein geprüftes Jahr zeigt die letzte Version, die vor dem Prüfvermerk beschlossen wurde, und einen Hinweis auf spätere. Das weicht von der Regel „zuletzt beschlossene“ ab.
2. **Kassenbericht ohne beschlossenen Plan:**
   - (A) Der Abschnitt fehlt ganz, und der Bericht ist byte-gleich zu heute. *Empfehlung*: Viele kleine Vereine beschließen keinen Plan, und ein Satz dazu läse sich wie ein Mangel vor der Mitgliederversammlung.
   - (B) Ein Satz „Für {Jahr} ist kein Haushaltsplan beschlossen.“ unter „Gesamt“.

## Später
- Kartenansicht für „Bestände der Konten“ bei 360 px.
- Soll-Ist im Druck des Haushaltsplans.
- Vorjahres-Ist als Planungshilfe.

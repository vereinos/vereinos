# Finanzen F5-iii-a: Soll-Ist in der Jahresübersicht (Schnittstelle und Oberfläche)

## Ziel
Seit F5-i/ii gibt es einen beschlossenen Haushaltsplan, aber Kassenwart, Vorstand und Kassenprüfung müssen das Ist noch von Hand danebenlegen. Danach liefert die Jahresübersicht zu jeder Kategorie, jedem Bereich und gesamt Soll, Ist und Abweichung („Ist − Soll“), am Handy lesbar. Kassenbericht und CSV folgen im zweiten Job (F5-iii-b, siehe „Später“).

## Umfang
- **Store** (`modules/finanzen/internal/store/overview.go`, neue Datei `budgetcompare.go`): `Overview` bekommt das Feld `Budget *BudgetComparison` (`json:"budget"`), berechnet in **derselben Transaktion** wie die übrigen Summen. Gültig ist die höchste beschlossene Version (`state = 'ADOPTED' ORDER BY version DESC LIMIT 1`); ohne sie `null`. Es wird nur diese eine Version gelesen: eine Abfrage auf `budget_lines` (≤ 300 Zeilen) mit Kategorie-Join; Soll-Summen je Bereich und gesamt per SQL `SUM … GROUP BY area, direction` oder in Go aus genau diesen Zeilen – nie alle Versionen mit allen Positionen (Hinweis aus Review F5-ii).
- **Inhalt `budget`**: `budget_id`, `version`, `adopted_on`, `adopted_body`; `lines[]` je (Bereich, Kategorie) als Vereinigung von Planpositionen und Ist-Kategorien aus `YearSums.Categories` mit `area`, `category_id`, `key`, `name_de`, `name_en`, `planned_in_cents`, `planned_out_cents`, `in_cents`, `out_cents`, `diff_in_cents`, `diff_out_cents`, `planned_in`, `planned_out` (bool: gibt es eine Planposition); `areas[]` (alle vier, Reihenfolge `Areas`) und `totals` mit Soll, Ist und Abweichung für Einnahmen, Ausgaben und Überschuss. Abweichung = Ist − Soll, vom Server gerechnet (Überlauf → `ErrOverflow` wie bisher). Planposition `IN` ↔ Ist `in_cents` (inkl. Tageslosungen), `OUT` ↔ `out_cents`; Stornos und Übertragskorrekturen zählen im Ist genau wie heute.
- **Annahmen** (bis Prüfpunkt entschieden, siehe dort): Jahressoll, nicht anteilig; fehlt eine Planposition, gilt Soll 0 mit `planned_* = false` (Summen gehen auf); ohne beschlossene Version `budget: null`, ein Entwurf wird nie verglichen.
- **API**: keine neue Route. `GET /api/years/{year}/overview` liefert `budget` zusätzlich; alle bestehenden Felder unverändert. `overview.html`, `report` und `overview.csv` bleiben in diesem Job byte-gleich (das Feld wird dort nicht benutzt).
- **Oberfläche** (`web/finanzen/src/pages/overview.tsx`, `types.ts`, `locales/{de,en}`): neuer Abschnitt „Soll und Ist {Jahr}“ unter „nach Bereichen“, bestehende Abschnitte unverändert. Kopf: „Haushaltsplan Version {n}, beschlossen am {Tag} ({Gremium})“ mit Link auf `/budget?year=…`. Je Bereich eine Karte mit Liste je Kategorie; je Richtung mit Soll oder Ist ≠ 0 drei Zeilen untereinander (Soll / Ist / Ist − Soll, vorhandene `Row`-Komponente) – **keine Tabelle**, daher kein waagerechtes Scrollen bei 360 px. Danach Summen je Bereich und Gesamt (Einnahmen, Ausgaben, Überschuss). Ohne Plan: ein Satz „Für {Jahr} ist kein Haushaltsplan beschlossen.“ und der Link zur Planseite.
- **Doku**: `docs/finanzen-verfahren.md` Abschnitte 10 und 14 („Soll-Ist“) und Änderungsverzeichnis; `modules/finanzen/module.json` Version **2026.11.39**. Keine Migration.

## Nicht im Umfang
Kassenbericht, Jahresübersicht zum Drucken und CSV (F5-iii-b); anteiliges Soll; Kostenstellen im Plan; Stand-Schutz für `PUT /api/budgets/{id}/lines` (eigener Backlog-Eintrag); Übernahme des Plans aus dem Vorjahr.

## Akzeptanzkriterien
1. Store-Test (tabellengetrieben): Plan mit Positionen in zwei Bereichen, Ist mit Einnahme, Tageslosung, Ausgabe und Storno → `lines`, `areas`, `totals` mit Soll, Ist und `diff = Ist − Soll` stimmen centgenau; Summe der Zeilen-Abweichungen = Gesamtabweichung.
2. Kategorie nur im Plan (kein Ist) erscheint mit Ist 0; Kategorie nur im Ist erscheint mit Soll 0 und `planned_* = false`; inaktive Kategorie aus dem Plan erscheint mit Namen.
3. Zwei beschlossene Versionen und ein jüngerer Entwurf → verglichen wird die höchste beschlossene; Jahr nur mit Entwurf oder ohne Plan → `budget: null`.
4. API-Test: Antwort von `GET …/overview` ohne das Feld `budget` ist für dieselben Daten identisch zu vorher (alle bisherigen Felder); `report`, `overview.html` und `overview.csv` sind byte-gleich mit und ohne beschlossenen Plan.
5. Rechte: Teilkasse bekommt auf `GET …/overview` weiter `403`; mit `finanzen.lesen` (auch Kassenprüfer-Rolle ohne weitere Rechte) kommt `budget`.
6. Prüfwerte unberührt: `facts_sha256` der Prüfseite, Kettenkopf und Prüfvermerk sind vor und nach dem Lesen der Übersicht mit Plan gleich; das Lesen schreibt nichts ins Prüfprotokoll.
7. Abfragen: Test oder Code-Review belegt, dass genau eine Version gelesen wird (keine Schleife über Versionen).
8. Oberfläche (vitest): mit Plan zeigt der Abschnitt Kopf mit Version, Tag, Gremium und Link, je Kategorie Soll/Ist/Ist − Soll und die Summen; „nicht geplant“ wird als Wort gezeigt.
9. Oberfläche (vitest): ohne Plan erscheint der Satz mit Link, kein leerer Vergleich; bestehende Tests von `overview.test.tsx` laufen unverändert.
10. Abweichung hat immer ein Vorzeichen und ein Wort („mehr als geplant“ / „weniger als geplant“ / „wie geplant“), keine Farbe als einzige Aussage; alle Texte in de und en (i18n-Test).
11. `./scripts/browsercheck` auf der Übersicht mit Plan: 360 px ohne waagerechtes Scrollen, hell/dunkel, axe ohne Fehler.
12. `./scripts/check` grün; Modulversion 2026.11.39; Verfahrensdoku ergänzt.

## Sicherheit & Datenschutz
- Gleiche Zielgruppe wie das Ist: Route bleibt `finanzen.lesen`, `partialDeny` (Teilkasse sieht nichts vom Plan, wie F5-i). Kassenprüfer (`finanzen.lesen` + `finanzen.pruefen`) und Vorstand sehen den Plan schon heute über `GET …/budgets`; der Vergleich legt nichts Neues offen.
- Keine personenbezogenen Daten: kein `created_by_sub`/`adopted_by_sub`, keine Fundstelle (`adopted_ref`) in der Übersicht. Nichts Neues gespeichert, keine Löschfrist berührt, nichts geloggt außer wie bisher.

## Bedienung
Kein Assistent (reine Anzeige). Texte über i18n (de + en), Material-3-Tokens, keine festen Farben; Beträge mit vorhandenem Formatierer; Hilfelink auf Abschnitt 14 der Verfahrensdoku.

## Vorbild
OpenJVerein: Buchungsklassen-Saldo mit Soll-Spalte im Wirtschaftsplan – wir übernehmen die Gliederung Kategorie/Bereich mit Soll, Ist und Differenz, nicht die Tabellenform am Handy.

## Mensch-Prüfpunkte
1. **Jahr ohne beschlossenen Plan:** (A) nichts vergleichen, Hinweis + Link – *Empfehlung*; (B) Entwurf vergleichen, deutlich „Entwurf“ markiert.
2. **Soll im Jahresverlauf:** (A) immer Jahressoll, Stand-Datum steht schon in der Übersicht – *Empfehlung* (Beiträge/Feste sind saisonal); (B) linear anteilig bis Stichtag; (C) beides.
3. **Darstellung Abweichung:** (A) Vorzeichen + Wort, keine Farbe – *Empfehlung* (bei Ausgaben ist „mehr“ schlecht, bei Einnahmen gut); (B) zusätzlich Farbe gut/schlecht je Richtung; (C) zusätzlich Prozent.
4. **Kategorie ohne Planposition / Ist ohne Plan:** (A) Soll 0, „nicht geplant“, Summen gehen auf – *Empfehlung*; (B) Abweichung leer und nur in einer Restzeile „ungeplant“ je Bereich.

## Später
- **F5-iii-b Kassenbericht und CSV:** Kassenbericht bekommt einen eigenen Abschnitt „Soll und Ist“ (nicht weitere Spalten neben Ist und Vorjahr); bei < 600 px stapelt jede Zeile per CSS (Kategorie oben, darunter Soll/Ist/Ist − Soll), A4 als Tabelle mit 4 Spalten. CSV als **eigene Datei** `GET /api/years/{year}/soll-ist.csv` (`soll-ist-{Jahr}.csv`), weil Planzeilen ohne Ist neue Zeilen in der bestehenden Datei erzeugen und Tabellen der Vereine verschieben würden; Format wie `overview.csv`. Jahresübersicht zum Drucken: nur Summen je Bereich. Mensch-Prüfpunkt dort: Soll im Kassenbericht auch vor dem Prüfvermerk / nur bei beschlossenem Plan.

# Finanzen F1d-ii: Druck der Jahresübersicht mit Kostenstellen und Ampeln

## Ziel
Der Vorstand will die Jahresübersicht auf Papier besprechen: Bereiche, Kostenstellen und die steuerlichen Ampeln. Bisher gibt es dafür nur JSON und CSV, und der Kassenbericht zeigt weder Kostenstellen noch Ampeln. Danach liefert `finanzen` eine druckbare Seite. Die CSV zeigt je Konto auch Anfangs- und Endbestand, und die Kleinunternehmer-Ampel ist im Code leichter zu prüfen.

## Umfang
- Nur Backend in `modules/finanzen`. Keine Migration, keine Oberfläche, Modulversion `2026.11.7`. `web/finanzen` und alles von F2a-i bleiben unberührt. `server.go` bekommt nur die eine Route, `README.md` nur eine Zeile.
- **Route** `GET /api/years/{year}/overview.html` mit `finanzen.lesen`. Jahr, Fehler (`400 invalid`, `404 year_not_found`) und Header wie bei `report`: CSP `printout.CSP`, `no-store`, `nosniff`, `Referrer-Policy: no-referrer`. Sie nutzt die vorhandene Hilfsfunktion `overview`.
- **Ampeln einmal rechnen:** In `api/overview.go` kommt `lightsOf(o)` dazu und rechnet `limits.Lights(o.Year, o.Basis, o.Settings, prior)`. `getOverview` und die neue Route nutzen beide diese Funktion. Damit zeigen Druck und JSON dieselben Ampeln.
- **Druckseite** `printout.OverviewPage(o store.Overview, lights []limits.Light) ([]byte, error)` in `internal/printout/overview.go`. Sie ist ein `html/template`, immer auf Deutsch, und nutzt dieselbe `report.css` und denselben Style-Hash. Neue CSS-Klassen kommen in `report.css`; der Hash ändert sich dadurch für beide Seiten.
  - **Kopf:** „Jahresübersicht {Jahr} – Arbeitsstand“ und dazu „kein Kassenbericht, ohne Prüfvermerk“. Darunter Stand (TT.MM.JJJJ) und Zustand des Jahres („offen“/„abgeschlossen“).
  - **Bereiche:** alle vier in fester Reihenfolge mit Einnahmen, Ausgaben und Überschuss, darunter die Gesamtsumme und die Umbuchungen (nicht in der EÜR).
  - **Kostenstellen:** in der Reihenfolge des Store mit Einnahmen, Ausgaben und Überschuss; `null` heißt „ohne Kostenstelle“ und steht zuletzt. Ohne Einträge steht dort „Keine Buchungen.“
  - **Ampeln:** Tabelle in der Reihenfolge von `Lights` mit diesen Spalten:
    - Name
    - Zustand **als Wort**: Grün, Gelb, Rot, Grau, „greift nicht“. Die Seite muss auch schwarz-weiß lesbar sein; Farbe ist nur ein Zusatz.
    - Grundlage
    - Grenze
    - Anteil in ganzen Prozent, abgerundet, ohne Überlauf (`basis / (limit / 100)` nur bei `limit ≥ 100`, sonst leer)
    - Rechtsgrundlage
    - Jahr der Grenzwerte
    - Hinweis
  - **Hinweistexte** (fest in `printout`):
    - `no_limits`: „Für {Jahr} sind keine Grenzwerte hinterlegt.“
    - `prior_year_missing`: „Vorjahr fehlt in der Kasse.“
    - `next_year_no_small_business`: „Ab dem Folgejahr kein Kleinunternehmer.“
    - Bei Rot die freigegebenen Sätze aus R6, R15 und R7 (F1d-Spec): „Steuerberatung hinzuziehen“, „wird wirtschaftlicher Geschäftsbetrieb, Option nach § 67a Abs. 2 AO prüfen“, „Mittel bis Ende des zweiten Folgejahres verwenden“. Für `small_business_current` gilt bei Rot „Kleinunternehmerregelung entfällt sofort, Steuerberatung hinzuziehen“.
    - Unter der Tabelle: „Gelb ab 80 % der Grenze ist eine Wahl des Moduls, keine Rechtsvorschrift.“
  - **Fuß:** Kettenkopf mit Anzahl und „Kette vollständig“ oder „Kette unterbrochen bei Nr. …“ wie im Bericht. Dazu dieselben festen Hinweise (`NoTaxAdvice`, `VATNote(year)`, `Depreciation`).
  - **Nicht enthalten:** Kategorien (die zeigt der Kassenbericht), Vorjahresspalte, Einzelbuchungen, Buchungstexte, Belegnummern, Personen.
- **CSV:** Zwei Spalten kommen ans Ende: `…;Überschuss;Anfangsbestand;Endbestand`. Nur im Abschnitt `Konto` sind sie gefüllt (`opening_cents`, `closing_cents`); in allen anderen Abschnitten bleiben sie leer. Fehlt der Anfangsbestand, steht dort `0,00` wie im JSON. Die übrigen Spalten und Zeilen bleiben unverändert.
- **`limits.Lights`, nur lesbarer, Verhalten gleich:** `small_business_current` bekommt einen eigenen Zweig, der den Zustand einmal festlegt: rot über der laufenden Grenze, sonst gelb mit Grund ab der Vorjahresgrenze, sonst `state(basis, Vorjahresgrenze)`. Dazu ein Kommentar mit dem Warum. Bestehende Tests ändern sich nicht.
- **Dokumentation:** `modules/finanzen/README.md` bekommt eine Zeile zur Route und die neuen CSV-Spalten. `docs/finanzen-verfahren.md` bekommt im Abschnitt „Jahresübersicht und Kassenbericht“ einen Satz zur Druckseite und den CSV-Spalten.

### Schnittstelle für F2b
- `GET /api/years/{year}/overview.html` gibt `200 text/html` zurück. Die Oberfläche öffnet die Seite wie `report` in einem neuen Tab oder als `blob:`-URL; die Style-Quelle ist dieselbe wie beim Bericht (`printout.StyleSource`). Fehler kommen als JSON wie bei `overview`.
- CSV mit den Spalten `Abschnitt;Bereich;Schlüssel;Name;Einnahmen;Ausgaben;Überschuss;Anfangsbestand;Endbestand`.
- Das JSON von `overview` bleibt unverändert.

## Nicht im Umfang
- Oberfläche und Druckknopf (F2b). Kategorien und Vorjahr in der Übersicht. Englische Fassung. Teilkassen-Sperre (F3b).
- Änderung von Grenzwerten, Ampelregeln oder der Gelb-Schwelle (freigegeben am 2026-11-26). Grenzwerte 2028 (bleibt Kleinkram).
- PDF-Erzeugung im Server; gedruckt wird aus dem Browser.

## Akzeptanzkriterien
1. Route: Mit `finanzen.lesen` gibt sie `200`, ohne das Recht `403`. `year=1999` gibt `400 invalid`, ein unbekanntes Jahr `404 year_not_found`. Die Header CSP (`printout.CSP`), `no-store`, `nosniff` und `no-referrer` sind gesetzt, und der Style-Hash passt zum `<style>` der Seite.
2. Die Seite enthält „Arbeitsstand“, alle vier Bereiche in fester Reihenfolge, die Gesamtsumme und die Umbuchungen. Die Kostenstellen stehen mit „ohne Kostenstelle“ zuletzt. Die Beträge stimmen mit `overview` überein (Test auf denselben Daten).
3. Ampeln (Tabellentest mit gemachten `Light`-Werten):
   - Jeder Zustand erscheint als Wort, jeder Grund als deutscher Satz.
   - Rot zeigt den Satz aus R6/R15/R7 bzw. den Kleinunternehmer-Satz.
   - Bei `grey`/`off` sind Grenze und Anteil leer.
   - Der Anteil ist abgerundet (40.000 € von 50.000 € ergibt 80 %), und eine Grundlage von `MaxInt64` bricht nicht ab.
4. Die Ampeln in der Seite sind dieselben wie `lights` im JSON (gleiche Daten, beide über `lightsOf`).
5. Escaping und Inhalt: Eine Kostenstelle `<script>` erscheint escaped. Die Seite enthält keine Buchungstexte und Belegnummern aus den Testdaten. Die Kette zeigt bei manipulierter Kette „Kette unterbrochen“.
6. CSV: Die Kopfzeile hat 9 Spalten. Konto-Zeilen tragen Anfangs- und Endbestand mit Dezimalkomma (auch negativ und bei fehlendem Anfangsbestand `0,00`). Die anderen Abschnitte haben dort leere Zellen. Die bisherigen Tests zu BOM, CRLF und Formelschutz bleiben grün.
7. `limits`: `limits_test.go` bleibt unverändert und ist grün. Ein zusätzlicher Tabellentest für `small_business_current` prüft 19.999,99 / 20.000,00 / 25.000,00 / 25.000,01 / 100.000,00 / 100.000,01 € sowie `small_business=false` und 2028. Er war schon vor dem Umbau grün.
8. Das Log der neuen Route enthält keine Beträge, Namen oder Kettenköpfe (Test mit Log-Puffer). `module.json` hat Version `2026.11.7`, `./scripts/check` ist grün, README und Verfahrensdoku sind ergänzt.

## Sicherheit & Datenschutz
- Die Route liest nur. Es gibt keinen neuen Datenbestand und keine neue Frist. Auf der Seite stehen keine Personen, keine Buchungstexte und keine Einzelbuchungen. Namen von Konten, Kostenstellen und Bereichen sind Vereinsdaten.
- Recht `finanzen.lesen` wie bei `overview`. Die Teilkassen-Sperre ist weiterhin offen; F3b muss auch diese Route sperren.
- Ausgabe nur über `html/template`. Die CSP erlaubt nur den Style-Hash, kein Skript und kein Formular. Logs nur Methode, Route, Status und Dauer.
- Nur der Modul-Code ist betroffen; es gibt keinen Zugriff auf Kern-Pakete.

## Vorbild
Der eigene Kassenbericht (`printout/report.go`) für Header, CSP-Hash und Druck-CSS. `spenden/internal/printout` für das Muster.

## Später
- Kategorien und Vorjahresspalte in der Übersicht, falls der Vorstand das braucht. Englische Fassung.
- Grenzwerte 2028 nachtragen, sobald beschlossen.
- Druckknopf in der Oberfläche (F2b).

# Imkerei 2f-ii: Verläufe am Volk als eigene SVG-Diagramme

## Ziel
Wer ein Volk betreut, sieht heute nur die Liste der Durchsichten und muss Entwicklungen (Stärke, Brut, Vorräte, Bewertung) im Kopf zusammensetzen. Danach zeigt die Volk-Seite einen Abschnitt „Verlauf“ mit kleinen, barrierefreien Liniendiagrammen aus den Durchsichten, die die Seite ohnehin lädt – ohne neue Diagramm-Bibliothek, ohne neue Daten im Browser.

## Umfang
- **Abhängigkeit:** `date-fns` (feste Version wie die übrigen) in `web/imkerei/package.json` + Lockfile; Begründung im Commit (Maintainer-Entscheidung 2026-11-03, statt `recharts`: Größe der PWA, CSP, Barrierefreiheit). Nur einzelne Funktionen importieren (`parseISO`, `differenceInCalendarDays`, `subMonths`, `format` mit `de`/`enUS`-Locale).
- **`web/imkerei/src/lib/charts.ts`** (rein, ohne React): aus `Inspection[]` nur `status === 'COMPLETED'`, nach Datum aufsteigend, gefiltert nach Zeitraum. Liefert je Diagramm Reihen `{ key, points: {date, value}[] }`; Werte `null` fallen weg (keine Linie durch Lücken erfunden, Punkt-Abstand nach Kalendertagen). Eine Reihe ohne Wert entfällt, ein Diagramm ohne Reihe entfällt. Achsen: y von 0 bis max(Wert, sinnvolle Untergrenze), Bewertung fest 0–10; „schöne“ Teilstriche (höchstens 5).
- **Diagramme** (Inhalte nach Stockkarte `hive-detail-page/charts`, nur was die API heute liefert):
  1. **Bewertung** – `score.overallScore`, `populationScore`, `storesScore`, `queenScore` (0–10).
  2. **Volksstärke** – `observations.strength`.
  3. **Brutnest** – `eggsFrames`, `uncappedBroodFrames`, `cappedBroodFrames`, `droneBroodFrames`.
  4. **Vorräte** – `honeyFrames`, `nectarFrames`, `pollenFrames`.
  Gewicht gibt es im Modul nicht (entfällt); Fütterung siehe „Später“.
- **`web/imkerei/src/components/line-chart.tsx`**: generisches SVG (`viewBox`, skaliert auf Containerbreite, ab 360 px lesbar), Linien + Punkte, Achsen-Beschriftung (Datum über `date-fns` mit Sprache von i18next). Farben nur über Klassen/`currentColor` aus den M3-Tokens (`stroke-primary`, `stroke-tertiary`, `stroke-secondary`, `stroke-error`/`outline` o. ä. aus `web/ui`), dazu je Reihe eigenes Punktsymbol bzw. Strichmuster, damit Farbe nicht allein unterscheidet (WCAG 1.4.1). Legende als HTML-Liste.
- **`web/imkerei/src/components/hive-charts.tsx`**: Abschnitt `<section aria-labelledby>` mit h2 „Verlauf“, Zeitraum-Auswahl als Radiogruppe „6 Monate“ / „12 Monate“ (Standard) / „Alle“, je Diagramm h3 + `LineChart` + `<details>` „Als Tabelle zeigen“ mit `<table>` (Datum je Zeile, Reihen als Spalten, `–` für fehlend). Weniger als 2 Durchsichten mit Werten im Zeitraum: „Für einen Verlauf braucht es mindestens zwei abgeschlossene Durchsichten.“
- **`pages/hive-detail.tsx`**: nur einbinden – unter der Durchsicht-Liste, gespeist aus `inspections.data` von `useInspections(id)`. Kein neuer Request, kein neuer Query-Schlüssel.
- **Ohne Netz:** Ist die Liste nicht vom Server da (Seite aus dem Schnappschuss oder `lost`), steht statt der Diagramme „Verläufe gibt es nur mit Netz.“ Der Schnappschuss `insp:` (höchstens 3 Durchsichten je Volk) reicht für keinen Verlauf und wird nicht erweitert. War die Liste vor dem Netzverlust geladen (Query-Cache), bleiben die Diagramme sichtbar.
- **i18n:** alle Texte in `locales/de.json` und `en.json` (Titel, Beschreibungen, Reihennamen – vorhandene Beobachtungs-/Bewertungs-Schlüssel wiederverwenden, Zeitraum, Tabelle, Hinweise).
- **Browserprüfung:** neuer Ablauf `imkerei/verlauf` (`web/e2e/flows/imkerei/verlauf.spec.ts`) und Zeile in `docs/browserpruefung.md`.
- **README** `modules/imkerei/README.md`: Zeile `/hives/:id` um „Verlauf“ ergänzen (Quelle, Diagramme, ohne Netz).
- Keine Go-Änderung, keine Migration. Richtwert ≤ ~800 Zeilen inkl. Tests.

## Nicht im Umfang
- Lageplan der Völker (`positionRow`/`positionCol`) und Bearbeiten der Position → 2f-iii.
- Tooltips/Zoom/Hover-Interaktion, Animation, Export als Bild.
- Diagramme aus Aktionen (Fütterung, Behandlungen), Brutbild, Weiselzellen, Ja/Nein-Ereignisse.
- Alles des parallelen Jobs sammel-imkerei-folgen-e9ec: Aktionen/Ableger-Rückgängig, `GET /api/hives`-Begrenzung, Freigaben, `lib/insp-local.ts` (nur lesen, nicht ändern).

## Akzeptanzkriterien
1. `lib/charts.test.ts` (tabellengetrieben): nur `COMPLETED`, aufsteigend sortiert, Zeitraum 6/12 Monate/alle, `null`-Werte fallen weg, leere Reihe/leeres Diagramm entfällt, Teilstriche ≤ 5 und Bewertung 0–10.
2. vitest der Volk-Seite (Fake-Server): mit 3 abgeschlossenen und 1 geplanten Durchsicht erscheinen h2 „Verlauf“ und je vorhandenem Diagramm ein `svg[role=img]` mit `<title>` und `<desc>` (`aria-labelledby`); die `<desc>` nennt Anzahl Durchsichten, Zeitraum und letzten Wert; die geplante zählt nicht.
3. „Als Tabelle zeigen“ öffnet eine Tabelle mit einer Zeile je Durchsicht und den Reihen als Spaltenköpfen (`th scope`).
4. Durchsichten ohne Rähmchenzahlen → kein „Brutnest“/„Vorräte“-Diagramm; ohne Bewertung → kein „Bewertung“.
5. Weniger als zwei Durchsichten mit Werten → Hinweistext, kein `svg`.
6. Volk-Seite ohne Netz aus dem Schnappschuss → „Verläufe gibt es nur mit Netz.“, kein Request, nichts Neues in IndexedDB/localStorage (Test prüft die Schnappschuss-Schlüssel unverändert).
7. Zeitraum-Umschaltung ändert die Punkte (Test: Durchsicht vor 9 Monaten nur bei 12 Monate/Alle).
8. `no-fixed-colors.test.ts` bleibt grün (auch SVG: keine Hex-/`rgb()`-Werte, keine Palettenklassen).
9. i18n-Test: alle neuen Schlüssel in de und en.
10. `./scripts/browsercheck --flow imkerei/verlauf`: Stand + Volk anlegen, zwei Durchsichten mit Stärke an verschiedenen Tagen (über die API), Volk öffnen → „Verlauf“ mit Diagramm, Tabelle aufklappbar; 360 px/Desktop, hell/dunkel, axe und CSP ohne Befund.
11. `web/imkerei/package.json` hat genau eine neue Laufzeit-Abhängigkeit (`date-fns`), kein `recharts`/d3.

## Sicherheit & Datenschutz
- Keine neuen Endpunkte, Rechte oder Datenarten; Diagramme zeigen nur, was der Leser über `GET /api/inspections?hiveId=` ohnehin sieht (Leserecht am Stand).
- Nichts Neues im Browser-Speicher; Schnappschüsse unverändert. Keine Personen­namen in Diagramm oder Tabelle (`createdByUserName` wird nicht verwendet).
- CSP: SVG inline als React-Elemente, kein `style`-Attribut mit Farbwerten, kein `innerHTML`.
- Neue Abhängigkeit (Lieferkette, CRA): `date-fns` ohne eigene Laufzeit-Abhängigkeiten, MIT; im Commit begründen.

## Bedienung
- Abschnitt ohne Assistent; Zeitraum per Radiogruppe (Ziele ≥ 48 px), Tastatur bedienbar; Tabelle als gleichwertige Alternative.
- Texte nur über i18n (de + en). Hell/dunkel über die Tokens; Diagramme auf 360 px ohne horizontales Scrollen (Tabelle darf in einem eigenen scrollbaren Container liegen).

## Vorbild
Stockkarte `apps/frontend/src/pages/hive/hive-detail-page/charts/` (Bewertung, Stärke, Brutnest, Vorräte, Zeitraum-Auswahl). Übernommen: Inhalte, Reihen und Zeitraum-Idee; nicht übernommen: `recharts`, feste Farben, Tooltips.

## Später
- 2f-iii: Lageplan der Völker am Stand als CSS-Grid über `positionRow`/`positionCol` (API kann sie schon lesen und per `PATCH /api/hives/{id}` setzen, 0–1000; das Formular `hive-form.tsx` kennt sie noch nicht), Völker ohne Position darunter; Position im Volk-Formular bearbeiten.
- Fütterungs-Diagramm aus `FEEDING`-Aktionen (`amountG`), Weiselzellen, Brutbild, Ja/Nein-Ereignisse.
- Sammel-Endpunkt für Chargen-Warnungen; Warnungen auch ohne Netz (aus 2f-Backlog).

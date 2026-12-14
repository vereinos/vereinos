# Imkerei 2f-i: Startseite „Übersicht“ (fällige Durchsichten über alle Stände, Warnungen)

## Ziel
Wer mehrere Stände betreut, muss heute jeden Stand einzeln öffnen, um zu sehen, welche Durchsichten überfällig oder heute fällig sind; abgelaufene Chargen, unterschrittene Mindestbestände und laufende Wartezeiten sieht man nur auf den einzelnen Seiten. Danach öffnet die App mit einer Übersicht, die genau das über alle Stände zeigt – auch ohne Netz, soweit Schnappschüsse da sind. Schließt Backlog „Imkerei Etappe 2b-iii-b“ mit ein (deckungsgleich: „heute fällig“ über alle Stände mit `apiaryId=all`; die Liste steht auf der Startseite statt zusätzlich auf `/apiaries`).

## Umfang
- **Route `/`** zeigt die neue Seite `web/imkerei/src/pages/overview.tsx` (Titel „Übersicht“) statt nach `/apiaries` umzuleiten. `public/manifest.webmanifest`: `start_url` → `/`.
- **Menü** (`lib/nav.ts`): erster Eintrag `{ to: '/', labelKey: 'nav.overview', icon: 'home', right: RIGHT_READ }`; `activeItem('/')` → `'/'`. `nav.test.ts` und `app-nav.test.tsx` anpassen. Erledigt damit den Punkt „Heute ins Menü“ aus den Folgen von imkerei-navigation-6db0.
- **Abschnitt „Fällige Durchsichten“**: `api.dueOfApiary('all', now)` (vorhanden; Server nimmt `apiaryId=all` schon an, `status/overdue` + `status=SCHEDULED&endDate=<Ende des lokalen Tags>`), Hook `useDueInspections('all')` bzw. eigener Schlüssel `keys.dueOf('all')`. Namen von Volk und Stand aus `GET /api/hives?apiaryId=all` (archivierte clientseitig weg) und `GET /api/apiaries`. Gruppen „Überfällig“ und „Heute“ nach lokalem Tag (`dueBucket` aus `lib/schedule.ts`), je Stand gruppiert, Zeile mit Volk, Datum, Link zum Volk und – bei Schreibrecht am Stand – „Durchsicht erfassen“ wie in `planning.tsx`. Die vorhandene `Groups`-Darstellung aus `components/planning.tsx` wiederverwenden (nur exportieren/um Stand-Überschrift ergänzen, keine Verhaltensänderung am Stand). Leer: „Heute ist nichts fällig.“ mit Link „Stände“.
- **Abschnitt „Hinweise“** (nur mit Netz), aus vorhandenen Daten, Reihenfolge nach Dringlichkeit:
  1. *Charge abgelaufen / läuft bald ab*: `GET /api/inventory/items` (aktive Posten, `quantity > 0`), je Posten `GET …/lots` (höchstens 50 Posten, parallel über React Query); Einstufung mit dem vorhandenen `lotState` (30 Tage) – dafür `lotState` nach `lib/stock-units.ts` oder `lib/inventory.ts` verschieben, Inventar-Seite importiert von dort.
  2. *Mindestbestand unterschritten*: `belowMinimum` aus `stock-item-card.tsx` (ebenso in `lib/` verschieben).
  3. *Wartezeit läuft*: `GET /api/actions?apiaryId=all&type=TREATMENT&startDate=<heute − 365 Tage>`; Hinweis je Volk mit dem spätesten Ende „Wartezeit bis {{date}} – keine Honigentnahme“. **Kleine Server-Änderung** (ohne Migration): `treatmentJSON` in `modules/imkerei/internal/api/treatments.go` liefert zusätzlich `withdrawalUntil` (Datum + `withdrawalPeriodDays` der gespeicherten Kopie, wie `medicine-records` in `inventory.go`) auch außerhalb des Exports; nur gesetzt, wenn Tage > 0. Tabellentest in `treatments_test.go`/`actions_test.go`. Typ in `web/imkerei/src/types/actions.ts` ergänzen.
  Jeder Hinweis verlinkt auf `/inventory` bzw. das Volk. Keine Hinweise: Abschnitt zeigt „Keine Hinweise.“. Lager-Fehler blenden nur den betroffenen Hinweis-Teil mit kurzem Fehlertext aus, die Seite bleibt nutzbar.
- **Ohne Netz** (`useOfflineReason`/`offline.ts`): Fällige Durchsichten aus den Schnappschüssen `apiaries`, `plan:<id>` und `hives:<id>` aller gespeicherten Stände (über `localPlans`/`offlineHives`, wie `OfflineDue`, nur Stände mit Schreibrecht wie dort), Kopfzeile „Ohne Netz – Stand vom {{date}}“. Ohne Schnappschüsse: klarer Hinweis „Ohne Netz ist die Übersicht nicht verfügbar. Öffne die Stände einmal mit Netz, dann geht es auch unterwegs.“ Hinweise-Abschnitt ohne Netz: „Hinweise gibt es nur mit Netz.“ Keine neuen Schnappschüsse, keine neuen Daten im Browser.
- **i18n**: neue Schlüssel unter `overview.*` und `nav.overview` in `locales/de.json` und `en.json`.
- **Tests (vitest)**: `overview.test.tsx` mit `test/fake-server.ts`: Gruppierung überfällig/heute über zwei Stände, archiviertes Volk fehlt, Hinweise (abgelaufen, bald, Mindestbestand, Wartezeit), leerer Zustand, Offline mit und ohne Schnappschuss, Lesen ohne Schreibrecht ohne „Durchsicht erfassen“.
- **Browserprüfung**: neuer Ablauf `web/e2e/flows/imkerei/uebersicht.spec.ts` (`imkerei/uebersicht`) und Zeile in `docs/browserpruefung.md`. `signIn` in `flows/imkerei/steps.ts` erwartet danach die Überschrift „Übersicht“ und öffnet über das Menü „Stände“, damit die übrigen Abläufe unverändert auf der Stand-Liste beginnen.

## Nicht im Umfang
- Diagramme am Volk und Lageplan (2f-ii/2f-iii, siehe „Später“).
- Neue Endpunkte, Sammel-Endpunkt für Hinweise, Migration (keine nötig; 0013 bleibt Job 2e).
- Freigaben/`sharing-tab` (2e), Stand-Formular/Ortssuche/CSP (2h-iii-b), `lib/queue.ts`/Kontobindung – nicht anfassen.
- Push-/E-Mail-Erinnerungen, Kalender, Wetter.

## Akzeptanzkriterien
1. Nach dem Anmelden zeigt `/` die „Übersicht“; Menüeintrag „Übersicht“ (Symbol `home`) ist dort aktiv, auf `/apiaries` ist „Stände“ aktiv.
2. Eine überfällige Durchsicht an Stand A und eine heute (lokaler Tag) geplante an Stand B erscheinen unter „Überfällig“ bzw. „Heute“, je mit Volk- und Stand-Namen; eine für morgen geplante erscheint nicht. Es werden genau drei Listen-Anfragen gestellt (`overdue`, `SCHEDULED`, Völker) plus Stände – keine Anfrage je Stand.
3. Volk archiviert → seine Planung fehlt in der Übersicht.
4. Viewer an einem fremden Stand sieht die Zeile ohne „Durchsicht erfassen“.
5. Lagerposten mit abgelaufener Charge, Charge mit Ablauf in 10 Tagen, Posten unter Mindestbestand und eine Behandlung mit 30 Tagen Wartezeit vor 5 Tagen erzeugen je einen Hinweis mit passendem Link; Behandlung vor 40 Tagen erzeugt keinen.
6. Go-Test: `GET /api/actions?type=TREATMENT` liefert `details.withdrawalUntil` = Datum + Tage; bei 0 oder fehlenden Tagen fehlt das Feld; Export unverändert.
7. Ohne Netz mit Schnappschüssen: fällige Durchsichten aus dem Gerät mit „Ohne Netz – Stand vom …“, Hinweise-Abschnitt mit „nur mit Netz“. Ohne Schnappschüsse: der klare Hinweis, kein Fehlerbildschirm.
8. Keine festen Farben (`no-fixed-colors.test.ts` grün), alle Texte über i18n de+en (`i18n.test.tsx` grün).
9. `imkerei/uebersicht` in `./scripts/browsercheck` grün: Stand mit Volk anlegen, Häufigkeit setzen, Durchsicht für heute planen → Menü „Übersicht“ zeigt sie unter „Heute“ → „Durchsicht erfassen“ öffnet das Formular → Lagerposten unter Mindestbestand anlegen → Übersicht zeigt den Hinweis → Netz aus, neu laden: Übersicht aus dem Schnappschuss; 360 px und Desktop, hell/dunkel, axe ohne Befund.
10. Alle bisherigen Imkerei-Abläufe bleiben grün (über das angepasste `signIn`).

## Sicherheit & Datenschutz
- Recht `imkerei.staende.lesen` für die Seite; die Daten kommen aus vorhandenen Endpunkten, der Server prüft Zugriff je Stand (`accessCTE`, `requireRole`) wie bisher. „Durchsicht erfassen“ nur bei Schreibrolle am Stand; der Server entscheidet.
- Lager ist je Person (`s.actor`): Hinweise zu Lager und Mindestbestand nur zum eigenen Lager. Wartezeiten nur für Völker, die die Person erreicht.
- `withdrawalUntil` ist keine personenbezogene Angabe; keine Namen anderer in Hinweisen. Keine neuen Daten im Browser, keine neuen Schnappschüsse; Löschung beim Abmelden bleibt wie in 2g. Nichts davon in Logs.

## Bedienung
- Kein Assistent nötig (reine Übersicht). Material-3-Tokens aus `web/ui` (`Section`, `Badge` wie vorhanden), Ziele mindestens 48 px, Überschriften-Hierarchie h1 „Übersicht“, h2 je Abschnitt, h3 je Stand. Datumsangaben im lokalen Tag (`formatDate`, `localDay`), Hinweis auf UTC-Tagesgrenze wie in 2b-iii nicht nötig, da clientseitig nach lokalem Tag gruppiert.

## Vorbild
Stockkarte/Hive-Pal-Dashboard (überfällige Durchsichten, Warnungen) – übernommen werden Inhalt und Reihenfolge, nicht Statistik-Kacheln oder Wetter.

## Später
- **2f-ii Diagramme am Volk**: Empfehlung **eigene kleine SVG-Diagramme ohne neue Bibliothek** (Komponenten `LineChart`/`BarChart` in `web/imkerei/src/components/charts/`, Skalen mit `date-fns`). Begründung: Maintainer-Entscheidung „schlank, mit date-fns“; `recharts` zieht d3-Pakete und rund 100 kB+ in die PWA (Lieferkette/CRA, Offline-Cache, langsame Geräte am Stand); wir brauchen nur wenige Verläufe (Bewertung, Volksstärke, Varroa, Gewicht); SVG lässt sich mit Material-3-Tokens färben, ist CSP-fest und mit Text-Alternative/Tabelle barrierearm. Neubewertung nur, wenn Zoom/Interaktion gefordert wird.
- **2f-iii Lageplan** der Völker über `positionRow`/`positionCol` als CSS-Grid.
- Sammel-Endpunkt `GET /api/inventory/lots?expiringBefore=` statt Abfrage je Posten, falls Lager groß werden.
- Hinweise auch offline (Schnappschuss des Lagers) nach Entscheidung zu Datenumfang im Browser.

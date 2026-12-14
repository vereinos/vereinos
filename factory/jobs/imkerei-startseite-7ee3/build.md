## Runde 1
Status: FERTIG
Commits: aaf0a29 Imkerei: overview start page with due inspections and alerts
Geändert:
- `modules/imkerei/internal/api/treatments.go`, `actions.go`: `treatmentJSON.withdrawalUntil` (Datum der Aktion + kopierte Wartezeit, wie `medicine-records`), nur außerhalb des Exports und nur bei Tagen > 0; `treatmentOut` bekommt das Datum.
- `treatments_test.go`: `TestTreatmentWithdrawalUntil` (30 Tage → gesetzt, 0/null/ohne Mittel → fehlt, Export ohne `withdrawalUntil`, mit `withdrawalPeriodDays`).
- `ui_echo_test.go`, `web/imkerei/src/lib/actions.ts` (+ Test): `toActionInput` lässt `withdrawalUntil` weg – sonst würde der PATCH einer Durchsicht mit Behandlung 400 („unknown field“) bekommen.
- `web/imkerei/src/pages/overview.tsx` (neu): Seite „Übersicht“ (Fällige Durchsichten, Hinweise, Offline-Ansicht).
- `components/planning.tsx`: `Groups` mit optionaler Überschriftenebene (`level` 3/4), neu `ApiaryDue` (h3 Stand mit Link + Groups mit h4), `dueOfModule`/`dueOnDevice` als gemeinsame Helfer; `DueInspections`/`OfflineDue` nutzen sie ohne Verhaltensänderung.
- `api/hooks.ts`, `lib/api.ts`: Schlüssel `recentTreatments` (unter `['actions']`) und `storedApiaries` (unter `['apiaries']`), Hooks `useStockLotsOf`, `useRecentTreatments`, `useStoredApiaries`, `useDeviceDue`; API `treatmentsSince`.
- `lib/inventory.ts` (+ Test, neu): `lotState` und `belowMinimum` aus den Inventar-Komponenten verschoben; `stock-history-dialog.tsx`, `stock-item-card.tsx` importieren von dort.
- `app.tsx`, `lib/nav.ts` (+ `nav.test.ts`, `app-nav.test.tsx`), `public/manifest.webmanifest`: Route `/` → Übersicht, Menüeintrag „Übersicht“ (`home`) zuerst, `activeItem('/')` → `/`, `start_url` `/`. `flows.test.tsx`: Test startet jetzt auf `/apiaries`.
- `locales/de.json`, `en.json`: `nav.overview`, `overview.*` (Wiederverwendung von `planning.dueTitle`, `planning.nothingDue`, `offline.snapshot`, `nav.apiaries`).
- `test/fake-server.ts`: `apiaryId=all` für Durchsichten, Filter `apiaryId`/`type`/`startDate` für `GET /api/actions`.
- `overview.test.tsx` (neu): Gruppierung über zwei Stände, morgen/archiviert fehlen, genau drei Listen-Anfragen, Viewer ohne „Durchsicht erfassen“, leerer Zustand, Hinweise (abgelaufen, bald, Mindestbestand, Wartezeit 5 Tage → ja / 40 Tage → nein, Reihenfolge), Lager-Fehler nur im Teil, Menü aktiv, offline mit/ohne Schnappschuss, offline nur spätere Planungen.
- `web/e2e/flows/imkerei/uebersicht.spec.ts` (neu), `steps.ts` (`signIn` erwartet „Übersicht“ und geht über das Menü zu „Stände“; neu `openMenuEntry`, `expectMenuActive`, `moreButton`), `grundablauf`, `lager`, `behandlungen`, `bestandsbuch`: Einträge unter „Mehr“ (siehe Hinweise).
- `docs/browserpruefung.md`, `modules/imkerei/README.md`: Ablauf, Route, Menü, `withdrawalUntil`.
Prüfungen: ./scripts/check – grün (ein Lauf parallel zur Browserprüfung war in `web/app` `admin-modules-manage.test.tsx` rot – Zeitüberschreitung unter Last, fremder Bereich; ohne Last wiederholt grün). ./scripts/browsercheck (alle Abläufe): erster Lauf rot (siehe unten, behoben), zweiter Lauf alle Abläufe grün außer `imkerei/uebersicht` (Offline-Schritt, behoben), danach `--flow imkerei/uebersicht` grün in allen 4 Projekten; Befunde 0, nur bekannte Hinweise (Skip-Link, Brotkrume 45 px, Checkbox im Formular).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Menü hat jetzt 6 Einträge** für Personen mit `imkerei.nachweise.drucken`: `<vos-nav>` zeigt dann 4 + „Mehr“ (sdk/nav.md), Lager und Bestandsbuch liegen unter „Mehr“. Ohne Druckrecht bleiben es 5 ohne „Mehr“. Das machte im ersten Browserlauf `grundablauf`, `lager`, `behandlungen`, `bestandsbuch` rot; die Abläufe gehen jetzt über `openMenuEntry`/`expectMenuActive`. Falls Lager/Bestandsbuch sichtbar bleiben sollen, wäre das eine Produktentscheidung (z. B. Futtersorten aus dem Menü nehmen).
- **Völker-Anfrage:** genutzt wird die vorhandene `GET /api/hives?includeInactive=true` (Schlüssel `['hives','all']`, geteilt mit `/hives`) statt `?apiaryId=all`; serverseitig identisch („all“ oder leer = alle erreichbaren Stände), aber inkl. inaktiver Völker wie am Stand (nur archivierte fliegen raus).
- **Anfragen je Stand:** Die Seite selbst stellt nur die drei Listen-Anfragen + `GET /api/apiaries`. `useApiaries` frischt wie auf `/apiaries` nebenbei die Schnappschüsse je Stand auf (bestehendes Verhalten, gedrosselt, höchstens `MAX_ROUNDS`); das hält die Übersicht offline aktuell, ist aber keine Anfrage der Übersicht. Der Unit-Test prüft deshalb die Anfragen mit `apiaryId=all`/`includeInactive`/`endDate`.
- **Offline:** Snapshot-Liste über `useStoredApiaries` (immer vom Gerät, auch wenn das Netz während der Sitzung wegfällt), Planungen/Völker über dieselben Schlüssel wie `useLocalPlans`/`useOfflineHives`. Spätere Planungen vom Gerät werden ausgefiltert. Der E2E-Ablauf öffnet den Stand einmal mit Netz, weil `refreshRounds` bei der geteilten Testperson den Stand nicht sicher erreicht.
- Hinweise: Lager-Fehler (Posten oder Chargen) und Behandlungs-Fehler blenden nur ihren Teil mit kurzem Text aus; „Keine Hinweise.“ nur ohne Fehler. Englische Überschrift „Alerts“ (statt „Notes“, das mit Notizen kollidiert).

## Runde 2
Status: FERTIG
Commits: 27d6a2a Imkerei: put Lager before Futtersorten in the module menu
Geändert:
- `web/imkerei/src/lib/nav.ts` – Reihenfolge jetzt Übersicht, Stände, Völker, Lager, Futtersorten, Bestandsbuch; Kommentar nennt den Grund (bei Druckrecht vier Ziele + „Mehr“).
- `web/imkerei/src/lib/nav.test.ts`, `web/imkerei/src/app-nav.test.tsx` – erwartete Reihenfolge angepasst (de/en, alle Rechte-Fälle).
- `web/e2e/flows/imkerei/grundablauf.spec.ts` – sichtbare Ziele Übersicht/Stände/Völker/Lager, unter „Mehr“ Futtersorten und Bestandsbuch; Ablauf geht jetzt Völker → Lager (direkt) → „Mehr“ → Futtersorten → Stände; Prüfpunkt „Lager über das Menü“ ersetzt „Futtersorten über das Menü“.
- `web/e2e/flows/imkerei/steps.ts` – Doku-Kommentar von `openMenuEntry` (was unter „Mehr“ liegt).
- `docs/browserpruefung.md` – Beschreibung von `imkerei/grundablauf` an die neue Reihenfolge angepasst.
Prüfungen:
- ./scripts/check – grün. Der erste Lauf nach der Änderung war rot, weil zwei Reihenfolge-Erwartungen in `app-nav.test.tsx` fehlten; die sind behoben. Im zweiten Lauf schlug `src/batch.test.tsx > a hive that moved away …` einmal fehl. Diese Datei hat mit der Änderung nichts zu tun, einzeln lief sie grün (24/24). Ein dritter voller Lauf war grün.
- ./scripts/browsercheck (alle Abläufe, ohne parallelen check, Ordner `.cache/browsercheck/run4`) – grün, Exit 0, 89/89 Tests bestanden (Selbsttest, alle `imkerei/*`-Abläufe und `sdk/nav` in desktop/mobile × hell/dunkel), Dauer 209 s. Die Tabelle in `report.md` zeigt nur 12 Zeilen (am-stand, bearbeiten-offline, behandlungen). Die Playwright-Ausgabe listet alle 89 Tests als bestanden, das Ergebnis ist also vollständig. Selbsttest erkennt axe, console, csp und overflow. Als Hinweise ohne Befund meldet er „axe ungeprüft 59“ und „Ziele < 48 px (mobil) 44“.
Review-Punkte:
- UX 1 (mittel, Menü-Reihenfolge) – behoben wie vorgeschlagen. Bei Druckrecht bleibt Lager sichtbar, unter „Mehr“ liegen nur Futtersorten und Bestandsbuch. Ohne Druckrecht sind es weiter 5 Einträge ohne „Mehr“.
- UX 2 / UI 1 / UI 2 (niedrig, Ziele < 48 px: Skip-Link, Brotkrume, Checkbox) – laut Auftrag nicht angefasst. Das sind bekannte Altbefunde außerhalb dieser Änderung.
- Code- und Security-Review: keine Befunde.
Hinweise für Reviewer: Die Änderung betrifft nur die Reihenfolge im Menü. `activeItem` bleibt unverändert, weil es nicht von der Reihenfolge abhängt. `report.md` zeigt beim vollen Lauf nicht jeden Ablauf in der Tabelle, maßgeblich ist die Testzahl in der Ausgabe (89 passed).

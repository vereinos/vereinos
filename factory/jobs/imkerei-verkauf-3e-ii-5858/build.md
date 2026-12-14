## Runde 1
Status: FERTIG
Commits: b785871 imkerei: sales summary, list bounds, late clientId repeat, me for sellers · 6af6783 imkerei: sales in the surface with offline quick sale (davor `git merge main`, Fast-forward auf 78b79a0)
Geändert:
- `modules/imkerei/internal/api/server.go` – `GET /api/me` über die neue Prüfung `apiAnyRight` (Sitzung, Kontobindung 412, eines von `staende.lesen`/`helfen`/`verkauf`, sonst 403); der jetzt tote Eintrag `GET /api/me` in `helperRoutes` ist entfernt, `apiWith` unverändert; Route `GET /api/sales/summary`; Store-Interface um `limit`/`SalesSummary` erweitert.
- `modules/imkerei/internal/store/sales.go` – `checkSale` läuft erst nach der `clientId`-Prüfung in der Transaktion (Wiederholung nach 20 Tagen ergibt 200, anderer Inhalt 409); `Sales(…, limit)` mit Kürzungs-Flag; neues `SalesSummary` (Monat/Kanal/Zahlart, Storno −1 mit negativen Beträgen, `addChecked`, Jahr in `VOS_TIMEZONE`, nur `owner_sub`).
- `modules/imkerei/internal/api/sales.go` – Zeitraum-Vorgaben (heute − 365 Tage bis Ende heute, Club-Zeitzone), höchstens 1000 mit `X-Imkerei-Truncated: 1`, CSV höchstens 366 Kalendertage (400), Handler `salesSummary` (`year` 2000–2200, sonst 400).
- `modules/imkerei/internal/api/sales_ui_test.go` (neu), `sales_test.go`, `vos_test.go`, `store/sales_test.go`, `mcptool_test.go`, `module.json` – Tests zu AK 1–3 (me-Rechte, späte clientId, 365/1000/366, summary mit Storno, zwei Kanälen, zwei Sätzen, Zeitzonengrenze, fremdes Konto, 403), Rollen-Tabelle um summary ergänzt; Version 2026.11.17 und Pin.
- `web/imkerei/src/pages/sales/*` (neu) – Schnellverkauf, Einrichtungsassistent, Verkäufe, Beleg mit Storno, Kunden, Kunde, Preise, Einstellungen, Auswertung, gemeinsame Teile (Unterseiten-Zeile, Fehlertext, Rechte-Wächter).
- `web/imkerei/src/api/sales-hooks.ts`, `lib/sales.ts`, `types/sales.ts` (neu) – Abfragen/Schreiben, Offline-Fallback des Schnellverkaufs, reine Helfer (Geld, Preis-/Satz-Eingabe mit Komma/Punkt, Summe, Zeitraum, Gerätespeicher nur Kanal und Zeitstempel, Fehlertexte).
- `web/imkerei/src/lib/save.ts`, `queue.ts`, `offline.ts`, `api.ts` – Art `sale.create` (`clientId` = Befehls-ID, Gruppe `sale`, Label nur Positionen und Summe), Schnappschuss `sales.products` (7 Tage, ohne Lose und Personen) und Bestandsabzug auf dem Gerät nach einem wartenden Verkauf; `requestWithHeaders` für den Kürzungs-Header.
- `web/imkerei/src/lib/nav.ts`, `app.tsx`, `permissions.ts`, `api/hooks.ts` – Menüpunkt „Verkauf“ (Recht `imkerei.verkauf`), `salesOnly` leitet `/` auf `/sales`, Routen unter `/sales`, `invalidateSynced` lädt Verkäufe nach dem Abgleich neu.
- `web/imkerei/src/pages/queue.tsx` – Verkaufseinträge als „Verkauf: n Positionen, Summe“, „Neu erfassen“ führt zum Schnellverkauf, Brotkrume für reine Verkäufer.
- `web/imkerei/src/pages/honey/lot-detail.tsx` – Abschnitt „Verkäufe“ an der Charge nur mit Verkaufsrecht, Wiederverkäufer hervorgehoben.
- `web/imkerei/src/locales/de.json`, `en.json` – alle Texte (inkl. Offline-Banner nennt den Schnellverkauf).
- Tests: `src/sales.test.tsx` (17 UI-Tests zu AK 4–11), `src/lib/sales.test.ts`, `src/lib/nav.test.ts`, `src/test/sales-server.ts` (Verkaufsrouten auf dem FakeServer); `no-fixed-colors.test.ts` erlaubt `lib/sales.ts` den Gerätespeicher (nur Kanal, Zeitstempel).
- `web/e2e/flows/imkerei/verkauf.spec.ts` (neu), `steps.ts`, `grundablauf.spec.ts`, `scripts/browsercheck`, `docs/browserpruefung.md` – neuer Ablauf; Testperson hat jetzt auch `imkerei.verkauf`, dadurch steht „Verkauf“ im Menü unter „Mehr“.
- `modules/imkerei/README.md` („Verkauf: Bedienung“, neue/geänderte Routen), `docs/konzept-imkerei-etappe3.md` Abschnitt 10.
Prüfungen: `./scripts/check` – grün (`# skipped 0`). `./scripts/browsercheck --flow imkerei/verkauf` – grün 4/4 (360 px/Desktop, hell/dunkel); `--flow imkerei/grundablauf` – grün 4/4. Gesamtlauf `./scripts/browsercheck` (alle 25 Imkerei-Abläufe mit der neuen Testperson): 100/100 grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Geschenk/Eigenverbrauch:** Der Schnellverkauf zeigt und sendet dort 0 € je Stück (Zahlart `NONE`), wie Stockkarte; sonst stünde ein Geschenk mit Erlös in der Auswertung. Die Spec sagt nur „setzen NONE“ – bitte prüfen.
- **Auswertung „Anzahl“:** Ein Storno zählt −1 Beleg (mit negativen Beträgen), damit ein stornierter Verkauf netto 0 ergibt; die Antwort nennt zusätzlich `reversals`, die Seite erklärt es.
- **Preise:** Speichern sendet den gewählten Satz immer mit, damit bestätigt Speichern auch die Vorgabe („bitte prüfen“ verschwindet danach).
- **Assistent:** Einmal geöffnet bleibt er für diesen Aufruf offen, auch wenn in Schritt 1 schon ein Preis gespeichert wurde (sonst verschwände er vor Schritt 2).
- **Nur Verkauf:** `/` leitet auf `/sales` um (der Menüpunkt zeigt so den aktiven Eintrag). Stände/Runden werden nicht anders geladen als bisher: Diese Seiten erreicht ein reiner Verkäufer nicht, und `refreshRounds` verlangt weiter `mayEdit`; der vitest prüft, dass außer `/api/me` nur Verkaufs-Routen gerufen werden.
- **Browser-Ablauf:** nutzt zwei Posten „Sonstiges“ statt Honig (abgefüllter Honig braucht den ganzen Ernte-/Charge-Ablauf, den `honig` schon prüft); „2 × Honig + 1 × Sonstiges“ prüft der vitest. Der Assistent erscheint im Ablauf nur im ersten Projekt (alle Projekte teilen Anna), daher optional mit „Später“.
- **Kunden-Löschen:** Die Seite des Kunden schaltet ihre Abfrage ab, sobald gelöscht wird, sonst lud sie vor der Navigation noch einmal in eine 404 (Konsolenbefund der Browserprüfung).
- Kein neues Paket, keine Migration (Kern und Modul).

## Runde 2
Status: FERTIG
Commits: bcff6e4 imkerei: setup saves typed prices, reverse from the receipt (davor `git merge main`: bereits aktuell)
Geändert:
- `web/imkerei/src/pages/sales/prices.tsx` – `PriceRow` meldet sich optional in einer `PriceRegistry` an (`dirty()` = Eingabe weicht vom gespeicherten Preis/Satz ab oder ist ungültig, `save()` prüft und speichert per `mutateAsync`); Speichern-Knopf unverändert.
- `web/imkerei/src/pages/sales/setup-wizard.tsx` – „Weiter“ speichert alle geänderten Zeilen und bleibt bei falscher Eingabe („Nicht alle Preise ließen sich speichern …“) oder ohne Netz („… Sie bleiben hier stehen …“) mit Hinweis stehen; „Fertig“ nur mit mindestens einem gespeicherten Preis, sonst erklärt Schritt 2 „Ohne Preis kannst du nichts verkaufen“ und bietet Zurück/Später/Jetzt nicht.
- `web/imkerei/src/pages/sales/sale-detail.tsx` – `Reverse` exportiert, mit optionaler Beschriftung und Erfolgstext, für den Bon.
- `web/imkerei/src/pages/sales/quick-sale.tsx` – Bon: „Falsch verkauft? Stornieren“ (gleiche Rückfrage, ohne Netz mit Grund); wartender Bon nennt, dass Stornieren nach dem Abgleich unter „Verkäufe“ geht. Ein gemeinsamer Hinweis über den Kacheln (fehlende Preise und/oder vorgegebener Satz) mit Link „Zu den Preisen“; „bitte prüfen“ bleibt klein auf der Kachel. Summenhinweis aus der festen unteren Leiste herausgenommen (weniger Höhe bei 360 px).
- `web/imkerei/src/pages/sales/report.tsx` – Tabellen-Container `role="region"`, `tabIndex={0}`, `aria-labelledby` (Überschrift), sichtbarer Fokus; Einrückung bereinigt.
- `web/imkerei/src/locales/de.json`, `en.json` – „Verkaufsweg“/„Channel“ in Schnellverkauf, Liste und Beleg; „Hobby oder gewerblich“; Storno-Hinweis der Auswertung in Worten; neue Texte für Assistent, Bon, Preis-Hinweis.
- `modules/imkerei/internal/api/sales.go` – Kommentar zu `daysBetween` (Kalendertage in Club-Zeitzone, Zeitumstellung zählt als ein Tag).
- `modules/imkerei/internal/store/sales.go` – Kommentar zu `SalesSummary` (summiert in Go, reicht für Hobby/Kleinbetrieb; bei Tausenden Belegen SQL-Aggregation).
- `web/imkerei/src/sales.test.tsx` – neue Tests: Assistent (Weiter speichert, bleibt bei falscher Eingabe und ohne Netz mit erhaltener Eingabe, Fertig erst mit Preis), Storno vom Bon, wartender Bon ohne Storno-Knopf, Region der Auswertung, Hinweis mit Link über den Kacheln; Label „Verkaufsweg“.
- `modules/imkerei/README.md` – Bedienung entsprechend.
Prüfungen: `./scripts/check` – grün (`# skipped 0`). `./scripts/browsercheck --flow imkerei/verkauf` – grün 4/4 (360 px/Desktop, hell/dunkel); Bildschirmfotos 360 px: untere Leiste mit Überbestands-Hinweis lässt Felder darüber sichtbar, Bon mit Storno-Knopf passt.
Review-Punkte:
- UX 1 (Weiter verwirft Preise) – behoben.
- UX 2 (Fertig = Später) – behoben.
- UX 3 (Verkauft am / Zahlart) – behoben in der Oberfläche; Bezahlung hieß dort schon überall „Bezahlung“. Nicht übernommen: CSV-Spaltenköpfe „Kanal“/„Zahlart“ (`internal/ui/salescsv.go`, 3e-i) und die Verarbeitungsbeschreibung in `vos.go` – Dateiformat bzw. Datenschutztext der Vorstufe, kein Teil dieser Oberfläche; Änderung wäre neuer Umfang.
- UX 4 (Hobby/privat) – behoben („Hobby oder gewerblich“).
- UX 5 (bitte prüfen) – behoben: einmal oben erklärt mit Link „Zu den Preisen“ (die Kachel ist ein Knopf, darin kein Link möglich).
- UX 6 (−1 Beleg) – behoben.
- UX 7 (Storno auf dem Bon) – behoben.
- UI 1 (Region der Tabelle) – behoben. UI 2 – kein Handlungsbedarf (Dunkelmodus im Browsercheck grün). UI 3 – geprüft, Summenhinweis aus der Leiste genommen.
- Code 1 (SalesSummary) – bleibt, Kommentar ergänzt. Code 3 (daysBetween) – Kommentar ergänzt.
- Code 2 / Spec-Hinweis: Geschenk und Eigenverbrauch gehen mit Zahlart `NONE` und 0 € je Stück (keine Scheinerlöse in der Auswertung); vom Server akzeptiert und von UX als sinnvoll bestätigt. Die Spec sagt nur „setzen NONE“ – bei Gelegenheit dort um „Preis 0 €“ ergänzen.
Hinweise für Reviewer:
- „Weiter“ speichert nur geänderte Zeilen; eine unveränderte Zeile mit vorgegebenem Satz („bitte prüfen“) wird nicht stillschweigend bestätigt.
- „Später“/„Jetzt nicht“ verwerfen ungespeicherte Eingaben weiterhin (der Offline-Hinweis sagt das ausdrücklich).
- Der Storno-Knopf auf dem Bon nutzt dieselbe Rückfrage und Fehlerbehandlung wie der Beleg (409 → „schon storniert“).

# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- `withdrawalUntil` (`modules/imkerei/internal/api/treatments.go:181`): wird aus Aktionsdatum und kopierter Wartezeit abgeleitet und nur über `actionOut` ausgegeben. Diese Funktion nutzen `GET /api/actions`, POST/PUT einer Aktion und die eingebetteten Aktionen einer Durchsicht. Sichtbar ist das Feld damit für alle, die das Volk schon heute lesen dürfen, auch Helfer und Viewer. Neu ist nur ein Datum über ein Tierarzneimittel. Das ist keine personenbezogene Angabe. Die Wartezeit lässt sich daraus ablesen, ist aber eine Eigenschaft des Mittels und kein schützenswertes Datum. Der Export (`vos.go`, `convert=false`) bleibt unverändert, `TestTreatmentWithdrawalUntil` ist grün.
- Rücklauf des abgeleiteten Felds: `toActionInput` (Go-Echotest und `web/imkerei/src/lib/actions.ts`) entfernt `withdrawalUntil`. Ein Client kann den Wert nicht setzen, weil der strikte Decoder unbekannte Felder mit 400 ablehnt.
- Wartezeiten über alle Stände (`GET /api/actions?apiaryId=all&type=TREATMENT&startDate=…`): Den Handler gibt es schon. `Store.Actions` filtert über `accessCTE` und `requireRole(RoleViewer)` bei gesetztem Stand, `hideCounterparts` greift weiter. `startDate` wird mit `parseDate` geprüft und im Client mit `encodeURIComponent` codiert. `type` wird gegen eine Whitelist geprüft. Es kommen nur Völker zurück, die die Person erreicht.
- Lager und Chargen: `GET /api/inventory/items` und `…/items/{id}/lots` laufen über `s.actor`. `StockLots` prüft `ownItem`, also nur das eigene Lager, eine fremde ID ergibt 404. Die Übersicht fragt höchstens 50 Posten parallel ab, nur eigene Daten. Das ist eine begrenzte Last.
- Fällige Durchsichten: Es gibt keine neuen Endpunkte (`apiaryId=all` wie bisher). „Durchsicht erfassen“ erscheint nur bei `editHives(role)`, die Entscheidung trifft weiterhin der Server.
- Browser-Speicher: Es gibt keine neuen Schnappschüsse und keine neuen Schlüssel in IndexedDB oder localStorage. `useStoredApiaries` und `useDeviceDue` lesen nur `apiaries`, `plan:<id>` und `hives:<id>`. `savePlans`/`saveHives` speichern nur ausgewählte Felder, Aktionen und damit `withdrawalUntil` landen nicht im Gerät. React Query bleibt ohne Persistenz. Entwürfe (`drafts.ts`) sind unberührt.
- Offline-Zweig: zeigt nur Stände mit Schreibrecht laut Schnappschuss, wie `OfflineDue`. Ohne Schnappschuss kommt ein klarer Hinweis statt eines Fehlerbildschirms. Hinweise gibt es offline nicht. Abmelden und Kontowechsel löschen weiter wie in 2g (`ownStore`).
- Hinweistexte enthalten nur Namen von Posten, Chargen, Völkern und Ständen und keine Personennamen. Es gibt keine neuen Logs.
- Lieferkette: keine neuen Abhängigkeiten (`useQueries` gehört zu `@tanstack/react-query`, `time` zur Standardbibliothek).
- Härtung: keine Änderung an Headern, CSP, Fehlerausgaben oder Container.

Urteil: OK

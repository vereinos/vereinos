# Imkerei 2d-ii-b: Chargen-Vorschlag bei Behandlungen, Lagerposten zurückholen, Symbol für Futtersorten

## Ziel
Wer ein Volk behandelt, tippt die Charge bisher von Hand ab. Danach schlägt der Behandlungsdialog der Halterin die offenen Chargen ihres Lagerpostens vor. Dadurch gibt es weniger Tippfehler, und mehr Einträge landen mit Charge im Bestandsbuch. Ein versehentlich archivierter Lagerposten lässt sich zurückholen, und „Futtersorten“ und „Lager“ bekommen im Menü verschiedene Symbole.

## Umfang
Keine Migration (0013 bleibt frei). Backend nur in einem Punkt (3).
1. **Chargen-Vorschlag** (`web/imkerei/src/components/treatment-fields.tsx`, neue Datei `components/treatment-lot-field.tsx`):
   - Neue Eigenschaft `ownStock: boolean` an `ActionForm` und `TreatmentFields`. Sie ist nur `true`, wenn die Rolle am Stand bekannt und `OWNER` ist (`apiary?.role === 'OWNER'`). `foreign` taugt dafür nicht, weil es beim Laden des Stands `false` ist. Aufrufer: `hive-detail.tsx`/`hive-actions.tsx`, `inspection-form.tsx` (3 Stellen), `batch/batch-inspect.tsx` (2 Stellen).
   - Der Vorschlag läuft nur mit `ownStock && useOnline()`, einem gewählten Mittel aus der Liste (nicht `OTHER_PRODUCT`) und einem nicht archivierten Posten mit `treatmentProductId === product` aus `useStockItems(false)`. Dann kommen die Chargen aus `useStockLots(item.id)`. `useStockItems` bekommt dafür einen Schalter `enabled` (Standard `true`). Unter jeder anderen Bedingung wird **nichts abgefragt**, und das Feld bleibt die heutige Freitext-Eingabe.
   - Gibt es Chargen, wird das Feld ein `<select>` (Beschriftung „Charge“ wie bisher). Jede Option zeigt „<Charge> · noch <Rest>“, mit Ablauf „… · bis <Datum>“. Den Rest formatiert `formatStockQuantity` in der Einheit des Postens. Die Reihenfolge kommt vom Server (zuerst die, die zuerst abläuft). Am Ende steht „Andere Charge eingeben“; die Wahl schaltet auf Freitext, setzt das Feld leer und setzt den Fokus ins Feld. Eine gespeicherte Charge, die nicht (mehr) unter den offenen ist, bleibt im Freitext stehen (Regel aus Stockkarte: `!value || known`). Der Wert bleibt das Formularfeld `lot`. `treatmentDetails` und `checkTreatment` ändern sich nicht.
   - Hinweis unter dem Feld: mit Chargen „Im Lager: <Bestand>“, ohne offene Charge „Keine offene Charge im Lager“. Der Hinweis „Ohne Charge fehlt sie im Bestandsbuch“ bleibt wie bisher. Ein Ladefehler oder fehlendes Netz zeigt keinen Fehler, nur den Freitext.
   - Ohne Netz gibt es keine Abfrage und keinen Hinweis. Speichern über die Warteschlange bleibt unverändert, weil die Charge nur Text ist. Lager-Daten kommen nie in IndexedDB oder in Schnappschüsse.
2. **Zurückholen** (`pages/inventory/`): Archivierte Karten bekommen „Zurückholen“ (Recht `schreiben`, ohne Netz aus mit „Lager nur mit Netz“).
   - Katalog-Posten (`catalogId`): Es kommt eine Bestätigung, dann `PATCH {archived:false}`.
   - Andere Posten: Ein Dialog verlangt die Wahl „Mittel“ (eingebaute und eigene, vorbelegt mit dem Mittel gleichen Namens, falls vorhanden), dann `PATCH {archived:false, treatmentProductId}`.
   - `409` erscheint als „Das Mittel gehört schon zu einem anderen Posten – den zuerst archivieren“. Danach werden Listen und Mittel neu geladen (`invalidateStock`).
3. **Backend** (`modules/imkerei/internal/store/inventory.go` `UpdateStockItem`): Wird ein archivierter Katalog-Posten mit `archived:false` zurückgeholt und hat er kein Mittel, verknüpft der Server wieder das Mittel der Person zum Katalog (`catalogProduct`, ohne Wartezeit zu ändern). Hält ein anderer Posten dieses Mittel, antwortet er mit `ErrStockItemTaken` (`409`). Ohne diese Änderung bucht ein zurückgeholter Katalog-Posten nie Verbrauch, und `treatmentProductId` darf bei Katalog-Posten nicht gesetzt werden (`ErrCatalogProduct`). Für andere Posten reicht die bestehende API.
4. **Symbol Futtersorten:** Ein neues Symbol `drop` kommt in den festen Satz von `<vos-nav>` (`web/topbar/src/nav-icons.ts`, Pfad von Material Symbols „water_drop“, Apache 2.0, NOTICE prüfen), dazu `sdk/nav.md` (Liste) und die Topbar-Tests. Das Imkerei-Menü nutzt `drop` für `/feed-types` (`lib/nav.ts`, `NavIcon`). Ein Kern ohne das Symbol zeigt den Anfangsbuchstaben; das ist dokumentiertes Verhalten und braucht keinen Sonderweg.
5. **i18n** de+en für alle neuen Texte. **README** Imkerei: Einleitung („Chargen-Vorschlag“ aus „Alles Weitere“ streichen), Zeilen `/inventory` (Zurückholen statt „kein Zurückholen“) und Behandlung (Vorschlag), Abschnitt „Lager“ (Zurückholen verknüpft wieder). **Browserprüfung** (`web/e2e/flows/imkerei/lager.spec.ts`, Tabelle in `docs/browserpruefung.md`), siehe Kriterium 11.

## Nicht im Umfang
Chargen-Vorschlag für Helfer (das Lager der Halterin ist für sie `404`, ein eigener Endpunkt wäre eine neue Freigabe), Vorbelegung der Menge aus dem Lager, eine Charge als Pflichtfeld, Warnung bei Überverbrauch, Futter- und Honigposten im Lager, Offline-Kopien des Lagers, weitere neue Nav-Symbole.

## Akzeptanzkriterien
1. Halterin, online, Mittel mit Posten und zwei Chargen: Das Feld „Charge“ ist ein `<select>` mit beiden Chargen in der Reihenfolge des Servers, mit Rest und Ablauf. Die Wahl der zweiten speichert `lotNumber` mit genau diesem Text (Test mit `fake-server`).
2. „Andere Charge eingeben“ zeigt ein leeres Textfeld mit Fokus. Die Eingabe wird als `lotNumber` gesendet (Test).
3. Bearbeiten einer Behandlung mit einer Charge, die nicht unter den offenen ist: Das Textfeld zeigt sie, und unverändert gesendet bleiben die Details gleich (`{...initial}`) (Test).
4. Rolle `EDITOR`/`VIEWER` am fremden Stand und Stand noch nicht geladen: Es gibt **keinen** Aufruf von `/api/inventory/items` oder `…/lots`, nur Freitext (Test zählt die Requests im `fake-server`).
5. Ohne Netz (`useOnline` falsch) gibt es keinen Lager-Request und keinen Fehlerhinweis. Speichern geht wie bisher in die Warteschlange, mit der eingegebenen Charge (Test).
6. Mittel ohne Lagerposten oder „Anderes Mittel“: Freitext, keine Lots-Abfrage. Posten ohne offene Charge: Freitext und Hinweis „Keine offene Charge im Lager“ (Test).
7. Zurückholen eines Katalog-Postens sendet `PATCH {archived:false}`, der Posten steht wieder in der aktiven Liste mit „Buchen“. Ein anderer Posten sendet zusätzlich `treatmentProductId`. `409` zeigt den Text aus Umfang 2 (Test).
8. Go-Test (tabellengetrieben, `store` und `api`): Ein Katalog-Posten wird archiviert und zurückgeholt; danach ist `treatmentProductId` wieder gesetzt, und eine Behandlung mit diesem Mittel bucht `CONSUMPTION`. Hält ein neuer Posten das Mittel, antwortet der Server mit `409`, und der Posten bleibt archiviert. Ein fremder Posten ergibt `404`.
9. Menü: `/feed-types` hat `icon: 'drop'`, `/inventory` hat `inventory` (`nav.test.ts`, `app-nav.test.tsx`). Topbar-Test: `drop` ist in `NAV_ICONS`, und `sdk/nav.md` nennt es.
10. `i18n.test.tsx` und `no-fixed-colors.test.ts` sind grün, alle neuen Texte stehen in de und en.
11. Browserprüfung `imkerei/lager` erweitert, nach „Verlauf“: Stand und Volk anlegen → „Behandlung“ mit dem Mittel des Postens → „Charge“ bietet die gekaufte Charge mit Rest „1 l“ → wählen und speichern → im Verlauf des Postens ein Verbrauch mit dieser Charge → Netz aus → Behandlungsdialog: „Charge“ ist ein Textfeld → Netz an → am Ende nach Archivieren „Zurückholen“ (Dialog) → Posten wieder aktiv mit „Buchen“. Die Tabellenzeile in `docs/browserpruefung.md` ist angepasst; 360 px/Desktop, hell/dunkel und axe sind ohne neue Befunde.

## Sicherheit & Datenschutz
- Rechte prüft weiter der Server. Lager-Endpunkte liefern nur eigene Posten (Helfer `404`). Die Oberfläche fragt bei Helfern gar nicht erst, damit sie keine eigenen, falschen Chargen vorschlägt: Der Verbrauch bucht auf das Lager der Halterin.
- Chargen und Lieferanten sind Betriebsdaten. Sie bleiben nur im React-Query-Cache, nie in IndexedDB, Local Storage, Schnappschüssen oder Logs. Neue Datenarten oder Löschfristen gibt es nicht.
- Zurückholen ändert nur `archived` und die Verknüpfung. Bewegungen und Sperre (README „Sperre“) bleiben unberührt.
- Das neue Symbol ist ein fester SVG-Pfad im Shadow DOM, ohne Markup von außen und ohne CSP-Änderung.

## Bedienung
Kein Assistent. Das Chargen-Feld ist ein natives `<select>` mit `selectClass()`, und Hinweise hängen per `aria-describedby` am Feld. „Zurückholen“ nutzt `confirm-dialog`/`modal` mit „Abbrechen“ und Fokus auf „Abbrechen“. Material-3-Tokens, Zielgröße mindestens 48 px, alle Texte über i18n.

## Vorbild
Stockkarte `apps/frontend/src/pages/inventory/treatment-lot-field.tsx`. Übernommen werden die Auswahl offener Chargen mit Rest und Ablauf, „Andere Charge“ als Wechsel zu Freitext und die Regel für unbekannte Werte. Statt Radix-Select gibt es ein natives `<select>`; neu sind die Bedingungen OWNER und Netz.

## Später
- Chargen-Vorschlag für Helfer über einen Endpunkt, der die offenen Chargen der Halterin zum Mittel des Stands liefert (eigene Freigabe-Entscheidung).
- Menge aus dem Lager vorschlagen und Überverbrauch einer Charge melden.

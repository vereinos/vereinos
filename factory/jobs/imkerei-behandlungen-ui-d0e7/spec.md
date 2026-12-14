# Imkerei 2d-i: Behandlung als Aktion und eigene Behandlungsmittel (Oberfläche)

## Ziel
Imkerinnen und Imker können Behandlungen bisher nur über die API erfassen; in der Oberfläche ist `TREATMENT` nur lesbar. Danach erfassen und ändern sie eine Behandlung mit Mittel, Charge, Menge und Dauer einzeln am Volk oder in einer Durchsicht, sehen die Wartezeit des Mittels und pflegen eigene Mittel auf einer eigenen Seite. Damit füllt sich das Bestandsbuch (Backend fertig) aus der Oberfläche.

## Umfang
Nur `web/imkerei`, kein Backend, keine Migration (0013 bleibt ungenutzt).
- **Typen** (`src/types/actions.ts` oder neue `src/types/treatments.ts`): `TreatmentProduct` wie `treatmentProductSchema` (README „Behandlungen“), `TreatmentProductInput`, Konstanten `TREATMENT_UNITS = ['ml','l','g','pcs']`, `PHYSICAL_FORMS`, `APPLICATION_METHODS`, Grenzen (Name 2–120, Dichte >0–10, Wartezeit 0–365). `TREATMENT` kommt in `EDITABLE_ACTION_TYPES`.
- **API/Hooks** (`src/lib/api.ts`, `src/api/hooks.ts`): `useTreatmentProducts(apiaryId)` (`GET /api/treatment-products?apiaryId=`), `useOwnTreatmentProducts()` (ohne `apiaryId`, nur eingebaute und eigene), `useCreate/Update/DeleteTreatmentProduct` (POST, PUT, DELETE), Invalidierung beider Listen.
- **Aktionsdialog** (`src/components/action-form.tsx`, neue Teilkomponente `TreatmentFields`, gern eigene Datei `treatment-fields.tsx`): Auswahl des Mittels mit Gruppen „Eingebaut“, „Eigene“ (bzw. die der Halterin/des Halters am fremden Stand) und „Anderes Mittel“ (Freitext `product`, `productId:null`); Menge (optional, Dezimalkomma erlaubt) mit Einheit aus `TREATMENT_UNITS`, Vorbelegung mit `defaultUnit` des Mittels, wenn passend; Charge (Freitext bis 100, optional); Dauer (Freitext bis 100, optional). Bei gewähltem Mittel mit Wartezeit ein Hinweis „Wartezeit: N Tage“, bei Einzelaktion mit Datum zusätzlich „bis <Datum>“ (Datum + N Tage, Formatierung über `lib/format.ts`). Validierung nach den Serverregeln (README „Behandlungen“), Fehlertexte über i18n.
- **Erhalt beim Ändern:** Felder, die der Dialog nicht zeigt (`miteCountMethod`, `miteCountBefore`, `miteCountAfter`, `miteSampleSize`), übernimmt `toInput` unverändert aus `initial`. `toActionInput` (entfernt `withdrawalPeriodDays`) bleibt; ein Mittel, das es nicht mehr gibt, erscheint als „Anderes Mittel“ mit dem gespeicherten Namen.
- **Speichern:** keine neue `SaveKind`. Einzelaktionen wie bisher über `useCreateAction`/`useUpdateAction` (nur mit Netz), Behandlungen an Durchsichten mit den bestehenden Befehlen aus `lib/save.ts` als Teil von `actions`.
- **Ohne Netz** (Hinweis „Behandlungen nur mit Netz“, Text über i18n): Im Dialog ist bei Art „Behandlung“ ohne Netz Speichern aus (`aria-describedby` auf den Hinweis). Im Durchsicht-Formular mit Warteschlange (`queue`) ist Speichern ohne Netz aus, solange die Aktionen eine neue oder gegenüber dem Start geänderte Behandlung enthalten; unveränderte Behandlungen blockieren nicht. `lib/queue.ts` und `lib/sync.ts` bleiben unverändert.
- **Seite Behandlungsmittel** `/treatment-products` (`src/pages/treatment-products.tsx`, nach dem Muster `pages/feed-types.tsx`): Liste eingebaute (nur lesen) und eigene Mittel mit Form, Einheit, Wartezeit; Anlegen/Ändern im Modal (Name, Form, Anwendungsart optional, Standardeinheit, Dichte optional, Wartezeit optional), Löschen mit Bestätigung („Bisherige Behandlungen behalten Name und Wartezeit“). `409` bei doppeltem Namen als verständliche Meldung. Schreiben nur mit `imkerei.staende.schreiben` und Netz.
- **Menü** (`src/lib/nav.ts`): Eintrag **Behandlungsmittel** (`/treatment-products`, Symbol `inventory`, Recht `imkerei.staende.lesen`) nach Futtersorten; `activeItem` aktiv auf `/treatment-products`. Route in `src/app.tsx`.
- **Anzeige:** `actionSummary` für `TREATMENT` zeigt zusätzlich die Charge, wenn vorhanden (`… Ch. <Charge>`).
- **i18n:** alle neuen Texte in `locales/de.json` und `en.json`; eingebaute Mittelnamen bleiben wie vom Server.
- **Tests** (vitest, `test/fake-server.ts` um Mittel erweitern) und README-Abschnitt „Oberfläche“ (Weg-Tabelle, Menü) ergänzen.

## Nicht im Umfang
Lager (Lagerposten, Erwerb, Bewegungen, Chargen-Auswahl aus dem Lager, Katalog `veterinary-medicines`), Bestandsbuch-Seite, Betriebsdaten, Varroa-Zählung im Dialog, Behandlungen offline in die Warteschlange, Wirkstoffe, Änderungen an Planung, Karte, Stand-Liste, `lib/queue.ts`, `lib/sync.ts`, Backend.

## Akzeptanzkriterien
1. Am Volk legt eine Person mit Rolle `OWNER`/`EDITOR` eine Behandlung mit eingebautem Mittel, Menge 2,5 ml, Charge „AB12“ an; der POST enthält `productId`, `quantity: 2.5`, `unit: "ml"`, `lotNumber: "AB12"`; die Liste zeigt sie mit Mittel, Menge und Charge (Test).
2. „Anderes Mittel“ mit Freitext sendet `productId: null` und `product`; leerer Name zeigt einen Feldfehler, kein Request (Test).
3. Mittel mit Wartezeit 0 zeigt „Wartezeit: 0 Tage“, ohne Wartezeit kein Hinweis; mit Datum erscheint „bis“ mit dem richtigen Datum (Test).
4. Ändern einer Behandlung mit gespeicherten Milbenzahlen sendet diese unverändert zurück; nur Notiz geändert → Details identisch zu `toActionInput` (Test).
5. In der Durchsicht wird eine Behandlung als Aktion hinzugefügt und mit dem `inspection.create`/`inspection.update`-Befehl gesendet (Test).
6. Ohne Netz: Dialog Art „Behandlung“ hat Speichern aus mit Hinweis „Behandlungen nur mit Netz“; im Sammel-Durchsicht-Formular ist Speichern mit neuer Behandlung aus, ohne Behandlung weiter in die Warteschlange möglich (Test).
7. Am fremden Stand (EDITOR) erscheinen die Mittel der Halterin in der Gruppe ohne `userId`-Anzeige; ein `VIEWER` sieht keinen Knopf zum Anlegen (Test).
8. `/treatment-products`: Anlegen, Ändern, Löschen eigener Mittel; eingebaute haben keine Knöpfe; `409` zeigt „Name schon vergeben“ (Test).
9. Menü zeigt „Behandlungsmittel“ mit `imkerei.staende.lesen`, aktiv auf `/treatment-products`; `nav.test.ts` erweitert.
10. Keine festen Farben (`no-fixed-colors.test.ts`), alle Texte de/en (`i18n.test.tsx`), `./scripts/check` grün.

## Sicherheit & Datenschutz
- Der Server prüft alle Rechte; die Oberfläche blendet nur aus (Schreiben: `imkerei.staende.schreiben` und Rolle `OWNER`/`EDITOR`).
- Charge, Mittel und Menge sind Betriebsdaten der Halterin; keine personenbezogenen Daten in Logs, keine Speicherung von Mitteln oder Behandlungen auf dem Gerät außer dem bestehenden Durchsicht-Entwurf/der Warteschlange (dort nur unveränderte Behandlungen).
- `userId` der Halterin wird nie angezeigt. Löschfristen und Sperre regelt das Backend (README „Sperre“); Löschen eines Mittels ändert keine Behandlung.

## Bedienung
Kein Assistent. Dialog und Seite folgen Futtersorten: Material-3-Tokens, mobil zuerst, Felder mit Beschriftung, Hinweise mit `aria-describedby`, Abbrechen statt Später.

## Vorbild
Stockkarte `apps/frontend/src/pages/inspection/components/inspection-form/actions/treatment.tsx` und `pages/treatment-products/treatment-products-page.tsx`: übernommen werden Gruppen der Mittelauswahl und Vorbelegung der Einheit; weggelassen werden Lager-Chargen, Milbenzählung, Wirkstoffe. Vorlage im Dateikopf nennen.

## Später
- **2d-ii Lager:** Seite `/inventory` (Lagerposten aus Katalog oder Mittel, Erwerb mit Lieferant/Charge/Ablauf, Korrekturen, Bewegungen, Archivieren), Chargen-Vorschlag im Behandlungsdialog aus `…/lots`; Menüeintrag „Behandlungsmittel“ wird „Behandlungen & Lager“.
- **2d-iii Bestandsbuch und Betriebsdaten:** Seite je Jahr mit Links auf Druckansicht und CSV (serverseitig), Formular `keeper-profile`, Menüeintrag „Bestandsbuch“ (Symbol `description`) nur mit `imkerei.nachweise.drucken`.
- Varroa-Zählung (vor/nach, Methode) im Dialog; Behandlungen offline in die Warteschlange.

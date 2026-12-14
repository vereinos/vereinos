# Sammeljob Imkerei: Folgen Behandlungen, Lager, Mengen

## Ziel
Aus sechs Imkerei-Jobs (behandlungen-204f, futter-7c71, mengen-exakt-3df3, behandlungen-ui-d0e7, lager-ui-363a, ortssuche-0ed8) sind kleine Befunde offen: Mengen stehen in Dialogen mit Punkt statt Komma, die Liste rundet 2,5 ml auf „3 ml“, „l“ klein wird anders angezeigt als „L“, Beschriftungen und Hinweise fehlen, die Doku ist an Stellen veraltet. Danach sieht die Imkerin Mengen so, wie sie sie eingegeben hat, versteht die Behandlungs- und Lagerdialoge ohne Rätselraten, und es gibt ein Verarbeitungsverzeichnis des Moduls.

## Umfang
Backend (`modules/imkerei`), ohne Migration:
1. **`ErrBuiltinProduct` einmal behandeln:** Sonderfall in `deleteProduct` (`internal/api/treatments.go:374`) entfernen; `fail()` (`internal/api/apiaries.go:304`) antwortet für Ändern und Löschen `403` „Built-in products cannot be changed“.
2. **`resolveFeeding` lesbarer** (`internal/store/feeding.go:434`): das Ergebnis von `DeriveFeeding` am Ende ausdrücklich `a.Feeding` zuweisen (`d := DeriveFeeding(f); a.Feeding = &d`), statt über den früh gesetzten Zeiger zu schreiben. Verhalten unverändert.
3. **„l“ wie „L“** in `store.ShownTreatmentQuantity` (`internal/store/treatments.go:162`): `l` wird wie `L` umgerechnet (unter 1 l in ganzen ml, sonst in „L“ auf zwei Stellen). Gespeichert bleibt die Eingabe (`enteredUnit: "l"`).
4. **Grenze 10⁹ im Lager** testen (`internal/api/inventory.go:20`): genau `1e9` wird angenommen, knapp darüber abgelehnt (Bewegung, ±; Mindestbestand). Nur Tests, außer ein Test findet einen Fehler.
5. **Ortsindex-Generator** (`cmd/imkerei-places/main.go:46,59`): Schlüssel als Typen statt Zeichenketten-Verkettung, `regionNames map[adminKey]string` mit `adminKey{country, admin1}` und `localNames map[geonameID]string`; Kommentar nennt das Schema je Tabelle. Ausgabe byte-gleich.

Oberfläche (`web/imkerei/src`, ohne `lib/{queue,sync,offline,save}.ts`, Sammel-Durchsicht, Planung):
6. **Mengen im Feld lokalisiert:** neuer Helfer `numberText(n, lang)` in `lib/format.ts` (ungerundet, ohne Tausendertrennung, wie `quantityText` in `lib/stock-units.ts`, das ihn dann nutzt). Verwendet in `action-form.tsx` (Futtermenge, Rähmchenzahl), `treatment-fields.tsx` (`treatmentDefaults` bekommt `lang`), `feed-types.tsx` und `treatment-products.tsx` (statt `maximumFractionDigits: 3`, damit „Unverändert speichern“ nichts rundet). Die Parser nehmen Komma und Punkt schon.
7. **Liste zeigt die genaue Menge:** `actionSummary` (`lib/actions.ts`) nimmt bei `TREATMENT` `enteredQuantity`/`enteredUnit`, wenn vorhanden (bis 3 Nachkommastellen), sonst `quantity`/`unit` wie bisher.
8. **„Anderes Mittel“:** Hinweis am Mittel-Feld „Wartezeit unbekannt – bitte aus der Packungsbeilage.“ (`actionForm.treatment.withdrawalUnknown`).
9. **Fehlende Charge:** Ist ein Mittel gewählt und die Charge leer, Hinweis am Charge-Feld „Ohne Charge fehlt sie im Bestandsbuch.“ (`actionForm.treatment.lotMissing`). Nur Hinweis, Speichern bleibt möglich.
10. **Lager „Vorhandenes Mittel“:** sichtbares Label der Mindestbestand-Einheit ist `inventory.field.minUnit` („Einheit des Mindestbestands“) statt „Einheit“ (`pages/inventory/stock-item-dialog.tsx:79`).

Doku:
11. `modules/imkerei/README.md`: Überschrift „Stand: Etappe 2d-iii“ statt „2c-ii“; „(dieser Stand)“ hinter 2a streichen; im Statusabsatz „Seit 1c-ii-e (nach 1d-i umgesetzt)“; Abschnitt Behandlung (Zeile 86) ergänzen: Eine Durchsicht mit neuer Behandlung kann in Sonderfällen in die Warteschlange gelangen (Status `0` bei bestehendem Netz, wartende Gruppe davor, noch nicht gesendete Durchsicht) – im Sinne der Offline-Entscheidungen (2026-11-02/03) akzeptiert. Punkte 1, 3, 7–10 dort nachziehen.
12. Neu `docs/datenschutz/imkerei.md` (Verarbeitungsverzeichnis, Aufbau wie `chat.md`): Zweck, Betroffene, Datenarten kurz mit Fristen (Bestandsbuch-Sperre 5 Jahre, Offline-Kopien 14/7 Tage, Freigaben 30 Tage, Grabsteine 30 Tage, Sitzung 60 min), Empfänger inkl. Kachel-Host der Karte, Verweis auf die Tabelle „Datenarten“ im README als Detail. Keine neuen Fakten, nur aus dem README.

## Nicht im Umfang
- Koordinaten in `apiary-form.tsx` bleiben mit Punkt: Dezimalgrad werden aus Karten-Apps kopiert, die Eingabe nimmt Komma schon an.
- Alles unter „Bleibt im Backlog“; keine Migration, keine neuen API-Felder.

## Akzeptanzkriterien
1. Go-Test: `PATCH` und `DELETE` eines eingebauten Mittels geben `403` mit derselben Meldung; `deleteProduct` enthält keinen `ErrBuiltinProduct`-Zweig mehr.
2. Bestehende Fütterungs-Tests (`feeding_test.go`, `actions_test.go`) laufen unverändert grün.
3. Tabellentest `ShownTreatmentQuantity`: `2.5 l → 2.5 L`, `0.5 l → 500 ml`, `2.5 L → 2.5 L`, `2.5 ml → 3 ml`; API-Test: Behandlung mit `unit:"l"` antwortet `unit:"L"` und `enteredUnit:"l"`.
4. Go-Tests Lager: Erwerb mit `quantity: 1e9` → `2xx`, `1e9+1` → `400`; Korrektur `-1e9` → `2xx`; `minQuantity: 1e9` → `2xx`, darüber `400`. Vitest: „1000000“ kg wird angenommen, „1000000,001“ kg zeigt „zu groß“.
5. `cmd/imkerei-places` Tests grün; erzeugte Dateien aus den Test-Eingaben unverändert.
6. Vitest: Bearbeiten einer Fütterung mit 2,5 kg, einer Behandlung mit 2,5 ml, einer Futtersorte mit Dichte 1,2345 und eines Mittels mit Dichte 1,22 zeigt bei `de` „2,5“, „2,5“, „1,2345“, „1,22“ (bei `en` mit Punkt); unverändert gespeichert gehen die Details wie bisher unverändert zurück.
7. Vitest: Liste zeigt eine Behandlung mit `quantity:3, enteredQuantity:2.5, unit/enteredUnit:"ml"` als „2,5 ml …“; ohne `enteredQuantity` wie bisher.
8. Vitest: „Anderes Mittel“ zeigt den Hinweis „Wartezeit unbekannt …“; ein Mittel mit Wartezeit zeigt ihn nicht.
9. Vitest: gewähltes Mittel ohne Charge zeigt den Charge-Hinweis, mit Charge nicht; Speichern geht in beiden Fällen.
10. Vitest: Im Lager-Dialog „Vorhandenes Mittel“ gibt es genau ein sichtbares Label „Einheit“ und eines „Einheit des Mindestbestands“ (`getByLabelText`).
11. Alle neuen Texte in `locales/de.json` und `en.json`; `i18n.test.tsx` grün.
12. `docs/datenschutz/imkerei.md` existiert, ist im README unter „Datenarten“ verlinkt; README-Überschrift nennt 2d-iii.

## Sicherheit & Datenschutz
Keine neuen Daten, Rechte oder Endpunkte. Fehlermeldungen nennen weiter keine Werte. Der Charge-Hinweis dient dem Bestandsbuch (Art. 108 VO (EU) 2019/6), erzwingt aber nichts. Neues Verarbeitungsverzeichnis schließt eine Doku-Lücke (Pflicht laut CLAUDE.md: Zweck und Frist je Datenart).

## Bedienung
Kein Assistent. Hinweise als `hint` am `Field` (bestehendes Muster, per `aria-describedby`), Texte nur über i18n (de Quelle, en).

## Vorbild
Stockkarte (`treatment.tsx`, `stock-units.ts`) für Einheiten und Anzeige; Verarbeitungsverzeichnis wie `docs/datenschutz/chat.md`.

## Schon erledigt
- `foreign` beim Laden: falsch nur bei geladenem fremdem Stand – `web/imkerei/src/pages/hive-detail.tsx:462` (`a !== undefined && a.role !== 'OWNER'`).
- Kürzeres Leisten-Label „Behandlungsmittel“: kein eigener Menüeintrag mehr, Menü heißt „Lager“ und markiert auch `/treatment-products` – `web/imkerei/src/lib/nav.ts:18-19,37`.
- Restrisiko für Clients ohne `enteredQuantity` im README – `modules/imkerei/README.md:324` („Restrisiko: …“).
- Länder als Generator-Parameter – `modules/imkerei/cmd/imkerei-places/main.go:83` (`-countries`, Standard `DE,AT,CH`).
- Wartezeit-Ende im Formular – `web/imkerei/src/components/treatment-fields.tsx:181-189` („…, bis <Datum>“).
- Etappenliste nennt 1c-ii-e schon „nach 1d-i umgesetzt“ – `modules/imkerei/README.md:13` (Statusabsatz folgt in Punkt 11).

## Bleibt im Backlog
- Wirkstoffe/Zusammensetzung (`ingredients`) – größeres Feature mit Datenmodell und Katalog.
- Tierarzt bei verschreibungspflichtigen Mitteln (Art. 108 Abs. 2 lit. g) – rechtlich/fachlich offen, braucht Migration.
- Korrekturen als Storno statt Löschen – Grundsatzentscheidung zum Bestandsbuch, Migration.
- Wartezeit-Ende in Liste/Volk („Wartezeit bis …“) – braucht `withdrawalPeriodDays` in API-Antworten (bisher bewusst nur im Export) und eine Bedien-Entscheidung.
- Weitere Länder im Ortsindex – Datenumfang und Lizenz/Größe abwägen.
- Kürzung im `<vos-nav>` auf dem Handy bei fünf Einträgen – SDK-Thema (`web/ui`), nicht Imkerei.
- 409 „Name schon vergeben“ nur im Unit-Test – E2E bräuchte eine Konsolen-Ausnahme im gemeinsamen `browsercheck`.

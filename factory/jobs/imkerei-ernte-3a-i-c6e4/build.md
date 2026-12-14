## Runde 1
Status: FERTIG
Commits: e7fc302 imkerei: harvests with withdrawal check in the backend (3a-i)
Geändert:
- `modules/imkerei/internal/store/migrations/0013_harvests.sql` – neu: `harvests`, `harvest_hives` (hive_id SET NULL, `hive_name` als Kopie), `harvest_actions`, `actions.harvest_id` (SET NULL); 0013 war die nächste freie Nummer.
- `internal/store/harvests.go` – neu: Store für Ernten über `accessCTE` (Liste, Lesen, Anlegen, PUT mit Änderungsfunktion, Gewicht, Abschluss, Wiedereröffnen, Löschen), `Distribute`, `HarvestError` (400/409), eine Antwort `ErrUnknownHarvestHive` für unbekannt/fremd/anderer Stand.
- `internal/store/withdrawal.go` – neu: `WithdrawalConflicts` (ohne DB, Kalendertage in der Vereinszeitzone, Behandlungstag zählt mit) und `RateWaterContent` (Regel aus Stockkarte `honey-rules.ts`).
- `internal/store/actions.go` – `HarvestID`/`Harvest`-Details an Aktionen, `harvest_actions` im Join, `HARVEST` nur über `FinalizeHarvest`, `ErrHarvestAction` bei PUT/DELETE.
- `internal/store/members.go` – Export je Stand mit `Harvests`; Erase läuft über die Kaskade des Stands, Verfasser-Kennung wie bisher über `authoredTables`.
- `internal/api/harvests.go` – neu: `/api/harvests` mit Validierung und JSON-Formen wie Stockkarte plus `honeyType`, `waterContent`, `waterContentRating`, `withdrawalConflicts`, `honeyLotId/Number:null`.
- `internal/api/actions.go` – `errHarvestAction` („HARVEST actions are created by finishing a harvest“), `harvestId` und `details {type, amount, unit}` in der Antwort.
- `internal/api/apiaries.go` – `fail` bildet `HarvestError` (400/409) und `ErrHarvestAction` (409) ab.
- `internal/api/keeper.go` – `keeperValue` lehnt Bidi-Steuerzeichen ab (gilt auch für die Betriebsdaten).
- `internal/api/server.go` – Routen und Store-Interface; `finalize`/`reopen` über `apiNoBody`.
- `internal/api/vos.go` – Export mit `harvests` und `actions[].harvestId`, Records `harvests`, `harvest_hives`, `harvest_actions` (de, en).
- Tests: `store/withdrawal_test.go`, `store/harvests_test.go` (Migration mit Altbestand inkl. Aktionen und Behandlung, `foreign_key_check`, Volk/Stand löschen), `api/harvests_test.go` (Rollen, gleiches 400 für Völker, Stand-Header/Body, Ablauf zweimal, Bearbeiten/Liste, Wartezeit, Validierung inkl. Bidi und `inspect`, Export/Erase/Logs), `api/actions_test.go` (alter „not supported yet“-Fall durch die neue Meldung ersetzt, dazu PATCH/PUT), `api/keeper_test.go` (Bidi), `vos_test.go` (failingStore), Golden-Dateien des Exports (`harvests: []`, `harvestId: null`), `store_test.go`/`members_test.go` (13 Migrationen, `actions.harvest_id` als spätere Spalte).
- `modules/imkerei/README.md` – Stand 3a-i, API-Tabelle, Abschnitt „Ernten“, Aktionen (HARVEST), Betriebsdaten (Bidi), Rollen, Pflicht-Endpunkte, Datenarten.
- `docs/datenschutz/imkerei.md` – Ernten in Zweck, Betroffenen, Tabelle, Auskunft, Logs.
- `modules/imkerei/module.json` – Version 2026.11.5 (Bau-Eingaben geändert); `mcptool_test.go` prüft die Version mit.
- `packaging/module-images.json` – imkerei-Pin entfernt, bis 2026.11.5 veröffentlicht ist (CONTRIBUTING).
Prüfungen: ./scripts/check – grün („all checks passed“, Web-Teil `# skipped 0`). Beim ersten Lauf scheiterte einmal `TestBrowsercheckCore` (core/cmd/vos-testcore, unverändert; einzeln dreimal grün, Lastproblem), beim zweiten der Web-Teil, weil `web/e2e/node_modules` im Worktree fehlte – nach `pnpm install --frozen-lockfile` grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Stockkarte-Abweichungen bewusst:** `PUT /api/harvests/{id}` nimmt kein `totalWeight` (Gewicht nur über `…/weight`, unbekanntes Feld `400`); `PUT` mit neuen `harvestHives` verteilt ein gesetztes Gewicht neu (Stockkarte vergisst das). `honeyAmount` etc. im Eingang von `harvestHives` werden als unbekannte Felder abgelehnt. `finalize` schreibt keine englische Notiz an die Aktion (Stockkarte: „Harvested … kg“), Menge steht in `details`. `rateWaterContent` erkennt zusätzlich „heather“ (englische Sorte); `normalize` (NFD) entfällt, da „heide“ keine Akzente hat.
- **`hiveName`** ist immer die Kopie (beim Anlegen, PUT mit Völkern und beim Abschluss aufgefrischt), nie der Live-Name – so verrät die Ernte nach einem Umzug des Volks keinen neuen Namen.
- **`until`** im Konflikt ist der Beginn des ersten freien Tags (Mitternacht Vereinszeitzone, als UTC-ISO), passend zu `withdrawal_until` im Bestandsbuch.
- **Konflikte zählen alle Behandlungen des Volks**, auch solche nach einem Umzug an einem Stand, den ein Helfer nicht sieht: Er sieht dann Mittelname und Datum einer Behandlung „seines“ Erntevolks. Für die Lebensmittelsicherheit habe ich Vollständigkeit vorgezogen; bitte bewerten.
- Abgeschlossene Ernte: `PUT`/`weight`/`finalize` `400`, `DELETE` `409` (Spec). Ein Volk mit gerundeter Menge 0 bekommt keine Aktion (getestet mit 0,1 kg auf 3+1 Waben).
- Version: Bau-Eingaben der Imkerei geändert → 2026.11.5, Pin entfernt; `mcptool_test.go` prüft die Modulversion hart (bestand schon) und wurde mitgezogen.

## Runde 2
Status: FERTIG
Commits: 2027f4d Merge branch 'main' into factory/imkerei-ernte-3a-i-c6e4; d7a68d8 imkerei: keep harvest finish and reopen to its apiary
Geändert:
- `modules/imkerei/internal/store/harvests.go` – `FinalizeHarvest` prüft in SQL (`EXISTS … hives.apiary_id <> harvests.apiary_id`) und lehnt umgezogene Völker mit `ErrUnknownHarvestHive` ab; Namens-Auffrischung nur `hive_id IN (SELECT id FROM hives WHERE apiary_id = ?)`; vor dem Anlegen werden alte `HARVEST`-Aktionen dieser Ernte an Völkern des Stands entfernt (Volk kommt nach Wiedereröffnen zurück → keine Doppelung); `ReopenHarvest` löscht nur Aktionen an Völkern des Erntestands.
- `modules/imkerei/internal/api/harvests.go` – Gewicht erst nach der `Set`/`Null`-Prüfung runden (Code-Review niedrig 2).
- `modules/imkerei/internal/api/harvests_test.go` – neuer `TestHarvestMovedHive`: Volk an zweiten Stand derselben Halterin umziehen und umbenennen; Helfer (EDITOR nur an A) schließt ab → 400 mit Text des unbekannten Volks, keine Aktion, `hiveName` unverändert; nach Rückkehr Abschluss, erneuter Umzug, Wiedereröffnen → Aktion am umgezogenen Volk bleibt, `hiveName` unverändert; Rückkehr und Abschluss → je Volk genau eine Aktion.
- `modules/imkerei/README.md` (Ernten: Ablauf, Völker, Konflikte) und `docs/datenschutz/imkerei.md` (Empfänger) – Verhalten bei Umzug und der Satz zu Wartezeit-Konflikten über Stände derselben Halterin.
Prüfungen: ./scripts/check – grün (# skipped 0)
Review-Punkte:
- Security 1 [mittel]: behoben. Entscheidung **ablehnen statt überspringen**: konsistent mit `POST`/`PUT`, die dasselbe Volk mit derselben `400` ablehnen; Überspringen würde die verteilte Menge des Volks still verlieren und eine Ernte als abgeschlossen melden, deren Verteilung nicht zu den Aktionen passt. Die Antwort ist dieselbe wie bei unbekannt/fremd, verrät also nichts über den neuen Stand. Reopen löscht nur Aktionen am Erntestand; die eines umgezogenen Volks bleibt als Verlauf an dessen neuem Stand.
- Security 2 [niedrig]: behoben (Satz in Datenschutz-Doku und README).
- Code 1 [niedrig]: durch denselben dokumentierten Satz bewusst bestätigt (Maintainer-Bestätigung laut Auftrag).
- Code 2 [niedrig]: behoben.
Hinweise für Reviewer: Eine nach Wiedereröffnen am neuen Stand verbliebene `HARVEST`-Aktion ist dort über `/api/actions` weiter `409` bei `PUT`/`DELETE` (gehört zur Ernte); sie verschwindet beim Löschen der Ernte nicht (FK `SET NULL`) und wird ersetzt, wenn das Volk zurückkommt und erneut abgeschlossen wird. Bitte prüfen, ob das als Verlauf so gewollt ist.

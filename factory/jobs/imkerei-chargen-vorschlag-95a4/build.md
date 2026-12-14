## Runde 1
Status: FERTIG
Commits: 006cc9d Imkerei: suggest stock lots in treatments, restore stock items
Geändert:
- `modules/imkerei/internal/store/inventory.go` – `UpdateStockItem`: Zurückholen (`archived:false`) eines archivierten Katalog-Postens ohne Mittel verknüpft wieder `catalogProduct` (ohne Wartezeit zu ändern), `itemFree` liefert danach `ErrStockItemTaken`/409; Katalog nicht mehr bekannt → bleibt ohne Mittel.
- `store/inventory_test.go` (`TestRestoreStockItem`), `api/inventory_test.go` (`TestRestoreCatalogItem`) – tabellengetrieben: zurückgeholt mit Mittel und `CONSUMPTION`, 409 bleibt archiviert, fremder Posten 404, Posten ohne Katalog bleibt ohne Mittel.
- `web/imkerei/src/components/treatment-lot-field.tsx` (neu) – Chargen-Vorschlag: nur mit `ownStock && useOnline()` und Mittel aus der Liste; `<select>` mit „Keine Charge“, Chargen „<Charge> · noch <Rest>[ · bis <Datum>]“, „Andere Charge eingeben …“ (Freitext, leer, Fokus); Regel `!value || known`; Hinweise „Im Lager: …“ / „Keine offene Charge im Lager.“ plus `lotMissing`.
- `components/treatment-fields.tsx`, `action-form.tsx`, `hive-actions.tsx`, `pages/hive-detail.tsx`, `pages/inspection-form.tsx` (3 Stellen), `pages/batch/batch-inspect.tsx` (BatchRun → HiveStep → InspectionForm) – neue Eigenschaft `ownStock` (`role === 'OWNER'`).
- `api/hooks.ts` – `useStockItems(includeArchived, enabled = true)`, `useOwnTreatmentProducts(enabled = true)`, neu `useRestoreStockItem` (invalidiert per `onSettled`, also auch nach 409); `invalidateActions`, `invalidateInspections`, `invalidateSaved` machen jetzt auch `['inventory']` ungültig (siehe Hinweise).
- `pages/inventory/stock-restore-dialog.tsx` (neu), `stock-item-card.tsx`, `inventory-page.tsx` – „Zurückholen“ auf archivierten Karten (Recht schreiben, ohne Netz aus mit „Lager nur mit Netz“), Katalog: Bestätigung + `PATCH {archived:false}`, sonst Wahl „Mittel“ (vorbelegt gleichen Namens) + `treatmentProductId`; 409-Text im Dialog.
- `components/confirm-dialog.tsx` – optionale `tone` (`'default'` für nicht zerstörendes Bestätigen, Standard bleibt destructive).
- `lib/stock-units.ts` – `useStockQuantity`/`formatDay` aus `stock-item-card.tsx` hierher verschoben, damit `components/` nicht aus `pages/` importiert.
- `types/inventory.ts` – `StockItemChange.treatmentProductId`.
- `test/fake-server.ts` – PATCH `archived:false` wie das Modul (Katalog verknüpft neu, 409 bei belegtem Mittel), `treatmentProductId` bei Katalog-Posten 400.
- `treatment-lots.test.tsx` (neu), `inventory.test.tsx` – Kriterien 1–7.
- `web/topbar/src/nav-icons.ts` – Symbol `drop` (Material Icons „water_drop“, Pfad unverändert aus `google/material-design-icons` `src/social/water_drop/materialicons/24px.svg`, Apache 2.0, NOTICE deckt NAV_ICONS bereits ab); `nav.test.ts` – `drop` zeichnet sich, und `sdk/nav.md` nennt genau den Satz von `NAV_ICONS`; `vite.config.ts` – nur im Testmodus `server.fs.allow` für die Repo-Wurzel, damit der Test `sdk/nav.md` lesen darf.
- `sdk/nav.md` – `drop` in der Liste; `lib/nav.ts`, `nav.test.ts`, `app-nav.test.tsx` – `/feed-types` nutzt `drop`.
- `locales/de.json`, `en.json` – neue Texte de+en.
- `modules/imkerei/README.md` – Einleitung, `/inventory` (Zurückholen), Behandlung (Abschnitt Chargen-Vorschlag), Lager (Zurückholen verknüpft wieder).
- `web/e2e/flows/imkerei/lager.spec.ts`, `docs/browserpruefung.md` – Ablauf laut Kriterium 11 erweitert.
Prüfungen: ./scripts/check – grün (Go, Typen, vitest: imkerei 1034, topbar 123, app 858, chat 146, ui 42; keine sporadischen Fehler). `./scripts/browsercheck --flow imkerei/lager` grün (4/4, 0 Befunde); danach alle Abläufe `./scripts/browsercheck` grün: 60 Läufe (15 Abläufe × 4 Projekte), 0 Befunde, Exit 0 (`.cache/browsercheck/20261103T151013Z`). Hinweise (kein Fehler) wie bisher: axe ungeprüft, Ziele < 48 px mobil.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung Kriterium 5:** Der Behandlungsdialog speichert ohne Netz nicht (bestehend: „Behandlungen nur mit Netz.“, im Durchsichtformular blockiert jede neue/geänderte Behandlung die Warteschlange). „Wie bisher in die Warteschlange, mit der eingegebenen Charge“ gibt es also nur für unveränderte Behandlungen. Der Test prüft daher: Durchsicht bearbeiten ohne Netz → Behandlungsdialog mit Textfeld und gespeicherter Charge, keine Lager-Abfrage, kein Hinweis → übernehmen → Speichern geht in die Warteschlange, `actions` fehlt (die Charge bleibt gespeichert). Zusätzlich: Netz fällt bei offener Auswahl weg → Textfeld mit der gewählten Charge. An der Offline-Regel für Behandlungen habe ich nichts geändert.
- **Zusätzliche Invalidierung:** Die Browserprüfung zeigte, dass nach einer Behandlung Verlauf, Bestand und Chargen-Rest bis zu 10 s (staleTime) veraltet waren – mit dem Vorschlag hätte der nächste Dialog falsche Reste gezeigt. Deshalb invalidieren Aktionen, Durchsichten und Warteschlangen-Läufe nun auch `['inventory']` (nur aktive Abfragen laden neu; deaktivierte, z. B. bei Helfern/ohne Netz, nicht). Test im ersten Fall von `treatment-lots.test.tsx`.
- **Browserablauf:** Die Korrektur „Abgang 100 ml“ trägt jetzt die Charge AB12, sonst wäre der Rest der Charge 1,1 l statt der in der Spec verlangten „1 l“. Für `desktop-dunkel` (VarroMed) heißt ein eingebautes Mittel genauso wie das Katalog-Mittel; der Ablauf wählt deshalb die Option aus der Gruppe „Eigene“ per Wert.
- Leere Option „Keine Charge“ im `<select>`: nötig, weil der Wert leer sein darf (Speichern ohne Charge bleibt möglich) und ein natives `<select>` sonst die erste Charge anzeigen würde, ohne dass sie gewählt ist.
- „Stand noch nicht geladen“ (Kriterium 4): Auf allen Seiten gibt es den Dialog erst mit bekannter Rolle; `ownStock` ist `apiary?.role === 'OWNER'`, der Test prüft EDITOR (Dialog, Mittel des Halters und eigenes), VIEWER und fehlgeschlagenes Laden des Stands mit 0 Lager-Requests.
- Restore eines Katalog-Postens, dessen Katalogeintrag inzwischen fehlt: Er kommt zurück, bleibt aber ohne Mittel (kein Fehler, Stabilität vor Vollständigkeit).

## Runde 2
Status: FERTIG
Commits: eacac82 Imkerei: align lot texts, explain disabled restore
Geändert:
- `web/imkerei/src/locales/de.json`, `en.json` – leere Chargen-Option „Ohne Charge“ / „Without a lot number“ passend zum Hinweis „Ohne Charge fehlt sie im Bestandsbuch.“; neuer Hinweis `inventory.field.productRequired` („Zum Zurückholen ein Mittel wählen.“ / „Choose a product to restore the item.“).
- `web/imkerei/src/pages/inventory/stock-restore-dialog.tsx` – `Field` zeigt den Hinweis (per `aria-describedby`), solange kein Mittel gewählt und Bestätigen deshalb aus ist.
- `web/imkerei/src/pages/hive-detail.tsx` – `<HiveActions>` ein Attribut je Zeile.
- `modules/imkerei/internal/store/inventory.go` – lokale Variable `id` → `productID`, kein Überschatten des Posten-Parameters.
- `web/imkerei/src/treatment-lots.test.tsx` – erwarteter Optionstext angepasst; `web/imkerei/src/inventory.test.tsx` – neuer Test: ohne Mittel ist „Zurückholen“ aus, Hinweis am Feld, nach Wahl weg und Knopf an.
Prüfungen: ./scripts/check – grün (beim ersten Lauf, kein Wiederholen nötig); ./scripts/browsercheck --flow imkerei/lager – Exit 0.
Review-Punkte:
- UX 1 (Texte „Keine Charge“/Hinweis abstimmen) – behoben.
- UX 2 (Hinweis bei deaktiviertem Zurückholen) – behoben, mit Test.
- Code 1 (JSX-Umbruch HiveActions) – behoben.
- Code 2 (`id` überschattet Parameter) – behoben.
Hinweise für Reviewer: reine Text-/Formatrunde, kein Verhaltenswechsel außer dem zusätzlichen Hinweistext im Zurückholen-Dialog.

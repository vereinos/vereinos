## Runde 1
Status: FERTIG
Commits: 399f01b imkerei: exact quantities, treatment hints, records doc
Geändert:
- `modules/imkerei/internal/api/treatments.go`: Sonderfall `ErrBuiltinProduct` in `deleteProduct` entfernt (und nicht mehr gebrauchter Import `errors`).
- `modules/imkerei/internal/api/apiaries.go`: `fail()` antwortet für Ändern und Löschen `403` „Built-in products cannot be changed“.
- `modules/imkerei/internal/api/treatments_test.go`: PUT und DELETE eines eingebauten Mittels erwarten dieselbe Meldung.
- `modules/imkerei/internal/store/feeding.go`: `resolveFeeding` setzt am Ende `d := DeriveFeeding(f); a.Feeding = &d`, statt den Zeiger früh zu setzen.
- `modules/imkerei/internal/store/treatments.go` (+ `_test.go`): `ShownTreatmentQuantity` rechnet `l` wie `L` um; Tabellenfälle `0.5 l → 500 ml`, `2.5 l → 2.5 L`, `2.5 L → 2.5 L` (`2.5 ml → 3 ml` gab es schon).
- `modules/imkerei/internal/api/treatment_quantity_test.go`: Fall „litres“ jetzt `1.234 l → 1.23 L`, neu `2.5 l → 2.5 L` und `0.5 l → 500 ml`; geprüft werden `unit:"L"` und `enteredUnit:"l"`, gespeichert bleibt `l`.
- `modules/imkerei/internal/api/inventory_test.go`: neuer `TestStockQuantityBound` (Erwerb `1e9` → 201, `1e9+1` → 400; Korrektur `-1e9` → 201, `±(1e9+1)` → 400; `minQuantity` `1e9` → 200, `1e9+1` → 400). Kein Fehler gefunden, Code unverändert.
- `modules/imkerei/cmd/imkerei-places/main.go`: Typen `adminKey{country, admin1}`, `districtKey{adminKey, admin2, admin3}`, `geonameID`; `regionNames map[adminKey]string`, `localNames map[geonameID]string`, Kommentare nennen den Schlüssel. Ausgabe mit dem alten Programm verglichen: `places.tsv.gz` und `SOURCE` aus den Test-Eingaben byte-gleich (`cmp`).
- `web/imkerei/src/lib/format.ts`: neuer `numberText(n, lang)` (ungerundet, ohne Gruppierung); `lib/stock-units.ts` `quantityText` nutzt ihn.
- `web/imkerei/src/components/action-form.tsx`, `treatment-fields.tsx`: Futtermenge, Rähmchenzahl und Dosis über `numberText`; `treatmentDefaults(d, lang)`; Hinweis „Wartezeit unbekannt …“ bei „Anderes Mittel“ am Mittel-Feld; Hinweis „Ohne Charge fehlt sie im Bestandsbuch.“ an der Charge, wenn ein Mittel gewählt und die Charge leer ist (nur Hinweis).
- `web/imkerei/src/pages/feed-types.tsx`, `treatment-products.tsx`: Dichte/Zuckergehalt über `numberText` statt `maximumFractionDigits: 3`.
- `web/imkerei/src/lib/actions.ts`: `actionSummary` zeigt bei `TREATMENT` `enteredQuantity`/`enteredUnit` (bis 3 Nachkommastellen), sonst `quantity`/`unit`.
- `web/imkerei/src/pages/inventory/stock-item-dialog.tsx`: sichtbares Label „Einheit des Mindestbestands“ statt „Einheit“ + `aria-label`; das Feldpaar steht auf dem Handy untereinander (`medium:grid-cols-2`), weil das lange Label in der `auto`-Spalte das Mengenfeld zu schmal gemacht hätte.
- `web/imkerei/src/locales/de.json`, `en.json`: `actionForm.treatment.withdrawalUnknown`, `actionForm.treatment.lotMissing`.
- `web/imkerei/src/test/fake-server.ts`: `shownTreatmentQuantity` wie der Server auch für `l`.
- Tests: neu `web/imkerei/src/quantities.test.tsx` (Akzeptanz 4 Vitest-Teil, 6 de/en, 8, 9, 10); `lib/actions.test.ts` (7); angepasst `treatments.test.tsx` (Liste zeigt 2,5 ml, Feld „2,5“), `boxes-actions.test.tsx` („2,5“), `inventory.test.tsx` (`minUnit` über das Label), `edit-offline.test.tsx` (nur `treatmentDefaults(…, 'en')`).
- `web/e2e/flows/imkerei/behandlungen.spec.ts`: Liste „2,5 ml …“, Feld „2,5“, Charge-Hinweis erscheint und verschwindet, Hinweis „Wartezeit unbekannt“ bei „Anderes Mittel“.
- `modules/imkerei/README.md`: Überschrift 2d-iii, „(dieser Stand)“ gestrichen, „Seit 1c-ii-e (nach 1d-i umgesetzt)“, Behandlungs-Abschnitt der Oberfläche (Hinweise, Felder in der Sprache der Seite, Liste wie eingegeben, Sonderfälle der Warteschlange als akzeptiert nach Offline-Entscheidungen 2026-11-02/03), Ausgabe `l` wie `L`, `403`-Meldung, Label des Mindestbestands, Verweis auf das Verarbeitungsverzeichnis unter „Datenarten“.
- `docs/datenschutz/imkerei.md` (neu): Verarbeitungsverzeichnis nach dem Aufbau von `chat.md`, nur Fakten aus dem README.

Prüfungen: ./scripts/check – grün (erster Lauf rot durch einen sporadischen, nicht berührten Test `src/batch.test.tsx > a hive that moved away (hive null) cannot be saved, only left out` – „expected 'Umgezogenes Volk' to be 'Volk 2'“; Wiederholung grün, auch zuvor ein Einzellauf aller Vitest-Tests grün). `./scripts/browsercheck` – grün (Exit 0, alle Abläufe in 4 Projekten, Bericht `.cache/browsercheck/sammel` im Worktree; Hinweise wie bisher: axe ungeprüft, Ziele < 48 px mobil).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Die Spec nennt `PATCH` für eingebaute Mittel; die Route ist `PUT /api/treatment-products/{id}` (es gibt kein PATCH), getestet ist PUT.
- Die Liste zeigt eine Menge mit `enteredQuantity` mit Tausendertrennung wie andere Anzeigen (`1.500 ml`), das Feld ohne (`1500`).
- Der Charge-Hinweis gilt für jedes gewählte Mittel einschließlich „Anderes Mittel“ (das Bestandsbuch braucht die Charge unabhängig vom Katalog).
- `MinimumFields` wird auch im Bearbeiten-Dialog benutzt; dort steht das neue Label ebenfalls.
- Ein unverändert gespeicherter Behandlungsdialog schickt wie bisher (`toActionInput`) `quantity` gleich der eingegebenen Menge (2,5), nicht die gerundete Anzeige.

## Runde 2
Status: FERTIG
Commits: b9fc168 docs: complete imkerei records entry (erase, browser, tombstones)
Geändert:
- `docs/datenschutz/imkerei.md`: Löschung sperrt „Erwerb, Korrekturen und Behandlungen (Verbrauch folgt seiner Behandlung)“; Zeile Bestandsbuch nennt, dass Verbrauch seiner Behandlung folgt und was gesperrt wird; neue Zeile „Browser“ für Cache `imkerei-<build>` des Service Workers und `sessionStorage` `imkerei.sign-in` (Fristen aus README-Zeile „Browser“); Grabsteine „früher mit dem Stand oder `/vos/erase`“. Alles aus README `Datenarten` (`stock_movements`, `inspection_deletions`, `Browser`).
Prüfungen: ./scripts/check – grün (erster Lauf)
Review-Punkte:
- security-1 Nr. 1 (Löschung/Verbrauch): behoben.
- security-1 Nr. 2 (Browser-Speicher): behoben, eigene Zeile statt Verweis.
- security-1 Nr. 3 (Grabsteine): behoben.
- code-1, ui-1, ux-1: Urteil OK, laut Auftrag nur die Security-Befunde in dieser Runde.
Hinweise für Reviewer: Nur Doku geändert, kein Code; browsercheck nicht erneut gelaufen.

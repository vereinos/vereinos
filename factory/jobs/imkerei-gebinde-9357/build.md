## Runde 1
Status: FERTIG
Commits: 565097f imkerei: containers instead of jar types, up to 40 kg (vorher `git merge main`, fast-forward auf 56a36af mit Imkerei 2026.11.13)
Geändert:
- `modules/imkerei/internal/store/migrations/0016_containers.sql` – Neuanlage `jar_types` (12-Schritte-Verfahren), `kind` mit CHECK, Füllgewicht 10–40000, Kommentar „jar type = container (Gebinde)“
- `modules/imkerei/internal/store/store.go` – `migrateOne`: feste Verbindung (`db.Conn`), `foreign_keys=OFF` vor BEGIN, `foreign_key_check` vor COMMIT (Fehler nennt nur Tabellen, keine Werte), `foreign_keys=ON` per `defer` mit eigenem Kontext und Nachprüfung; schlägt das fehl, wird die Verbindung verworfen (`driver.ErrBadConn`) und ein Fehler gemeldet
- `internal/store/honey.go` – `JarType.Kind`, Konstanten `KindJar…KindOther`, `Kinds`; Lesen/Anlegen (leer → jar)/Ändern (auch bei `inUse`); Fehlermeldungen „container“
- `internal/api/honey.go` – `maxFillWeightG = 40000`, `kind` in Antwort/POST/PATCH, Vorgabe jar, unbekannt/null → 400
- `internal/api/vos.go` – Export `jarTypes[].kind`; Verzeichnistexte (records) auf Gebinde/Stück
- `internal/api/apiaries.go`, `internal/store/inventory.go` – Meldung „part of a container“
- `internal/ui/honeylabels.go` – `netQuantity` (g bzw. kg, max. 3 Nachkommastellen, Dezimalzeichen je Sprache), Kommentar R2 freigegeben
- `internal/ui/honeytrace.go` – Spalten „Gebinde“/„Stück“ (en „Container“/„Items“)
- Tests: `internal/store/containers_test.go` (AK1 Migration mit Daten, CHECK 40000/40001/9/barrel; AK2 Rücknahme bei FK-Verletzung, `user_version` 15, `foreign_keys` 1), `internal/api/containers_test.go` (AK3–AK6), `internal/ui/honeylabels_test.go` (AK7, tabellengetrieben), `store_test.go` (16 Migrationen), `mcptool_test.go` (Version)
- `module.json` – 2026.11.14; `packaging/module-images.json` war schon `{}` (kein imkerei-Pin)
- Oberfläche: `types/honey.ts` (`CONTAINER_KINDS`, `kind`, 40000), `lib/honey.ts` (`formatFillWeight`, `defaultLabelFormat`), `pages/honey/jar-types.tsx` (Gebindeart zuerst, Gewicht in g/kg wie im Lager über `toBaseQuantity`, Liste „Eimer · 12 kg“), `filling-dialog.tsx` (Option mit g/kg), `labels-dialog.tsx` (105x74 für Eimer/Hobbock, sonst gespeichertes Format; Anzahl = Stückzahl), `lib/api.ts` (Kommentare), `test/fake-server.ts` (kind, Grenzen, Meldungen)
- i18n de/en: Glasart → Gebinde, Gläser → Stück, Gebindearten, „Lagerbehälter (optional)“, Einführungstext laut Spec; Test in `i18n.test.tsx` (kein „Glasart“ in de, kein „jar type(s)“ in en; gleiche Schlüssel prüft der bestehende Test)
- vitest: `honey.test.tsx` (AK8: Eimer 12 kg → `{kind:"bucket", fillWeightG:12000}`, Liste „Eimer · 12 kg“, Hobbock → 105×74, Glas → gespeichertes Format, Art eines benutzten Gebindes änderbar), `lib/honey.test.ts`
- `web/e2e/flows/imkerei/honig.spec.ts` – Gebindeart, Hobbock 25 kg in kg, neue Listenzeile
- Doku: `modules/imkerei/README.md`, `docs/datenschutz/imkerei.md`, `docs/konzept-imkerei-etappe3.md` (Gebinde, Lagerbehälter, Etikett-Hinweis nur noch R1 und R3)
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --flow honig – Exit 0 (4 Tests bestanden), --flow lager – Exit 0 (4 Tests bestanden)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Migrationslauf: Alle Migrationen (auch 0001–0015) laufen jetzt mit Fremdschlüsseln aus; keine von ihnen enthält DML, die sich auf Kaskaden verlässt (geprüft per grep auf DELETE/UPDATE/INSERT/DROP).
- `kind` steht in der neuen Tabelle als letzte Spalte (wie ein ADD COLUMN), damit positionale INSERTs in Tests von 3d/3e nicht brechen.
- Die Gebindeart der Etiketten-Vorbelegung kommt aus `useJarTypes()` (keine neue JSON-Feld an der Abfüllung); bis die Liste geladen ist, gilt das gespeicherte Format, eine eigene Wahl bleibt bis zum Wechsel der Abfüllung.
- Lose-Meldungen („once jars were filled“ bei Losnummer/Sorte) habe ich nicht umbenannt, weil sie Chargen betreffen und der Oberfläche als feste Schlüssel dienen; die en-Texte dazu sagen jetzt „fill“ ohne „jars“.
- en „jars_one/other“ → „{{quantity}} item/items“ (Spec erlaubt pcs/items).

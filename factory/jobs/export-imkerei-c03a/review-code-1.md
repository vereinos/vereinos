# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (Vorgabe für diese Runde); laut build.md zuletzt grün, inkl. `./scripts/browsercheck --core` (44/44)

## Befunde
(keine)

## Anmerkungen (nicht befundrelevant)
- Die beiden Abweichungen aus den Hinweisen (Aufbau des `--core`-Laufs mit Volume/zwei Starts; 502 `module_unavailable` greift nur beim eigentlichen Download, nicht bei `/check`) sind nachvollziehbar begründet und ändern das Produkt nicht; sauber in `docs/browserpruefung.md` bzw. `docs/export.md` festgehalten.
- Der Cursor-Fallback auf die Volk-ID bei Namen > 256 Zeichen base64url ist im Store (`exportKey`, `encodeCursor`) klar kommentiert und durch `TestHiveExportCursor` (inkl. gelöschtem Volk und fremdem Actor) abgedeckt.
- Stichprobe gegen die Akzeptanzkriterien der Spec: Manifest (`module.json`), Store (`HiveExport`, Zugriff/Paging/Spalten/Cursor-Tests), API-Handler (`clubexport.go`, Vertragstest `conformtest.ClubExport`, Fehlercodes, Seitengröße mit Fake-Store, kein Query-Logging), Kern (`/kinds` mit `module_name`), Oberfläche (`club-export.ts`/`admin-export.tsx`, Arten aus `/kinds`, Rückfallsprache, `personal`-Hinweis, 502-Text, Wiederherstellen nur bei gelisteter Art) decken die Punkte 1–8 der Spec ab; Tests prüfen Verhalten (sichtbare Zeilen, Fehlercodes, UI-Text), nicht Implementierungsdetails.
- Keine unnötigen Abhängigkeiten; Store/Handler bleiben in der Standardbibliothek; Modul spricht weiterhin nur über `sdk/`.
- Ressourcen: Seiten sind auf 500 Zeilen/≈3 MiB begrenzt, kein Polling, Keyset-Paging statt Offset.

Urteil: OK

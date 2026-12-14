# Code-Review Runde 2
Prüfungen: ./scripts/check – laut Builder grün (3. Lauf; zwei frühere Rotläufe nur durch Last, fremde Dateien). Selbst ausgeführt und grün: `./scripts/go-run go test -count=1 ./modules/imkerei/internal/api/` (ok) und `vitest web/imkerei src/datev.test.tsx --testTimeout=60000` (10/10). Gewertet als grün.

## Befunde
1. [niedrig] web/imkerei/src/lib/api.ts:158 – `requestFile` hat keine eigenen Tests (nur indirekt über datev.test.tsx: Dateiname, Fehlerfälle, ohne Netz). 401-Pfad und Fallback-Dateiname sind ungetestet. → optional ergänzen, kein Blocker.
2. [niedrig] web/imkerei/src/lib/api.ts:164 – `saveFile` ist in jsdom nur über den Download-Test abgedeckt; Blob-URL wird per `setTimeout(0)` widerrufen, das ist für die Browser üblich und vom e2e-Ablauf (`waitForEvent('download')`) abgedeckt. Kein Mangel.

Geprüft ohne Mangel:
- `requestFile`: gleiche Fehler wie `request` (Netz → ApiError(0), 401 → Anmeldung, sonst Status + JSON-Body); Dateiname aus Content-Disposition mit Fallback; keine Ressourcenlecks.
- `datev.go`: 400 bei unbekanntem Steuersatz trägt `receipts` (nur Belegnummern der eigenen Verkäufe), `message`/`error` bleiben erhalten; Test prüft die Liste. `X-Imkerei-Skipped` wird gesetzt und von `useDatevExport` gelesen (gleicher Ursprung, kein CORS nötig); Zahl wird robust geparst.
- `datevErrorText` übernimmt nie Servertext, nur `receipts`; 0/403 gehen über bestehende Verkaufs-Texte; sonst allgemeiner Satz.
- `DatevExport`: Knopf während Laden gesperrt, offline deaktiviert mit Grund, Meldungen in Statusbereich/Alert, Ungeprüft-Hinweis erst nach Laden der Einstellungen, Download bleibt möglich; `key` je Zeitraum setzt Meldungen zurück. Zählung aus der Liste (Grenze 1000) entfällt.
- Rahmenwechsel-Dialog über vorhandenen `ConfirmDialog`; Abbrechen behält Rahmen und Eingaben, Verlust ungespeicherter Eingaben wird genannt; Tests decken Rückfrage/Abbrechen/Eingaben/Bestätigen ab.
- Tests prüfen Verhalten (Dateiname/Inhalt/Zeitraum, Zähler aus Header, Link, drei Fehlerfälle, ohne Netz, Abschnitt nur bei gewerblich). Keine neue Abhängigkeit, kein toter Code erkennbar. Merge d5ff79c konfliktfrei.
- Spec-Abweichung (SKR04 4184/ SKR03 8192) bereits in Runde 1 akzeptiert.

Urteil: OK

# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- `GET /api/departments` (`modules/finanzen/internal/api/server.go:186`, `categories.go:157`): steht in der Routentabelle mit `RightSetup`, läuft also durch dieselbe Sitzungs- und Rechteprüfung wie alle `/api`-Routen. `TestDepartments` belegt 401 ohne Sitzung, 403 für nur `lesen` und für `buchen`+`abschliessen`, 200 mit `einrichten`.
- Antwort: nur `id` und `name` (`coredir.Department` mit genau zwei Feldern; Schlüssel, Eltern und Beitragsarten verwirft schon der JSON-Decoder). Der Test prüft, dass jedes Objekt genau zwei Schlüssel hat.
- Nichts gespeichert, nichts geloggt: Der Handler schreibt keinen Prüfeintrag (Test: `audit_log` leer). Den Fehler des Kerns gibt er nicht weiter, sondern `errCoreUnavailable`, also `503 core_unavailable` ohne Interna. Laut Test steht im Log weder ein Name noch eine Kennung.
- Kern-Aufruf: `context.WithTimeout(coreCheckLimit)` (10 s), Antwort mit `io.LimitReader(maxBody)` begrenzt, Fehler-Body auf 4 KiB verworfen. Ohne `Directory` und bei 403/500 vom Kern antwortet der Handler mit 503.
- Modulgrenze: Kern nur über `coredir` (`/api/v1/module/departments`, Client-Credentials). `core.departments.read` stand schon im Manifest, kein neues Recht. Kein Zugriff auf Kern-Pakete, Docker oder fremde DB.
- Rechte der drei Seiten: Alle schreibenden Routen (`PUT /api/settings`, `POST /api/years`, Konten, Anfangsbestand, Kategorien, Vorlage, Kostenstellen) verlangen serverseitig schon `RightSetup`. `SetupOnly` blendet in der Oberfläche nur aus. Die Lese-Routen bleiben bei `finanzen.lesen` wie bisher.
- Eingaben im Frontend: IDs in Pfaden mit `encodeURIComponent`, das Jahr ist eine Zahl. Abteilungsnamen werden als React-Text gerendert, kein `dangerouslySetInnerHTML`, kein `localStorage`/`sessionStorage`, kein direktes `fetch` außerhalb von `lib/api.ts`. `useDepartments` mit `gcTime: 0`, die Namen bleiben also nicht im Query-Cache.
- Härtung: `/api` antwortet weiter mit `Cache-Control: no-store`, `nosniff` und `no-referrer` (bestehender Wrapper). Neue SPA-Pfade liefern die Shell mit CSP (`webui_test.go` `TestCSP` ergänzt).
- DSGVO: keine neue Datenart, keine neue Frist. `department_directory` ist in `records.go` und `docs/datenschutz/finanzen.md` um die Weitergabe der Namen an die Oberfläche (nur mit `finanzen.einrichten`, nur im Arbeitsspeicher) ergänzt, die TOMs passend. `iban_last4` wird nur maskiert angezeigt, eine volle IBAN wird nicht abgefragt.
- Lieferkette: keine neuen Abhängigkeiten (weder `go.mod` noch `package.json` geändert).
- `go test ./modules/finanzen/...` grün.
Urteil: OK

# Security-Review Runde 1

Geprüft: Commit f1446340 im Verzeichnis `/home/[geschwärzt]/vereinos/.worktrees/beitraege-glaeubigername-vorbelegen-fcf0`.

Befehle (alle dort, nur lesend):
- `git diff main...HEAD` (und `--stat`, auch auf `go.mod`, `go.sum`, `package.json`, `pnpm-lock.yaml`: leer)
- `./scripts/go-run go test -count=1 ./modules/beitraege/internal/coredir/ ./modules/beitraege/internal/api/ ./modules/beitraege/internal/sepa/ ./modules/beitraege/internal/store/`: alle `ok`
- `./scripts/go-run go vet ./modules/beitraege/...`: ohne Ausgabe
- `grep` nach `dangerouslySetInnerHTML` in `web/beitraege/src`: nur im Test, der es verbietet

## Befunde
Keine.

## Ohne Befund geprüft
- **Zugriff:** `GET /api/settings/core-club` steht in `routes()` mit `RightSetup` (`beitraege.einrichten`) und läuft damit über dieselbe Prüfung der Sitzung und Rechte auf dem Server wie die anderen Routen. `TestCoreClubRight` prüft `403` ohne das Recht, und dass dann gar kein Abruf am Kern erfolgt (`ClubCalls() == 0`). `TestRoles` hat die Route aufgenommen. Die Route hat keine Parameter, also auch keine IDOR-Fläche. Die Antwort enthält nur den öffentlichen Vereinsnamen.
- **Modulgrenze:** Abruf nur über `coredir.get` gegen `VOS_CORE_URL` + `/api/v1/module/club` (vos-club.v1) mit Basic-Auth des Moduls. Kein Import von Kern-Paketen, kein Docker- oder DB-Zugriff. Kein neuer Eintrag unter `permissions` (Entscheidung laut Spec).
- **Kern-Fehler, Hängen, Panik:** `context.WithTimeout(ctx, ClubTimeout=2s)` auf dem Request-Kontext. Rumpf begrenzt durch `maxBody` (`LimitReader`). Nicht-200 (auch 500 nach einer Panik im Kern), 404, ungültiges JSON, `name` fehlt oder `null`, ungültiges UTF-8 und mehr als 100 Zeichen ergeben `""` und damit `200 {"name":null,"fits":false}`. Nur ein Abruf gleichzeitig (`fetching`), danach eine Pause ab Ende des Abrufs, sodass ein ausgefallener Kern nicht mit Anfragen überflutet wird. Bricht der Aufrufer ab, gibt es weder Pause noch Warnung. `GET /api/settings` ist unverändert und ruft den Kern nicht ab.
- **Log:** Name nie im Log. Die Warnung schreibt nur `err` (`statusError`/`transportError` mit Pfad, Status oder Transportfehler ohne URL, Dekodierfehler ohne Rumpf). 404 kommt nur als Debug-Log, Warnungen höchstens alle 10 min. Die Tests (`noName` in `club_test.go`, Log-Prüfung in `TestCoreClub`) bestätigen das. Ohne Logger wird `slog.DiscardHandler` verwendet. Kein Geheimnis im Log.
- **SEPA-Zeichen:** `fits` wird im Server berechnet als `store.ValidCreditorName` (1–70, keine Steuer- und Formatzeichen, auch kein Bidi-Override, siehe Testfall „format character“) und `sepa.Fits` (jedes Zeichen in `IsBasicLatin`, Leerraum oder `replacements`, Länge nach `Text` höchstens 70). Tab oder Zeilenumbruch nimmt `Fits` zwar an, `ValidCreditorName` lehnt sie aber ab. Die Länge in Bytes ist gleich der Zeichenzahl, weil `Text` nur ASCII ausgibt. Der Wert von `fits` steuert nur die Vorbelegung. Gespeichert wird weiterhin nur über `PUT /api/settings/creditor` mit `Validate`, und in die Datei kommt alles nur über `sepa.Text`. Beides ist unverändert, auf diesem Weg gelangen also keine neuen Zeichen in die SEPA-Datei.
- **Kein automatisches Überschreiben:** Die Vorbelegung setzt nur den Entwurf im Browser, und nur wenn kein Gläubiger gespeichert ist und das Feld leer ist. „Übernehmen“ öffnet nur das Formular, mit leerer IBAN, und sendet keinen Request. Der Server speichert den Kern-Namen nicht (er liegt nur im Speicher, höchstens 60 s).
- **Ausgabe:** Der Kern-Name wird in React als Text und über die i18n-Interpolation ausgegeben, nicht als HTML. `dangerouslySetInnerHTML` und Ähnliches sind per Test verboten. Die Antwort geht über `writeJSON`.
- **DSGVO:** Der Vereinsname ist nicht personenbezogen, und es gibt keine neue Datenart. Daher ändert sich bei `/vos/export` und `/vos/erase` nichts. Im Browser gibt es keine Persistenz (kein Persister im Query-Cache).
- **Lieferkette:** keine neuen Abhängigkeiten (Go oder npm).
- **Härtung:** Fehler gehen nicht an den Client, die Antwort ist immer `200` mit festem Schema. Header und Container sind unverändert.

Urteil: OK

# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Keine neue Datenart im Browser: `minimalHive` (`web/imkerei/src/lib/offline.ts`) kopiert nur `id`, `name`, `status`, `apiaryId`, `inspectionType`, dazu eine leere Bewertung und `offlineAt`. Es gibt kein Spread mehr auf das gespeicherte Objekt. Der Test mit `notes: 'nie'` und `boxes` im Schnappschuss belegt, dass beides nicht durchkommt. `offlineHives` liest nur den bestehenden `hives:<apiaryId>`. Der Diff hat keinen neuen `putSnapshot`, `saveHives`, `localStorage` und keine neue IndexedDB-Version.
- Kontobindung: Die neue Stand-Seite schreibt Schnappschüsse nur über das bestehende `useKeepHives`. Das läuft mit `readAs`/`keepAs` und `X-Imkerei-Account`, und `saveHives` prüft `ownStore()`. Neue Befehle (`inspection.create` aus dem Formular, `quickCheck.create` am Volk) gehen über das unveränderte `useSubmit` → `queued` → `enqueue`. Gesendet wird nur über `lib/sync.ts` mit dem gebundenen Konto (Abbruch bei fremdem `meta.account`, 412 → `wrongAccount`). Der Diff baut keinen eigenen Sendeweg am Gate vorbei.
- Minimales Volk nie unter `keys.hive`: Die Volk-Seite und `InspectionCreatePage` lesen `keys.formHive` (`['hives', id, 'form']`). Bearbeiten, Zargen und Ableger lesen weiter `useHive`/`keys.hive`. `useReplaceBoxes` setzt `keys.hive` nur mit der Server-Antwort. `fromStore` erkennt `offlineAt` und macht den Eintrag sofort veraltet. AK 7 ist getestet (Bearbeiten-Seite offline zeigt die Fehleransicht). `orOffline` gibt bei Status 0 höchstens den Speicherinhalt desselben `formHive`-Schlüssels zurück.
- `/vos/records` (`modules/imkerei/internal/api/vos.go`): Bei `offline-queue` wurden nur Zweck und Kategorien de/en ergänzt (Durchsicht am Volk mit Aktionen und Notizen, Volk-Seite). Löschfrist, Rechtsgrundlage und Speicherort sind unverändert und passen weiter (14 Tage Einträge, 7 Tage Schnappschüsse, Löschen bei Kontowechsel). Der Datenarten-Text im README passt dazu.
- Zugriff: Die Rolle aus dem Schnappschuss steuert nur Knöpfe (`editHives(apiary?.role)`, ohne Stand keine Knöpfe). Die Rechte prüft der Server beim Abgleich. Am Backend gibt es keine Änderung, also auch keinen neuen Endpunkt und keine IDOR-Fläche.
- Eingaben/Injection: Router-State ist nur ein Boolean. Volksnamen werden als React-Text gerendert (kein `dangerouslySetInnerHTML`). Links bauen sich aus Server-IDs aus dem eigenen Schnappschuss. Das Limit von 200 Einträgen in der Warteschlange gilt weiter.
- Kein `console.*` und keine `id` in Anzeige oder Log. Keine neuen Abhängigkeiten (`package.json`, Lockfile, `go.mod` unverändert). Modulgrenzen eingehalten (nur `web/imkerei`, Doku und Texte in `vos.go`).
- `offlineHiveById` sucht ohne Grenze von 20 in allen `hives:*`. Die Menge bleibt durch `saveApiaries` (nur gelistete Stände) und die Frist von 7 Tagen begrenzt. Daraus entsteht kein Sicherheitsproblem.
- Tests: `vitest run src/hive-offline.test.tsx src/flows.test.tsx` mit 29/29 grün.

Urteil: OK

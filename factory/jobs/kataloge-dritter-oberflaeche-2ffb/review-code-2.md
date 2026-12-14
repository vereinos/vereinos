# Code-Review Runde 2
Prüfungen: ./scripts/check – laut Auftrag nicht ausgeführt; build.md meldet Exit 0 grün, Protokoll `WT/.cache/check-r2.log` liegt vor und endet mit „✓ all checks passed“ (58/58 Go-Tests im letzten Paket, kein Fail/Skip).

## Befunde

Keine Befunde bei Korrektheit, Tests, Einfachheit, Stabilität, Ressourcen oder Konventionen.

Im Einzelnen geprüft:

- `installFromManifest` (`core/internal/supervisor/supervisor.go`): `unmarked` wird nur für `prev == nil` und `kept == ""` und `want != catalogPublisher` gesetzt, also genau wenn ein Dritter ein Modul ohne `state.json` und ohne Markierung installiert. `hasUnmarkedData` läuft nach dem Rootless-Check (Reihenfolge wie Schritt 4 vor 5 in `docs/supervisor.md`) und vor `docker pull`; bei Treffer `keptDataDiffers(m.ID, catalogPublisher, want)` mit Exit-Code `publisher_differs`, kein Pull. Die Markierung wird erst nach `checkOwnership` und vor dem Anlegen von Daten (Postgres-Vorbereitung, Compose-Create) geschrieben, mit `cmp.Or(o.publisher, catalogPublisher)` – deckt sowohl den Katalog-Fall (`o.publisher` gesetzt) als auch den direkten CLI-Fall ab. Bei Erfolg löscht der bestehende Code die Markierung weiterhin (unverändert, nicht im Diff).
- `hasUnmarkedData`: prüft zuerst `hasDBCredentials` (liest nur `secrets/<id>`, legt nichts an), dann beide Volumenamen über `d.ComposeProject`; kurzgeschlossen bei erstem Treffer oder Fehler. Kein Leck, keine Schleife mit Seiteneffekt, keine unbegrenzte Ressource.
- `TestUnmarkedKeptData`: deckt die drei Auslöser (Datenvolume, DB-Volume, Zugangsdaten) ab – jeweils Exit 2, exakter Text, kein Pull (`e.d.pulls`), keine neu geschriebene Markierung. Der zweite Teil deckt den im Auftrag beschriebenen Rand ab: ein gescheiterter Versuch ohne Altdaten hinterlässt die Markierung `acme\n`, und der nächste Versuch desselben Dritten gelingt und löscht sie wieder (`state(t).Publisher == "acme"`, Markierung verschwunden). Die Tests prüfen Verhalten (Exit-Code, Text, Dateizustand), nicht Interna.
- `TestPublisherPatternCopies`: vergleicht die drei Kopien des Herausgeber-Musters über den tatsächlichen Dateiinhalt (`os.ReadFile` + exakter Teilstring), nicht nur durch Beschreibung – das löst den in Runde 1 genannten Befund „niedrig“ sauber. Pfade relativ zum Testpaket sind korrekt (`../modules/jobs.go`, `../../../web/app/src/lib/modules.ts`), beide Dateien enthalten die erwarteten Zeilen laut Diff.
- `modules.publisher.unknown` in `admin-modules.tsx`: `publisher` ist jetzt `string | null | undefined` mit klarer Bedeutung (null = Katalog geladen, kein Eintrag; undefined = Katalog nicht geladen); der Vitest-Fall `says so when the catalog has no entry for an installed module` prüft Text und das Fehlen von `data-third-party`, passt zur Spec-Entscheidung aus Runde 1 (nur Kennzeichen bei installierten Karten, keine Warnung) und zur im build.md begründeten Einschränkung, warum der tatsächliche Herausgeber hier nicht anzeigbar ist.
- Usage-Text in `supervisor.go`: jetzt an Satzgrenzen umbrochen, behebt den kosmetischen Befund aus Runde 1.
- Kommentare in `sshsig.go`, `core/internal/modules/jobs.go`, `web/app/src/lib/modules.ts` verweisen jetzt explizit aufeinander und auf `TestPublisherPatternCopies`; `module-publisher.tsx` begründet jetzt die bewusste Farbwahl (tertiary vs. error). Beide offenen UX-/Code-Hinweise aus Runde 1 sind damit entweder behoben oder nachvollziehbar begründet.
- `docs/supervisor.md`: Schritt 3, Restrisiko-Absatz und Dateiliste (`secrets/<id>/publisher`) sind konsistent mit dem neuen Verhalten; der Restrisiko-Text erklärt nachvollziehbar, warum unmarkierte Altdaten sicher VereinOS zugeordnet werden dürfen (nur VereinOS konnte vor dieser Stufe installieren).
- Keine neue Abhängigkeit, keine Änderung an `update.go`/`backups.go`/`compose.go`, wie im build.md vermerkt.

Urteil: OK

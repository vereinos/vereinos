# UX-Review Runde 2

Geprüft: `JOB/review-ux-1.md` (mittlerer Befund zu `consent_required`), `JOB/build.md` (Runde 2) und `git -C WT diff 4312ea7~1 4312ea7 -- web/ docs/`.

## Befunde

Der mittlere Befund aus Runde 1 ist behoben: In `web/app/src/locales/de.json` und `en.json` nennt `consent_required` jetzt nur noch „andere Rechte oder Internetzugang“ bzw. „other rights or internet access“, der Halbsatz zur Datenbank ist gestrichen. Das passt zur Logik in `update.go`, wo eine andere `database` ausschließlich zu `update_unsupported` führt, dessen Text weiterhin korrekt „eine andere Datenbank“ nennt. Kein Widerspruch zwischen den beiden Texten mehr.

Die neue CLI-Rückmeldung für „gleiche Version, andere Bytes“ ist in `docs/supervisor.md` verständlich beschrieben: Schritt 3 im Abschnitt „Update“ ergänzt den Satz „Bietet der Katalog die installierte Version mit einer anderen `module.json` an (andere Bytes), endet `update` mit Exit-Code 2 bzw. Code `not_newer`, denn ein Update braucht eine neue Version.“ Das greift den Begriff „neue Version“ auf, den der Abschnitt schon vorher für die normale Versionsprüfung (Schritt 2) verwendet, und der CLI-Text selbst (`core/internal/supervisor/update.go:247`, „an update needs a new version, nothing was changed“) sagt dasselbe auf Englisch – gleiche Begriffe in Code und Doku. Auch im Abschnitt „Update mit Zustimmung“ ist die passende Ergänzung vorhanden (Schritt 2: `409 not_newer`, wenn das Modul laut Supervisor schon in dieser Version läuft). Der Code `not_newer` selbst ist nicht neu; die Oberfläche hat dafür bereits einen Text (`web/app/src/locales/{de,en}.json`, Schlüssel `not_newer`: „Ein Modul hat schon diese oder eine neuere Version. Es wurde nichts aktualisiert.“), unverändert durch diesen Job und weiterhin stimmig mit dem neuen Fall.

Keine neuen Befunde. Der niedrige Befund 2 aus Runde 1 (CLI-Feldnamen vs. Oberflächen-Begriffe) und Befund 3 (lange Sätze in `docs/supervisor.md`) wurden laut `build.md` bewusst nicht in diesem Job übernommen; das ändert nichts an diesem Urteil, da beide nur „niedrig“ waren.

Urteil: OK

# Code-Review Runde 1
Prüfungen: ./scripts/check – grün ("all checks passed")

## Befunde
1. [niedrig] core/internal/dataexport/export.go (run, Fehlerpfad) – Bei Fehler werden die Dateien schon vor dem Schreiben von `completed` entfernt und danach (bei "gone") nochmals. Harmlos, da idempotent; ein Kommentar dazu wäre hilfreich, nötig ist er nicht → optional.
2. [niedrig] core/internal/modsetup/modsetup.go (list) – `c.entry(m.ID).mod = &m` nutzt die Schleifenvariable pro Iteration (go 1.27, in Ordnung). Ein nach Update gealtertes `mod` im Eintrag wirkt sich laut build.md nur auf ID/Upstream aus; das ist hier korrekt begründet und vom Schreibtisch bei jedem Abruf aufgefrischt → keine Änderung nötig.
3. [niedrig] web/e2e/flows/core/gaeste-modul.spec.ts – Behebung im Ablauf (Warten auf `/api/v1/club/wizard`, `about:blank` vor Cookie-Wechsel), `allow.ts` unverändert. Ursache plausibel und in build.md/docs/browserpruefung.md beschrieben; die Browser-Läufe (zwei volle Läufe grün) wurden nicht erneut ausgeführt, nur laut build.md übernommen.

## Bewertung der Schwerpunkte
- dataexport: `completed` wird vor sichtbarem Status geschrieben, DB-Schreibvorgang liegt außerhalb von `m.mu`, "inzwischen gelöscht" wird vor und nach dem Schreiben geprüft. `TestCompletedIsRecordedBeforeReady` hält `completed` per Fake-Audit an, prüft `Get` (weder ready noch failed) und `Open` (ErrNotFound) und danach die Audit-Reihenfolge. AK 1 erfüllt.
- modsetup: Eintrag merkt sich `Module`, `run` listet nur ohne bekannten Eintrag; `HasRight`-Fehler blendet nur die Karte aus, Warnung nur mit Modul-ID. Tests `TestCallUsesListedModule` und `TestDeskSourceRightFails` vorhanden. AK 4 und 5 erfüllt.
- Schema/Parität: Label-Pattern einmal unter `$defs/label`, per `$ref` genutzt; Test zählt das Pattern (1) und die `$ref` (4) und prüft die Cf-Klasse gegen `unicode.Cf`. Der Test-Validator löst `#/$defs/…` auf (`schemaDef`, mit Panic bei unbekanntem Ref, nur im Test). Paritätstest über `sdk/testdata/notifications/` mit Cf, zusätzlichem Sprachschlüssel und Duplikat-Ausnahme. Die Verschärfung in Go (`Validate`) mit Toleranz in `ParseInstalled` ist über die Spec hinaus, aber nötig für Parität und rückwärtskompatibel. AK 8 und 9 erfüllt.
- purpose_items: neues optionales Feld `omitzero`, nicht Teil von `vos-records.v2`, Modulexport (`records.Core`) bleibt v2; Test prüft Abwesenheit ohne Mailmodule, unveränderten `purpose`, Golden-Markdown mit Aufzählung und vitest mit `<ul>`. AK 10 erfüllt.
- Fehlerarten: backupstatus `*net.DNSError` → unreachable; syshealth nur `*net.OpError`/`*net.DNSError` → network, Tabellentests ergänzt. AK 6 erfüllt.
- Testabdeckung: Jede AK hat Test oder beschriebenen Ablauf. AK 2 und 3 sind Browserläufe (neuer Ablauf `modul-einrichten.spec.ts`, Testmodul nur im Ablauf, nichts unter `modules/`). AK 12: im Diff `main...HEAD` nichts unter `modules/` und keine Migration.
- Stabilität/Ressourcen: kein Panic über Paketgrenzen im Produktivcode, keine neuen Abfragen in Schleifen, weniger Listenabrufe in modsetup.

Keine hohen oder mittleren Befunde.
Urteil: OK

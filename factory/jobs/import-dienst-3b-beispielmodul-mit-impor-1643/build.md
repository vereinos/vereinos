## Runde 1
Status: FERTIG
Commits:
- 58dd205b9 Show an import list with a member in the module template
- 58d6cf0f7 Run the import assistant end to end with the module template
- 56be9c7f6 Document the module template import and the end-to-end run

Geändert:
- `templates/module/` (`module.json`, `manifest.go`, `cmd/beispiel/*`, `Dockerfile`, `.dockerignore`): Liste „Leihgaben“ mit Mitgliedsfeld, Auskunft und Löschung für `subject_kind=member`, Frist von 30 s, `memory_mb` 64, Tests dazu
- `templates/module/README.md`, `go.mod` (nur Kommentar): neue Fähigkeiten, `@main` für Import-Listen bis zum nächsten SDK-Etikett
- `packaging/template_test.go`: erlaubt zusätzlich genau den eigenen Modulpfad der Vorlage, fremde Importe scheitern weiter
- `scripts/gesamtlauf`, `web/e2e/playwright.gesamtlauf.config.ts`, `web/e2e/flows/gesamtlauf/beispielmodul.spec.ts`: der Gesamtlauf
- `web/e2e/Dockerfile`: kopiert die neue Konfiguration mit; `scripts/check`: shellcheck auch für `scripts/gesamtlauf`
- `sdk/pflicht-endpunkte.md`: genau der eine Satz
- `docs/architektur.md`, `docs/import.md`, `docs/module-anbieten.md`, `docs/browserpruefung.md`, `CHANGELOG.md`: veraltete Sätze, Hinweis `@main`, Abschnitt „Gesamtlauf“

Prüfungen:
- ./scripts/check – grün (auf dem Inhalt von 56be9c7f6). Der erste Lauf war rot, nur wegen shellcheck-Hinweisen im neuen Skript; behoben.
- `./scripts/browsercheck --core --flow import-liste` – grün, 4/4 Projekte
- `git diff main -- sdk` – ein Satz
- `scripts/gesamtlauf` mit dem Endstand zweimal hintereinander Exit 0, warm rund 20 s:

| Schritt | Ergebnis | Belegt durch |
| --- | --- | --- |
| Zustimmen | belegt | vorher gesperrt (409), Modul leer; danach geht es weiter |
| Einlesen | belegt | 3 Zeilen, 2 Mitglieder, 1 Zuordnung nur per Nummer; danach 3 Einträge |
| Dieselbe Datei noch einmal | belegt | 0 neu, 3 vorhanden, kein Knopf „Einlesen“, Bestand bytegleich |
| Zustimmung zurücknehmen | belegt | wieder gesperrt, 409 consent_missing, Bestand bleibt |
| Mitglied löschen | belegt | Löschprotokoll abgeschlossen; 2 Einträge und Pseudonym weg, 1 Eintrag des anderen unverändert |
| Volume ohne Namen und Nummern | belegt | 7 Kopien, 7 Suchwörter; Gegenprobe: 3 Gegenstände gefunden |
| Logs ohne Personenbezug | belegt | Kern 75, Supervisor 18, Modul 1, Relay 1 Zeilen; 0 Treffer bei 15 Suchwörtern |
| Aufgeräumt | belegt | 0 übrig, 24 vorher vorhandene Container, Netze und Volumes unverändert |

- Gegenproben mit absichtlich kaputtem Modul (danach zurückgenommen): Löschen ohne Wirkung → Exit 1 bei „Mitglied löschen“; Modul loggt ein Pseudonym → Exit 1 bei „Logs“
- Schutz: vorhandenes Volume `vos-mod-beispiel-data` → Exit 2, Volume bleibt; fremder Container mit Terminal-Label → Exit 2, läuft weiter; zweiter Lauf → Exit 2, der erste läuft weiter
- Abbruch mit TERM und INT mitten im Lauf: Exit 2 (die Proben vor der letzten Änderung noch 130), alles aufgeräumt
- Speicher: Prüfanfragen mit 4 MB und 5000 Zeilen in einem Container mit 64 MB bestanden; Spitze 49 MB (Testprogramm, das Client und Modul zugleich enthält; Probe nicht im Repository)

Fehler im Kern oder in der Oberfläche: keine gefunden. Die ersten Läufe waren rot, weil der neue Test falsche Annahmen hatte (Dateifeld bei gesperrter Liste, ein Textschlüssel); nur der Test wurde geändert.

Review-Punkte: keine (Runde 1)

Nicht geprüft:
- Abbruch während der Image-Builds und ein schon vorhandenes Image `ghcr.io/example/vereinos-beispiel:2026.12.0` (Exit 2 ist umgesetzt, aber nicht ausprobiert)
- eine Kopie der Vorlage außerhalb des Repositorys mit `sdk@main`

Hinweise für Reviewer:
- Bei gesperrter Liste zeigt die Seite das Dateifeld weiter; erst „Weiter“ meldet, dass zuerst die Zustimmung nötig ist. Der Gesamtlauf prüft dieses Verhalten so, wie es ist.
- Das Modul-Log hat im grünen Lauf nur die Startzeile. „0 Treffer“ heißt dort, dass das Modul zu Import und Löschung nichts schreibt.
- Der Test sieht im Volume nach jedem Schritt nach, nicht laufend dazwischen; was über die Leitung geht, sichert `TestOneWayToModule`.
- Aufräumen: `tear_down`, `free` und `imported` in `scripts/gesamtlauf`. Nur feste Namen, Relay- und Terminal-Image nur, wenn der eigene Supervisor sie laut Log importiert hat.
- Im Docker-Cache bleiben Kern- und Runner-Image dieses Worktrees, wie bei `browsercheck`. `web/node_modules` im Worktree stammt aus `pnpm install --offline --frozen-lockfile`.

## Runde 2
Status: FERTIG
Commits: 557c414f8 Finish the end-to-end clean-up and clarify the module template

Geändert:
- `scripts/gesamtlauf`: Aufräumen ignoriert weitere Signale; Start des Runner-Containers gescheitert (125 bis 127) → Exit 2
- `templates/module/README.md`: Schritt 3 nennt alle Stellen, wenn jemand keine Liste anbietet
- `templates/module/module.json`, `cmd/beispiel/loans.go`: „Ausgeliehen an“ / „Lent to“, „keine Leerzeichen“ / „no spaces“, englischer Datumsfehler mit „day.month.year“
- `cmd/beispiel/loans_test.go`, `web/e2e/flows/gesamtlauf/beispielmodul.spec.ts`: an die Texte angepasst, Testfall heißt „tomorrow everywhere“

Prüfungen:
- ./scripts/check – grün (auf dem Inhalt von 557c414f8, direkt vor dem Commit)
- `scripts/gesamtlauf` auf 557c414f8 – Exit 0, alle 8 Zeilen belegt, 28 s
- Probe: viermal SIGINT an die Prozessgruppe während des Browserlaufs → Exit 2, 0 übrig, 24 vorher vorhandene unverändert
- Probe: `docker run` des Runners liefert 125 (vorgeschaltetes Ersatzprogramm, nicht im Repository) → Exit 2 mit Meldung, aufgeräumt
- Probe: README-Schritt 3 an einer Kopie befolgt, mit dem SDK-Stand `sdk/v1.202612.0` (per `replace`, nicht per `go get`): `go vet` und `go test` grün. Image-Bau und Manifest-Prüfung dieser Kopie nicht ausprobiert.

Review-Punkte:
- Security 1, Code 1: behoben
- Code 2, UX 4: behoben
- Code 3: behoben
- Code 4: behoben
- UX 1 bis 3: behoben
- UX 5: nicht übernommen, laut Auftrag bleibt es so

Hinweise für Reviewer: Tabellen mit der Überschrift „Ausgeliehen von“ ordnet die Vorlage nicht mehr von selbst zu; „Entleiher“ und „Mitglied“ weiterhin.

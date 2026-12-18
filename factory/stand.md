# Stand der Fabrik

Die einzige Übergabedatei: Eine neue Sitzung liest zuerst `docs/projektfuehrung.md`, dann diese Seite. Einzelheiten stehen im Backlog, nicht hier.

## Stand 2026-12-18

## Wo stehen wir

- **Release 2026.12.5** ist das veröffentlichte Release (Latest auf GitHub); das Repo ist öffentlich.
- **2026.12.6** ist aus Commit `d81078763` gebaut, **signiert** und als **Vorabversion** `v2026.12.6` auf GitHub (13 Dateien, Signatur und Prüfsummen von mir gegen das Etikett geprüft, bytegleich mit dem getesteten Paket). Das Etikett setzte ich auf Wunsch des Maintainers am 2026-12-18. Die Installationsbefehle in README und `docs/installation.md` bleiben bis Teil C bei 2026.12.5.
- **Abnahme bestanden:** Update von 2026.12.5 (lokale VM) und Neuinstallation auf Hetzner (arm64, Debian 13, Domain `test.vereinos.org`): Einrichtung, Module, Gäste, Imkerei-Helfer, Backup und Wiederherstellung, Neustart, Terminal. Neu in `main` für 2026.12.6: Hinweis und gesperrte Knöpfe, solange das Zertifikat einer neuen Modul-Adresse fehlt (Job `modul-hinzufuegen-wartezeit-der-modul-ad-b74a`).

## Was läuft

Laufende Jobs stehen in `factory/backlog.md` als `- [~] … (job <id>)` und auf `factory/board.json` (Dashboard: `go run ./factory/serve`). Diese Seite wiederholt sie nicht.

## Was ist offen

- 2026.12.6 Teil C: Test mit `get.sh` auf einem frisch zurückgesetzten Hetzner-Server (Befehl für die Vorabversion zeigen, versionsfest) und Kern-Update im Browser von 2026.12.5 auf 2026.12.6. Danach „Latest“ setzen, `v2026.12.5` als überholt kennzeichnen, README und `docs/installation.md` auf 2026.12.6 (Pull Request), `packaging/catalog-floor` anheben (zwei Zeilen im Backlog).
- Funde aus der Abnahme stehen im Backlog unter „Pflicht fürs nächste Release nach 2026.12.6“ (Backup-Schlüssel im Assistenten, Jetzt sichern im Browser, Kachel „Angaben zum Verein ändern“, Wartezeit des Zertifikats, Gäste-Voreinstellung, erster Zugang ohne Person, Imkerei-Freigabe, Chat-Name, Hilfeartikel Helfer).
- Nach dem Release: Meilensteine und Issues (Texte vorher zeigen; Issue „Mehrere Vereine“ dabei), „Erklärt, warum“ in den Modulen, Rettungshunde und Archiv/E-Rechnung (nur Spezifikation).
- „Nachträglich prüfen“ in `factory/backlog.md`: 27 offene Zeilen (Stand 2026-12-18).
- Ideen ohne Beschluss: `factory/ideen.md`; Entscheidungen fürs spätere Release: `factory/entscheidungen-spaeter.md`.
- Nicht anfassen: die Docker-Anmeldung für ghcr.io auf dem Rechner des Maintainers ist veraltet (Token gelöscht); der Release-Bau läuft mit leerer `DOCKER_CONFIG` anonym.

## Was entscheidet der Maintainer

Offene Entscheidungen und Schritte, nummeriert:

- E8 Nach bestandenem Teil C das GitHub-Release `v2026.12.5` als überholt kennzeichnen (Tag bleibt) und `v2026.12.6` zu „Latest“ machen.
- E9 Hetzner-Server (`test.vereinos.org`) morgen zurücksetzen (Rebuild, Debian 13) für den Test mit `get.sh`.

## So aktualisieren

Der Orchestrator pflegt diese Datei am Ende jeder Sitzung:

1. Datum unter „Stand“ setzen.
2. „Wo stehen wir“: was seit dem letzten Stand gemergt oder veröffentlicht wurde (`git log --oneline`, `git tag`), nur große Etappen.
3. „Was läuft“ bleibt ein Verweis; laufende Jobs nie hier auflisten.
4. „Was ist offen“: Anzahl offener Nachprüfzeilen neu zählen, Erledigtes streichen.
5. „Was entscheidet der Maintainer“: Erledigtes streichen, Neues mit der nächsten freien Nummer (E5, E6, …) anfügen, Nummern nicht neu vergeben.
6. Unter 60 Zeilen bleiben, keine Namen, Adressen oder Hostnamen. `./scripts/check` prüft die Datei mit `fab scan`.

# Stand der Fabrik

Die einzige Übergabedatei: Eine neue Sitzung liest zuerst `docs/projektfuehrung.md`, dann diese Seite. Einzelheiten stehen im Backlog, nicht hier.

## Stand 2026-12-14

Erstbefüllt aus `factory/backlog.md`, `docs/projektfuehrung.md`, `git tag` und `git log`.

## Wo stehen wir

- **Release 2026.12.4** ist gebaut und signiert, Tag `v2026.12.4`. Es ist das erste Release, das veröffentlicht wird (2026.12.3 bleibt ungenutzt).
- Der Umfang dafür ist komplett gemergt: Stapel 0 (Personen und Funktionen), Stapel 1 bis 3 (Finanzen, Modulseite, Community Store mit Rückbau), dazu Logo, Installation mit einem Befehl (`get.sh`) und das verständliche Ende der Wiederherstellung.
- Ab jetzt gilt der **Halbjahres-Zyklus**: nächstes Kern-Release **2027.4.0**, Funktionsstopp vier Wochen vorher. Module dürfen dazwischen neue Versionen bekommen.
- Werkzeuge, Board und Job-Berichte der Fabrik liegen in Git (`factory/tools/`, `factory/README.md`).

## Was läuft

Laufende Jobs stehen in `factory/backlog.md` als `- [~] … (job <id>)` und auf `factory/board.json` (Dashboard: `go run ./factory/serve`). Diese Seite wiederholt sie nicht.

## Was ist offen

- Nächste Aufträge (Backlog, Ende von „Schritte des Maintainers fürs Release“): mehrere Vereine auf einem Server (Kern, für 2027.4.0, erst Spec mit Risikoabschätzung), Installation ohne Terminal, Recherche für das Modul „Vereinsseite“. Die Zeile „Release signieren und Tag setzen“ ist mit `v2026.12.4` erledigt und wird beim nächsten Backlog-Schnitt abgehakt.
- „Nachträglich prüfen“ in `factory/backlog.md`: 39 offene Zeilen (Stand 2026-12-14), gebündelt nach Themen in `factory/nachpruefung.md`.
- Einrichtung von Hand (Abschnitt „Einrichtung“ im Backlog): Codeberg-Labels und Meilensteine, Wiki, CI-Workflow.
- Ideen ohne Beschluss: `factory/ideen.md`; Entscheidungen fürs spätere Release: `factory/entscheidungen-spaeter.md`.

## Was entscheidet der Maintainer

Offene Entscheidungen und Schritte, nummeriert:

- E1 Release-Dateien von 2026.12.4 auf Codeberg hochladen.
- E2 Repo öffentlich schalten (ohne `push --all`/`--mirror`).
- E3 Danach unter *Einstellungen → Einheiten* „Actions“ aktivieren.
- E4 Weitere Punkte aus „Noch offen beim Maintainer“ im Backlog (Codeberg-Token für Pakete, Muster für Altbestand und Sachspenden).

## So aktualisieren

Der Orchestrator pflegt diese Datei am Ende jeder Sitzung:

1. Datum unter „Stand“ setzen.
2. „Wo stehen wir“: was seit dem letzten Stand gemergt oder veröffentlicht wurde (`git log --oneline`, `git tag`), nur große Etappen.
3. „Was läuft“ bleibt ein Verweis; laufende Jobs nie hier auflisten.
4. „Was ist offen“: Anzahl offener Nachprüfzeilen neu zählen, Erledigtes streichen.
5. „Was entscheidet der Maintainer“: Erledigtes streichen, Neues mit der nächsten freien Nummer (E5, E6, …) anfügen, Nummern nicht neu vergeben.
6. Unter 60 Zeilen bleiben, keine Namen, Adressen oder Hostnamen. `./scripts/check` prüft die Datei mit `fab scan`.

# Stand der Fabrik

Die einzige Übergabedatei: Eine neue Sitzung liest zuerst `docs/projektfuehrung.md`, dann diese Seite. Einzelheiten stehen im Backlog, nicht hier.

## Stand 2026-12-17

## Wo stehen wir

- **Release 2026.12.5** ist das veröffentlichte Release; das Repo ist öffentlich auf GitHub.
- **2026.12.6 ist gebaut und in `main`** (Phasen 1–3): Modulpfad `vereinos.org/vereinos`, SDK-Tag `sdk/v1.202612.0`, Modulvertrag, Katalogformat, Ersatzschlüssel, Modul-Vorlage, Änderungsprotokolle. Modul-Images 2026.12.0 sind veröffentlicht und im Code festgehalten.
- **Abnahme:** Update von 2026.12.5 (Kern und fünf Module) auf einer lokalen VM bestanden. Offen: Neuinstallation auf einem Server mit Domain, danach Signatur, Vorabversion und Test mit `get.sh`. Reihenfolge und Protokoll: `ablauf.md` im Ordner des Jobs `2026-12-6-phase-3-…` unter `factory/jobs/`.

## Was läuft

Laufende Jobs stehen in `factory/backlog.md` als `- [~] … (job <id>)` und auf `factory/board.json` (Dashboard: `go run ./factory/serve`). Diese Seite wiederholt sie nicht.

## Was ist offen

- 2026.12.6: Rest der Abnahme, Signatur, Vorabversion. Installationsbefehle in README und `docs/installation.md` bleiben bis zur bestandenen Abnahme auf 2026.12.5. Nach dem Tag die Untergrenze `packaging/catalog-floor` anheben (zwei Zeilen im Backlog).
- Nach dem Release: Meilensteine und Issues (Texte vorher zeigen), „Erklärt, warum“ in den Modulen, neues Modul und Archiv/E-Rechnung (nur Spezifikation).
- „Nachträglich prüfen“ in `factory/backlog.md`: 26 offene Zeilen (Stand 2026-12-17).
- Ideen ohne Beschluss: `factory/ideen.md`; Entscheidungen fürs spätere Release: `factory/entscheidungen-spaeter.md`.

## Was entscheidet der Maintainer

Offene Entscheidungen und Schritte, nummeriert:

- E6 Release 2026.12.6 und Signatur freigeben, erst nach der Abnahme.
- E8 Nach bestandener Abnahme das GitHub-Release `v2026.12.5` als überholt kennzeichnen (Tag bleibt).
- E9 Test-Server mit Domain für die Neuinstallation bereitstellen.

## So aktualisieren

Der Orchestrator pflegt diese Datei am Ende jeder Sitzung:

1. Datum unter „Stand“ setzen.
2. „Wo stehen wir“: was seit dem letzten Stand gemergt oder veröffentlicht wurde (`git log --oneline`, `git tag`), nur große Etappen.
3. „Was läuft“ bleibt ein Verweis; laufende Jobs nie hier auflisten.
4. „Was ist offen“: Anzahl offener Nachprüfzeilen neu zählen, Erledigtes streichen.
5. „Was entscheidet der Maintainer“: Erledigtes streichen, Neues mit der nächsten freien Nummer (E5, E6, …) anfügen, Nummern nicht neu vergeben.
6. Unter 60 Zeilen bleiben, keine Namen, Adressen oder Hostnamen. `./scripts/check` prüft die Datei mit `fab scan`.

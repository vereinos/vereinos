# Stand der Fabrik

Die einzige Übergabedatei: Eine neue Sitzung liest zuerst `docs/projektfuehrung.md`, dann diese Seite. Einzelheiten stehen im Backlog, nicht hier.

## Stand 2026-12-16

## Wo stehen wir

- **Release 2026.12.5** ist das erste veröffentlichte Release (Tag `v2026.12.5`), das Repo ist öffentlich auf GitHub.
- **Als Nächstes 2026.12.6** (einmalige Ausnahme vom Halbjahres-Zyklus): alles, was später schwer durchzusetzen wäre. Auftragsliste im Backlog, Abschnitt „Release 2026.12.6“.
- Phase 1 ist fertig: CI auf GitHub, CODEOWNERS, Vorlagen; `main` nimmt nur noch Pull Requests mit grüner Prüfung `check` (`factory/tools/merge-job`, `factory/tools/land`).

## Was läuft

Laufende Jobs stehen in `factory/backlog.md` als `- [~] … (job <id>)` und auf `factory/board.json` (Dashboard: `go run ./factory/serve`). Diese Seite wiederholt sie nicht.

## Was ist offen

- 2026.12.6: freigegebene Doku (drei Verantwortungsstufen), dann Phase 2 (Modulpfad `vereinos.org/vereinos` und SDK-Modul, ein Ordner je Modul, Modulvertrag und Katalogformat mit Ersatzschlüssel, Modul-Vorlage, DSGVO-Hinweis), dann Neubau der Module und Abnahme.
- „Nachträglich prüfen“ in `factory/backlog.md`: 19 offene Zeilen (Stand 2026-12-16).
- Ideen ohne Beschluss: `factory/ideen.md`; Entscheidungen fürs spätere Release: `factory/entscheidungen-spaeter.md`.

## Was entscheidet der Maintainer

Offene Entscheidungen und Schritte, nummeriert:

- E5 Tag `sdk/v1.202612.0` am Ende von Phase 2 setzen; vorher eine Regel für `sdk/v*` anlegen.
- E6 Release 2026.12.6 und Signatur freigeben, erst nach der Abnahme; Modul-Images erst nach ausdrücklichem Ja.
- E7 Zweiten Release-Schlüssel erzeugen (vor 2026.12.6).
- E8 Nach 2026.12.6 das GitHub-Release `v2026.12.5` als überholt kennzeichnen (Tag bleibt).

## So aktualisieren

Der Orchestrator pflegt diese Datei am Ende jeder Sitzung:

1. Datum unter „Stand“ setzen.
2. „Wo stehen wir“: was seit dem letzten Stand gemergt oder veröffentlicht wurde (`git log --oneline`, `git tag`), nur große Etappen.
3. „Was läuft“ bleibt ein Verweis; laufende Jobs nie hier auflisten.
4. „Was ist offen“: Anzahl offener Nachprüfzeilen neu zählen, Erledigtes streichen.
5. „Was entscheidet der Maintainer“: Erledigtes streichen, Neues mit der nächsten freien Nummer (E5, E6, …) anfügen, Nummern nicht neu vergeben.
6. Unter 60 Zeilen bleiben, keine Namen, Adressen oder Hostnamen. `./scripts/check` prüft die Datei mit `fab scan`.

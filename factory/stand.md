# Stand der Fabrik

Die einzige Übergabedatei: Eine neue Sitzung liest zuerst `docs/projektfuehrung.md`, dann diese Seite. Einzelheiten stehen im Backlog, nicht hier.

## Stand 2026-12-30

## Wo stehen wir

- **Release 2026.12.5** ist „Latest“ auf GitHub. **2026.12.6** ist signiert und bleibt **Vorabversion** (Entscheidung 2026-12-21).
- **Nächstes Release: „Umsteigen“.** Die Nummer bekommt es beim Erscheinen. `2026.12.7` bleibt für Sicherheitsupdates (`docs/versionen.md`).
- **Plan vom 2026-12-28, fünf Pakete:** 1 Aufräumen, 2 Import-Dienst für Module, 3 Betrieb, 4 Für Entwickler, 5 Rettungshunde Etappe 1 und Release.
- Seit dem letzten Stand gemergt: Mitgliederimport mit Kontaktdaten, Paket 1 (a und b), der Datenbankfehler „disk I/O error“ und Paket 2.
- **Paket 2 (Import-Dienst, Issue 37):** fertig und gemergt (Jobs 1, 2, 3 und 3b). Beispielmodul in `templates/module`; `scripts/gesamtlauf` belegt den Ablauf mit echtem Kern, Supervisor und Modul.

## Was läuft

Laufende Jobs stehen in `factory/backlog.md` als `- [~] … (job <id>)` und auf `factory/board.json`. Geparkt: Worker-Sperre (Rest im Backlog).

## Erster Schritt danach

Ansage des Maintainers abwarten, dann Paket 3 mit dem ersten Job (Adressen) beginnen. Vorher `git status` und den letzten GitHub-Lauf auf main ansehen.

## Was ist offen

- **Paket 3 (Betrieb):** seit 2026-12-28 freigegeben, noch nicht begonnen. Start erst auf Ansage des Maintainers. Kurz-Spec `dist/kurz-spec-paket-3-betrieb.md` (nicht in Git). Jobs: Adressen, Backup-Download, Update-Hinweis mit Offline, Mailversand (samt wackligem Test `TestDeliver/closed_port`). **Vor dem Merge von Backup und Update-Hinweis fragen.**
- **Pflicht vor dem nächsten Release:** eigene Zeilen im Backlog (`Pflicht vor dem nächsten Release`, dazu der Abschnitt „Pflicht fürs nächste Release“).
- Kein neues SDK-Etikett, keine Veröffentlichung, kein Release ohne Ja des Maintainers. Bis zum nächsten SDK-Etikett braucht die Vorlage außerhalb des Repos für Import-Listen `@main`.
- **Abnahme vor dem Release:** `docs/abnahme-debian-vm.md`; für „Umsteigen“ noch nicht gelaufen. Issue 33 bleibt bis zur Gesamtabnahme offen.
- „Nachträglich prüfen“ in `factory/backlog.md`: 38 offene Zeilen.
- Ideen ohne Beschluss: `factory/ideen.md`; Entscheidungen fürs spätere Release: `factory/entscheidungen-spaeter.md`.
- Nicht anfassen: die Docker-Anmeldung für ghcr.io auf dem Rechner des Maintainers ist veraltet; der Release-Bau läuft mit leerer `DOCKER_CONFIG` anonym.

## Was entscheidet der Maintainer

- E11 Abschlusstexte für die Issues 32 und 33.
- E12 Hetzner-Testserver für die Abnahme von „Umsteigen“ bereitstellen, wenn es so weit ist.

## So aktualisieren

Der Orchestrator pflegt diese Datei am Ende jeder Sitzung:

1. Datum unter „Stand“ setzen.
2. „Wo stehen wir“: was seit dem letzten Stand gemergt oder veröffentlicht wurde (`git log --oneline`, `git tag`), nur große Etappen.
3. „Was läuft“ bleibt ein Verweis; laufende Jobs nie hier auflisten.
4. „Was ist offen“: Anzahl offener Nachprüfzeilen neu zählen, Erledigtes streichen.
5. „Was entscheidet der Maintainer“: Erledigtes streichen, Neues mit der nächsten freien Nummer (E5, E6, …) anfügen, Nummern nicht neu vergeben.
6. Unter 60 Zeilen bleiben, keine Namen, Adressen oder Hostnamen. `./scripts/check` prüft die Datei mit `fab scan`.

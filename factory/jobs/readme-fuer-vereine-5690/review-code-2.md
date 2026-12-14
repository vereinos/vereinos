# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (Auftrag des Orchestrators: kein volles check, der Diff ändert nur README.md und SECURITY.md). Stattdessen Links, Anker und Git-Stand von Hand geprüft.

Geprüft:
- `git diff --stat main...HEAD`: nur README.md und SECURITY.md. Commits 32b7dbb1 und 11e7b83f. Arbeitsbaum sauber.
- Befund 1 aus Runde 1 (mittel, Fabrikablauf) ist behoben. README.md:35 sagt jetzt „Jede neue Funktion“, nennt getrennte KI-Prüfungen und sagt „Übernommen wird automatisch nur, wenn kein ernster Befund offen ist“. Das deckt sich mit factory/README.md:45 (Auto-Merge ohne „hoch“/„mittel“). „Heikle Änderungen an Bezahlung, Rechten, Mitgliederdaten oder Installation prüft der Maintainer danach selbst“ entspricht der Liste dort (Bezahlung, Zugangsrechte, Nutzerdaten, Deployment), die Aufzählung ist nur gekürzt. Für den Testrechner gibt es Belege in factory/backlog.md (z. B. :302–314 „Handprüfung offen: … auf der Test-VM“). Der Link auf factory/nachpruefung.md ist entfernt.
- Befund 2 aus Runde 1 (niedrig, Backup ohne Schlüssel) ist behoben. README.md:9 macht das nächtliche Backup vom einmal eingerichteten Schlüssel abhängig. Dass sich der Schlüssel im Browser mit einem Assistenten einrichten lässt, belegt docs/backup.md:12/16–23 („Verwaltung → Backup“, Assistent „Backup einrichten“ mit vier Schritten). Laut docs/backup.md:10 bewahrt der Vorstand die Identität auf, sie liegt „nie auf dem Server“, Passwortmanager und Papier stehen in :20. Damit ist README.md:12 belegt.
- Weitere Aussagen der Nacharbeit:
  - Laut docs/installation.md:7/15/18 legt man zwei DNS-Einträge an und meldet sich per SSH an.
  - Das Wiederherstellen läuft heute per Befehl (docs/backup.md:323 ff.).
  - Ein Update eines Moduls lässt sich im Browser zurücknehmen („Vorige Version“, docs/backup.md:149).
  - Die Issues-URL passt zur Clone-URL in README.md:54.
- Der Anker `factory/backlog.md#nachträglich-prüfen` ist gültig. Die Überschrift `## Nachträglich prüfen` steht genau einmal in factory/backlog.md:171, im Worktree und auf main. Forgejo/Codeberg erzeugt den Anker in Kleinbuchstaben, behält die Umlaute und macht aus dem Leerzeichen „-“. Der Anker `docs/architektur.md#13-fahrplan` ist weiter gültig (architektur.md:205).
- Nur Dateien in Git: SECURITY.md, docs/installation.md, docs/backup.md, docs/architektur.md, factory/README.md, factory/backlog.md und .claude/agents/*.md stehen alle in `git ls-files`. factory/jobs/ und factory/nachpruefung.md sind nicht verlinkt.
- Im SECURITY.md-Diff ändert sich weiter nur der Absatz „Lücken melden“. Der Ton ist sachlich, Fristen werden nicht zugesagt.

## Befunde
Keine Befunde der Stufe „hoch“ oder „mittel“.

1. [niedrig] README.md:11 – Der Text sagt „Ihr bedient alles im Browser oder als App auf dem Handy“. Der Assistent für den Backup-Schlüssel ist auf dem Handy aber gesperrt (docs/backup.md:18, „Nur am Computer“). Im Browser am Computer stimmt die Aussage, deshalb ist das nur ein Hinweis. → Optional „Ihr bedient alles im Browser, vieles auch als App auf dem Handy“.

Urteil: OK

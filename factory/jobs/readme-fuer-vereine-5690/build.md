## Runde 1
Status: FERTIG
Commits: 32b7dbb1 Explain VereinOS for clubs in README, honest response times
Geändert:
- README.md – neuer Abschnitt „Für Vereine“ vor „Idee“ mit fünf Unterabschnitten (Nutzen, Was ihr braucht, Daten bleiben beim Verein, Schon da / Als Nächstes, Wie VereinOS entsteht); ersetzt den Stand-Kasten; Kasten „Keine Rechts- oder Steuerberatung“ unverändert danach; Idee/Installation/Mitmachen/Lizenz unverändert.
- SECURITY.md – „innerhalb von 72 Stunden“ ersetzt durch Ehrenamt/ein Maintainer, Eingang in der Regel innerhalb einer Woche, Behebung nach Schwere, keine garantierten Fristen, ein Satz warum das trägt; Rest Wort für Wort unverändert.
Prüfungen: ./scripts/check nicht ausgeführt (Orchestrator: Maschine ausgelastet, nur Markdown geändert). Stattdessen alle relativen Links und Anker beider Dateien per Skript gegen `git ls-files` und die Überschriften der Ziele geprüft – alle vorhanden. `git diff --stat main`: nur README.md und SECURITY.md.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Zahlenbelege: 2 GB und Debian 13 aus docs/installation.md; 2 vCPU/4 GB aus docs/architektur.md (Leitplanke Ressourcen); 2026.12.3 und fünf Module aus der bisherigen README.
- Sicherheitsaussagen gestützt auf docs/backup.md (Identität nie auf dem Server, WebDAV außer Haus, nächtliche Timer, Rückbau „Vorige Version“), SECURITY.md (signierte Releases, getrennte Sicherheitsupdates), architektur.md (Module getrennt, keine Tracker, DSGVO-Werkzeuge, Kalender als Kern-Dienst).
- „Assistenten führen durch Einrichtung, Import und Backup“ – belegt durch Onboarding-, Import/Export- und Backup-Assistent (architektur.md, backup.md); bewusst nicht „Alltag“, um nichts zu überdehnen.
- „Wiederherstellen eines Backups im Browser“ steht nur unter „Als Nächstes“; die Backlog-Zeile liegt laut Orchestrator in factory/backlog.md auf main (im Worktree-Stand noch nicht enthalten).
- `factory/jobs/` wird nicht verlinkt; verlinkt sind nur factory/README.md, factory/backlog.md, factory/nachpruefung.md, .claude/agents/ (alle in Git).
- Ton durchgehend Ihr-Form, keine Preise, keine Anbieter, keine Klarnamen.
- Co-Authored-By im Commit nennt das tatsächlich bauende Modell (Claude Opus 5.5), nicht „Sonnet 5.5“ wie im Orchestrator-Hinweis, damit die Herkunftsangabe stimmt.

## Runde 2
Status: FERTIG
Commits: 11e7b83f Address review: honest setup, backup key, factory flow
Geändert:
- README.md – Backup-Aussagen mit Bedingung und Schlüsselverwahrung, ehrliche Einrichtung, Ehrenamt und Codeberg-Issues, Fabrikablauf wie belegt, Jargon erklärt oder gestrichen.
- SECURITY.md – Schlusssatz „Lücken melden“ ohne Rechtfertigungston.
Prüfungen: ./scripts/check nicht ausgeführt (Orchestrator: nur Markdown). Links geprüft: docs/installation.md, docs/backup.md, factory/README.md, factory/backlog.md, .claude/agents/ vorhanden; Anker `factory/backlog.md#nachträglich-prüfen` → Überschrift „## Nachträglich prüfen“ existiert genau einmal. `git diff --stat main`: nur README.md und SECURITY.md.
Review-Punkte:
- code 1 (mittel): behoben – „Jede neue Funktion“ mit Spec, mehrere getrennte KI-Prüfungen, automatische Übernahme nur ohne offenen ernsten Befund, heikle Änderungen (Bezahlung, Rechte, Mitgliederdaten, Installation) prüft der Maintainer danach selbst, wichtige Abläufe auf einem Testrechner. Link auf factory/nachpruefung.md entfernt, stattdessen Abschnitt „Nachträglich prüfen“ in factory/backlog.md.
- code 2 / security 1: behoben – „Sobald ihr einmal im Browser den Backup-Schlüssel eingerichtet habt (ein Assistent führt durch)…“ (belegt: docs/backup.md „Einrichten in der Verwaltung“, Assistent unter Verwaltung → Backup); unter „Sehr sicher“: Vorstand bewahrt den Schlüssel auf (Passwortmanager und Papier), ohne ihn lässt sich kein Backup öffnen. „Die nächtlichen Backups“ → „Die Backups“.
- security 2: behoben – Halbsatz, dass neue Updates nur kämen, wenn jemand den offenen Code weiterpflegt.
- ux 1: behoben – Absatz Ehrenamt/Maintainer, Fragen und Fehler als Issues auf Codeberg, Sicherheitslücken über SECURITY.md.
- ux 2: behoben – einmalige Einrichtung durch eine Person mit etwas Technikerfahrung (Server mieten, zwei Domain-Einträge, Anmeldung per SSH und Befehlsblock), Alltag im Browser. Backup-Schlüssel bleibt bei „Assistenten … Backup“, weil er laut docs/backup.md im Browser eingerichtet wird (der UX-Befund ging nur von `keygen` im Terminal aus).
- ux 3: behoben – „Transport von Test nach Produktion“ gestrichen.
- ux 4: behoben – Einladung „Ihr möchtet zu den ersten gehören?“ mit Link auf die Codeberg-Issues.
- ux 5: behoben – Debian 13, signiert, WebDAV, Claude Code erklärt; „Test-VM“ → „Testrechner“, „Repository“ → „hier im Projekt“, „Commit“ entfernt. „Tracker“ bleibt (allgemein verständlich genug, sonst wird der Satz länger).
- ux 6: behoben – Hardware-Satz geteilt.
- ux 7: behoben – Einleitung „als App auf dem Handy (PWA)“; „Debian-Server“ dort belassen (wird im Abschnitt erklärt).
- ux 8: behoben – „Dazu kommt: …“; „wir“ als Projektstimme belassen.
Hinweise für Reviewer: Der Abschnitt ist um einen kurzen Ehrenamt-Absatz länger geworden, sonst etwa gleich lang. Anker mit Umlauten (`#nachträglich-prüfen`) entspricht der Anker-Erzeugung von Forgejo/Codeberg.

## Runde 3
Status: FERTIG
Commits: 592c22a3 README: browser vs. phone app, full-sentence requirements
Geändert:
- README.md – „Einfach“: „Ihr bedient alles im Browser, vieles auch als App auf dem Handy (PWA).“; Backup-Satz „im Browser am Computer“ (Backup-Assistent auf dem Handy gesperrt, docs/backup.md:18); „Was ihr braucht“: alle drei Listenpunkte als ganze Sätze mit Großbuchstaben und Punkt.
Prüfungen: ./scripts/check – grün (web übersprungen, pnpm/node_modules fehlt im Worktree)
Review-Punkte:
- ux-2 / code-2 (niedrig) Handy vs. Browser: behoben wie oben.
- ux-2 / code-2 (niedrig) uneinheitliche Liste: behoben – Variante „ganze Sätze“, Mietserver-Satz bleibt im ersten Punkt.
Hinweise für Reviewer: Sonst nichts geändert (5 Zeilen in README.md).

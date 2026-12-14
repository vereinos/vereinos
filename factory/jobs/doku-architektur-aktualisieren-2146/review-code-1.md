# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (ein Lauf, "all checks passed", keine wackligen Tests aufgetreten; Log im Scratchpad des Reviewers)

Faktencheck jeder neuen oder geänderten Aussage in `docs/architektur.md` gegen Code und Fach-Doku. Gegengeprüft und tragend: Schaubild §2 (supervisor.sock, http.sock/core.sock, `vos_relay`, Projekt `vos-<id>`, Netze `vos-mod-<id>`/`vos-db-<id>`, `db` nur bei postgres, Volume `vos-mod-<id>-data`, "kein Netz zum Kern" = supervisor.md:188), Ingress `<id>-<zufall>.<kern-host>` und "kein Pfad-Modus" (ingress.md:8, 113), Rückweg-Allowlist (ingress.md "Rückweg"), TLS (tls.md:3, 208), alle fünf Manifeste `"database": "sqlite"`, alle Module Go (`modules/*/cmd`), Backups (age, Identität nie auf dem Server, Timer, WebDAV; backup.md), Signaturen (kein cosign gebaut; installation.md:350 nennt es "noch nicht enthalten"), Dienste/Benutzer/rootless Docker (installation.md "Die Dienste"), `vos stand show/diff/plan/apply` (core/cmd/vos/stand.go:29–35, genau diese vier), acht i18n-Ordner (scripts/check:39), 24 EU-Sprachen plus zh-Hans (25 Dateien in `core/internal/i18n/locales`), Repo-Aufbau §12 (`ls core/cmd web packaging scripts`), Fahrplan §13 (README.md:5), Überschriften `## 1.`–`## 13.` wortgleich zu main, alle relativen Links und Anker per Skript aufgelöst, externe Verweise `#4-modul-vertrag`, `#6-ki`, `#13-fahrplan` bestehen, Diff nur `docs/architektur.md` und `docs/supervisor.md`, Satz in supervisor.md:274 korrekt. Das Manifest-Beispiel §4 validiert mit `vos module validate` (✓).

## Befunde
1. [niedrig] docs/architektur.md:87–102 – Das Beispiel ist ein Auszug (u. a. fehlen `guest_rights`, `notifications`, `right_names`, `right_requires`, `role_hints`, `exports`; Version `2026.10.0` statt `2026.11.20`), der Text sagt das nicht. Wer es kopiert, hält es für das vollständige Manifest. → Vor dem Block "(gekürzter Auszug aus `modules/imkerei/module.json`)" ergänzen; Version egal oder angleichen.
2. [niedrig] docs/architektur.md:56 – "Mit dem Paket laufen beide jede Nacht über systemd-Timer": Ohne eingerichtete Empfängerdatei (`/etc/vereinos/backup-recipients.txt`) gilt ein Lauf als übersprungen (installation.md, Dienste; backup.md "braucht nur einmal den Schlüssel"). Der Satz klingt nach automatischer Sicherung ab Installation. → "nach dem einmaligen Einrichten des Schlüssels" ergänzen (Sicherheits-/Zusicherungsaussage, bewusst eher streng genannt).
3. [niedrig] docs/architektur.md:156 – "richtet drei Dienste ein": Das Paket richtet außerdem `vos-core-upgrade`, `vos-core-backup`/`vos-supervisor-backup` (Timer) und die Backup-Schlüssel-Pfade ein (installation.md "Was das Paket einrichtet"). → "drei Dauerdienste" oder "u. a." schreiben.
4. [niedrig] docs/architektur.md:53 – Der Rückweg arbeitet nur, wenn der Kern `supervisor_socket` kennt (ingress.md "Abgleich"); der Satz nennt das nicht. Für die Architektur unkritisch. → optional Halbsatz.
5. [niedrig] docs/supervisor.md:272 (nicht im Diff, nicht beauftragt) – "zuerst Imkerei" für postgres ist überholt, da Imkerei jetzt sqlite nutzt. Außerhalb des Umfangs, nur zur Kenntnis.

Keine Aussage gefunden, die der Code nicht trägt oder die mehr verspricht als gebaut ist; Sicherheitsaussagen (Socket als Identität, rootless, "kein Netz zum Kern", Signaturen, cosign "noch nicht") sind nicht stärker als in der Fach-Doku. Ereignisbus und Mitgliederfelder sind als geplant gekennzeichnet.

## Fragen für die Durchsicht des Maintainers (nicht sicher / Entscheidung)
- Zeile 14 (Leitplanke 4): E4 ("4 GB gilt für die Produktion allein") ist nicht aufgenommen; installation.md nennt mindestens 2 GB. Bleibt so, falls E4 nicht freigegeben ist (Spec-Frage a).
- Zeile 64: "Felder erweiterbar durch Module – geplant": streichen oder behalten (Frage b).
- Zeile 129: Ereignisbus als "geplant" belassen oder ganz streichen (Frage c).
- Zeile 209–214: Fahrplan nur mit Häkchen und "Stand"-Klammern; neu schneiden? Ist die Formulierung "in Teilen" für Kern 2/3 so gewollt (Frage d)?
- Zeile 52: Muster `<id>-<zufall>.<kern-host>` folgt dem Code, nicht der Hintergrund-Notiz (Frage e).
- Zeile 74: Die Zeile "Kern-Dienste" nennt "Backup" als Kern-Dienst für Module, obwohl Module nur gesichert werden und keine API nutzen. Bewusst so?
- Zeile 188 (Sandstorm): Aussage "Zufallsteil im Hostnamen" ist durch ingress.md:3 belegt, aber die Rolle von Sandstorm als Vorbild stammt aus dieser Doku, nicht aus einer Maintainer-Entscheidung. Passt das öffentlich?
- Ich habe die Fachtexte hinter den neuen Verweisen nicht vollständig gelesen (z. B. Web-Push in benachrichtigungen.md, E-Mail als Kern-Dienst); geprüft nur Existenz und die zitierten Zeilen.

Urteil: OK

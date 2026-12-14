# UX-Review Runde 1

## Befunde

1. [niedrig] `web/app/src/locales/de.json` `transport.progress.intro` – Der Einleitungstext der Fortschritts-Seite lautet weiterhin „Zuerst sichert der Supervisor alle Module, dann spielt er die Updates nacheinander ein.“ und erwähnt den neuen ersten Schritt „Rollen angepasst“ nicht, obwohl er bei gemischten Plänen tatsächlich vor dem Backup läuft. Wer nur diesen Satz liest, erwartet keinen Rollen-Schritt. → Satz ergänzen, z. B. „Zuerst passt VereinOS die Rollen an, dann sichert der Supervisor alle Module und spielt die Updates nacheinander ein.“ (analog zu `release.intro`, das schon korrekt ist).

2. [niedrig] CLI `core/cmd/vos/stand.go` `cmdRoles` – Die angezeigte Zeile zu einem Rollen-Schritt lautet „no command by hand: vos stand apply TARGET.json in the web terminal applies the role steps“. Das weicht im Ton von den anderen Befehls-Zeilen ab (die sonst reine Shell-Befehle sind) und nennt „web terminal“, obwohl `vos stand apply` laut Doku im normalen Terminal mit Browser-Bestätigung läuft, nicht im Web-Terminal von VereinOS (eigenes Feature, siehe `docs/supervisor.md#terminal`). Das kann Admins verwirren, die den Unterschied zwischen „Terminal auf dem Server“ und „Web-Terminal“ nicht kennen. → Formulieren als Kommentar ohne „web terminal“, z. B. „no command by hand: run vos stand apply TARGET.json; it applies the role steps and asks for a confirmation in the browser.“

3. [niedrig] `core/cmd/vos/supervisor_actions.go` `refusedMessage("invalid_stand")` – Text „confirmed, but the core does not accept a role of the stand file; nothing was done“ nennt keinen nächsten Schritt (anders als die übrigen Meldungen, die stets sagen, was zu tun ist). Für einen Vorstand ohne Entwicklerhintergrund bleibt unklar, woran es liegt. → Ergänzen, z. B. „… nothing was done; check the role names and rights in the stand file and try again“.

Alle anderen geprüften Punkte sind stimmig:
- Assistent behält „Später“/„Jetzt nicht“ (`transport.later`/`transport.notNow`), inkl. Speichern des Schritts bei „Später“.
- Plan-Schritt zeigt neue/geänderte Rollen getrennt von wegfallenden Rechten, mit Kontenzahl, Warnfarbe aus Tokens; Rollennamen werden mit `\uXXXX` maskiert, nie in einer CLI-Befehlszeile.
- Hinweise `role_only_current`/`role_builtin` sind in de/en klar erklärt und erscheinen auch im Hilfetext.
- Fehlertexte `unknown_right`, `too_many_roles`, `roles_forbidden` sagen jeweils, was zu tun ist (Modul aktualisieren, Rollen von Hand anpassen, nur eigene Rechte vergeben); `roles_applied_only` erklärt verständlich, dass die Rollen schon stehen und die Modul-Updates später erneut zu starten sind.
- CLI-Hilfe/Ausgaben (`vos stand plan`, `vos stand apply`) nutzen dieselben Begriffe wie die Oberfläche („Rollen“, „Modul-Updates“, „Rollen angepasst“ bzw. engl. Pendants) und zeigen `holders` nachvollziehbar an.
- `docs/hilfe/{de,en}/transport.md` und `docs/rollen.md` sind inhaltlich und terminologisch konsistent mit CLI/Oberfläche, erklären „Nie betroffen“ (Zuweisungen, eingebaute Rollen) nachvollziehbar in Alltagsbegriffen.
- Zustände (leer: „nichts zu transportieren“; lädt; Fehler; ohne Rechte: `Forbidden`; Plan nur mit Rollen ohne Supervisor-Auftrag) sind bedacht; KI ist hier nicht betroffen.

Urteil: OK

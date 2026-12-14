# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (laut Aufgabenstellung für diese Runde); laut build.md grün (`WT/.cache/check-r2.log`).

Geprüft: Diff `dd737df..3f30b84` ändert ausschließlich Kommentare/Doku (`git diff --stat`: nur `integration_terminal_test.go`, `terminal_agent.go`, `terminal_agent_linux.go`, `terminal_applets.go`, `docs/supervisor.md`; keine Zeile Testlogik oder Produktionsverhalten geändert, insbesondere die geprüften Shell-Befehle in `integration_terminal_test.go` sind unverändert, nur der Kommentar darüber).

## Befunde zu Runde 1
1. Code 1 [mittel, AK 3] – durch Maintainer-Entscheidung 2026-11-10 erledigt. Doku (`docs/supervisor.md`, Entscheidung 1 und Abschnitte „Image“/„Restrisiken“) formuliert AK 3 jetzt konsistent als „`wget`/`nc` scheitern ohne Netz außer dem Kern“, statt der ursprünglichen Spec-Formulierung „fehlen“. Der Integrationstest (`integration_terminal_test.go:170-178`) prüft genau das (Network unreachable, nicht „command not found“) und sein Kommentar verweist korrekt auf die Entscheidung vom 2026-11-10. Kein Widerspruch zwischen Spec-Zitat, Doku und Testverhalten gefunden.
2. Code 2 [niedrig] `ptyShell.stop` – behoben durch präzisierenden Kommentar (zwei Phasen, dieselbe Deadline, Wirkung bei früh beendeter vs. nie reagierender Shell). Verständlich und deckt den tatsächlichen Code korrekt.
3. Code 3 [niedrig] doppeltes `defer cancel()` – behoben durch Kommentar, der LIFO-Reihenfolge und Zweck des zweiten `defer` erklärt. Nachvollziehbar.
4. Security 1 [niedrig] Applet-Liste ist keine Grenze – Kommentar in `terminal_applets.go` und Doku-Tabelle/Restrisiken-Absatz stellen jetzt klar, dass die Liste nur `/bin` füllt und die eigentliche Grenze der Container/Docker ist. Konsistent mit dem neuen Restrisiko-Absatz „Applets“.
5. Security 2 [niedrig] gleiche UID Shell/Agent – bewusst nicht im Code geändert (Begründung: `CAP_SETUID` wäre nötig, Tausch gegen ein schlechteres Risiko), dafür als neues Restrisiko „Shell gegen Agent“ in `docs/supervisor.md` dokumentiert, inklusive konkreter, überprüfbarer Pflichten für 21b (Leerlauf/Höchstdauer im Kern erzwingen, Token-Widerruf bei Verbindungsende, immer `DELETE` aufrufen, kein Verlass auf Rahmen `0x05`). Nachvollziehbare, für ein reines Dokumentationsupdate angemessene Antwort; die Pflicht, das in die 21b-Spec zu übernehmen, ist im build.md explizit vermerkt.

Keine neuen Befunde in dieser Runde. Keine Diskrepanz zwischen dem, was `spec.md`/die Maintainer-Entscheidung verlangen, und dem, was Doku, Kommentare und Tests jetzt aussagen.

Urteil: OK

# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag)
## Befunde
Keine.

Stichproben (Diff `b887904..e2abd96`, passend zu den Security-Befunden aus Runde 1):
- Befund „Haltefrist während des Starts“ (Security 1, mittel) behoben: `serveShell`/GET in `core/internal/terminal/confirm.go:275-279` prüft jetzt `!c.closed.IsZero()` statt `c.state != ConfirmPending`, damit eine `confirmed`-Bestätigung ohne `job` (Supervisor-Aufruf läuft noch) nicht als `404` erscheint; `DELETE` in diesem Fenster bleibt über die unveränderte State-Prüfung bei `409 confirmation_closed`. `TestConfirmWhileStarting` (`confirm_test.go:472-517`) deckt GET, DELETE und eine neue Anfrage während `runs.block` ab, inklusive einer vorgespulten Uhr über `confirmKeep` hinaus – genau das Fenster, das vorher fälschlich `404` lieferte.
- Zusätzliche Begrenzung `confirmGap` (2 s, `Request` in `confirm.go:121-136`) für Security 2 (niedrig): verhindert, dass eine Schleife aus `Request`/`DELETE` den Dialog in schneller Folge mit neuem Inhalt überschreibt. `TestConfirmRuns` und `TestConfirmNextToOutput` sind entsprechend angepasst (`ce.clock.add(confirmGap)` vor der nächsten Anfrage), `ErrTooSoon` wird in `core/internal/modules/actions.go` zu `429 too_many_requests` und in `core/cmd/vos/supervisor_actions.go` zu einer verständlichen Meldung; beides mit Tests (`actions_test.go`, `supervisor_actions_test.go`).
- UI-Sperre für „Bestätigen“ (`terminal-confirm-dialog.tsx`): `CONFIRM_HOLD_MS` sperrt den Knopf 1 s nach jedem Öffnen **und** jedem Inhaltswechsel (Schlüssel aus `id`,`action`,`module`,`all`), unabhängig vom bisherigen `inFlight`-Schutz; `aria-disabled` hält den Fokus wie dokumentiert. Test `admin-terminal.test.tsx` prüft Öffnen, Inhaltswechsel ohne Schließen und Schließen+Neuöffnen; bestehende Bestätigen-Tests warten die Sperre korrekt ab (`passHold`). e2e-Test wartet ebenfalls ab, bevor geklickt wird.
- Reihenfolge der Prüfungen in `Request` bleibt klar: zuerst die bestehende Pending/Expiry-Behandlung, danach der neue, allgemeine Block für „läuft noch“ (`ErrConfirmationPending`) und „zu schnell“ (`ErrTooSoon`); beide Fälle sind durch Tests getrennt abgedeckt, keine Überschneidung mit der bestehenden Logik.
- Die Änderungen sind minimal und auf die zwei offenen Security-Befunde begrenzt; keine neue Abhängigkeit, keine unnötige Abstraktion. Doku (`docs/supervisor.md`) und Build-Protokoll sind konsistent mit dem Code.
- Die bewusst nicht übernommenen Hinweise (UX 1/2, UI 1/2) sind im build.md nachvollziehbar begründet und ändern nichts am Kern der Spec.

Urteil: OK

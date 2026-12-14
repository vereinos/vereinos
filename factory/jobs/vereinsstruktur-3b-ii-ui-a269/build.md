## Runde 1
Status: FERTIG
Commits: b0a44d9 transport: confirm the club structure on the page and the terminal
(vorher `git merge main`: Fast-forward auf 78b79a0, keine Konflikte)

Geändert:
- `core/internal/terminal/confirm.go`: `Action` mit `WithDepartments`, `Structure []StructureStep` (Art, Schlüssel, Regel, Name aus der Datei, `reach`, `confirm`, `sensitive`, keine Personen) und den nicht serialisierten `ConfirmStructure`/`ConfirmReach`; `RoleStep` mit `reach`/`confirm` (für `role:<id>`); Nachricht an den Browser mit `with_departments` und `structure`; `readAction` nimmt für `transport` `confirm_structure`/`confirm_reach` an (für andere Aktionen 400); der Runner bekommt die gespeicherte Aktion plus das, was der Browser bestätigt hat; `maxConfirmBody` 1 KiB → 64 KiB; `MaxStructureSteps = 200`.
- `core/internal/transport/http.go`: Terminal-Weg lehnt Pläne mit Bestätigungsbedarf nicht mehr vorab ab; `ask` füllt Struktur und Schalter, über 200 Struktur-Schritte `409 too_many_structure_steps`; `RunConfirmed` plant mit `WithDepartments`, prüft `check`, dann `plan.confirmed(...)` (sonst `409 confirmation_required`); `release` prüft die Bestätigung zusätzlich gegen den Plan der schreibenden Transaktion (`errNotConfirmed` → `409 confirmation_required` mit `reach`), für Web und Terminal.
- `core/internal/transport/transport.go`, `structure.go`: `terminalStructure`, `sensitiveOf` (sensible Rechte einer gebundenen Rolle aus Datei, sonst Produktion); totes `needsConfirmation` entfernt.
- `core/cmd/vos/stand_apply.go`, `stand.go`, `supervisor_actions.go`: `confirmation_required` verweist auf die Bestätigung im Browser neben dem Web-Terminal; `structure_*` ohne `journalctl` („ask whoever runs the server“); neuer Text `too_many_structure_steps`; Zeile unter Struktur-Schritten in `vos stand plan`: „by vos stand apply [--with-departments ]TARGET.json, confirmed step by step in the browser“; Texte für bestätigte, aber abgelehnte Transporte (`confirmation_required`, `structure_*`). Goldens neu geschrieben.
- `web/app/src/lib/transport.ts`: `PlanStep` mit Struktur-Feldern, strenges `toPlan` (Schlüssel, Art, Regel, `reach`/`confirm` nur zusammen, unbekannte Schritt-Arten → `invalid_response`), `STRUCTURE_KINDS`, `STRUCTURE_NOTE_CODES`, `structureStepsOf`, `reachStepsOf`, `reachesOf`, `sensitiveRightsOf`, `planTransport(text, {withDepartments})`, `applyTransport(text, plan, {withDepartments})` (Zahlen nur aus dem übergebenen Plan), `StoredTransport.withDepartments`, `RIGHT_GROUPS_READ`.
- `web/app/src/components/transport-structure.tsx` (neu): gemeinsame Liste mit Kästchen für Seite und Terminal-Dialog, Warnung bei sensiblen Rechten (Warnfarbe, `aria-describedby`), Namen über `roleName`.
- `web/app/src/pages/admin-transport.tsx`: Schalter (checkbox mit `role="switch"`, plant neu), Abschnitt „Vereinsstruktur“ in Plan und Freigabe, Hinweise mit Handlungsempfehlung, „Transport starten“ aria-disabled bis alle Kästchen gesetzt, Neuladen und Leeren bei `plan_changed`/`confirmation_required` mit `reach`, `confirmDetail` mit Struktur-Schritten, eigene Texte für 403 mit `core.groups.read`, `roles_forbidden` mit `rights`, `structure_conflict`/`structure_invalid`; Download nur mit `core.groups.read`; alte Rollen-Editor-Hilfe-Links entfernt.
- `web/app/src/lib/terminal.ts`, `components/terminal-confirm-dialog.tsx`: `parseConfirm` liest `with_departments`/`structure` streng (≤ 200, Schlüssel, Regel ≤ 20 Zeilen, Bestätigungsschlüssel einmalig), `confirmRequest` sendet `confirm_structure`/`confirm_reach` aus der Anfrage; Dialog zeigt die Struktur mit Kästchen, „Bestätigen“ bleibt aus bis alle gesetzt sind; Problemtexte `confirmationRequired`, `structure`.
- `web/app/src/locales/{de,en}.json`: alle neuen Texte, Plural für Personen, 0 = „Wirkt noch für niemanden“; „gebunden“/„bound“ aus Transport-Texten entfernt; `transport.confirmationHelp` entfällt.
- `docs/hilfe/{de,en}/transport-struktur.md` (neu, 38 Zeilen), `transport.md` verlinkt sie in #plan (und nennt `core.groups.read` beim Download), `hilfe_test.go` und `lib/help.ts` kennen die Seite.
- `docs/stand.md` (Kasten ersetzt, Abschnitt „In der Oberfläche“/„Im Web-Terminal“ statt „Noch nicht in der Oberfläche“, `too_many_structure_steps`), `docs/terminal.md`, `docs/rollen.md`, `docs/konzept-vereinsstruktur.md`.
- Tests: Go (`TestApplyStructureTerminal`, `…ReachChanged`, `…TooMany`, `TestReleaseChecksConfirmationInTx`, `TestSensitiveOf`, `TestConfirmTransportStructure`), vitest (`transport.test.ts`, `terminal.test.ts`, `admin-transport.test.tsx` Block „club structure“, `admin-terminal.test.tsx`, `admin-transport-core.test.tsx`), e2e `transport.spec.ts` (Struktur-Plan mit langen Schlüsseln, allen Hinweisen, Warnung, Kästchen) und `terminal.spec.ts` (Bestätigung mit Struktur).

Prüfungen:
- `./scripts/check` – grün (`# skipped 0`, „all checks passed“)
- `./scripts/browsercheck --core --flow core/transport` – grün 4/4 (360 px/Desktop, hell/dunkel)
- `./scripts/browsercheck --core --flow core/terminal` – grün 4/4 (Hinweis „axe ungeprüft“ color-contrast hinter dem Dialog, wie vorher; kein Befund)

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Sicherheitskern Terminal-Weg: Der Browser schickt `confirm_reach`, `RunConfirmed` vergleicht mit dem neu gerechneten Plan (`confirmed`), `release` vergleicht in der schreibenden Transaktion noch einmal Plan-ID **und** Bestätigung (`again.confirmed`), danach prüft `sameReach` nach jedem Schritt. Der Client rechnet keine Zahl selbst: Seite nimmt `reachesOf(plan)` des zuletzt geladenen Plans, Dialog `reachesOf(request)` der Nachricht.
- `AK 7/8` sind umgesetzt, nicht als 3b-iii abgetrennt.
- AK 6 nennt „Gruppen bearbeiten“/„Gruppen lesen“; die Seite nimmt wie verlangt die Namen aus dem Rollen-Editor (`roles.rightShort`): „Gruppen verwalten“/„Gruppen ansehen“.
- Signatur `applyTransport(text, plan, {withDepartments})` statt `(text, planId, {withDepartments, confirmReach})`: so kann die Seite keine fremde Zahl übergeben; `confirm_reach` entsteht nur aus dem Plan-Objekt.
- Neuer Code `409 too_many_structure_steps` (nur Terminal-Weg, > 200 Struktur-Schritte, die Grenze von `parseConfirm`): sonst würde der Browser die Nachricht verwerfen und die Shell bis zum Ablauf warten. Text in CLI und docs/stand.md.
- Namen in der Terminal-Nachricht gehen roh (JSON) wie bei Rollen und werden im Browser mit `roleName` maskiert (gemeinsame Komponente); Logs zählen nur.
- Die sensiblen Rechte einer Verbindung kommen auf der Seite aus der Stand-Datei (wie `vos stand apply`), im Terminal aus `sensitive` des Kerns (Datei, sonst Produktion). `role:<id>`-Schritte erscheinen als Eintrag „Rolle … bekommt ein sensibles Recht“ mit Kästchen in der Struktur-Liste.
- Der Schalter ist ein natives `<input type="checkbox" role="switch">` (kein Switch in `web/ui`).

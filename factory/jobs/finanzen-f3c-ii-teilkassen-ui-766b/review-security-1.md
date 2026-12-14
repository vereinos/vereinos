# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- `GET /api/roles` (`modules/finanzen/internal/api/server.go:253`, `scope.go:89`): Recht `finanzen.einrichten`, kein `partial` → Nullwert `partialDeny`, also auch mit `finanzen.teilkasse` und mit lesen+Teilkasse `403` (in `TestRoles` geprüft). Zeitlimit `coreCheckLimit`, Kernfehler/fehlendes Verzeichnis → `503 core_unavailable` ohne Interna. Antwort nur `{id,name}`: `coredir.Role` hat keine Members-Feld, Inhaber fallen beim Dekodieren weg; der Test prüft, dass weder `members` noch `sub` im Body stehen, und dass Log/Audit weder Rollen noch Inhaber nennen (nur die Anfragezeile mit Route). Fehlt `roles` in der Kern-Antwort → `ErrUnavailable` (fail closed). `TestPartialTable` unverändert und grün; die README-Routentabelle nennt die Route als gesperrt.
- Oberfläche Teilkasse: `permissionsOf` macht `subCash` nur ohne `finanzen.lesen`; `close`/`setup` bleiben an `lesen` gebunden. Fehlendes `sub_cash` → keine Seite, kein Abruf (fail closed, nie „alle“); leere `account_ids` → nur Leerzustand. `/overview` und Einrichten-Routen über `NotForSubCash`/`SetupOnly` – nichts darunter lädt. `StatusBanners` fragt `/api/settings` nur mit `read`, Kassenbuch fragt die Übersicht nur mit `read`. Verbleibende Abrufe der Teilkassen-Seiten (`/api/me`, `/api/years`, `/api/categories`, `/api/cost-centers`, `/api/accounts`, `/api/entries`, `/api/drafts`, `/api/restore`, Zählrouten) sind laut Routentabelle erlaubt oder gefiltert. Fremde Konten filtert ohnehin der Server (F3b).
- Kontenseite/Dialog: `useRoles`/`useSubCash` nur auf der Seite hinter `SetupOnly`; Rollen-Query mit `gcTime: 0`, ohne Retry. Konto-ID im Pfad über `id()` kodiert. Rollennamen werden als React-Text gerendert (kein `innerHTML`). Höchstgrenze 8 nur Komfort, Server prüft `409`/`422`.
- Kein neues `localStorage`/`sessionStorage`, kein `console.*`, kein `dangerouslySetInnerHTML` im Diff.
- Testkern: Kai nur in `core/cmd/vos-testcore` (nicht in `packaging/`, nicht im Release); `-partial-rights` wird wie `-rights` gegen `provides.rights` geprüft (`slices.Concat`, `TestRunPartialRights` mit `core.admin` abgelehnt); `personRights.HasRight` gibt Kai nur `partial`, anderen Personen nichts Neues. `vos_rights` jetzt immer Liste statt `null`: `sdk/vosauth/idtoken.go` behandelt `null` und `[]` gleich (leere Rechte), keine Rechteausweitung für andere Module.
- `scripts/browsercheck`: `-partial-rights "$partial_rights"` in Anführungszeichen, Wert fest im Skript; leer für andere Module → keine Rechte für Kai.
- DSGVO: `docs/datenschutz/finanzen.md` Zeile `role_directory` nennt jetzt Rollennamen an die Oberfläche (ohne Inhaber), Zweck und Speicherdauer (nur Arbeitsspeicher), Zugriff nur mit `finanzen.einrichten`. Keine neue Datenart, kein Einfluss auf `/vos/export`/`/vos/erase`.
- Lieferkette: keine neuen Abhängigkeiten (Go oder pnpm).
- Tests: `go test ./modules/finanzen/... ./core/cmd/vos-testcore/...` grün.

Urteil: OK

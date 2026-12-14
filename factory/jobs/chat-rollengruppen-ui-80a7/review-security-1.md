# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Rechte nur auf dem Server: `/neu/rolle` blendet nur aus; `POST /api/v1/conversations/groups` mit `role` prüft weiter `CreateRoleGroup` beim Kern (3d-i). `role_taken` liefert `conversation` nur an Mitglieder (`modules/chat/internal/api/roles.go:94`). Die Oberfläche springt mit der Kennung nur nach `/c/:id`, der Server liefert den Verlauf nur an Mitglieder.
- Keine neue Preisgabe über Rollen oder Gruppen: Die Gruppeninfo (`web/chat/src/components/group-info.tsx`) nimmt Name, Beschreibung und Mitglieder nur aus `state.conversations` (`GET /api/v1/conversations`, nur eigene Gespräche). Bei fremder oder unbekannter `/c/:id/info` steht „nicht gefunden“, Direktgespräche leiten auf `/c/:id` weiter. Rollennamen kommen nur aus `GET /api/v1/roles`, also nur eigene Rollen. Fehlt die eigene Rolle, steht der Text ohne Namen.
- XSS: Rollen-, Gruppen-, Beschreibungs- und Personennamen werden nur als React-Textknoten oder Attribut (`aria-label`) ausgegeben. i18next `escapeValue: false` ist sicher, weil kein `dangerouslySetInnerHTML` und kein `<Trans>` mit HTML verwendet wird. `Link to={`/c/${r.conversation}`}` ist eine relative Route mit fester Vorsilbe, kein `javascript:`-Ziel möglich.
- Rollen nur im Speicher: `roles` liegt im Store-Zustand, wird beim Abmelden zurückgesetzt und nicht in session-/localStorage geschrieben (Web Storage nutzt nur `lib/renew.ts`, unverändert).
- `/vos/export`: `group_role` kommt aus `c.role_id` per Platzhalter-Query (keine Injection). Bei Direktgesprächen ist der Wert immer `null`, bei Gruppen ohne Bindung ebenfalls. Der Go-Test in `modules/chat/internal/vos/vos_test.go` deckt alle drei Fälle ab und läuft grün. Es gibt keine neue Datenart und keine neue Löschfrist, `/vos/erase` bleibt unverändert, Doku in `docs/datenschutz/chat.md` ist ergänzt.
- Testkern: `GET /api/v1/module/roles` hängt an `clientOK` (Basic-Auth, `subtle.ConstantTimeCompare` für ID und Secret), 401 mit `WWW-Authenticate`. Die Warnung im Log nennt kein Subject. Rollen und Personen sind erfunden. `vos-testcore` ist nicht im Release: `packaging/packaging_test.go:304ff.` prüft das, `scripts/release` und `packaging/` nennen ihn nicht, und der Test läuft grün.
- Eingaben: Name und Beschreibung werden auf dem Client nur zur Bedienung begrenzt (`MAX_NAME`/`MAX_DESCRIPTION`). Die Grenzen setzt weiter der Server (3d-i, Chat-API unverändert).
- Modulgrenze unverändert, keine neuen Abhängigkeiten (weder `go.mod` noch `package.json`/Lockfile geändert), keine Geheimnisse im Code. Die Konstante `testSecret` steht nur im Test.
- Ausgeführt: `go test ./core/cmd/vos-testcore/ ./packaging/ ./modules/chat/internal/vos/ ./modules/chat/internal/store/`, alle grün.

Urteil: OK

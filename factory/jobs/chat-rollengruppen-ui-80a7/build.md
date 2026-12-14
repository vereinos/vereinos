## Runde 1
Status: FERTIG
Commits: 062ba86 chat: create role groups and show group info in the UI
Geändert:
- `web/chat/src/lib/api.ts`: `Conversation.role`, Typ `Role`, `api.roles()`, `api.createRoleGroup()` (Body `{role, name[, description]}`, nie `members`), `MAX_NAME`/`MAX_DESCRIPTION`, `ApiError.conversation` für `409 role_taken`.
- `web/chat/src/lib/chat.ts`: Zustand `roles` (`loading|ok|unavailable`, nur im Speicher), `loadRoles()` (frisch, ein Abruf zur Zeit), `ensureRoles()` (einmal, für Kopfzeile/Gruppeninfo), `createRoleGroup()` übernimmt die Gruppe wie `startDirect` und trägt die Kennung in die Rollenliste ein; Abmelden setzt Rollen zurück. `role` aus SSE kommt über das bestehende `upsert`.
- `web/chat/src/app.tsx`: Routen `/neu/rolle` und `/c/:id/info` (Liste markiert das Gespräch auch in der Gruppeninfo).
- `web/chat/src/components/new-conversation.tsx`: Eintrag „Gruppe für eine Rolle“ nur bei ≥ 1 Rolle.
- `web/chat/src/components/new-role-group.tsx` (neu): Formular mit Radiogruppe (nach Name), „Gruppe öffnen“ für gebundene Rollen, Name/Beschreibung/Hinweis, Fehlerbehandlung laut Spec, Fokus auf Überschrift.
- `web/chat/src/components/group-info.tsx` (neu): Gruppeninfo nur lesend, `useRoleName`; Direktgespräch unter `/info` leitet auf `/c/:id`.
- `web/chat/src/components/conversation-view.tsx`: Unterzeile „Rolle: …“/„Rollengruppe“, Menüeintrag „Gruppeninfo“ bei Gruppen, Hinweis bei fehlender Sprungnachricht, `HIGHLIGHT_MS` entfernt (Hervorhebung bis `blur`/nächster Sprung/Gesprächswechsel).
- `web/chat/src/components/search.tsx`: Pfeil hoch im Feld → letzter Treffer.
- `web/chat/src/locales/{de,en}.json`: neue Schlüssel (`roleGroup.*`, `groupInfo.*`, `errors.roleGroup.*`, `history.info|role|roleGroup|jumpMissing`, `newConversation.roleGroup`).
- Tests: `roles.test.tsx` (neu, Kriterien 1–3, SSE-Rolle, Handy/Desktop), `search.test.tsx` (Kriterien 4–5), `test/helpers.tsx` (`role: null`).
- `modules/chat/internal/store/privacy.go` + `internal/vos/vos_test.go`: `group_role` im Export, Test mit Rollengruppe, normaler Gruppe, Direktgespräch.
- `modules/chat/internal/webui/webui_test.go`: `/neu/rolle`, `/c/5/info` liefern die Hülle.
- `modules/chat/module.json` 2026.11.3; `README.md`, `Dockerfile` (Tag im Kommentar), `docs/datenschutz/chat.md`: Doku zu Oberfläche, Export, Rollennamen nur im Speicher.
- `core/cmd/vos-testcore/testcore.go` + Test: `GET /api/v1/module/roles` (trainer: Anna, Bernd; kasse: Clara), gemeinsamer `writeTagged` für ETag/304; `TestRoleDirectory`.
- `web/e2e/flows/chat/rollengruppe.spec.ts` (neu), `docs/browserpruefung.md` (Testkern-Rollen, Ablauf, Grenzen).
Prüfungen: ./scripts/check – grün; `vos module validate modules/chat/module.json` – grün; `./scripts/browsercheck --module chat` – grün, 16/16 (Bericht `WT/.cache/browsercheck/20261110T085159Z/`). Der erste Lauf hatte einen axe-Befund (label-content-name-mismatch an „Gruppe öffnen“, aria-label „Gruppe für „Kasse“ öffnen“); behoben mit „Gruppe öffnen: {{role}}“.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Fehlertexte stehen unter `errors.roleGroup.*` statt direkt in `errors.*`: `errors.network` und `errors.rate_limited` sprechen von „Nachricht“ und passen nicht zum Formular. `errors.generic` wird wiederverwendet.
- Die Hervorhebung endet bei `blur` der Nachricht; das Zurücksetzen bei Gesprächswechsel ist ein `useLayoutEffect` vor dem Sprung-Effekt, sonst löschte er beim Öffnen per Klick die gerade gesetzte Hervorhebung.
- Hinweis der Browserprüfung (kein Fehler): Radiobutton 20 × 20 px; Ziel ist die ganze Zeile (Label, 48 px hoch), wie in `web/app`.
- Der Ablauf `chat/rollengruppe` verzweigt: das erste Projekt legt an, die anderen sehen „Gruppe öffnen“ oder bekommen `role_taken` mit Kennung. Fehlerfälle des Formulars prüft nur vitest.
- `docs/browserpruefung.md` hat (schon vor diesem Job) keine Zeile für `chat/suche`; nicht ergänzt.

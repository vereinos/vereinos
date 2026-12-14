## Runde 1
Status: FERTIG
Commits: 41f9efa imkerei: share apiaries with own helpers and guests
Geändert:
- `modules/imkerei/module.json`: 2026.11.8, `core.helpers.read`, Recht `imkerei.helfen` mit `guest_rights` und Namen de/en; keine `role_hints`, kein `right_requires` (liegt auf diesem Branch nicht vor; Merge mit rollen-seite-44ff nötig).
- `packaging/module-images.json`: Eintrag `imkerei` entfernt.
- `internal/directory`: zweiter Abruf `GET /api/v1/module/helpers` mit eigenem ETag, je Anfrage Timeout und Body-Grenze; Snapshot mit `Helpers(host)`, `Allowed(host, sub)`, `Known(sub)`, `Name` (Mitglieder vor Helfern); `Find` → `FindFor(host, sub)`; `Config.Reconcile` bekommt den Snapshot.
- `internal/store`: `Actor.SharesOnly` (`accessCTE` mit `:owned`); `Reconcile(ctx, Directory)` gleicht je Paar Halterin–Helfer ab (`Allowed`), Verfasser über `Known`; `TreatmentProducts`/`FeedTypes` ohne eigene Daten bei SharesOnly.
- `internal/api`: Allowlist `helperRoute` zentral in `apiWith` (Kontextmarke → `actorOf`); `GET /api/directory` mit `helpers`/`members`; `POST …/members` über `FindFor`, eine 400-Meldung für unbekannt und fremdes Paar; `/vos/records` (directory, apiary_members, missing_authors) ergänzt.
- `core/cmd/vos-testcore`: `GET /api/v1/module/helpers` (Anna → Bernd, Tom Gartenfreund (Gast); Clara → Gina Gast) mit Test gegen `vosconform.ValidateHelpers`.
- `core/internal/roles/*_test.go`: nur Tests, die das echte Imkerei-Manifest lesen (neues Recht in den Erwartungen, `GuestRights` in den künstlichen Manifesten geleert).
- `web/imkerei`: `RIGHT_HELP`, `lib/rights.ts` (`canEditAt`, `mayEdit`) für `permissions.ts`, `sync.ts`, `offline.ts`; Navigation „Stände“ für helfen-only, `/` leitet nach `/apiaries`; Dialog mit „Meine Helfer“ (Badge „Gast“), „Weitere Mitglieder“, gemeinsame Suche/Radiogruppe, Hinweis mit Link `<coreUrl>/konto/helfer`; Texte de+en.
- `web/e2e/flows/imkerei/freigaben.spec.ts`: Tom als Gast wählbar, Gina nicht sichtbar, Clara unter „Weitere Mitglieder“.
- Doku: `modules/imkerei/README.md` (Verzeichnis, Freigaben, Abschnitt „Recht helfen“, Rechte, Oberfläche), `docs/datenschutz/imkerei.md`.
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --flow imkerei/freigaben – grün (4/4, Exit 0)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Orchestrator-Abweichung umgesetzt: Helfer 403/404 → frisch ohne Helfer (Mitglieder-Freigaben wirken, Gast-Freigaben bekommen `missing_since`), einmalige Info-Logzeile mit Status; 401 der Helfer verwirft sofort wie 401/403 der Mitglieder; 5xx/Timeout/kaputtes JSON → nicht frisch (bis MaxAge bleibt der letzte Stand). Tests: `TestHelperFailures` (directory), `TestAddHelperRefused` (api).
- `GET /api/me` steht zusätzlich in der Allowlist (Spec: „liefert die Rechte wie bisher“; ohne sie wäre die Oberfläche für helfen-only tot).
- `GET /api/apiaries/{id}/members` ist für helfen erreichbar, gibt Helfern aber wie bisher 403 (nur Halter); im Test so erwartet.
- Spec sagt `present func(owner, sub)`; umgesetzt als Interface `store.Directory{Allowed, Known}`, weil Verfasser zusätzlich `Known(sub)` brauchen; `*directory.Snapshot` erfüllt es direkt.
- Test-Env der Imkerei (`env_test.go`): `setDirectory` entfernt wie der Kern Paare ausgeschiedener Mitglieder, sonst hielte Bernds Helfer-Paar alte „Mitglied fehlt“-Tests am Leben.
- Merge-Konflikte erwartet: `module.json` (rollen-seite-44ff, gleiche Version), `vos-testcore` (gastkonten-4b-7feb), `core/internal/roles/*_test.go` falls rollen-seite sie auch anfasst.

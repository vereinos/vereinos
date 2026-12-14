## Runde 1
Status: FERTIG
Commits: 8ffaa17 roles: rights with prerequisites, role editor as its own page (vorher `git merge main`: Fast-Forward auf 08a87b1)
Geändert:
- `core/internal/access/access.go` (+Test): `Requires(Right)`, gibt eine Kopie zurück; Test prüft Katalog, Zyklenfreiheit, Kopie.
- `core/internal/manifest/manifest.go`, `rightrequires_test.go`: `provides.right_requires`, `validateRightRequires` (eigene Rechte, kein Selbstbezug, keine Doppelten, 1–8, keine Zyklen), `role_hints` müssen abgeschlossen sein, `ParseInstalled` lässt kaputtes Feld weg (`ignored` = `provides.right_requires`); Schema-Abgleich und Test mit Imkerei-Manifest.
- `sdk/module.schema.json`, `sdk/pflicht-endpunkte.md`: Feld und Abschnitt „Voraussetzungen der Rechte (optional)“.
- `core/internal/roles/catalog.go`: `GroupRight.Requires`, `Catalog.Requires`, `Catalog.WithRequirements`, `missingRequirement` (Regel „keine neue Lücke“, Voraussetzung außerhalb des Katalogs zählt nicht).
- `core/internal/roles/roles.go`: `CodeMissingRequirement`, gemeinsame `checkRights` für `CreateRole`, `SetRights`, `ApplyDefinitionsFrom`.
- `core/internal/roles/http.go`: `requires` je Recht (immer Array).
- `core/internal/roles/requires_test.go` + angepasste Tests: Akzeptanz 4–6 (POST 400/201, Altrolle per SQL lesbar und unverändert wirksam, PUT mit alter Lücke 200, neue Lücke 400, `roles.read` entfernen 400, `ApplyDefinitions` gleich).
- `core/internal/modules/rolehints.go` (+Test `TestRoleHintsAddRequirements`): `missing` enthält fehlende Voraussetzungen, Übernahme gibt sie mit; `RoleService` bekommt `Catalog()`.
- `core/internal/transport/*`: `RefusalMissingRequirement` → `409 missing_requirement` beim Anwenden (+Test).
- `core/cmd/vos/stand_apply.go`, `supervisor_actions.go` (+Test): Text für `missing_requirement`.
- `core/internal/oidc/clients.go`, `core/cmd/vos-core/manifest_names_test.go`: Warnung zu weggelassenen Manifest-Feldern allgemeiner formuliert (nennt jetzt auch Voraussetzungen/Vorschläge).
- Bestehende Tests (vos-core wiring, transport, roles): Testrollen um Voraussetzungen ergänzt (z. B. `roles.write` + `roles.read`).
- `modules/imkerei/module.json`: `right_requires`, Version 2026.11.8 (+`mcptool_test.go`); `packaging/module-images.json`: Pin `imkerei` entfernt.
- `web/app/src/lib/roles.ts` (+Tests): `requires` im Katalog, `getRole`, `rightShortKey`, `requirementsOf`, `prerequisites` (transitiv), `dependents`, `fillGaps`, `catalogGrants` (aus roles.tsx verschoben), `ROLE_NEW_PATH`/`roleEditPath`.
- `web/app/src/pages/role-edit.tsx` (+`role-edit.test.tsx`): neue Seite mit drei Schritten; `components/editor-page.tsx`: Seitenhülle mit Prop `blocked` für die spätere Bedingung „nur am Computer“.
- `web/app/src/components/role-editor.tsx`: Dialog entfernt, nur noch gemeinsame Helfer (`roleProblem` inkl. `missing_requirement`, `useRoleWrite`, `checkRoleFields`, `rightName` mit Kurztitel, `RightLabel`, `groupTitle`).
- `web/app/src/pages/roles.tsx` (+Tests): verlinkt auf die Seiten, zeigt Meldung nach dem Speichern (Router-State), Kurztitel der Kern-Rechte auf den Karten.
- `web/app/src/app.tsx`: Routen unter `RequireRight core.roles.write`.
- `web/app/src/pages/admin-transport.tsx` (+Test): Text für `missing_requirement`.
- `web/app/src/locales/de.json`, `en.json`: `roles.rightShort.*`, neue Editor-Texte, `roles.notice.saved`, `transport.error.missing_requirement`; tote Schlüssel `roles.editor.chosen_*`, `roles.notice.rightsSaved` entfernt.
- `web/e2e/flows/core/rollen.spec.ts`, `docs/browserpruefung.md`: Ablauf für die neue Seite.
- Doku: `docs/rollen.md` (Rechtemodell „Voraussetzungen“, Transport, In der Oberfläche, API, Fehlercode-Tabelle, vorgeschlagene Rollen), `docs/architektur.md` Abschnitt 4, `docs/stand.md` (Ablehnung), `docs/hilfe/de|en/rollen.md` (neuer Abschnitt `#voraussetzungen`, Seite mit Schritten).
Prüfungen: ./scripts/check – grün (# skipped 0). ./scripts/browsercheck --core – grün, 92/92 (23 Abläufe × 4 Projekte: 360 px/Desktop, hell/dunkel), keine axe-, CSP- oder Zielgrößen-Befunde.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Akzeptanz 2 / `ParseInstalled`: Bei einem *nicht abgeschlossenen role_hint* (die Voraussetzungen selbst sind gültig) fällt `provides.role_hints` weg, nicht `right_requires` – so wie jeder kaputte Vorschlag. Die Voraussetzungen sind für jedes Speichern wichtig, die Vorschläge nur beim Hinzufügen. Für Fremd-/unbekanntes Recht, Selbstbezug, Zyklus, Doppelte, leere Liste fällt `right_requires` weg (getestet in `TestParseInstalledRightRequires`).
- Eine leere Liste `"recht": []` lehne ich ab (1–8), wie bei `role_hints`.
- Rolle mit der Kennung `neu` kollidiert mit `ROLES_PATH/neu`; sie wird über `/verwaltung/rollen/neu?bearbeiten` bearbeitet (`roleEditPath`, getestet). Keine Reservierung im Kern, damit bestehende Rollen `neu` weiter gehen.
- Bearbeiten speichert erst `PUT …/rights` (falls geändert), dann `PATCH` (falls der Name geändert ist); beide unter einer Wiederanmeldung. Scheitert nur der zweite Aufruf, sind die Rechte schon gespeichert; „Erneut versuchen“ wiederholt beides (PUT ist dann ohne Änderung).
- `missing_requirement` beim Transport findet erst das Anwenden (wie `roles_forbidden`), nicht der Plan; der Spec verlangt nur Text in CLI und Seite.
- Ankreuzen eines Rechts, dessen Voraussetzung man selbst nicht hat (Altlücke in der eigenen Rolle), wählt die Voraussetzung trotzdem mit; der Kern lehnt dann mit `403` ab (Text „Niemand vergibt mehr …“).
- Die Kurztitel (`roles.rightShort.*`) stehen jetzt auch auf den Rollen-Karten der Liste; die langen Texte nur noch als Erklärung im Editor.

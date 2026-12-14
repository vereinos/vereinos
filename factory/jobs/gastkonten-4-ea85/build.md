## Runde 1
Status: FERTIG
Commits: a0c8729 Add helper directory and guest rights for modules (davor `git merge main`, Fast-Forward auf 00e2d8a)
Geändert:
- `core/internal/manifest/manifest.go`: nur additiv – `HelpersRead` in `CorePermissions`, Feld `Provides.GuestRights`, Aufruf `validateGuestRights` in `Validate`, `dropInvalidGuestRights` in `ParseInstalled` (Doku-Kommentar ergänzt).
- `core/internal/manifest/guestrights.go` (neu): `HelpersRead`, `MaxGuestRights`, `validateGuestRights` (⊆ rights, je einmal, 1–8, mindestens ein Recht bleibt draußen), `dropInvalidGuestRights` (fail-closed als Ganzes), `IsGuestRight`, `ValidGuestRights` und `ValidRightName` für die Katalogprüfung im Kern; Tests `guestrights_test.go` (tabellengetrieben, Schema-Abgleich, ParseInstalled).
- `sdk/module.schema.json`: `core.helpers.read` und `provides.guest_rights`.
- `core/internal/helperdir/` (neu): Handler nach Vorbild memberdir/roledir über `moduledir.Authorize`/`WriteJSON`; Paare aus `helper_relations` mit aktivem Gastgeber-Konto (`kind='regular'`) und aktivem Helfer, Gastgeber mit vereinsweitem Nicht-Gast-Recht (`Rights.HasRight`, Fehler → 500), Gäste nur bei gespeicherten `guest_rights`; Sortierung (host, sub); Logs nur Modul/Anzahl/Status. Tests decken AK 4–7 ab (inkl. JSON-Schlüssel gegen `vos-helpers.v1`, Antwort gegen `vosconform.ValidateHelpers`).
- `core/cmd/vos-core/helperdir_wiring.go`, `backchannel.go`, `main.go`: nur am Rückweg eingehängt, Rechte aus `c.roles`; Wiring-Test über Socket und TCP mit echtem Rollendienst, öffentliche Adresse 404.
- `core/internal/supervisor/catalog.go`: `guest_rights`, `guest_right_names` je Eintrag, `previous.guest_rights`; Tests (Katalogfelder, `consentChanges` meldet `provides` bei neuen Gast-Rechten – AK 7).
- `core/internal/modules/jobs.go`, `manage.go`: Felder durchreichen und prüfen (ungültig → Eintrag weg mit `problem=guest_rights`; älterer Supervisor → `[]`); Tests angepasst/ergänzt.
- `core/internal/records/records.go`: Eintrag `helpers`, Empfänger „später“ → tatsächliche Übermittlung an Module mit `core.helpers.read`, auch Beziehungen zwischen Mitgliedern; Test erweitert.
- `sdk/contracts/vos-helpers.v1.json`, `sdk/vosconform/helpers.go` (`Helpers`, `ValidateHelpers` mit Duplikat-/Sortierprüfung, `CheckGuestRights`), `sdk/testdata/vos-helpers/answer.json`, Tests.
- `sdk/kern-erreichen.md` (Abschnitt „Helferverzeichnis“ mit den vier Regeln), `sdk/pflicht-endpunkte.md` (Abschnitt „Gast-Rechte“), `docs/datenschutz/gaeste.md` (Abschnitt „Helferverzeichnis für Module“), `docs/datenschutz/mitgliederverzeichnis.md` (Verweis), `docs/supervisor-schnittstelle.md` (Katalogfelder), `docs/browserpruefung.md` (Ablauf `core/modul-gaeste`).
- `web/app/src/lib/modules.ts`: `core.helpers.read`, `guestRights`/`guestRightNames`, `previous.guestRights`, `newGuestRights`; `components/module-guest-rights.tsx` (neu, Abschnitt „Gäste“ und Liste), `module-dialogs.tsx` (Abschnitt im Installationsdialog), `module-update-dialog.tsx` („Neue Gast-Rechte:“ unter `provides`), Locales de/en; vitest `pages/admin-modules-guest-rights.test.tsx`; Playwright-Ablauf `web/e2e/flows/core/modul-gaeste.spec.ts`.
Prüfungen: ./scripts/check – grün („all checks passed“, `# skipped 0`). `./scripts/browsercheck --core --flow core/modul-gaeste` grün (4/4, Exit 0), `--flow core/module-update` grün (Exit 0, keine neuen Befunde).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Merge-Rücksicht: `manifest.go` nur um ein Feld, eine Konstante in `CorePermissions` und zwei Aufrufe ergänzt; alles andere in `guestrights.go`. `ParseInstalled` hängt `dropInvalidGuestRights()` an `dropInvalidLabels()` an.
- Leeres `"guest_rights": []` wird abgelehnt (wie leere `role_hints`/`counters`); `omitempty` schreibt es ohnehin nie.
- Der Katalog liefert eigene Felder `guest_rights`/`guest_right_names` statt ein allgemeines `right_names`, damit es nicht mit rollen-seite-44ff kollidiert. Die Prüfung im Kern kennt `provides.rights` nicht und prüft daher nur Präfix, Muster, Eindeutigkeit, ≤ 8 (die volle Prüfung macht der Supervisor mit `manifest.Parse`).
- Gastgeber-Recht: `roles.HasRight` – `admin` hält implizit jedes nicht-explizite Modulrecht, ist also Gastgeber in jedem Modul. Das entspricht „vereinsweites Recht“ wie im Spec, sollte aber bewusst so sein.
- Die Warnung in `oidc.ClientManifests` für `ignored` nennt nur Namen; bei `provides.guest_rights` ist der Text etwas ungenau (Feldname steht aber in `fields`). Nicht geändert, um `oidc` nicht anzufassen.
- `vos-testcore` hat noch keinen Nachbau von `/api/v1/module/helpers`; Job 5 (Imkerei) braucht ihn für die Browserprüfung des Moduls.

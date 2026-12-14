## Runde 1
Status: FERTIG
Commits: 560f6c5 Tighten Dockerfile check, group wizard key, roles through groups
Geändert:
- `packaging/epoch_test.go`: `type=` ohne Rücksicht auf Groß-/Kleinschreibung (Schlüssel und Wert), jede RUN-Zeile mit `\` am Ende abgelehnt (`arg == "\\"` entfällt), `# escape=` im Kopf der Datei abgelehnt (Regex `(?i)^#\s*escape\s*=`, nur in den führenden Kommentarzeilen wie bei Docker); 10 neue Tabellenfälle.
- `modules/chat/Dockerfile`, `modules/imkerei/Dockerfile`: die vier RUN-Zeilen mit `\` aufgelöst (`go build` und `mkdir` als zwei RUN, sbom-Aufruf auf einer Zeile), sonst wäre `TestDockerfileInputs` an der neuen Regel gescheitert. Das Image bleibt inhaltlich gleich; die Module-Epoch wandert dadurch auf diesen Commit.
- `core/internal/roles/groups.go`: `rolesWithOrigins` mit Map id → Herkunft; `ConfirmationError.Rights`, `confirmReach` bekommt die auslösenden Rechte; `addsSensitive` → `addedSensitive` (sortiert, ohne Doppelte). Beim Binden alle sensiblen Rechte der Rolle, bei SetRights nur die neuen.
- `core/internal/roles/roles.go`, `http.go`: 409 ergänzt `"rights": [...]` (additiv).
- `core/internal/roles/http_groups_test.go`: erwartete 409-Antworten mit `rights`; SetRights-Fall prüft, dass nur neue sensible Rechte sortiert kommen (`core.roles.read` nicht).
- `core/cmd/vos-core/groups_wiring.go`, `main.go`: `wireRoleGroups` setzt nur noch Resolver und Checker; neues `wireReachGuards` (nach `newGuests` aufgerufen) setzt Membership-, Structure- und Group-Guard als rolereach-Prüfung + `guests.RightsChangedTx` mit Akteur `user(by)`.
- `core/cmd/vos-core/rolegroups_guests_wiring_test.go` (neu): AK 4 (a) manuelle Gruppe verlassen, (b) Abteilung der Regelgruppe verlassen (`ended_on` gestern) → `guest.link_revoke` mit `right_revoked`, Akteur das Admin-Konto, Link nicht mehr abrufbar; (c) direktes Recht → kein Widerruf, Link offen. Ohne die Verdrahtung scheitern (a) und (b) (geprüft).
- `web/app/src/lib/groups.ts`, `pages/admin-groups.tsx`, `pages/groups-wizard.tsx`: Router-State `start: { kind }`; `handedOverGroupName()` gibt den Namen einmal; der Assistent schlägt den Key aus dem Namen vor (`follow` startet `true`) und rechnet ihn neu, sobald die Keys der anderen Gruppen geladen sind.
- `components/role-origins.tsx`, Locales: `roles.origins.viaGroup` = „über Gruppe <a>{{group}}</a>“ / „through group <a>{{group}}</a>“ per `<Trans>`; `viaGroupPrefix` entfällt. Tag heißt `<a>`, nicht `<link>`: `link` ist ein void element im Parser von react-i18next und blieb leer.
- `pages/admin-group.tsx`: kein `listGroups` mehr (Umbenennen bekommt eine leere Key-Menge, Kollision meldet der Kern am Feld); unbekannte Rolle als „Unbekannte Rolle“ ohne Link (`groups.roles.unknown`); Retry mit `type="button"`.
- `lib/roles.ts`, `components/reach-confirm-dialog.tsx`, `role-groups.tsx`, `pages/role-edit.tsx`: `isSensitiveRight` entfällt, neu `rightsToConfirm(err)`; `withReach(send)` ohne Rechte-Parameter, der Dialog zeigt die Rechte der jeweils letzten 409-Antwort (auch bei neuer Reichweite).
- `locales/de.json`, `en.json`: nur `groups.roles.*`, `roles.groups.*`, `roles.reach.why`, `roles.origins.viaGroup`: „verbinden/trennen“ bzw. „connect/disconnect“, neuer Schlüssel `groups.roles.unknown`.
- Tests web: `admin-groups.test.tsx` (Jugend Fußball → `jugend-fussball`, kein `key` im State, zweiter `handedOverGroupName()` = '', Namensänderung ändert Key), `lib/groups.test.ts`, `role-origins.test.tsx` (de/en aus einem Satz, Gruppenname mit Markup bleibt Text), `admin-group-roles.test.tsx` (Unbekannte Rolle, Retry-Typ, kein `GET /api/v1/groups`, Key-Konflikt am Feld mit `aria-describedby`/`aria-invalid`), `role-edit-groups.test.tsx` (Rechte aus der 409, ohne `rights` kein Absatz, neue Wörter), `lib/roles.test.ts` (`rightsToConfirm`).
- `web/e2e/flows/core/rollen-gruppen.spec.ts`: gespielte 409 mit `rights`, Prüfung des Rechte-Absatzes, Prüfpunkt „Gruppe trennen“.
- Doku: `docs/rollen.md` (409 mit `rights`, Oberfläche, Widerruf über Gruppen), `docs/konzept-gastkonten.md` (Widerruf über Gruppen/Abteilungen), `docs/browserpruefung.md`, Hilfe `docs/hilfe/{de,en}/{rollen,gruppen}.md` (verbinden/trennen).

Prüfungen: ./scripts/check – grün („all checks passed“, `# skipped 0`). ./scripts/browsercheck --core --flow core/rollen, core/rollen-gruppen, core/gruppen, core/gaeste – je Exit 0, nur die bekannten Hinweise „axe ungeprüft“.

Review-Punkte: – (Runde 1)

Transport `confirmation_required` (AK 5, nur bestätigt, nichts geändert): Kern `core/internal/transport/transport.go:80` (`RefusalConfirmationRequired`), `core/internal/transport/http.go:452-453` (Feldfehler `rights=confirmation_required` → 409); Oberfläche `web/app/src/pages/admin-transport.tsx:82,85` und `web/app/src/lib/transport.ts:39`. `git diff --stat main...` enthält keine Datei unter `core/internal/transport`, `admin-transport.tsx`, `lib/transport.ts` oder `core/cmd/vos`; die Transport-Texte in den Locales (`transport.*`, sagen noch „gebunden“) sind bewusst unverändert.

Hinweise für Reviewer:
- Die Guards bekommen nur `by.ID` (Typ geht in departments/groups verloren); `RightsChangedTx` protokolliert daher als `user/<id>` wie rolereach. Der Aufbewahrungs-Lauf von departments schreibt Löschungen ohne Guard.
- `RightsChangedTx` prüft bei jedem Schreibvorgang an Gruppen/Zugehörigkeiten/Struktur alle Gastgeber mit offenen Links (je ein `HasRightTx`); bei üblichen Mengen klein, aber es ist eine Abfrage mehr je Schreibvorgang.
- Zwischen `wireRoleGroups` und `wireReachGuards` in `main` sind kurz keine Guards gesetzt; dort läuft nur Aufbau, kein Schreibzugriff.
- Ohne `listGroups` kann „Schlüssel aus dem Namen vorschlagen“ im Umbenennen-Dialog einen vergebenen Key vorschlagen; der Kern lehnt dann am Feld ab (so von der Spec gewollt).
- Zum Wort-Wechsel: API und `docs/rollen.md` sagen weiter „binden/lösen“, die Oberfläche und die Hilfe „verbinden/trennen“; `docs/rollen.md` sagt das ausdrücklich.

## Merge mit main
Status: FERTIG
Commits: 413065e Merge branch 'main' into factory/sammeljob-11-3151 (ohne Konflikte), b401af7 Raise chat to 2026.11.7 and imkerei to 2026.11.13
Geändert: `modules/chat/module.json` 2026.11.7 und `modules/chat/README.md` (Image-Tag), `modules/imkerei/module.json` 2026.11.13 und `modules/imkerei/internal/api/mcptool_test.go` (Versionsprüfung); `packaging/module-images.json` ist jetzt `{}`. Grund: Die Dockerfiles aus Runde 1 ändern die Build-Eingaben, die veröffentlichten Images chat 2026.11.6 und imkerei 2026.11.12 passten nicht mehr dazu.
Prüfungen: ./scripts/check – grün („all checks passed“, `# skipped 0`).

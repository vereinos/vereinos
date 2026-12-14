## Runde 1
Status: FERTIG
Commits: 651431e3 beitraege: web UI for charges, rates, reductions and payers (B4a)
Geändert:
- `web/beitraege/**` (neu): Oberfläche nach dem Muster web/imkerei – Sollliste `/` (Zeitraum/Abteilung/Beitragsart/Stand, Karten < 840 px, Tabelle darüber, „Mehr laden“, „gelöschtes Mitglied“), Sollstellung `/charge-run` (Vorschau → Bestätigungsdialog → Lauf mit `expect`, 409 preview_changed lädt neue Vorschau), `/rates`, `/reductions`, `/payers`, „Kein Zugriff“; Service Worker nur Hülle; de/en; vitest (sw, i18n, no-fixed-colors, money, period, charge-run, rights, forms, charges).
- `modules/beitraege/internal/webui/` (neu): Kopie von imkerei/webui ohne Karten-Hosts, `CSP(core)`; Tabellentest.
- `modules/beitraege/internal/api/pages.go` (+Test): `GET /api/me`, `/api/fee-types` (mit `current_rate`), `/api/members` (nur 4 Felder, 503 bei leerem Cache).
- `api/server.go`, `cmd/beitraege/main.go`: UI als Fallback-Handler, `CorePublicURL` aus dem Issuer; Directory-Interface um `Members`/`FeeTypes`.
- `api/charges.go`, `store/charges.go`, `store/data.go`: OpenItems ganz in SQL (Abteilung, Zustand, `within`), `limit` 1–500, Cursor `after`, Antwort `{items,next}`, Sortierung fällig/Mitglied/Beitragsart/Zeitraum; `CurrentRates`.
- `coredir/coredir.go`: Register-Cache hält Name/Mitgliedsnummer (nur Arbeitsspeicher), Fee-Types mit Abteilungsname; stale Cache antwortet, wenn der Kern ausfällt; `ForgetMember` entfernt auch Namen.
- `api/records.go`, `docs/datenschutz/beitraege.md`: `register_cache` um Anzeige der Namen ergänzt (keine neue Datenart).
- `fakecore`: Mitgliedsnummer und sub im Register (für den Vier-Felder-Test).
- `Dockerfile`, `Dockerfile.inputs`, `Dockerfile.dockerignore`: Web-Stufe, npm-Lizenzen, SBOM mit npm; `image_test.go` prüft Shell+CSP sowie npm in LICENSE-3RD-PARTY/SBOM.
- `module.json` 2026.11.3; `packaging/unreleased-modules` ohne beitraege (nur Kommentar); `unreleased_test.go` Test für leere Liste; `pins_test.go` prüft auch die Beiträge-Dockerfile-Stufen.
- `README.md`, `session/*.go`, `server.go`: „until B4a“-Kommentare/Texte aktualisiert.
- `core/cmd/vos-testcore/register.go` (+Test): feste, erfundene departments/register/memberships (16 Mitglieder); `scripts/browsercheck` kennt `--module beitraege` (alle vier Rechte, `-members-optional`) mit Test.
- `web/e2e/flows/beitraege/` (sollstellung, saetze, ermaessigungen, zahler), e2e-Dockerfile kopiert die Locales.
- `docs/hilfe/{de,en}/beitraege.md` (Anker sollstellung, saetze, ermaessigungen, zahler), `hilfe_test.go` prüft Seite und die Hilfe-Links in `web/beitraege/src`; `web/app/src/lib/help.ts` kennt die Seite; `docs/browserpruefung.md` ergänzt.
- `web/pnpm-workspace.yaml`, `web/package.json` (build), `web/pnpm-lock.yaml` (nur neuer Importer, keine neuen Pakete), `scripts/check` (i18ncheck), `.gitignore`.
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --module beitraege – Exit 0 (20/20 grün, 4 Abläufe + sdk/nav in allen 4 Projekten). `VOS_BEITRAEGE_IMAGE_TEST=1 TestImage` – grün (Testbinary auf dem Host ausgeführt, da kein lokales Go).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Antwortform von `GET /api/open-items` ändert sich von Array zu `{items,next}` (Spec „Antwort trägt next“); einziger Aufrufer ist die neue Oberfläche. Neuer Parameter `within`, weil die Sollliste „Jahr“ wählt, Posten aber Quartals-/Monatszeiträume haben können; `period` bleibt exakt.
- Der Register-Cache hält jetzt Namen im Arbeitsspeicher (Spec: „Cache im Arbeitsspeicher wie bisher“); `/api/members` liefert bei Kernausfall den letzten Cache, sonst 503.
- Chat- und Imkerei-Dockerfiles kopieren `web/beitraege/package.json` nicht (wie bei `web/e2e`, pnpm toleriert fehlende Workspace-Ordner); so ändern sich deren Build-Epochen nicht.
- Browsercheck-Abläufe teilen eine Datenbank: je Projekt eigene Jahre (2022–2025), Monate (2028) und Mitglieder (`slot` in steps.ts).
- `--break-secret` bleibt nur für die Imkerei (Beiträge rufen das Register erst bei Bedarf ab).
- web/ui wurde nicht angefasst.

## Runde 2
Status: FERTIG
Commits: 7e9aa317 beitraege: bound the stale register cache, link preview hints
Geändert:
- modules/beitraege/internal/coredir/coredir.go – `StaleFor = 15 min`; Fehler typisiert (`statusError`, `transportError`, beide `errors.Is(…, ErrUnavailable)`); `failed()` lässt den alten Cache nur bei Ausfall (kein Transport/Zeitlimit/abgebrochener Body, 5xx) und höchstens `StaleFor` seit dem letzten erfolgreichen Abruf (`ok`, von `ForgetMember` nicht zurückgesetzt) antworten, sonst (401, 403, 4xx, Vertragsbruch, Frist abgelaufen) werden `ids`/`pages` verworfen und `ErrUnavailable` geht zurück; gilt für `all`, `known` und `RegisterMembers`.
- modules/beitraege/internal/coredir/coredir_test.go – `TestMembersStale` (Tabelle: 500/503 innerhalb, 502 genau an der Grenze, 504 danach, 401, 403, 404; Cache danach wirklich verworfen) und `TestMembersStaleTransport` (keine Verbindung innerhalb der Frist, `MembersKnown` nach der Frist verwirft).
- modules/beitraege/internal/api/records.go – Frist von `register_cache` (de/en) beschreibt das tatsächliche Verhalten.
- docs/datenschutz/beitraege.md, modules/beitraege/README.md – dasselbe in Datenschutzseite und `GET /api/members`.
- web/beitraege/src/pages/charge-run.tsx, locales/de.json, en.json – Hinweise „Beitragsart ohne Satz“/„ohne Zahler“ verlinken auf /rates bzw. /payers („Zu den Beitragssätzen“/„Zu den Zahlern“, 48 px Zielhöhe); Bestätigungstext jetzt „Angelegte Posten lassen sich nicht löschen.“ ohne Verweis auf Stornieren.
- web/beitraege/src/charge-run.test.tsx – prüft Links und neuen Bestätigungstext.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --module beitraege – grün (20/20, exit 0); `docker build` von modules/chat/Dockerfile und modules/imkerei/Dockerfile mit dem geänderten Lockfile – beide exit 0 (`pnpm install --frozen-lockfile --filter …` kommt ohne web/beitraege/package.json aus, wie schon bei web/e2e), Images danach entfernt.
Review-Punkte:
- security 1 (Cache ohne Zeitgrenze) – behoben wie oben.
- code (Images chat/imkerei) – geprüft, bauen; keine Änderung nötig.
- UX (Hinweis-Links, „nur stornieren“) – behoben.
Hinweise für Reviewer: Der Cache wird beim nächsten Zugriff nach Ablauf verworfen (kein Timer); ohne Zugriff bleibt er bis dahin bzw. bis zum Neustart im Speicher, wird aber nie mehr ausgeliefert. Ein vom Client abgebrochener Request zählt als Transportfehler und verwirft den Cache daher nicht.

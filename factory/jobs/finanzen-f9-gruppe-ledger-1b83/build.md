## Runde 1
Status: FERTIG
Commits: 97e1de76 finanzen: join the menu group "Finanzen" with the cash book (F9)
(vorher `git merge main`: Fast-Forward auf 41e37a5f, ohne Konflikte)

Geändert:
- `modules/finanzen/module.json` – Version 2026.11.20 (Auftrag des Orchestrators, main stand schon auf 2026.11.19), `provides.group` mit genau der Seite `/` „Kassenbuch“/„Cash book“, `list`, order 10; `permissions` unverändert, kein `core.ledger.read`.
- `web/finanzen/src/components/app-nav.tsx` – `<vos-nav group="finanzen">` (Konstante `MENU_GROUP`), JSX-Typ um `group` ergänzt; Kinder unverändert.
- `web/finanzen/src/group.test.tsx` (neu) – AK 2 (Manifest = `nav.ledger` de/en, Symbol = `/` aus `NAV_ITEMS`), AK 3 (`group="finanzen"` auf `/`, `/book`, `/count`, `/overview`, `/settings`, `/accounts`, `/categories`, `/setup` mit Kassenwart-Rechten, Kinder `Kassenbuch, Buchen, Übersicht, Einrichten`; dazu „Kein Zugriff“ mit Menü: Leser auf `/settings`, Teilkasse auf `/overview`), AK 4 mit dem echten `<vos-nav>` aus web/topbar: nach `vos-topbar-groups` dieselben vier Einträge, Menü heißt „Finanzen“, auf `/count` ist „Kassenbuch“ aktiv; Teilkasse sieht `Kassenbuch, Buchen`.
- `web/finanzen/package.json`, `web/topbar/package.json`, `web/pnpm-lock.yaml` – Workspace-Paket `@vereinos/topbar` als devDependency von finanzen, neuer Export `./nav` (nav-index.ts). Kein externer Code, nur für den Vitest mit dem echten Element.
- `core/cmd/vos-testcore/testcore.go`, `group.go`, `selftest.go`, `group_test.go` – das Modul unter Prüfung ersetzt seine gleichnamige Vorlage in `sdk/testdata/group` und meldet seine echte `provides.group` (bar[0]/mods[0] mit `m.Provides.Group`). Der zweite Ingress-Proxy für `/group/` am Anker-Host (5525a80a) und `/group/nav.css` entfallen dadurch. Test `TestGroupFixturesWithTheAnchorUnderTest` neu: Seiten = echte Ankerseite `/` + Gruppentest, alle Pfade des Finanzen-Hosts gehen ans Modul.
- `web/e2e/flows/finanzen/gruppe.spec.ts` (neu) – Ablauf `finanzen/gruppe` (360 px und Desktop, hell/dunkel).
- `web/e2e/flows/finanzen/steps.ts` – `menu()` sucht das Menü jetzt unter dem Gruppennamen „Finanzen“ (`GROUP`), `GROUP_TEST` für die Seite der Vorlage.
- `web/e2e/flows/finanzen/teilkasse.spec.ts` – Kai sieht das Gruppenmenü ohne gesperrte Einträge: `Kassenbuch, Gruppentest, Buchen`.
- `web/e2e/flows/sdk/group.spec.ts` – unter `--module finanzen` echte Ankerseite statt der zwei Vorlagenseiten, Schritt „Kassenbericht“ entfällt dort; für alle anderen Module unverändert.
- `docs/browserpruefung.md` – Testkern-Beschreibung, Zeilen `sdk/group`, `finanzen/teilkasse`, neue Zeile `finanzen/gruppe`.
- `modules/finanzen/README.md` – Stand 2026.11.20/F9, Abschnitt „Menügruppe und Kernversion“ (Gruppenseite, warum nur eine, Pflicht `<vos-nav group>`, Mindest-Kernversion, Zustimmung, Satz für den Release-Hinweis).
- `docs/konzept-finanzen.md` – 3.1: `core.ledger.read` ab F8 mit Begründung; Tabelle F9 (nur Gruppe, Abhängigkeit K-F1) und F8 (`core.ledger.read`).
- `sdk/nav.md` – Checkliste bleibt allgemein, nennt `finanzen` (F9) als umgesetzt; Vertrag unverändert.

Prüfungen:
- `./scripts/check` – grün, `# skipped 0`.
- `./scripts/browsercheck --module finanzen` – grün (Exit 0), 40/40, darunter `finanzen/gruppe` und `sdk/group` in allen vier Projekten (.cache/browsercheck/20261126T153839Z).
- `./scripts/browsercheck` (imkerei) – grün (Exit 0), 120/120 (20261126T154116Z).
- `./scripts/browsercheck --module spenden` – grün (Exit 0), 40/40 (20261126T155128Z). Im Log stand zusätzlich der Bericht eines fremden Laufs 20261126T154817Z (spenden, Exit 1, 38/40), der nicht in diesem Worktree liegt; vermutlich parallel F4a-ii. Der eigene Lauf ist grün.
- `vos module validate modules/finanzen/module.json` – grün.

Review-Punkte: – (Runde 1)

Satz für Release-Hinweis und Backlog: „Die Vereinskasse ab 2026.11.22 meldet sich in der Menügruppe „Finanzen“ an und braucht einen Kern ab dem ersten Release mit Menügruppen (K-F1, nach 2026.11.14); ältere Kerne lehnen das Manifest ab. Sichtbar ändert sich nur der Name des Menüs („Finanzen“), sobald der Kern die Gruppe ausliefert.“

Zum Release: `web/topbar/package.json` (neuer Export `./nav`) steht in `Dockerfile.inputs` von imkerei, beitraege, spenden und chat. Deren Images bekommen beim nächsten Release einen neuen Zeitstempel, aber keinen Codeunterschied.

Hinweise für Reviewer:
- **Testkern (Abweichung von „nur so viel wie nötig“, bewusst):** Mit der Vorlage als Gruppe von `finanzen` hätte das echte Kassenmenü acht Einträge (zwei Vorlagenseiten, Gruppentest, doppeltes „Kassenbuch“, vier eigene) und damit „Mehr“ – AK 5 und die Kassenabläufe wären nicht prüfbar. Deshalb ersetzt das echte Manifest die Vorlage. Der `/group/`-Proxy am Anker-Host wäre danach toter Code und ist entfernt; `/group/` im Modul ist damit wieder frei. `sdk/group` prüft unter `--module finanzen` das echte Manifest (wie in der Spec vorgesehen), der Schritt „Kassenbericht“ läuft für jedes andere Modul.
- AK 5: Der Testkern liefert `gruppentest` als zweites Gruppenmodul, daher die Alternative der Spec: Kachel „Finanzen“, im Kassenmenü erst „Kassenbuch“, dann „Gruppentest“, dann die eigenen Einträge (fünf, kein „Mehr“).
- Das Menü heißt nach dem Laden der Leiste „Finanzen“ statt „Vereinskasse“ (Vertrag sdk/nav.md); auch produktiv, sobald der Kern die Gruppe ausliefert.
- Version 2026.11.20 laut Auftrag (Spec nannte 2026.11.19, das main schon hat); F4a-ii nimmt 2026.11.21.
- Nicht angefasst: packaging/, web/ui, Kern-Pakete, beitraege/spenden/ehrenamt.

## Merge mit main
Status: FERTIG
Commits: 29e06af2 Merge branch 'main' into factory/finanzen-f9-gruppe-ledger-1b83
`git merge main` (fa6d630f, mit F4a-ii: Jahr wiederöffnen, finanzen 2026.11.21, Migration 0010). Konflikte:
- `modules/finanzen/module.json` – Version jetzt 2026.11.22 (über F4a-ii mit 2026.11.21); `provides.group` bleibt.
- `modules/finanzen/README.md` – Stand-Kopf mit Version 2026.11.22, nennt F9 und F4a-ii; „Seit F9 (2026.11.22)“ und Satz für den Release-Hinweis auf 2026.11.22. Übrige Abschnitte von F4a-ii (Rechte, Routen, Fristen) automatisch übernommen.
- `docs/finanzen-verfahren.md` – nicht betroffen (F9 ändert kein Verfahren, keine eigene Zeile in der Änderungstabelle).
- Hier in build.md: Satz für den Release-Hinweis auf 2026.11.22, Ergänzung zum Menünamen und zu `web/topbar/package.json` in `Dockerfile.inputs`.
Sonst nichts geändert.

Prüfungen:
- `./scripts/check` – grün, `# skipped 0`.
- `./scripts/browsercheck --module finanzen` – grün (Exit 0), 40/40, darunter `finanzen/gruppe`, `sdk/group`, `finanzen/teilkasse` (.cache/browsercheck/20261126T160300Z).

# Dependabot: react-router und zod aktualisieren

## Ziel
GitHub Dependabot meldet 16 Lücken (alle „High“) in `react-router` 7.18.4 (sechs Oberflächen und Lock-Datei) und `zod` 3.25.76 (Imkerei und Lock-Datei). Sie sind in unserer Nutzung voraussichtlich nicht ausnutzbar, sollen aber trotzdem geschlossen werden: Danach sind die Meldungen erledigt und die nächsten Modul-Images bringen keine bekannt verwundbaren Pakete mehr mit.

## Erreichbarkeit (geprüft 2026-12-15 an Quellen und GitHub-Advisories)
- **GHSA-2rq8-3rm6-2w8f** (DoS über Route-Manifest, behoben ab 7.18.5): betrifft laut Meldung nur den Framework-Modus mit Server-Rendering und Lazy Route Discovery sowie die RSC-Modi. Alle sechs Oberflächen (`web/{app,chat,finanzen,beitraege,spenden,imkerei}/src/main.tsx`) nutzen den deklarativen Modus (`BrowserRouter`, `Routes`, `Link`, Hooks; in Tests `MemoryRouter`). Kein `createStaticHandler`, `renderToString`, `ServerRouter`, `@react-router/dev|node|serve`. **Nicht erreichbar.**
- **GHSA-qhgm-jj2j-75wj** (Prototype Pollution im turbo-stream-Decoder, behoben ab 7.18.5): „Affected Modes: Framework“, braucht serialisierte Loader-Daten (Single Fetch). Wir haben keine Loader/Actions und kein Single Fetch; Daten kommen als JSON über `fetch`. **Nicht erreichbar.**
- **GHSA-mrhx-c7xc-m3w5** (zod, Speicher bei großen Arrays, betrifft alles „< 4.6.6“): zod läuft nur im Browser in den Formularen der Imkerei (`zodResolver` in 17 Dateien unter `web/imkerei/src`), nicht im Server und nicht für Antworten des Moduls. Die einzigen Arrays (`inspection-form.tsx`, Checkbox-Listen aus festen Enums) füllt die eigene Oberfläche. Schlimmstenfalls friert die eigene Browser-Registerkarte ein. **Voraussichtlich nicht ausnutzbar.**
- Es gibt **keine korrigierte 3.x-Version** von zod: 3.25.76 ist die letzte 3.x (npm-Registry), die Korrektur kommt erst mit 4.6.6. `zod` ist sonst nur Peer von `@hookform/resolvers` 5.9.1 (`^3.25.0 || ^4.0.0`), kein weiteres Paket zieht es transitiv.

## Umfang
- `react-router` in `web/{app,chat,finanzen,beitraege,spenden,imkerei}/package.json` von `7.18.4` auf **`7.18.7`** (neueste 7.x, enthält die Korrektur aus 7.18.5; exakte Version wie bisher, keine Hauptversion 8).
- `zod` in `web/imkerei/package.json` von `3.25.76` auf **`4.6.7`** (neueste 4.x, ≥ 4.6.6). `@hookform/resolvers` bleibt 5.9.1 (unterstützt zod 4).
- `web/pnpm-lock.yaml` mit `pnpm install` in `web/` neu schreiben; danach darf es keine Einträge `react-router@7.18.4` und `zod@3.` mehr geben. **Keine** `pnpm.overrides` (nicht nötig, da kein Paket zod oder react-router transitiv in alter Version zieht).
- Anpassungen im Quelltext der Imkerei nur, soweit zod 4 sie verlangt (Typfehler/Tests), z. B. Typ `z.ZodEnum<…>` (andere Generics in v4), veraltete, aber laufende APIs (`.email()`, `.url()`, `message:`) bleiben unverändert. Verhalten und Fehlermeldungen der Formulare bleiben gleich (Texte kommen weiter aus i18n).
- **Modulversionen:** `web/pnpm-lock.yaml` und `web/*/package.json` sind Bau-Eingaben aller fünf Module (`modules/*/Dockerfile.inputs`). Nach CONTRIBUTING „Wann die Modulversion steigt“ erhöht der Builder in diesem Job `version` in `modules/{beitraege,chat,finanzen,imkerei,spenden}/module.json` auf **`2026.12.0`** (M = Monat des Erscheinens, `docs/versionen.md`), entfernt die fünf alten Einträge aus `packaging/module-images.json` (wie in Commit dd2bb2c41; sonst schlägt `packaging/pins_test.go` fehl) und passt die „Stand: Version“-Angaben in `modules/*/README.md` an. Bei finanzen eine Zeile in der Versionstabelle von `docs/finanzen-verfahren.md` („nur Abhängigkeiten, Sicherheitsupdate“).
- Commit-Nachricht nennt die drei GHSA-Nummern und begründet die Hauptversion von zod.

## Nicht im Umfang
- `.github/dependabot.yml` (Gruppierung, Umgang mit Hauptversionen) – Folgejob.
- react-router 8, sonstige Paket-Updates, Umstieg auf Framework-Modus.
- Bauen, Hochladen oder Pinnen neuer Modul-Images, Katalog signieren, Release – Maintainer.
- Dependabot-Pull-Requests auf GitHub schließen – Maintainer nach dem Merge.

## Akzeptanzkriterien
1. Alle sechs `package.json` nennen `"react-router": "7.18.7"`, `web/imkerei/package.json` nennt `"zod": "4.6.7"`.
2. `grep -E "react-router@7\.18\.4|zod@3\." web/pnpm-lock.yaml` findet nichts; `cd web && pnpm install --frozen-lockfile` läuft durch.
3. `cd web && pnpm typecheck` und `pnpm test` grün, ohne dass Tests der Imkerei-Formulare gelöscht oder abgeschwächt werden.
4. `./scripts/check` grün (inkl. `packaging/pins_test.go`, `epoch_test.go`, Modul-Manifeste).
5. Fünf `module.json` auf `2026.12.0`, `packaging/module-images.json` ohne Einträge für diese fünf, READMEs angepasst.
6. `cd web && pnpm build` baut alle Oberflächen ohne Fehler.
7. `./scripts/browsercheck` für die Imkerei grün (zod-Hauptversion ändert die Formularprüfung; ein Formular mit Fehler absenden zeigt die übersetzte Meldung wie vorher). Für die übrigen Oberflächen nicht nötig (nur Patch-Update von react-router, keine sichtbare Änderung).

## Sicherheit & Datenschutz
Keine neuen Daten, Rechte, Endpunkte oder Logs. Keine neue Abhängigkeit, nur neuere Versionen vorhandener (Lieferkette: Integritätswerte kommen aus der Registry über das Lockfile; Lizenz bleibt MIT). Modulgrenzen unverändert.

**Prüfer:** reviewer-security (Einordnung der Erreichbarkeit, Lockfile), reviewer-code (zod-4-Anpassungen, Versionen/Pins), reviewer-ui (die Imkerei-Formulare validieren mit neuer Hauptversion; Fehlermeldungen und Verhalten müssen gleich bleiben). Kein ux: keine neuen Abläufe oder Texte.

## Hinweis für den Maintainer (nach dem Merge)
- Neue Images und Pins entstehen beim nächsten `./scripts/release` (oder Handweg „Modul-Image festlegen“ + `scripts/catalog-sign`, falls die Module vorher über den signierten Katalog kommen sollen). Kein Notfall: kein eigenes Kern-Release nötig; `web/app` kommt mit dem nächsten Kern-Paket.
- Dependabot-PRs (react-router 7.18.5 spenden, zod 4.6.6) schließen, Meldungen prüfen, ob sie nach dem Push auf `main` verschwinden.

## Später
- `.github/dependabot.yml`: npm-Updates in `web/` gruppiert, Hauptversionen nur als Meldung.
- Prüfen, ob die Imkerei zod überhaupt braucht oder eigene Prüfungen reichen (Lieferkette).

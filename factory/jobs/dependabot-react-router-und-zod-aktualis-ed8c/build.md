## Runde 1
Status: FERTIG
Commits:
- c2782b373 web: update react-router to 7.18.7 and zod to 4.6.7
- feb106d38 imkerei: run zod without JIT so the CSP sees no eval

Geändert:
- `web/{app,chat,finanzen,beitraege,spenden,imkerei}/package.json` – `react-router` 7.18.4 → 7.18.7 (exakt); `web/imkerei/package.json` zusätzlich `zod` 3.25.76 → 4.6.7.
- `web/pnpm-lock.yaml` – mit `pnpm install` in `web/` neu geschrieben (27+/23−), keine Overrides; `grep -E "react-router@7\.18\.4|zod@3\."` findet nichts, `pnpm install --frozen-lockfile` läuft durch.
- `web/imkerei/src/pages/inspection-form.tsx` – einzige von zod 4 verlangte Typänderung: `z.ZodEnum<['', 'yes', 'no']>` hat in v4 andere Generics; jetzt `const flag = () => z.enum(['', 'yes', 'no'])` und `ReturnType<typeof flag>` (versionsunabhängig). Laufzeit unverändert.
- `web/imkerei/src/zod-config.ts` (neu), `web/imkerei/src/main.tsx` – `z.config({ jitless: true })`, als erster Import in `main.tsx`. Grund: zod 4 prüft beim Bau jedes Objekt-Schemas mit `new Function("")`, ob es einen schnelleren Parser erzeugen darf. Die CSP des Moduls verbietet `eval`; der abgefangene Versuch erscheint trotzdem als CSP-Verstoß. Der erste Browsercheck war deshalb in allen 28 Imkerei-Abläufen rot (Befund „script-src blockiert eval“). Mit `jitless` überspringt zod die Probe (so in `zod/v4/core/util.js` kommentiert) und prüft gleich, nur ohne generierten Schnellweg.
- `web/imkerei/src/zod-config.test.ts` (neu) – prüft, dass `main.tsx` die Datei als ersten Import lädt und dass Objekt-Schemas mit gesperrtem `Function` gebaut und geprüft werden, ohne `Function` aufzurufen, mit gleicher Meldung (`validation.required`). Gegenprobe: ohne die Konfiguration schlägt der Test fehl.
- `modules/{beitraege,chat,finanzen,imkerei,spenden}/module.json` – `version` auf `2026.12.0` (Lockfile und package.json sind Bau-Eingaben aller fünf).
- `modules/imkerei/internal/api/mcptool_test.go` – erwartete Manifest-Version 2026.11.22 → 2026.12.0.
- `packaging/module-images.json` – alle fünf alten Pins entfernt; Datei ist jetzt `{}` (Form, die `pins_test.go` als „empty“ kennt und `write-pins` selbst schreibt).
- `modules/*/README.md` – „Stand: Version“ auf 2026.12.0 mit kurzem Vermerk „Sicherheitsupdate der Oberfläche“ (Imkerei: zod 4, ohne JIT wegen CSP).
- `docs/finanzen-verfahren.md` – Zeile 2026.12.0 in der Versionstabelle („Nur Abhängigkeiten, Sicherheitsupdate“).
- `docs/installation.md` – Beispielausgabe der Image-Prüfung („Erwartete Ausgabe, mit den Modulversionen aus module.json“) auf 2026.12.0 gezogen, damit sie zu `module.json` passt (nicht ausdrücklich in der Spec, aber sonst veraltet).

Prüfungen:
- `./scripts/check` – grün (nach beiden Commits, inkl. Typen und Tests der Oberfläche, `pins_test.go`, `epoch_test.go`, Manifeste).
- `cd web && pnpm typecheck` grün; `pnpm test` grün (imkerei 84 Dateien / 2280 Tests, keine Tests gelöscht oder abgeschwächt; die vorhandenen Formular-Tests prüfen die übersetzten Meldungen wie „Bitte ausfüllen.“ und laufen mit zod 4 unverändert grün).
- `cd web && pnpm build` – alle Oberflächen ohne Fehler (Imkerei-Bundle meldet wie gehabt nur die Chunk-Größen-Warnung, 1,41 MB / 396 kB gzip).
- `./scripts/browsercheck` (Imkerei, Docker): 1. Lauf Exit 1 (CSP-eval, siehe oben), nach dem Fix Exit 0, 124/124 grün, 152 Tests bestanden (Bericht lag in der Scratchpad-Ablage, nicht im Repo).
- Node 22.23 und pnpm 12.14 lokal vorhanden, kein Docker-Umweg für pnpm nötig.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Erreichbarkeit der drei GHSA steht in der Spec; Commit-Nachricht nennt sie und begründet die zod-Hauptversion (keine korrigierte 3.x).
- `jitless` ist eine Abweichung vom wörtlichen Spec-Umfang („Quelltext nur, soweit zod 4 es verlangt“): ohne sie verletzt die Imkerei ihre eigene CSP sichtbar (Akzeptanzkriterium 7). Alternative wäre `'unsafe-eval'` in der CSP – bewusst nicht gewählt.
- Reihenfolge: zod baut Objekt-Schemas teils schon beim Laden der Module (Konstante auf Modulebene); deshalb muss `./zod-config` der erste Import in `main.tsx` bleiben. Der Test sichert das.
- Kein Browsercheck für chat/beitraege/spenden/finanzen gelaufen (laut Spec nicht nötig, nur Patch von react-router).
- Nicht im Umfang, offen für den Maintainer: Images bauen/pinnen (`module-images.json` ist jetzt leer, der nächste `./scripts/release` schreibt die Pins), Dependabot-PRs schließen.

## Runde 1
Status: FERTIG
Commits: eb5ff0e39 Finalize module versions and changelogs for 2026.12.6
Geändert:
- `modules/{beitraege,chat,finanzen,imkerei,spenden}/CHANGELOG.md` – Überschrift `## 2026.12.0`, Satz „Erscheint mit dem Kern 2026.12.6.“; fetter Imkerei-Hinweis unverändert.
- `CHANGELOG.md` – `## 2026.12.6`, neuer Abschnitt „Bitte beachten“ (Imkerei aktualisieren mit Verweis auf Verwaltung → Module und Imkerei-Protokoll; fünf Modulversionen 2026.12.0 mit relativen Links; 2026.12.5 überholt), Satz „Überholt durch 2026.12.6 …“ unter 2026.12.5, SDK-Zeile auf Tag `sdk/v1.202612.0`. Sicherheitszeile zur Imkerei unverändert.
- `docs/module-anbieten.md`, `sdk/pflicht-endpunkte.md`, `templates/module/README.md`, `templates/module/go.mod` (Kommentar) – `@v1.202612.0` als Standard, `@main` nur für Unveröffentlichtes; `replace`-Zeile bleibt.
- `factory/backlog.md` – die beiden Zeilen (Versionshinweis Imkerei, Tag `sdk/v1.202612.0`) abgehakt.
Prüfungen: ./scripts/check – grün (web übersprungen, pnpm/node_modules fehlt im Worktree; keine Web-Änderung). Akzeptanzkriterien 1–5 per grep/`git diff main` geprüft: kein „Unveröffentlicht“, kein „bis zum ersten SDK-Tag“/„Tags … folgen“, `@v1.202612.0` in allen vier Dateien, alle `module.json` auf 2026.12.0, Diff auf Bau-Eingaben außer Protokollen leer. Tag `sdk/v1.202612.0` existiert lokal.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- „Bitte beachten“ steht nach dem bestehenden Einleitungssatz („Einmalige Ausnahme vom Halbjahres-Zyklus …“) und vor „Kern und Paket“, damit der Einleitungssatz nicht unter der neuen Überschrift landet.
- README.md und docs/installation.md bleiben laut Maintainer-Entscheidung auf 2026.12.5 (nicht angefasst).
- Die Modul-Protokolle sind Bau-Eingabe; dieser Commit ändert Epoche/Digest der Images (laut Spec unkritisch, 2026.12.0 nie veröffentlicht).

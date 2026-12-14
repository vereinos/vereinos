## Runde 1
Status: FERTIG
Commits: c7a2eeb16 docs: name 2026.12.4 as first published release
Geändert:
- README.md Z. 27 und Z. 51: 2026.12.3 → 2026.12.4, weil 2026.12.3 nie veröffentlicht wurde (Z. 51 behält „dem ersten veröffentlichten“).
- docs/installation.md Z. 47: Beispielversion `2026.12.3` → `2026.12.4`.
Prüfungen: ./scripts/check – grün (web übersprungen, pnpm/node_modules fehlt im Worktree)
Review-Punkte: – (Runde 1)
Weitere Fundstellen von 2026.12.3 (grep über das Repo, ohne factory/jobs), nicht geändert:
- factory/backlog.md:17: Historie „Tag v2026.12.3 bleibt ungenutzt“ – stimmt bereits, keine Installationsaussage.
- factory/backlog.md:598: „erster großer Job nach 2026.12.3“ – historische Notiz, nicht dieselbe Aussage.
Hinweise für Reviewer: reine Doku-Änderung, 3 Zeilen; keine weiteren Stellen nennen 2026.12.3 als erstes Release oder Installationsversion.

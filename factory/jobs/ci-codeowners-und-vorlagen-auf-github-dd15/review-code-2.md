# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (lokal im Worktree, Stand 91b8a7277). `./scripts/ci` nicht erneut voll ausgeführt; der Beleg der Runner-Nachstellung trägt: Protokoll zum selben Commit, flacher Klon, Go und shellcheck 0.9.0 im PATH, kein pnpm, keine git-Identität, `✓ ci passed` in 5:50 min, mit „→ test release-sign, catalog-sign“, „→ test factory tools“, „→ test wiki-sync“, „→ shellcheck (Docker)“, Windows-Build und Web-Teil.

Runde 1:
- 1 (Go des Runners): behoben. `VOS_PINNED_TOOLS` wirkt in `scripts/go-run`, und `local_go()` nutzt dasselbe Prädikat für die Host-Tests.
- 2 (shellcheck 0.9.0): behoben, gepinntes 0.11.0-Image.
- 3 (`*.yaml`): behoben, auch in `TestImagesPinned`.
- 4 (Flow-Schreibweise, `secrets: inherit`): behoben, mit Gegenbeispielen.
- 5 (Floor-Tag): behoben. Der Tag `v2026.11.14` liegt auf GitHub und zeigt auf den in `packaging/catalog-floor` genannten Commit (`git ls-remote` geprüft).

## Befunde
1. [niedrig] scripts/check (letzter Block, `else`-Zweig) – Mit `VOS_PINNED_TOOLS` meldet das CI-Protokoll „→ web: übersprungen (pnpm/node_modules fehlt)“, obwohl der Web-Teil gleich danach in `scripts/ci` läuft. Wer das Protokoll eines Pull Requests liest, wird in die Irre geführt. → Eigene Meldung für diesen Fall, z. B. „→ web: läuft in scripts/ci“. Blockiert nicht.

Nicht prüfbar vor dem Merge: echter Lauf auf GitHub (AK 8).

Urteil: OK

# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] README.md:58 – Der feste Befehl mit `v2026.12.5` wird vom Test nicht gegen `v=` in `docs/installation.md` geprüft (nur Kurzer Weg und Block werden geprüft) → bei Gelegenheit `checkShortWayFirst` um die README-Version erweitern. Kein Blocker, im build.md benannt.
2. [niedrig] docs/installation.md:518 und CONTRIBUTING.md:220 – „bis 2026.12.4“ (Codeberg-Images) bleibt stehen → bewusst, historisch richtig, in build.md begründet.

Geprüft ohne Befund:
- `git grep '2026\.12\.4'`: nur die genannten Reste und Testdaten in web/app/src/pages/admin-backup-restore.test.tsx. "nächsten Release" nur noch in docs/projektfuehrung.md:38 (Fabrikprozess) und modules/spenden/README.md:5 (Modulstand), beides sachlich unabhängig.
- Anker: `#selbst-prüfen-ausführlicher-weg`, `#kurzer-weg`, `#fragen-im-terminal` existieren; keine Verweise mehr auf `#schritt-für-schritt` (SECURITY.md angepasst). versionen.md und SECURITY.md konsistent (Sicherheitsupdates ab 2026.12.6).
- guide_test.go: `checkShortWayFirst` prüft Reihenfolge und gleiche Version; Block darf `domain` nicht enthalten; die neun Manipulationsfälle laufen weiter für Install- und Update-Block, nur die Domain-Wächter-Fälle entfielen zu Recht.
- `packaging/get.sh` unverändert (Platzhalter `@VERSION@`, von scripts/release gesetzt).
- Befehle und Optionen stimmen mit install.sh und get.sh überein (`--deb`, `--domain`, `--proxy`, `--yes`, Fragen per /dev/tty, Domain-Frage, `| sudo sh`).
Urteil: OK

# Security-Review Runde 1
Geprüft: Commit 3226d4e2 (Test-Infrastruktur, Kassenprüfung im Browser).

## Befunde
Keine.

## Ohne Befund geprüft
- Kein Produktivcode: `git diff main...HEAD` ändert nur `core/cmd/vos-testcore/`, `scripts/browsercheck`, `web/e2e/` und `docs/browserpruefung.md`; kein Kern-Paket, kein Modul, kein `web/ui`.
- Auslieferung: `packaging/packaging_test.go` `TestTestCoreNotReleased` stellt sicher, dass `scripts/release` (PROGRAMS) und `build-deb` nur vos, vos-core, vos-supervisor und vos-upgrade bauen und vos-testcore nicht nennen; kein Modul-Dockerfile nennt den Testkern. `go test ./packaging/` ist grün.
- Rechte der neuen Flags: `New` prüft `-auditor-rights` und `-co-auditor-rights` zusammen mit den übrigen Listen gegen `provides.rights` (`testcore.go`, `slices.Concat(...)`). `core.admin` steht in keinem `provides.rights` und wird daher abgelehnt; `TestRunAuditorRights` deckt beide Flags ab.
- Ohne Flag: `splitRights("")` liefert nil, dadurch gibt `HasRight` false zurück und das Token-Claim `vos_rights` ist `[]`. Durch `TestPersonCookie` belegt (ina/ole ohne Rechte, keine Module in der Leiste). Ina und Ole haben weder Rolle noch Mitgliedschaft (`TestAuditors`).
- Cookie und Anmeldung: `vos_testcore_person` mit den Werten `ina`/`ole` wird nur in `core/cmd/vos-testcore` ausgewertet. In `core/internal` und `core/cmd/vos-core` gibt es keinen Treffer.
- Daten: Ina Innig und Ole Ortmann sind erfunden (Subs `sub-ina-P6d`/`sub-ole-V2s`). Die Namen der Unterzeichnenden in den e2e-Abläufen stammen aus `years.ts` (INA/OLE). `printout.ts` prüft zusätzlich, dass das Druckfenster keinen Subject `sub-…` enthält. Konsolentexte laufen weiterhin durch `clean(..., runSecrets())`.
- Shell-Quoting: `scripts/browsercheck` übergibt `"$auditor_rights"` und `"$co_auditor_rights"` in Anführungszeichen. Die Werte sind feste Literale und werden nur für finanzen gesetzt, sonst sind sie leer. `browsercheck_test.go` prüft beide Fälle.
- Druckfenster-Hilfe: prüft `window.opener === null` und dass der CSP-Wächter auch im Pop-up aktiv ist. Sie schwächt keine Prüfung ab.
- Tests: `go test ./core/cmd/vos-testcore/` grün.

Urteil: OK

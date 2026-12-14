# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] `sdk/vosconform/helpers.go:40-72` (`CheckGuestRights`) duplicates the validation logic of `core/internal/manifest/guestrights.go:validateGuestRights` almost line for line. Begründet (SDK darf `core/internal/manifest` nicht importieren), aber bei künftigen Änderungen an der Regel (z. B. `MaxGuestRights`) müssen beide Stellen synchron gehalten werden. Kein Blocker, nur ein Hinweis für spätere Pflege.
2. [niedrig] `core/internal/helperdir/helperdir.go:161-168` (`pairs`) liest bei `guests=true` auch Zeilen von Gastgebern ohne Modulrecht und verwirft sie erst danach in Go (`hostsIn`); bei vielen Helfer-Beziehungen im ganzen Verein wächst der Speicher für `out` entsprechend. Für die heutige Größenordnung (ein Verein) unkritisch, dem Vorbild `memberdir` entsprechend, aber bei sehr großen Vereinen ggf. in SQL vorfiltern.

## Prüfung gegen Akzeptanzkriterien
- AK 1–3 (Manifest, `ParseInstalled`, `module validate`/Schema): erfüllt, tabellengetriebene Tests in `guestrights_test.go`, additive, kleine Änderung an `manifest.go`.
- AK 4–7 (`helperdir`): alle Fälle (404 öffentlich, 401/403/304/400/405, Testdaten A/B/G/M, gesperrte Konten, nur-ein-Gastrecht, paarweise `sub`, stabile Sortierung, Übernahme erst nach Zustimmung) sind in `helperdir_test.go` einzeln abgedeckt (`TestDirectory*`), inkl. Abgleich gegen `vosconform.ValidateHelpers`.
- AK 6 (keine Konto-/Mitglieds-ID, keine `note`, keine Gerätedaten; Logs nur Modul/Anzahl/Status): per Test (`noPersonalData`, Log-Assert) sowie Schema `vos-helpers.v1.json` mit `additionalProperties: false` sichergestellt.
- AK 8 (Oberfläche): `module-guest-rights.tsx`, Einbindung in `module-dialogs.tsx`/`module-update-dialog.tsx`, Locales de/en vollständig, vitest-Datei `admin-modules-guest-rights.test.tsx` deckt die vier Fälle ab.
- AK 9 (`vosconform`): `ValidateHelpers`/`CheckGuestRights` mit Tests und `sdk/testdata/vos-helpers/answer.json`.
- AK 10: `./scripts/check` grün laut Build-Protokoll und eigener Lauf hier; `browsercheck --core` laut Build-Notiz ohne neue Befunde (nicht erneut selbst ausgeführt).

## Merge-Rücksicht mit rollen-seite-44ff
`core/internal/manifest/manifest.go` ändert nur additiv (eine Konstante, ein Feld, zwei Aufrufe); die eigentliche Logik liegt in der neuen Datei `guestrights.go`. `web/app/src/lib/modules.ts` und `module-dialogs.tsx` fügen eigene, bewusst von einem generischen `right_names` abgegrenzte Felder (`guestRights`/`guestRightNames`) hinzu – im Build-Protokoll als Absicht vermerkt, um Kollisionen mit der Rollen-Seite zu vermeiden. Der parallele Worktree `rollen-seite-44ff` hat bislang keine Commits über `main` hinaus, ein Merge-Konflikt lässt sich daher nicht beobachten; die Vorkehrungen in diesem Job erscheinen aber angemessen.

## Sonstiges
- Sicherheitsmodell (fail-closed bei ungültigen `guest_rights`, `HasRight`-Fehler → 500 statt ungefilterter Liste, keine neue Speicherung, kein Audit-Log je Abruf) entspricht den Vorgaben in Spec „Sicherheit & Datenschutz“.
- Datenschutz-Doku (`docs/datenschutz/gaeste.md`, Verweis in `mitgliederverzeichnis.md`) und `records.Core`-Eintrag `helpers` wurden ergänzt.
- Keine unnötigen Abhängigkeiten, Code folgt dem Vorbild `memberdir`/`roledir`, Namen und Kommentare verständlich, Englisch im Code, Deutsch in `docs/`.

Urteil: OK

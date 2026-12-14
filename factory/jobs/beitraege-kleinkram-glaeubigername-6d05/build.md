## Runde 1
Status: FERTIG
Commits: 4409650d beitraege: drop unsafe club names, live hints, shorter texts
Geändert:
- `modules/beitraege/internal/coredir/club.go` – `decodeClubName` gibt bei Steuer-/Formatzeichen (`unicode.IsControl` oder `Cf`, Regel wie `store.validText`) `""` zurück, ohne Fehler (keine Pause, keine Warnung), wie spenden.
- `modules/beitraege/internal/coredir/club_test.go` – Tabellenfälle U+202E, U+0007, U+200B in `TestClubNameAnswers`; neuer `TestClubNameUnsafe`: kein Logeintrag, wird wie ein guter Name gecacht, nach `ClubMaxAge` gilt der neue Name.
- `modules/beitraege/internal/api/coreclub_test.go` – Fälle „control character“/„format character“ erwarten jetzt `{"name":null,"fits":false}` (vorher Name mit `fits:false`), plus U+200B.
- `web/beitraege/src/components/field.tsx` – `liveHint` (polite Live-Region ab dem ersten Rendern, `empty:sr-only`), `break-words` an jedem Hinweis; übernommen aus spenden.
- `web/beitraege/src/pages/setup.tsx` – Namensfeld im `CreditorStep` mit `liveHint`; in der Ansicht „gespeichert“ steht der Absatz `differsId` immer im DOM (`aria-live="polite"`, `empty:sr-only`) und wird bei Abweichung gefüllt; „Namen übernehmen“ wie bisher nur bei `fits`, mit `aria-describedby`.
- `web/beitraege/src/locales/{de,en}.json` – `setup.creditor.prefilled` und `coreNameUnfit` im Wortlaut der Option B (Entscheidung des Maintainers vom 2026-11-30).
- `web/beitraege/src/coreclub.test.tsx` – `CREDITOR_NAME_MAX` statt `70`; neue Tests: Live-Region am Namensfeld vor/nach zurückgehaltener Antwort (dasselbe Element, `break-words`, `aria-describedby`), Kernsatz von `prefilled` je Sprache („Weiter“/“Next” und Anschrift/IBAN), Absatz zur Abweichung vor/nach zurückgehaltener Antwort (mit und ohne `fits`), `coreNameUnfit` in en („Change“, Grenze), leere Region bei gleichem Namen bzw. `name: null`.
- `web/beitraege/src/mandates.test.tsx` – `HOLDER_NAME_MAX` statt `70`/`71`.
- `modules/beitraege/README.md` – Absatz `core-club`: Namen mit Steuer-/Formatzeichen gelten als „kein Name“.
- `modules/beitraege/module.json` – Version 2026.11.20.
Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, Node-Tests `# pass 78 # fail 0 # skipped 0`; vitest beitraege 488 bestanden).
- `./scripts/browsercheck --module beitraege` – Exit 0, 48/48 grün (4 Projekte × 12 Abläufe), Hinweise „axe ungeprüft 23“ (kein Fehler), Ordner `.cache/browsercheck/20261130T071950Z` im Worktree, Dauer 319 s.
- `grep -rnE "max: 70|70 Zeichen" web/beitraege/src --include=*.test.tsx` – keine Treffer.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `mandates.test.tsx:121` prüft den Namen des Kontoinhabers, nicht den Gläubiger. Die Spec nennt `CREDITOR_NAME_MAX`, ich habe die dort passende Konstante `HOLDER_NAME_MAX` (`lib/limits.ts`, ebenfalls 70) genommen, die auch `mandates.tsx` nutzt.
- Am Namensfeld ist die Live-Region nie leer (vor der Antwort steht `nameHint`), der Hinweis wechselt also von `nameHint` zu `prefilled` im selben Element und wird höflich vorgelesen.
- Hilfe `docs/hilfe/{de,en}/beitraege.md` unverändert; sie enthält die Langfassung und widerspricht den gekürzten Texten nicht.
- Browserabläufe für „vorbelegt“/„Abweichung“ und `einrichtung.spec.ts` bewusst nicht angefasst (Spec „Nicht in diesem Job“).

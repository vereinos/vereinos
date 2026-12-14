## Runde 1
Status: FERTIG
Commits: 3395f10c spenden: return after sign-in, core query limits, club name hints
Geändert:
- `modules/spenden/internal/session/oidc.go`, `session.go`: `/login?next=` merkt das Ziel nur im `pending` (`returnTarget`: feste Seitenliste, Query ≤ 256 Byte, `url.ParseQuery` + neu kodiert, keine Steuer-/Formatzeichen roh oder dekodiert, mehrfaches `next` verworfen); `Callback` 303 auf `cmp.Or(p.next, "/")`.
- `modules/spenden/internal/session/oidc_test.go` (neu): tabellengetrieben über echten `/login` → `/callback` mit `fakecore` (36 Ziele inkl. `//evil`, `https://`, `javascript:`, `/\evil`, `\\evil`, `/mine/../api/me`, `/%2F%2F…`, `#`, Groß-/Schreibung, Trailing Slash, `/api`, `/vos`, `/login`, `/callback`, `/logout`, CRLF, NUL, U+202E roh/kodiert, `;`, > 256 Byte); prüft auch, dass das Ziel weder in der Location zum Kern noch im Cookie noch im Log steht; zweiter/dritter Login überschreibt das Ziel des ersten nicht.
- `modules/spenden/internal/coredir/addresses.go`, `coredir.go`: `AddressesTimeout = 10 s` (Config-Feld zum Absenken in Tests) um die Schleife; `MemberKnown` nach D5 (frischer Cache antwortet auch in der Pause, neue Hilfsfunktion `freshenAfterLocked`); Kommentar am Epoch-Fall in `refreshRegister`.
- `modules/spenden/internal/coredir/club.go`: `decodeClubName` gibt bei `unicode.IsControl`/`Cf` einen leeren Namen zurück (als „kein Name“ gecacht, keine Pause, keine Warnung).
- Tests: `addresses_test.go` (Gesamtgrenze, AK 3; Vorgabewert), `coredir_test.go` (`TestMemberKnownPause`, AK 4), `club_test.go` + `api/coreclub_test.go` (U+202E, U+0007, U+200B → `{"name":null}`, AK 5), `api/donors_test.go` (`POST /api/donors` in der Pause → 422 `unknown_member`, nicht 503).
- `web/spenden/src/lib/session.ts`, `app.tsx`: `loginHref()` hängt `next=pathname+search` an (bei `/` ohne), auch am Link „Anmelden“ im blockierten Fall; `session.test.tsx` (neu, AK 2).
- `web/spenden/src/components/field.tsx`: `liveHint` (Region `aria-live="polite"` ab dem ersten Rendern, leer `sr-only`), `break-words` an allen Hinweisen.
- `web/spenden/src/pages/settings.tsx`, `lib/setup.ts`: Vereinsname mit `liveHint`; `sameClubName` (ohne Leerzeichen, Punkte, Groß-/Kleinschreibung, D3-B); `void save.mutateAsync(…)`.
- `web/spenden/src/api/hooks.ts`: Kommentar an `useChange`.
- `web/spenden/src/locales/{de,en}.json`: D1, D3-A, D4, neue Linktexte am Schalter Mail.
- `web/spenden/src/components/page.tsx` + `reload-focus.test.tsx` (neu): siehe Hinweise – nach einem Neuladen bekommt die Überschrift nicht mehr den Fokus.
- `web/spenden/src/coreclub.test.tsx`, `mine.test.tsx`: Live-Region vor/nach Antwort, `break-words`, „tsv Musterstadt e.V.“ ohne Hinweis, D3/D4-Wortlaut; Leerzustand de + en (AK 8, 9).
- `web/e2e/flows/spenden/mine.spec.ts`: neuer Test „Meine Spenden, leer“ (Ole über `/login?next=%2Fmine`, h1, Leerzustand, kein „Kein Zugriff“, Aufnahme); Fokusprüfung nach dem Klick im App-Raster (AK 11, 12). `einrichtung.spec.ts`: Links mit `exact: true`.
- `docs/hilfe/{de,en}/spenden-bestaetigungen.md`: Versionssatz nach D2 ersetzt. `modules/spenden/README.md`: Stand S5-iii, `next`, `AddressesTimeout`, D5. `module.json`: 2026.11.17.

Prüfungen: `./scripts/check` – grün („✓ all checks passed“, „# skipped 0“; spenden-vitest 21 Dateien/456 Tests). Ein erster Lauf scheiterte einmal an `modules/finanzen/internal/api TestEntriesExportErase` („export holds "4242"“) – außerhalb dieses Jobs, dreimal einzeln grün, danach zweimal kompletter Lauf grün; vermutlich ein zufälliger Bezeichner mit „4242“ (flaky).
`./scripts/browsercheck --module spenden` – Exit 0, 44/44 grün (48 Tests bestanden, Selbsttest erkannt), Ordner `.cache/browsercheck/20261129T202920Z` im WT. Fotos „Meine Spenden, leer“ (360 px hell/dunkel, Desktop) selbst angesehen: h1, Hinweise, Leerzustand mit neuem Wortlaut, kein Überlauf.

Review-Punkte: – (Runde 1). Entscheidungen D1 A, D2 A, D3 C, D4 A, D5 A umgesetzt.

Hinweise für Reviewer:
- Fokus (AK 12): Der Link „Meine Spenden“ im App-Raster ist absolut und lädt `/mine` neu. Chrome behält dabei `history.state`, der Router-Key ist also nicht `default`, und `PageHeader` setzte den Fokus auf die h1 – der erste Tab landete auf „Hilfe“ in `main`. Behoben in `components/page.tsx`: Der Key des ersten Renderns im Dokument (`loadKey`) zählt wie `default` als erster Aufruf. Bewegungen innerhalb der App fokussieren die Überschrift weiter. Nebenwirkung: Zurück auf genau den Eintrag des Ladens fokussiert nicht – vertretbar.
- `returnTarget` verwirft eine Query mit `;` ganz (Fehler von `ParseQuery`), statt nur den Teil; „still verworfen“ wie in der Spec.
- `decodeClubName` liefert bei unsicheren Zeichen `""` als gültige Antwort (Cache wie ein leerer Name), nicht als Fehler – sonst gäbe es alle 3 s einen neuen Abruf und eine Warnung.
- Live-Region: das leere `<p aria-live>` ist `empty:sr-only`, damit es im Barrierebaum bleibt, aber keinen Abstand im Flex-Layout erzeugt; `aria-describedby` zeigt nur bei Hinweis darauf.

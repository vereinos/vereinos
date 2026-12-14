## Runde 1
Status: FERTIG
Commits: f1446340 beitraege: prefill creditor name from the core, hint when it differs
Geändert:
- `modules/beitraege/internal/coredir/club.go` (neu): `ClubName(ctx)`, Kopie aus spenden (2 s, `If-None-Match`, ein Abruf gleichzeitig, Pause ab Ende des Abrufs, 404 nur Debug, Warnung höchstens alle 10 min, Name nie im Log); Konstanten `Club…`, kein Konflikt mit `RetryAfter`.
- `internal/coredir/coredir.go`: `Config.Logger` (nil = nichts loggen), Feld `club`, Paketdoku.
- `internal/coredir/club_test.go` (neu): die Tests aus spenden auf beitraege umgestellt (Antworten, Cache, Fehler/Pausen, Zeitlimit, Parallelität, Abbruch, Pause ab Ende, `fetching`-Reset).
- `internal/fakecore/fakecore.go`: Route `/api/v1/module/club` mit `SetClubName`, `SetClubRoute`, `SetClubAnswer`, `ClubCalls`, `HoldClub`; Vorgabename „Sportfreunde Musterhausen e. V.“ (absichtlich anders als der Test-Gläubiger „TSV Musterstadt e. V.“).
- `internal/sepa/translit.go` (+ `translit_test.go` neu): `Fits(s, max)` nach Spec, ohne neue Zeichenliste (`IsBasicLatin`, `replacements`, `Text`); `isSpace` mit `Text` geteilt.
- `internal/store/creditor.go`: `ValidCreditorName` exportiert, `Validate` nutzt sie.
- `internal/api/handlers.go`, `server.go`: `GET /api/settings/core-club` (`beitraege.einrichten`), immer `200 {"name", "fits"}`; `Directory` um `ClubName` erweitert.
- `internal/api/coreclub_test.go` (neu), `api_test.go` (Route in `TestRoles`), `env_test.go` (Logger für coredir, `withoutDirectory()`).
- `cmd/beitraege/main.go`: Logger an coredir.
- `web/beitraege`: `CoreClub`-Typ, `api.coreClub`, Hook `useCoreClub(enabled)` (eigener Key, keine Wiederholung, Fehler = `{name:null, fits:false}`), Vorbelegung und Abweichungshinweis in `pages/setup.tsx`, Texte de/en, `holdOnly` und `coreClub` im Fake-Server, `coreclub.test.tsx` (neu).
- `modules/beitraege/module.json`: 2026.11.18 → 2026.11.19.
- `docs/hilfe/{de,en}/beitraege.md`: Satz bei Schritt (3); `docs/konzept-beitraege.md` E-Einrichtung und `modules/beitraege/README.md`: Endpunkt beschrieben.

Prüfungen (Verzeichnis jeweils `/home/[geschwärzt]/vereinos/.worktrees/beitraege-glaeubigername-vorbelegen-fcf0`, vor dem Commit f1446340, Inhalt identisch):
- `./scripts/check` – grün, „✓ all checks passed“, „# skipped 0“ (Tests-Zeile: `# tests 78`, `# pass 78`, `# fail 0`, `# skipped 0`; beitraege vitest `Tests 482 passed (482)`).
- `./scripts/browsercheck --module beitraege` – grün (Exit 0), 48/48 (360 px/Desktop, hell/dunkel, CSP, axe), Bericht `.cache/browsercheck/20261128T204531Z`.
- `go test -race -count=1 -run 'Club|CoreClub|Fits'` für `coredir`, `api`, `sepa` im Image `golang:1` mit `CGO_ENABLED=1`, `--network none` – ok (das alpine-Image von `scripts/go-run` kann kein `-race`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Entscheidungen des Maintainers umgesetzt: „passt“ = `ValidCreditorName` und `sepa.Fits(name, 70)`; bei Abweichung und nicht passendem Namen Hinweis mit Begründung ohne Knopf.
- Eine Ergänzung über die Spec hinaus: Ein nur vorbelegter, unveränderter Name zählt in Schritt 3 nicht als Eingabe. Sonst ließe sich der optionale Schritt mit „Weiter“ nicht mehr ohne Gläubiger überspringen (Fehler an Anschrift, ID, IBAN), und auch der e2e-Ablauf `einrichtung` geht dort ohne Eingaben weiter. Der Name bleibt im Entwurf, gespeichert wird nichts. Test: „a name only taken from the core keeps the step optional“.
- „Übernehmen“ setzt neben dem Kern-Namen auch den Hinweis „vorbelegt“ am Feld (gleicher Text wie bei der Vorbelegung), damit klar ist, woher der Name im Formular kommt; ein Klick auf „Ändern“ zeigt ihn nicht.
- Abweichungshinweis steht im `dd` unter dem gespeicherten Namen (`text-on-surface-variant`, kein Fehlerton); der Knopf hat `aria-describedby` auf den Hinweis. Im Formular hängt der Hinweis „vorbelegt“ per `aria-describedby` am Feld (ersetzt dort den Längenhinweis, der vorbelegte Name passt ja in 70 Zeichen).
- Vergleich exakt nach `trim()` beidseitig (Kern-Name kommt schon getrimmt vom Server/Hook).
- en-Knopftext „Use this name“ (de „Übernehmen“).

## Runde 2
Status: FERTIG
Commits: dd911940 beitraege: say when the prefilled creditor name is saved
Geändert:
- `web/beitraege/src/locales/{de,en}.json`: `prefilled` neu (änderbar, Vereinsverwaltung bleibt; gespeichert nur mit „Weiter“ zusammen mit Anschrift, Gläubiger-ID und IBAN, sonst überspringt „Weiter“ den Schritt); neu `takenOver` (Feldhinweis nach „Namen übernehmen“, ohne den Satz zum Überspringen, der dort nicht gilt); `takeOver` „Namen übernehmen“ / „Use this name“; neu `takeOverHint` (IBAN neu eingeben, gespeichert erst mit „Weiter“); `coreNameUnfit` mit `{{max}}`, konkretem Grund (Umlaute zählen doppelt, Zeichen wie ★ oder griechische Buchstaben) und Ausweg über „Ändern“; `coreNameDiffers` um „muss kein Fehler sein“ ergänzt.
- `web/beitraege/src/pages/setup.tsx`: nur Textwahl – `takeOverHint` bzw. `coreNameUnfit({max})` im Abweichungshinweis (bleibt `aria-describedby` des Knopfs), Feldhinweis `takenOver` bei gespeichertem Gläubiger, sonst `prefilled`. Kein Verhalten geändert.
- `web/beitraege/src/coreclub.test.tsx`: Knopfname, `describedBy` (Abweichung + `takeOverHint`; `takenOver` nach Übernehmen), `coreNameUnfit` mit `max: 70`, „länger als 70 Zeichen“ steht im Text, ohne passenden Namen kein `takeOverHint`.
- `docs/hilfe/{de,en}/beitraege.md`: Absatz „Name aus der Vereinsverwaltung“ aus dem langen Schritt-Absatz herausgelöst, beschreibt das tatsächliche Verhalten (UX 1, 2, 3, 4, 5, 6). Ein Absatz statt zwei wegen der Grenze von 60 Zeilen (`docs/hilfe/hilfe_test.go`).
- `modules/beitraege/internal/sepa/translit_test.go`: „ä“×35 → 70 Zeichen → true; „ä“×35 + „a“ → 71 → false.

Prüfungen (Verzeichnis `/home/[geschwärzt]/vereinos/.worktrees/beitraege-glaeubigername-vorbelegen-fcf0`, Stand = Commit dd911940, vor dem Commit ausgeführt, Inhalt identisch):
- `./scripts/check` – grün, „✓ all checks passed“; Tests-Zeile `# tests 78`, `# pass 78`, `# fail 0`, `# skipped 0`; beitraege vitest `Tests 482 passed (482)`.
- `./scripts/browsercheck --module beitraege` – grün (Exit 0), 48/48, Bericht `.cache/browsercheck/20261128T210810Z`.

Review-Punkte:
- UX 1 [hoch] Hilfe/Hinweis behaupten Speichern mit „Weiter“: behoben (Hinweis `prefilled`, Hilfe de/en); Verhalten unverändert.
- UX 2 [mittel] Name darf geändert werden: behoben (`prefilled`, `takenOver`, Hilfe).
- UX 3 [mittel] „Übernehmen“: behoben – „Namen übernehmen“ / „Use this name“ plus `takeOverHint` (IBAN neu, gespeichert erst mit „Weiter“); nach dem Klick zeigt das Formular weiterhin `changeIntro`.
- UX 4 [mittel] `coreNameUnfit`: behoben (Ausweg „Ändern“, konkrete Zeichen, `{{max}}`).
- UX 5 [niedrig] Abweichung kein Fehler: behoben.
- UX 6 [niedrig] langer Absatz: behoben (eigener Absatz).
- UX 7 [niedrig]: nichts zu tun.
- Code [niedrig] zwei Fits-Fälle an der Grenze 70: behoben.

Hinweise für Reviewer:
- `prefilled` ist bewusst länger (drei Aussagen: Herkunft, änderbar, wann gespeichert). Nach „Namen übernehmen“ (Gläubiger gespeichert) steht stattdessen der kürzere `takenOver`, weil dort Anschrift und ID schon gefüllt sind und „Weiter“ nicht überspringt, sondern die IBAN verlangt.
- en „Use this name“ blieb, es war schon die wörtliche Entsprechung.

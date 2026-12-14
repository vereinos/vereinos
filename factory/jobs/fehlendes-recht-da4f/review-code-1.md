# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); build.md meldet grün (inkl. zweitem Gesamtlauf wegen eines zeitabhängigen UI-Tests außerhalb des Umfangs).

## Befunde
1. [niedrig] `core/internal/calendar/module.go:112`, `counters/module.go:85`, `inbox/module.go:117`, `notify/module.go:108`, `tiles/module.go:101` – Die fünf Modul-Callback-Pfade (`/api/v1/module/*`) nennen jetzt die fehlende Manifest-Berechtigung (`access.Right(manifest.X)`). Das steht nicht ausdrücklich im Umfang der Spec (nur `/api/v1/*` und „Kern-eigene Pfade“ sind genannt, „Nicht im Umfang“ erwähnt diese Pfade nicht explizit), ist aber nötig, um AC7 (grep-Kriterium) zu erfüllen, und durch das Sicherheits-Kapitel gedeckt („Berechtigungen aus dem bestätigten Manifest“). Build.md weist das selbst als Abweichung/Rückfrage aus. Inhaltlich sauber (feste Konstante, keine Anfragewerte, Doku/SDK aktualisiert) – aus meiner Sicht unbedenklich, aber dem Auftraggeber zur Bestätigung vorlegen, falls „Nicht im Umfang“ strenger gemeint war.
2. [niedrig] `core/internal/access/forbidden.go` `AuthorizeAll` – Erweiterung über die Spec hinaus (Spec nennt nur `ForbiddenAny`/`Forbidden`, keine eigene Mehrfachprüf-Helferfunktion). Sinnvoll, da sie Duplizierung bei `stand_wiring.go` und `clubexport.allowed` vermeidet, und ist tabellengetrieben getestet (`forbidden_test.go`). Keine Änderung nötig, nur zur Kenntnis.

Beide Punkte sind in `build.md` unter „Hinweise für Reviewer“ selbst benannt und für mich nachvollziehbar begründet; sie verhindern aus meiner Sicht kein „OK“.

## Prüfung gegen die Akzeptanzkriterien
1. `forbidden_test.go`: `errors.Is` (auch gewrappt), `WriteForbidden`-Bodies (eins, sortiert/dedupliziert, any, gewrappt, ohne Rechte, bares `ErrForbidden`, anderer Error, nil), Status 403, `Content-Type` – alles abgedeckt und stimmt mit dem Soll aus der Spec überein (Beispiel `Forbidden(b,a,a)` → `{"error":"forbidden","rights":["a","b"]}`).
2. `authorizer_test.go`: ohne Recht `*access.ForbiddenError` mit genau dem geprüften Recht; `ErrUnauthenticated` bleibt ohne Rechte – passt.
3. `roles/http_test.go` (`wantMissing`): `GET` ohne `core.roles.read` → exakt `{"error":"forbidden","rights":["core.roles.read"]}`; ohne Anmeldung weiter `401 unauthenticated` ohne Rechte – passt.
4. `modules/handler_test.go` (`any:true`, beide Rechte) und `stand_wiring_test.go` (nur `system.read` → `["core.roles.read"]`, keines → beide, `any` fehlt) – passt exakt zum Soll in AC4.
5. `leave_wiring_test.go` neu: Ohne `core.members.write` wird das Recht genannt, und zwar identisch für ein bekanntes Admin-Mitglied und eine unbekannte Kennung (Beweis, dass das Recht vor dem Lesen des Ziels prüft) – genau der verlangte Reihenfolge-Test. `lock_wiring_test.go`: Sperre eines Admin-Kontos bleibt nackt (`len(body)==1`) – passt.
6. Keine Änderung an 404-Pfaden für Objekt-Sichtbarkeit sichtbar; bestehende Tests dafür unverändert gelassen.
7. `TestNoOtherForbiddenWriter` (neu) plus manuelle Gegenprobe (`grep -rn '"forbidden"' core/internal core/cmd/vos-core --include=*.go | grep -v _test`) liefert nur `access/forbidden.go` und `moduledir/moduledir.go:72` – passt exakt zu AC7.
8. CLI-Tests (`main_test.go: TestForbiddenNamesRights`, `stand_test.go`, `supervisor_actions_test.go`): alle drei Meldungsformen (ein Recht / any / mehrere ohne any, inkl. „Komma ab drei“), Exit 1, stderr geprüft; ohne Rechte bleibt die allgemeine Meldung; `errStandForbidden` ist entfernt (`stand.go`), `vos members leave` zeigt bei nacktem 403 weiter `errLeaveForbidden`, mit `rights` die allgemeine Meldung (`main_test.go` m-2 vs. m-3) – passt zu AC8.
9. Laut `build.md` grün; nicht selbst nachgeprüft (Auftrag).

## Weitere Beobachtungen
- Sicherheitsreihenfolge (Anmeldung → Recht → Objekt) ist in `members/http.go`, `roles/http.go`, `stand_wiring.go` korrekt erhalten: der generische `require`/`Authorize`-Pfad liefert jetzt das benannte Recht, die spezifischen Eskalationsprüfungen (`fail`, `denied`) bleiben beim bloßen `ErrForbidden`.
- Keine neue Abhängigkeit; nur Standardbibliothek (`slices`, `strings`, `encoding/json`, `errors`, `net/http`).
- `WriteForbidden` setzt nur `Content-Type`, `Cache-Control` bleibt Sache der Handler – wie gefordert; `stand_wiring_test.go` prüft das explizit.
- Doku (`docs/rollen.md`, `docs/cli.md`, `docs/stand.md`, `docs/mitglieder.md`, `sdk/*.md`) wurde konsistent mit dem neuen Format aktualisiert, inkl. Abschnitt „Antwort bei fehlendem Recht“ mit den geforderten Angaben (Format, `any`, wann nackt, was preisgegeben wird, Reihenfolge).
- `listRights`/`describe()` in `core/cmd/vos/client.go` erzeugen die drei geforderten Meldungsformen; Rechte bleiben technische Namen (keine Übersetzung) wie gefordert.

Urteil: OK

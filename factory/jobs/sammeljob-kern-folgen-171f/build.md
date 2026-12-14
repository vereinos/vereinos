## Runde 1
Status: FERTIG
Commits:
- 411dd84 vos: wrap help to 80 columns, name rights on stand show 403
- 1894364 ingress: throttle the refused-request warning per module and reason
- 141b7ad moduledir: share auth and ETag code of memberdir and roledir

Geändert:
- `core/cmd/vos/main.go` – `vos members add …` mit Fortsetzungszeile `--joined-on YYYY-MM-DD` (wie `vos import members`), keine Hilfezeile mehr über 80 Zeichen.
- `core/cmd/vos/main_test.go` – neuer `TestUsageWidth` (Runen je Zeile ≤ 80, AK 1).
- `core/cmd/vos/stand.go` – `errStandForbidden`; `standShow` übersetzt nur `403 forbidden` (nach dem 503-Fall), alles andere geht weiter über `describe()`.
- `core/cmd/vos/stand_test.go` – `TestStandShowRefusals` prüft für `forbidden` beide Rechte, dazu Fälle `reauth_required` („needs a fresh confirmation“) und `forbidden_origin` (AK 2, 3). `vos roles list` mit 403 behält „not allowed: your roles do not permit this …“ – geprüft vom bestehenden Fall in `main_test.go:436`.
- `docs/cli.md`, `docs/stand.md` – 403-Meldung von `vos stand show` nennt beide Rechte, weil der Kern das fehlende nicht nennt.
- `core/internal/ingress/refusal.go` (neu) – `refusalLog` (`last`/`count` als `atomic.Int64`), `note(now)` und `module.refused(l, reason)`; Konstante `refusalInterval = 10 s`.
- `core/internal/ingress/proxy.go` – `module` bekommt `now`, `activeRefusals`, `streamRefusals`; beide Warn-Stellen rufen `m.refused(…)`; `Options.Now` (schon da, Uhr des Breakers) ist auch die Uhr der Drosselung.
- `core/internal/ingress/refusal_test.go` (neu) – AK 4 (`TestRefusalLogThrottles`: 1000 Abweisungen → eine Zeile `refused=1`, +10 s → `refused=1000`), Grenze 10 s − 1 ns (`TestRefusalLogInterval`), AK 5 (`TestRefusalLogSeparate`: 2 Module × 2 Gründe, je erste Zeile sofort), AK 6 (`TestRefusalLogConcurrent`: 32 Goroutinen × 2000, Summe der `refused` + Reststand = 64000).
- `core/internal/ingress/watch_test.go` – `TestStreamLimits`/`TestActiveLimits` sammeln jetzt das Log und prüfen die echte Zeile über HTTP (`reason=… status=503 refused=1`); Asserts zu 503, `Retry-After`, Breaker unverändert (AK 7).
- `docs/ingress.md` – Störungstabelle (`stream_limit`-Zeile ergänzt, `refused=<n>`) und neuer Punkt „Abweisungen gedrosselt“ unter „Zeitlimits und Störungen“.
- `core/internal/moduledir/` (neu) – `Clients`, `Authorize`, `WriteJSON`, `WriteError`, `noneMatch`, `clientForLog` mit Tests (alle Schritte von `Authorize` inkl. Log-Texte, `WriteJSON` mit festem ETag, `TestNoneMatch` umgezogen, neu `TestClientForLog`).
- `core/internal/memberdir/memberdir.go`, `core/internal/roledir/roledir.go` – `Clients` ist Alias auf `moduledir.Clients`; `ServeHTTP` = no-store + Pfadprüfung + `Authorize` + `list` + `WriteJSON` + eigenes Debug-Log `served`.
- `core/internal/memberdir/memberdir_test.go`, `core/internal/roledir/roledir_test.go` – nur `TestNoneMatch` entfernt (zieht laut Spec nach `moduledir`), sonst unverändert.

Prüfungen: `./scripts/check` – grün (Protokoll `.cache/check.log`). Zusätzlich `go test -race -count=1` für `core/internal/{ingress,moduledir,memberdir,roledir}` und `core/cmd/vos` im Image `golang:1` mit `CGO_ENABLED=1` – grün (`.cache/race.log`; `golang:1-alpine` aus `scripts/go-run` hat kein cgo).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Abweichung von der Spec im Detail: Statt `n := count.Load(); count.Add(-n)` nimmt der CAS-Gewinner `count.Swap(0)`. Das ist atomar und verliert ebenso keine gleichzeitigen Abweisungen (was nach dem Swap kommt, bleibt für die nächste Zeile), nur ohne Lücke zwischen Load und Add. AK 6 prüft genau diese Summe unter `-race`.
- Randfall: Hängt ein CAS-Gewinner > 10 s zwischen CAS und Swap und ein zweiter gewinnt inzwischen, kann der erste `0` bekommen; dann schreibt er keine Zeile (`n > 0`). Die Summe bleibt richtig. Eine rückwärts laufende Uhr unterdrückt Zeilen, bis sie wieder 10 s über `last` liegt.
- AK 8: `grep -n "sha256\|BasicCredentials" core/internal/memberdir core/internal/roledir` trifft noch `crypto/sha256` in `memberdir_test.go`/`roledir_test.go`: Die Handler-Tests rechnen den erwarteten ETag selbst nach und sollen laut AK 9 unverändert bleiben. Im Produktionscode gibt es keinen Treffer.
- `served`-Debug-Log bei 304 kommt jetzt nach `WriteHeader` statt davor; Inhalt und Felder gleich.
- `docs/ingress.md` sagt, dass die Zählung bei neuem Proxy-Eintrag (anderer Upstream/Pfad) oder Neustart von vorn beginnt – das folgt aus `Build`, das gleiche Module übernimmt.

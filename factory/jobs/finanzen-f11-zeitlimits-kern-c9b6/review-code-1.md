# Code-Review Runde 1
Worktree /home/[geschwärzt]/vereinos/.worktrees/finanzen-f11-zeitlimits-kern-c9b6, Commit 39c091e6.
Prüfungen: ./scripts/check – grün (Exit 0, `# skipped 0`).
- `./scripts/go-run go test -count=5 ./modules/finanzen/internal/coredir/ ./modules/finanzen/internal/api/` – ok (coredir 36,7 s, api 18,4 s).
- `-race` mit lokalem Image `golang:1` (CGO_ENABLED=1), `-count=2`, beide Pakete – ok, keine Datenrennen (coredir 15,7 s, api 86,5 s).
- `./scripts/browsercheck --module finanzen` – Exit 0; Tests: 159 bestanden (main hat 163); Durchgänge: Abläufe grün (Exit 0, 71 s) · Vorjahr grün (Exit 0, 85 s); 72/72 grün.

## Prüfung der Nebenläufigkeit (coredir.go, club.go)
- Mutex wird nie über einen Netzaufruf gehalten; `fetching`, `holders`, `etag`, `checked`, `failed` werden nur unter `mu` gelesen/geschrieben. Das `defer` in `refreshHolders` setzt Zustand, `fetching = nil` und `close(done)` in einem Abschnitt unter `mu`; `done` wird nur dort und genau einmal geschlossen (Starter legt ihn unter `mu` an, nur eine Goroutine je `done`). Kein verlorenes Aufwecken: Wer `fetching` unter `mu` sieht, wartet auf denselben `done`; wer es nicht sieht, sieht den fertigen Zustand.
- Goroutine-Lecks: Die Goroutine endet spätestens nach `Timeout` (WithTimeout auf der Anfrage), unabhängig von Aufgebenden; `TestRolesOfManyGiveUp` belegt das.
- Frische: `now − checked >= MaxAge` ist unfrisch, bei `MaxAge − 1 ms` frisch; `checked` = Beginn des Abrufs; Uhr rückwärts gilt als unfrisch. Bei Fehler wird `holders = nil` gesetzt, ein Wartender kann nach einem gescheiterten Abruf also keinen alten Stand lesen. Erfolgreich, aber laut Testuhr erst nach `checked + MaxAge` beendet: `ErrUnavailable` (konservativ, korrekt).
- Pause: `failed` wird nach dem Abruf (`Now()` im defer) gesetzt; `failed` und `fetching = nil` im selben Lock, daher kein Zustand "failed + fetching" und keine Lücke. Rückwärtslaufende Uhr fällt auf Abruf zurück (kein Dauer-503).
- Panik: `err` ist vorbelegt mit "role fetch panicked"; bei Panik bleibt es so, Zustand wird fail-closed gesetzt, `fetching` zurückgesetzt, nächster Abruf nach `RetryAfter` möglich. Log ohne Wert. Gerechtfertigt, weil die Goroutine sonst das Modul beendet.
- `ClubName`: `defer` setzt `fetching` in jedem Pfad zurück; Pause ab Ende. Korrekt.
- Der Start-Abruf läuft mit `context.WithoutCancel(ctx)`, trägt also die Werte des Starters (nur Logging), keine Abbruchkette; gewollt.
- `TestRolesOfHanging` zu ersetzen ist durch die Spec gedeckt (es erwartete das serielle Nachholen, das die Spec abschafft); die neuen Tests decken AK 1–7 ab, die übrigen Bestandstests sind unverändert.

## Befunde
1. [niedrig] modules/finanzen/internal/coredir/coredir_test.go:~497 – `TestRolesOfManyGiveUp` erwartet direkt nach dem Aufgeben aller Aufrufer (20 ms) genau einen Kernaufruf. Auf stark belasteter Hardware könnte die Goroutine den Fake-Kern noch nicht erreicht haben (0 statt 1) → vor der Prüfung `waitRoleCalls(t, core, 1)` verwenden (gibt es schon).
2. [niedrig] modules/finanzen/internal/coredir/club_test.go (AK 7) und coredir_test.go (Pause/Hang-Tests) – echte Wartezeiten (2 s `ClubTimeout`, Limit + 1 s Schranken, Sleep-Polling je 5 ms). Die Grenzen sind großzügig, nicht wackelig (5-mal und mit -race grün); nur die Laufzeit der Suite steigt (coredir ≈ 7 s je Lauf). Kein Handlungsbedarf.
3. [niedrig] docs/finanzen-verfahren.md (Änderungsverzeichnis, neue Zeile) und modules/finanzen/README.md (Teilkassen) – Datum der Zeile 2026-11-27, Reihenfolge 2026.11.35 nach .31 ist wie die Nachbarzeilen unsortiert; im README steht "Eine im Kern gelöschte Rolle wirkt nicht." jetzt zweimal im selben Absatz → den zweiten Satz entfernen. Version 2026.11.35 passt zur Absprache (F4c-v nimmt .34); beim Merge abgleichen.

Keine Befunde der Stufe hoch oder mittel. Konventionen (Fehler mit %w, slog ohne personenbezogene Daten, Kommentare, Englisch im Code) eingehalten; `coreCheckLimit` kommt in finanzen nicht mehr vor (spenden außerhalb des Umfangs).

Urteil: OK

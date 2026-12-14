# Code-Review Runde 2
Prüfungen (alle in /home/[geschwärzt]/vereinos/.worktrees/kern-ks2-vereinsname-93b9, Commit 0d360762):
- `./scripts/check` – grün, Exit 0, "✓ all checks passed", `# skipped 0`.
- `./scripts/browsercheck --module finanzen` – Exit 0 (.cache/browsercheck/20261127T192818Z im Worktree). `| **Summe** 72/72 grün | 18/18 | 18/18 | 18/18 | 18/18 |`; `Tests: 149 bestanden, bekannte Fehler: 2`; `Durchgänge: Abläufe grün (Exit 0, 70 s) · Vorjahr grün (Exit 0, 83 s, vorjahr/report.md)`; `Aufbau Vorjahr (finanzen-vorjahr/setup, Projekt finanzen-vorjahr-setup): grün.` Bekannter Fehler nur F4a-iv (mobil hell/dunkel).
- `-race` nicht möglich; Nebenläufigkeit durch Lesen geprüft.

## Befunde
1. [niedrig] modules/finanzen/internal/coredir/club.go:55 und :95 – `now` wird vor dem Abruf gelesen und für `failed` benutzt. Die Pause (RetryAfter 3 s) läuft also ab Beginn des Abrufs; bei hängendem Kern (2 s Limit) bleibt effektiv nur 1 s Pause, statt 3 s wie dokumentiert. Die Tests merken es nicht (feste Testuhr). Schlimmster Fall bleibt begrenzt (je Aufruf ≤ 2 s, ein Abruf gleichzeitig), aber die Last auf den Kern und die Zahl der verzögerten Seiten sind höher als beschrieben. → Bei Fehler `failed = c.cfg.Now()` nach dem Abruf setzen (wie roledir, coredir.go:185); `checked` darf beim Startwert bleiben.
2. [niedrig] modules/finanzen/internal/coredir/club.go:69-82 – `fetching` wird nur im normalen Rückweg zurückgesetzt. Käme es in `c.fetch`/JSON-Decode zu einer Panik (net/http-Handler fängt sie, aber die Zeile zwischen Setzen und Zurücksetzen ist ungeschützt), bliebe `fetching` für immer true und ClubName lieferte dauerhaft alten Namen/"". Praktisch unwahrscheinlich (Standardbibliothek, kein eigener Code dazwischen), daher niedrig. → Abruf in eine kleine Funktion auslagern oder `defer` benutzen, der `fetching=false` unter dem Mutex setzt.
3. [niedrig] club_test.go (TestClubNameTimeout) – prüft Dauer zwischen 2 s und 3 s mit echter Zeit; auf stark belasteter CI theoretisch wackelig, kostet 2 s Laufzeit. Akzeptabel; keine festen Sleeps zur Synchronisation (waitClubCalls pollt bis 5 s Frist, Fake-Kern zählt sofort). Concurrent/Canceled sind nicht zeitabhängig außer der großzügigen 1-s-Grenze.

## Geprüft ohne Befund
- Zustandsübergänge: Prüfen und Setzen von `fetching` in einem Mutex-Abschnitt, Zurücksetzen unter dem Mutex; Cache, ETag, `checked`, `failed`, `warned` nur unter dem Mutex. Kein Datenrennen. Kein Aufwecken nötig, da niemand wartet (kein verlorenes Aufwecken). Das Argument `etag` wird vor dem Entsperren kopiert. 304 nur mit gesendetem ETag, also gesetztem Namen.
- Zweig "ctx des Aufrufers abgebrochen": `ctx.Err()` gehört dem Aufrufer, das eigene 2-s-Limit läuft über `fctx` und zählt als Fehler (Pause, Warnung). `fetching` wird in diesem Pfad zurückgesetzt, Cache bleibt, keine Pause, kein Log. Fehlerpfad und Erfolgspfad setzen `fetching` zurück.
- Erster Aufruf beim Start mit mehreren gleichzeitigen Aufrufen: alle bis auf einen bekommen "" (Blatt ohne Namen). Vertretbar: Name ist nachrangig, Fenster nur ≈ eine Antwortzeit des Kerns nach dem Start (normal Millisekunden), danach 60 s Cache; kein Fehlerfall, nichts wird gecacht. In der Spec/README so beschrieben.
- Hilfe-Text: Pfad "Verwaltung → Verein → Verein einrichten" → Schritt "Dein Verein" → Feld "Name des Vereins" stimmt mit web/app/src/locales/de.json (admin 1593ff "Verwaltung", club.title "Verein", clubWizard.menu "Verein einrichten", clubWizard.club.title "Dein Verein", nameLabel "Name des Vereins") und en.json (Set up the club, Name of the club) überein.
- closing.tsx: doppelte Klasse entfernt, Test angepasst. fakecore.HoldClub: release idempotent, Handler hält den Mutex nicht während des Hängens.

Urteil: OK

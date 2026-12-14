## Runde 1
Status: FERTIG
Commits: 2272d9d3 Stabilise three load-flaky tests, German date fields in browsercheck
Geändert:
- `core/cmd/vos-core/handler_test.go` – `testConfig(t)` (Defaults mit `data_dir` = `t.TempDir()`), `newTestCore` nutzt es und stoppt per Cleanup den Export-Manager (`c.exports.Run` mit abgebrochenem Kontext, `c.exports` erst beim Aufräumen gelesen); neu `TestTestCoreStaysInTempDir`.
- `core/cmd/vos-core/{ingress_test,tls_test,clientaddr_wiring_test}.go` – die übrigen direkten `newCore`-Aufrufe mit `testConfig(t)` statt `config.Defaults()`.
- `core/internal/supervisor/terminal_agent_linux_test.go` – `a.diag()` (Agent-Log + bisherige Ausgabe) in allen Abbrüchen von `startAgent`, `until`, `end` und im Cleanup, `until` mit verstrichener Zeit; `startAgent` wartet innerhalb der vorhandenen 5-s-Frist auf Socket-Modus 0666 statt einmal zu lesen (die gemessene Ursache).
- `web/finanzen/src/budget.test.tsx` – an den drei Stellen (alt 204, 765, 806) wartet der Test per `eventually`/`until` auf „Haushaltsplan aufstellen“.
- `web/e2e/Dockerfile` – `LANG=de_DE.UTF-8`: erst damit zeigt Chromium Datumsfelder als TT.MM.JJJJ.
- `web/e2e/flows/finanzen/buchen.spec.ts` – automatische Prüfung: Teile des Datumsfelds aus dem Zugänglichkeitsbaum (CDP `Accessibility.getFullAXTree`) in der Reihenfolge Tag, Monat, Jahr.
- `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts` – vor „Kassenbuch, Storno wartet auf Freigabe“ die Meldung mit „Zu den Freigaben“ ins Bild scrollen.
- `docs/tests-unter-last.md` – neuer Abschnitt „Last durch Fuzzing“ mit Vorher/Ursache/Behebung/Nachher für alle drei Tests; `docs/browserpruefung.md` – Absatz zur Sprache des Testbrowsers.

Prüfungen: `./scripts/check` auf 2272d9d3 – grün („✓ all checks passed“, „# fail 0“, „# skipped 0“). Browsercheck siehe unten.

### Nachweise
Last: parallel `go test -run '^$' -fuzz '^FuzzFrameDecoder$' -fuzztime 300s ./core/internal/termframe` (24 Worker; startet neu, wenn der Test länger läuft), Last = `uptime` 1-Minuten-Mittel, enthält die anderen Fabrik-Jobs. Fuzz-Läufe strikt nacheinander. Kein lokales Go: Tests über `scripts/go-run` (Container, nicht root) bzw. als vorgebautes Testbinary im Container.

**AK 1 `TestGuestAccountReport`**
- Vorher (`f30f6780`), `-count=50` via go-run: 50/50 grün, 8,6 s, Last 12–17. `-count=500`: 500/500 grün, 85 s, Last 20–35.
- Vorher als root im Container (Worktree read-only, `/var/lib/vereinos` ist das eigene Verzeichnis des Containers), `-count=500`, Last 28–42: grün, aber im Log 499× „recording a finished job failed“, 463× „building a report failed“, 1064× „sql: database is closed“, 136× „disk I/O error (1802)“ – die Jobs liefen nach Testende weiter. Rot („directory not empty“) wurde es in diesen Läufen nicht.
- Nachher: `-count=50` via go-run 50/50 grün (9,9 s, Last 39–44); als root `-count=50` 50/50, 0 Fehlerzeilen (Last 49); als root `-count=500` 500/500, 0 Zeilen der vier Arten (88 s, Last 19–36).
- `/var/lib/vereinos`: Ja, vorher hätte ein Test dorthin geschrieben. `newTestCore` nahm `config.Defaults()` (`DataDir: "/var/lib/vereinos"`); der Export-Job ruft `ensureDir` und legt `<data_dir>/exports/<id>.tmp` an (`dataexport/collect.go:175–179`), ebenso Posteingang (`inbox/files.go`), Kern-Update und Backup-Status bei Nutzung. Im Container als root gelang das (Log ohne Rechtefehler, Bericht gebaut bis zum Store-Schluss). Auf dieser Maschine wurde `/var/lib/vereinos` weder gelesen noch angefasst; die Messungen liefen in Containern.

**AK 2/3 `TestAgentEnds`** (`-count=200 -run '^TestAgentEnds$' ./core/internal/supervisor`)
| Stand | Ergebnis | Last | Dauer |
| --- | --- | --- | --- |
| `f30f6780` unverändert (Testbinary) | 199/200, 1 rot | 62–110 | 386 s |
| nur neue Fehlermeldungen | 200/200 | 44–87 | 383 s |
| Endstand | 200/200 | 66–100 | 383 s |
- Rote-Quote vorher 1/200, nicht in `second_init`, sondern `shell_ignores_SIGHUP`: `terminal_agent_linux_test.go:264: pty.sock: &{pty.sock 0 16777727 …}` = Socket-Modus 0777 statt 0666.
- Ursache: `listenPTY` lauscht mit Umask 0 (0777) und setzt danach `Chmod 0666`; der Socket nimmt schon vorher Verbindungen an, `startAgent` las den Modus genau einmal. Trifft jeden Fall (alle starten über `startAgent`), `t.Errorf` → rot erst am Ende. Dass der ursprüngliche `second_init`-Fehler dieselbe Ursache hatte, ist wahrscheinlich, aber ohne dessen Meldung nicht belegt (so auch in der Doku).
- Gegenprobe (nicht committet): 100 ms Pause zwischen Listen und Chmod in `listenPTY` → alter Test rot in jedem Fall (`pty.sock … 16777727`), neuer grün.
- `second_init` dauerte in allen Läufen höchstens 0,04 s; keine Frist erhöht, `idle`/`maxLife`/`grace` unverändert.

**AK 4 `budget.test.tsx`**
- Vorher (Kopie des alten Tests): `LOAD=8 scripts/flaky-repeat finanzen src/budget.test.tsx 20` 20/20 grün (Last 75–98, Fuzzing lief parallel) – nicht direkt reproduziert.
- Gegenbeweis (Fake-Server vorübergehend: GET `/api/years/Y/budgets` des Vorjahres +500 ms, nicht committet): alter Test 3/49 rot, genau die drei Stellen mit `no button or link "Haushaltsplan aufstellen"`; neuer Test 49/49 grün.
- Nachher: `LOAD=8 scripts/flaky-repeat finanzen src/budget.test.tsx 20` 20/20 grün (Last 79–88).

**AK 5 Browsercheck-Sprache**
- Nur `launchOptions.args: ['--lang=de-DE']`: Foto zeigt weiter „11/30/2026“ (`.cache/bb89/bc-lang-flag/screenshots/finanzen/buchen/desktop-dunkel/buchen/01-einnahme-bereich-vorgeschlagen.png`) → nicht übernommen.
- `ENV LANG=de_DE.UTF-8` allein: „30.11.2026“ (`.cache/bb89/bc-lang-envonly/screenshots/finanzen/buchen/mobile-hell/buchen/04-einnahme-bereich-vorgeschlagen.png`, ebenso `.cache/bb89/bc-lang-env/…/desktop-dunkel/buchen/01-…png`; Pfade relativ zum Worktree).
- Automatische Prüfung in `finanzen/buchen`: Teile `[30, 11, 2026]` = `day()` umgekehrt. Gegenprobe ohne `LANG`: Exit 1, erhalten `[11, 30, 2026]` (`.cache/bb89/bc-nolang-check.log`). Die Namen der Teilfelder bleiben englisch („Day“, „Month“, „Year“), darum prüft der Test die Reihenfolge der Werte, nicht die Namen.

**AK 6 Datumsfelder in den Abläufen:** 19 `fill()`-Zeilen auf Datums-/Monatsfeldern (13 direkt, 6 in Helfern mit 20 Aufrufstellen) und 16 Wertprüfungen (15 `toHaveValue`, 1 `inputValue`), alle ISO; 0 per Tastatur; **0 angepasst**. Die Spec erwartete 12 `fill()`-Stellen; genauer gezählt sind es 19 (Monatsfeld `rates.field.validFrom` eingeschlossen). fill: `imkerei/lager:89`, `spenden/einrichtung:68,75`, `beitraege/ermaessigungen:37,38`, `beitraege/sollstellung:23`, `beitraege/saetze:27`, `beitraege/steps:118` (createRate), `beitraege/steps:217` (createMandate), `beitraege/einzug:136`, `finanzen-vorjahr/setup:85,218`, `finanzen-vorjahr/uebertrag:67,435`, `finanzen-vorjahr/pruefung:44` (fillDraft), `imkerei/planung:52,86`, `imkerei/planung-offline:33,94`. Wertprüfungen: `finanzen/zaehlen:57`, `imkerei/planung:33,85,94,106`, `imkerei/planung-offline:118,251,265`, `core/mitglieder:49,51`, `core/einrichtung:31`, `finanzen/buchen:17`, `finanzen/ruecklagen:87`, `finanzen/festkasse:40`, `finanzen-vorjahr/pruefung:96`, `finanzen-vorjahr/uebertrag:126`. `keyboard.type` nur in `imkerei/lageplan` (Zahlenfelder) und `core/terminal`.

**AK 7:** `.cache/bb89/final-finanzen/vorjahr/screenshots/finanzen-vorjahr/freigaben/mobile-hell/freigaben-mit-zweiter-person/04-kassenbuch-storno-wartet-auf-freigabe.png` zeigt bei 360 px die Meldung „Storno von K1-2026-0001 beantragt …“ mit dem Knopf „Zu den Freigaben“.

**Browsercheck auf dem Endstand 2272d9d3** (nacheinander, Ordner relativ zum Worktree):
- `./scripts/browsercheck --module finanzen` – Exit 0, 293 s, `.cache/bb89/final-finanzen` (mit Vorjahr-Durchgang; Datumsfeld-Foto z. B. `screenshots/finanzen/buchen/mobile-hell/buchen/01-einnahme-bereich-vorgeschlagen.png`, Prüfung `dateParts` grün in allen vier Projekten).
- `./scripts/browsercheck --module beitraege` – Exit 0, 132 s, `.cache/bb89/final-beitraege`.
- `./scripts/browsercheck --module spenden` – Exit 0, 79 s, `.cache/bb89/final-spenden`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Kein Produktcode geändert. Denkbar wäre, `listenPTY` den Socket gleich mit Umask 0111 anlegen zu lassen (kein Zeitfenster mit 0777); 0777 und 0666 geben bei Sockets aber denselben Zugriff, darum bleibt es beim Test.
- `scripts/check` unverändert (Festlegung der Spec).
- Messprotokolle (nicht im Repo): Scratchpad der Sitzung `guest-*.log`, `agent-*.log`; Browsercheck-Ordner unter `.worktrees/wacklige-tests-bb89/.cache/bb89/`.

## Nach Merge mit main
Status: FERTIG
Commits: b5119a6c e2e: pass notice to reverse.requested after merge with main
Geändert: web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts – die von diesem Job ergänzte Zeile `status(page, t('reverse.requested', { number })).scrollIntoViewIfNeeded()` übergibt jetzt wie die Nachbarzeilen `...notice`, weil F4d-v (main) dem Text den Platzhalter `{{notice}}` gegeben hat.
Prüfungen: `./scripts/browsercheck --module finanzen` – Exit 0, Abläufe grün (112 s), Vorjahr grün (111 s), 92/92 grün, 191 Tests bestanden; `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`).
Weitere Stellen: `git grep "reverse.requested\|notice" -- web/e2e` zeigt keine weitere Stelle dieses Jobs ohne `notice`.

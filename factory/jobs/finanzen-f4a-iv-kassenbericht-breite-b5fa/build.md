## Runde 1
Status: FERTIG
Commits: a6eeaba0 finanzen: wide print tables scroll in their own frame at 360 px

Geändert:
- `modules/finanzen/internal/printout/report.go`, `overview.go`: die breiten Tabellen in `<div class="wide" role="region" tabindex="0" aria-label="…">`, Hinweis `<p class="wide-hint">Breite Tabelle: zum Weiterlesen seitlich wischen.</p>` je Abschnitt vor dem ersten Rahmen.
- `report.css`: `.wide-hint { display: none; }`, sonst alles in `@media screen { … }` (Scrollrahmen, Scroll-Schatten, Fokusring, Wortgrenzen, Köpfe `th.num` umbrechbar, `.prior` dunkler) und `@media screen and (max-width: 40rem)` (Hinweis sichtbar). `@media print` wörtlich gleich; CSP-Hash ergibt sich weiter aus der Datei (`StyleSource`, auch für `webui.go`).
- `printout/narrow_test.go` (neu): `TestPrintoutNarrow` – Print-Block wörtlich gegen Konstante, neue Regeln nur in `@media screen`, außerhalb nur `.wide-hint { display: none; }`, Rahmen und Hinweis in Kassenbericht/Jahresübersicht mit und ohne Vorjahr, kein Rahmen in Zählbericht und Prüfbericht.
- `printout/testdata/report_{draft,audited,club}.html`: mit `-update` neu geschrieben, Diff nur Hinweise, `<div class="wide" …>` und `</div>` (je 12 Zeilen); `audit_*`, `day_*` unverändert.
- `web/e2e/src/printout.ts`: Helfer `printWidth(win)` (Dokument, je Rahmen Scrollbreite/Hinweis/letzte Spalte nach Scrollen/Zeilen der ersten Zelle, alle Tabellenbreiten, umbrochene `td.num`).
- `web/e2e/src/check.ts`: axe in eine private Methode gezogen; neu `vos.axeWindow(win, step)` für das Druckfenster.
- `web/e2e/flows/finanzen-vorjahr/uebertrag.spec.ts`: `knownBug` und Import entfernt; „Kassenbericht Y-1 ohne Überlauf“ hart (+ `emulateMedia print` am Desktop), neu „Jahresübersicht Y-1 ohne Überlauf“ und „Zählbericht ohne Überlauf“, gemeinsam über `expectFits`. `known.ts` unverändert.
- `docs/browserpruefung.md`: kein bekannter Fehler mehr, neue Tests in der Tabelle; `docs/finanzen-verfahren.md`, `modules/finanzen/README.md`, `module.json`: 2026.11.33.

Prüfungen:
- `./scripts/check` – grün (`✓ all checks passed`, `# skipped 0`).
- `./scripts/browsercheck --module finanzen` – Exit 0, Ordner `.cache/browsercheck/final` im Worktree. Zeile wörtlich: `Tests: 159 bestanden` (keine „bekannte Fehler“; `known` fehlt in `report.json` und `vorjahr/report.json`, `result: ok`).
- Gegenprobe Go: `TestPrintoutNarrow` mit dem alten `report.css` (aus HEAD) scheitert; ebenso mit einer zusätzlichen Regel im Print-Block. Danach zurückgesetzt.

### Messwerte (Druckfenster, Durchgang Vorjahr, Y-1 = 2025)
Vorher: `.cache/browsercheck/vorher` (Stand main, nur e2e-Messung neu); nachher: `.cache/browsercheck/nachher` (Layout wie final, nur Farben danach geändert). scrollWidth/clientWidth des Dokuments, je Tabelle Breite in px und Zeilen der ersten Zelle.

| Seite / Tabelle | 360 px vorher | 360 px nachher (Rahmen 328 px) | Desktop vorher | Desktop nachher |
| --- | --- | --- | --- | --- |
| **Kassenbericht Dokument** | **534** / 360 | **360** / 360 | 1280 / 1280 | 1280 / 1280 |
| Bestände der Konten | 435 px, „B1 Barkasse“ 10 Zeilen | 518 px im Rahmen, 2 Zeilen | 960 | 960, kein Überlauf |
| Übertragskorrektur (ohne Rahmen) | 328 | 328 | 960 | 960 |
| Ideeller Bereich (mit Vorjahr) | 518 px, „Kassendifferenz“ 13 Zeilen | 448 px im Rahmen, 1 Zeile | 960 | 960 |
| VV / ZB / WGB (mit Vorjahr) | je 518 | je 419 im Rahmen | 960 | 960 |
| Gesamt (ohne Rahmen) | 328 | 328 | 960 | 960 |
| **Jahresübersicht Dokument** | **385** / 360 | **360** / 360 | 1280 / 1280 | 1280 / 1280 |
| nach Bereichen | 328, 2 Zeilen | 412 im Rahmen, 1 Zeile | 960 | 960 |
| Übertragskorrektur (ohne Rahmen) | 328 | 328 | 960 | 960 |
| Kostenstellen | 328, 3 Zeilen | 351 im Rahmen, 2 Zeilen | 960 | 960 |
| Ampeln | 368, 26 Zeilen | 719 im Rahmen, 2 Zeilen | 960 | 960 |
| **Zählbericht Dokument** | 360 / 360 | 360 / 360 | 1280 / 1280 | 1280 / 1280 |
| Soll und Ist / Stückelung | 328 / 328 | 328 / 328 | 960 | 960 |

Kein `td.num` auf zwei Zeilen, weder vorher noch nachher. Nach dem Scrollen liegt die letzte Spalte jedes Rahmens ganz im Rahmen und im Fenster (alle 4 Projekte).

**Abweichungen von der Spec:**
- Jahresübersicht war **nicht** 360 px, sondern 385 px breit (Ampeln 368 px trotz buchstabenweisem Umbruch, „Wirtschaftlicher Geschäftsbetrieb“ 26 Zeilen). Der Fehler war also schon sichtbar, nicht nur bei längeren Werten.
- Kassenbericht 534 px (die Spec nennt 534–580 px).
- Alle Rahmen laufen bei 360 px tatsächlich über (auch „Kostenstellen“ mit 351 px), daher ist der immer sichtbare Hinweis dort nie falsch. Ohne Vorjahr hat der Kassenbericht ebenfalls Rahmen um die Bereiche (Spec, Test „mit und ohne Vorjahr“); dort kann der Hinweis bei kurzen Kategorien überflüssig sein – ohne Skript nicht erkennbar (Spec, „Später“).
- **Hinweis einmal je Abschnitt** statt vor jedem Rahmen: Im Kassenbericht stünde er sonst viermal hintereinander (je Bereich). Er steht direkt nach der `h2` „Einnahmen und Ausgaben nach Bereichen“ vor dem ersten `h3`; bei „Bestände der Konten“ und in der Jahresübersicht steht er direkt vor dem Rahmen. `TestPrintoutNarrow` prüft: genau ein Hinweis je Abschnitt mit Rahmen, vor dem ersten Rahmen, keiner ohne Rahmen.
- **aria-label** der Bereichstabellen „Einnahmen und Ausgaben: <Bereich>“ statt nur Text der `h2`, damit jeder Rahmen eindeutig benannt ist (vier Tabellen unter einer `h2`).
- **Farbe `#5f5f5f` statt `GrayText`** für den Hinweis, und am Bildschirm auch für `.prior` (Vorjahresspalten): axe meldete im Druckfenster `color-contrast (serious)` für `GrayText` auf Weiß (Chrome #808080, 3,9:1) – beim Hinweis neu, bei `.prior` schon vorher vorhanden, nur nie geprüft, weil `checkWindow` kein axe ausführte. `#5f5f5f` hat 6,4:1. Die Druckseiten sind immer hell (`color-scheme: light`), der Druck setzt ohnehin alles auf Schwarz. Die bestehende Regel `.prior { color: GrayText; }` bleibt unverändert, die Überschreibung steht in `@media screen`.
- Zusätzlich zur Spec: Scroll-Schatten (reines CSS, `background-attachment: local`) und Fokusring `.wide:focus-visible` in `@media screen`. Folge: axe kann den Kontrast der Köpfe über dem Verlauf nicht entscheiden – 8 Hinweise „color-contrast (ungeprüft)“ (je Projekt Kassenbericht und Jahresübersicht), keine Befunde. Die Screenshots zeigen den Text schwarz auf Weiß.

### Screenshots (relativ zu `.worktrees/finanzen-f4a-iv-kassenbericht-breite-b5fa/.cache/browsercheck/final/vorjahr/screenshots/finanzen-vorjahr/uebertrag/`)
- 360 px hell: `mobile-hell/kassenbericht-y-1-ohne-uberlauf/01-kassenbericht-breite.png`, `02-…-tabelle-gescrollt.png`, `03-…-letzte-tabelle.png`; `mobile-hell/jahresubersicht-y-1-ohne-uberlauf/01…03`; `mobile-hell/zahlbericht-ohne-uberlauf/01-zahlbericht-breite.png`
- 360 px dunkel: dieselben unter `mobile-dunkel/…` (Seite bleibt hell, wie bisher `color-scheme: light`)
- Desktop: `desktop-hell/…/01-kassenbericht-breite.png`, `01-jahresubersicht-breite.png`, `01-zahlbericht-breite.png`, Druck: `desktop-hell/kassenbericht-y-1-ohne-uberlauf/02-kassenbericht-druck.png` (und `desktop-dunkel/…`)
- Vorher zum Vergleich: `.cache/browsercheck/vorher/vorjahr/screenshots/finanzen-vorjahr/uebertrag/mobile-hell/kassenbericht-y-1-ohne-uberlauf/02-fehler.png`

Beschreibung: Bei 360 px kein waagerechtes Scrollen der Seite. „Bestände der Konten“: Konto „B1 Barkasse“ in zwei Zeilen an der Wortgrenze, Köpfe „Anfangsbestand / 1.1.“ zweizeilig, Beträge einzeilig; rechts ein Schatten, der zeigt, dass es weitergeht. Nach Tab hat der Rahmen einen deutlichen schwarzen Fokusring; ans Ende gescrollt sind Zugänge, Abgänge und Endbestand ganz sichtbar, links erscheint der Schatten. Hinweis grau, klein, unter jeder betroffenen Überschrift, verständlich. Ampeln: Namen brechen an Wortgrenzen (2–3 Zeilen), Grenze/Anteil/Rechtsgrundlage per Wischen erreichbar. Zählbericht unverändert ohne Rahmen. Desktop: kein Hinweis, Tabellen in voller Breite wie vorher. Druck (emulateMedia print): kein Hinweis, kein Schatten, keine Rahmen, Tabellen in voller Breite schwarz – wie der bisherige A4-Druck.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `@media print` ist wörtlich unverändert (Konstante in `narrow_test.go`); alles Neue außer `.wide-hint { display: none; }` steht in `@media screen`.
- `vos.axeWindow` ist neu im gemeinsamen e2e-Harness (`check.ts`), nur von den drei Breitentests benutzt; `checkWindow` selbst bleibt ohne axe, andere Druckfenster ändern sich nicht.
- Der Druckcheck (`emulateMedia print`) läuft nur in den Desktop-Projekten (bei 360 px wäre die Druckbreite nicht A4); die mobilen Projekte prüfen in demselben Test den Bildschirm hart.
- „Zählbericht ohne Überlauf“ stellt am Formular den Tag 31.12.Y-1 ein (nicht gespeichert), damit die Liste das Vorjahr zeigt, und druckt dessen Zählung.

## Runde 1
Status: FERTIG
Commits: 930c63a0 Hide top bar and menu on paper, light print scheme, reopen focus

Geändert:
- `web/topbar/src/styles.ts`, `nav-styles.ts`: am Ende je `@media print { :host { display: none !important; } }` – Leiste und Menü blenden sich auf Papier selbst aus.
- `web/topbar/src/test-print.ts` (neu, nur von Tests importiert), `topbar.test.ts`, `nav.test.ts`: vitest liest das Stylesheet des Shadow-Roots (adoptiert oder `<style>`) und prüft die `@media print`-Regel für `:host` (AK 3; Gegenprobe mit `@media speech` scheitert).
- `web/finanzen/src/index.css`: `color-scheme: light !important`; zusätzlich `:has(> #main)` (der Layout-Wrapper mit `bg-background`) auf Papier ohne Fläche – siehe Hinweise.
- `web/app/src/index.css`: `color-scheme: light !important` in beiden `@media print`-Blöcken (Liste/Verarbeitungsverzeichnis/Gruppe und Sicherungsschlüssel), Kommentar angepasst.
- `web/finanzen/src/pages/closing.tsx`: leerer/zu langer Grund → `setTimeout(0)` und Fokus ans Grund-Feld (Ref am `Input`); `Reopen.run` ruft `focus.restore` erst nach `await refresh()`, Fallback Überschrift „Wiederöffnen“, sonst `#main h1` (nach dem Bestätigen).
- `web/finanzen/src/closing.test.tsx`: Fokus am Grund (mit `aria-invalid`, kein POST), auf `#closing-reopen` nach Zurückziehen und Ablehnen, auf der Seitenüberschrift nach dem Bestätigen. Damit der Test den echten Fehler trifft, hält `clickThenHold` den Reload an (`server.hold`), wie ein langsames Netz; mit dem alten `closing.tsx` scheitern 4 Tests.
- `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts`: `F4C_III` und alle sechs `test.fail` entfernt, Kommentare angepasst; „Druckansicht hell“ prüft danach `emulateMedia screen` → in dunklen Projekten wieder `dark`.
- `web/e2e/flows/core/print.ts` (neu): `expectPaper` – Blatt sichtbar, `vos-topbar` und jedes `nav` ausgeblendet, `color-scheme: light`, danach am Bildschirm das Schema von vorher.
- `web/e2e/flows/core/gruppen.spec.ts` (Druckansicht, mit `vos.check` auf Papier), `verarbeitungsverzeichnis.spec.ts`, `backup.spec.ts` (Schlüsselblatt, ohne Screenshot), `posteingang.spec.ts` (neuer Test „Postfach: Druckliste auf Papier“, mit `vos.check` auf Papier).
- `docs/browserpruefung.md`: Absatz „Bekannte Fehler“ unter Vorjahr → „Druck und Fokus“; Beispiel im Abschnitt `test.fail` mit erfundenem Ticket, „Derzeit ist kein bekannter Fehler eingetragen“; Tabellenzeilen finanzen-vorjahr/abschluss und core/gruppen, backup, verarbeitungsverzeichnis, posteingang ergänzt.
- `sdk/topbar.md`, `sdk/nav.md`: „Im Druck (`@media print`) ausgeblendet“.
- `modules/finanzen/module.json`, `README.md`: Version 2026.11.29 (F3a-ii hat laut Orchestrator 2026.11.28 auf main; main nicht gemergt).

Prüfungen:
- `./scripts/check` – grün (`✓ all checks passed`, `# skipped 0`). Erster Lauf war rot: der i18n-Scanner von finanzen hielt `() => heading.current ?? document.querySelector<HTMLElement>(…)` für JSX-Text; umgeschrieben, danach grün.
- `git diff main -- web/topbar/package.json packaging/ modules/*/Dockerfile.inputs modules/chat modules/imkerei packaging/module-images.json` – leer (0 Bytes). Paketierungs-Tests in `./scripts/check`: `ok codeberg.org/oerm/vereinos/packaging`, `…/packaging/notices`, `…/packaging/sbom`.
- `./scripts/browsercheck --core` (Ordner `.cache/browsercheck/20261127T111934Z`):
  `# Browserprüfung core: grün (Exit 0)` · `| **Summe** 156/156 grün | 39/39 | 39/39 | 39/39 | 39/39 |` · `Tests: 252 bestanden` · `→ .cache/browsercheck/20261127T111934Z (exit 0)`
- `./scripts/browsercheck --module spenden` (Ordner `.cache/browsercheck/20261127T113040Z`):
  `| **Summe** 44/44 grün | 11/11 | 11/11 | 11/11 | 11/11 |` · `Tests: 44 bestanden` · `→ .cache/browsercheck/20261127T113040Z (exit 0)`
- `./scripts/browsercheck --module finanzen` (Ordner `.cache/browsercheck/20261127T113342Z`):
  `| **Summe** 60/60 grün | 15/15 | 15/15 | 15/15 | 15/15 |` · `Tests: 89 bestanden` · `Durchgänge: Abläufe grün (Exit 0, 83 s) · Vorjahr grün (Exit 0, 26 s, vorjahr/report.md)` · `→ .cache/browsercheck/20261127T113342Z (exit 0)`. Keine „bekannte Fehler“ in `report.md`/`vorjahr/report.md`, kein `known` in `report.json`/`vorjahr/report.json`, kein „F4c-iii“.
- Vorher (Zwischenstand): erster `--module finanzen`-Lauf `20261127T111432Z` Exit 1 – axe color-contrast in „Druckansicht 2024“ der dunklen Projekte (siehe Hinweise), behoben; Kontrolllauf `--flow finanzen-vorjahr` `20261127T111734Z` Exit 0, `Tests: 33 bestanden`. Keine Zeitüberschreitungen, keine Wiederholungen nötig.

Druck-Screenshots (alle Pfade unter `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f4c-iii-druckansicht-ab76/.cache/browsercheck/`):
- Kasse, Abschlussnachweis (`20261127T113342Z/vorjahr/screenshots/finanzen-vorjahr/abschluss/<projekt>/nachweis-und-wiederoffnen/02-druckansicht-2024.png`, angesehen: desktop-dunkel, desktop-hell, mobile-dunkel, mobile-hell; dunkle Projekte zusätzlich in `20261127T111734Z`): keine Leiste, kein Menü/keine Rail, Text beginnt bündig links bei x=0 (kein Rand für die Rail, `body` padding 0), nichts abgeschnitten (Hashes brechen am Handy sauber um), schwarze Schrift auf weißem Grund auch in den dunklen Projekten, Karte mit dünnem Rahmen. Im ersten Lauf (`20261127T111432Z/vorjahr/screenshots/finanzen-vorjahr/abschluss/desktop-dunkel/nachweis-und-wiederoffnen/02-druckansicht-2024.png`) war die Schrift schon dunkel, aber der Wrapper des Layouts (`bg-background`) noch dunkelgrau – das hat axe gemeldet und `:has(> #main)` behoben. Weiterhin sichtbar (nicht neu, nicht im Umfang): der Link „Hilfe“ der Seitenüberschrift oben rechts.
- Kern, Gruppe drucken (`20261127T111934Z/screenshots/core/gruppen/{desktop-dunkel,mobile-dunkel}/druckansicht/02-druckansicht-auf-papier.png`) und Druckliste (`20261127T111934Z/screenshots/core/posteingang/desktop-dunkel/postfach-druckliste-auf-papier/01-druckliste-auf-papier.png`): keine Leiste, keine Navigation, links bündig, schwarz auf weiß im dunklen Projekt, Tabellenlinien schwarz. Bei 360 px reicht der Kopf „Unterschrift/Notiz“ bis an den rechten Rand der Tabelle (vollständig lesbar, nicht abgeschnitten; auf A4 ist Platz genug, unverändert gegenüber vorher).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Abweichung/Ergänzung zur Spec: In finanzen wird zusätzlich der Layout-Wrapper (`:has(> #main)`) auf Papier ohne Hintergrund gesetzt – mit hellem Schema wäre sonst schwarze Schrift auf dem dunklen `bg-background` (sichtbar bei „Hintergrundgrafiken drucken“ und in Screenshots; axe meldete es). `web/app` hatte diese Regel schon.
- Kein Rand für die Rail in der Druckansicht der Kasse und der Kern-Druckseiten (Screenshots); das allgemeine Zurücksetzen von `--vos-nav-inset-*` bleibt „Später“. `sdk/nav.md` sagt, dass eine Druckansicht den Rand selbst auf 0 setzt.
- Nebenwirkungen der Leiste: `openPrintout`-Seiten haben keine Leiste (eigene Server-Seiten), unverändert; am Bildschirm ändert sich nichts (alle vitests, `--core`, `--module spenden`, `--module finanzen` grün; „Druckansicht hell“ und `expectPaper` prüfen, dass das Schema am Bildschirm danach wieder das alte ist).
- `web/topbar/package.json` unverändert, keine Kern-Versionsdatei (die Kernversion kommt aus dem Release-Aufruf bzw. `dev+<commit>`). Die Korrektur der Leiste kommt erst mit dem nächsten Kern-Paket zu den Modulen.
- Version finanzen 2026.11.29 (nach Hinweis des Orchestrators: F3a-ii mit 2026.11.28 ist auf main); beim Merge mit main ist `module.json`/README Zeile 3 ein erwartbarer Konflikt.
- `report.test.ts` der Browserprüfung nutzt „Finanzen F4c-iii“ weiterhin als Beispieltext für das Werkzeug selbst; das ist kein eingetragener bekannter Fehler.

## Merge mit main
- `git merge main` (main mit F3a-ii, finanzen 2026.11.28) → Merge-Commit `0471b8fe Merge branch 'main' into factory/finanzen-f4c-iii-druckansicht-ab76`.
- Konflikte nur wie erwartet: `modules/finanzen/module.json` (Version **2026.11.29** behalten), `modules/finanzen/README.md` Standzeile (Text von main mit F3a-ii übernommen, davor „Version 2026.11.29, F4c-iii (…)“ ergänzt). `docs/browserpruefung.md` lief automatisch zusammen. Keine weiteren Konflikte.

## Runde 2
Status: FERTIG
Commits: 0471b8fe Merge branch 'main' into factory/finanzen-f4c-iii-druckansicht-ab76 · 67b5c950 Keep links off the printed closing record, add print date and margins

Geändert:
- `web/finanzen/src/components/page.tsx`: `HelpLink` trägt immer `print:hidden` – damit ist die Hilfe der Seitenüberschrift (PageHeader) und jeder andere Hilfe-Link aller Kassen-Seiten auf Papier weg (ein Link ist auf Papier tot); das einzelne `print:hidden` am Nachweis-Link in `closing.tsx` ist dadurch überflüssig und entfernt.
- `web/finanzen/src/components/layout.tsx`: Sprunglink „Zum Inhalt“ `print:hidden` – den hat der neue Browsertest als einzigen „sichtbaren“ Link gefunden (sr-only, 1 px; fokussiert vor dem Drucken stünde er sogar sichtbar auf dem Blatt).
- `web/finanzen/src/pages/closing.tsx`: neue Komponente `PrintedAt` – „Gedruckt am {Datum, Uhrzeit}“ (`formatTime`, also Zeitzone und Sprache des Browsers) nur auf Papier (`hidden print:block`) über dem Abschnitt „Abschlussnachweis“; die Zeit wird bei `beforeprint` mit `flushSync` erneuert, damit das Blatt die Druckzeit trägt, nicht die Ladezeit. Fokus bei leerem/zu langem Grund jetzt per Effekt auf einen Zähler `rejected` statt `setTimeout(0)` (Zähler statt `reasonErr`, damit auch der zweite Fehlversuch mit gleichem Fehler fokussiert).
- `web/finanzen/src/locales/{de,en}.json`: `closing.proof.printedAt` („Gedruckt am {{at}}“ / „Printed on {{at}}“).
- `web/finanzen/src/index.css`: `@page { margin: 15mm; }`; Überschriftzeile des Abschnitts (`section:has(> [data-print-closing]) > div:first-child`) und `h3`/`h4` der Karte mit `break-after: avoid`, `article` und Konto-Blöcke (`li`) mit `break-inside: avoid`; doppelte `display:none`-Regel für `vos-nav`/`vos-topbar` entfernt (beide blenden sich im Shadow-Root selbst aus; die Tests „Druckansicht ohne Leiste/Menü“ belegen es weiter).
- `web/app/src/index.css`: `@page { margin: 15mm; }` im Druckblock (gilt für jeden Druck der Kern-Oberfläche: Druckliste, Verarbeitungsverzeichnis, Gruppe, Sicherungsschlüssel); `tr { break-inside: avoid }` in der Gruppentabelle; doppelte Regel für `vos-topbar` entfernt. Die Regel für `nav` bleibt bewusst: sie blendet die **eigene** React-Navigation der App (`components/navigation.tsx`) aus, kein Web-Component.
- `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts`: neue Tests „Druckansicht ohne Link und Knopf“ (wartet, bis die Hilfe-Links überhaupt da sind, dann listet `a:visible, button:visible` per `expect.poll` und erwartet `[]` – bei Fehlschlag steht das HTML der Fundstelle im Bericht) und „Druckansicht mit Druckdatum“ (auf Papier sichtbar mit „Gedruckt am“, am Bildschirm unsichtbar).
- `web/e2e/flows/core/print.ts`: `try/finally` um die Druck-Emulation.
- `web/finanzen/src/closing.test.tsx`: zweites, redundantes `until(declineDone)` gestrichen; neuer Test: alle Hilfe-Links mit `print:hidden`, Druckzeile `hidden print:block`, Text mit fester Zeit, nach `beforeprint` neue Zeit. Gegenprobe: ohne Effekt bzw. ohne `beforeprint`-Handler scheitern genau die beiden betroffenen Tests.
- `docs/browserpruefung.md` (acht statt sechs kurze Tests, beschrieben), `docs/hilfe/{de,en}/finanzen-abschluss.md` (Drucken: ohne Links, mit „Gedruckt am …“).

Prüfungen:
- `./scripts/check` – grün (`✓ all checks passed`, kein `# skipped` ≠ 0).
- `./scripts/browsercheck --module finanzen` – `.cache/browsercheck/20261127T115627Z`: `| **Summe** 64/64 grün | 16/16 | 16/16 | 16/16 | 16/16 |` · `Tests: 101 bestanden` · `Abläufe grün (Exit 0) · Vorjahr grün (Exit 0)` · exit 0. „bekannte Fehler“/„known“ in `report.md` und `vorjahr/report.md`: 0 Treffer.
  Zwischenstand: `20261127T115311Z` und `20261127T115538Z` (nur Vorjahr) Exit 1 – der neue Test fand den sr-only-Sprunglink; behoben (siehe layout.tsx).
- `./scripts/browsercheck --core` – `.cache/browsercheck/20261127T115826Z`: `| **Summe** 156/156 grün | 39/39 | 39/39 | 39/39 | 39/39 |` · `Tests: 252 bestanden` · exit 0.
- `git diff main -- web/topbar/package.json packaging/ <alle Dockerfile.inputs>` – leer (0 Bytes).
- Gebautes CSS geprüft (vite build in Scratch): `@media print{@page{margin:15mm}…` und `break-after:avoid` bleiben erhalten.

Druck-Screenshots (Pfade unter `/home/[geschwärzt]/vereinos/.worktrees/finanzen-f4c-iii-druckansicht-ab76/.cache/browsercheck/`):
- Kasse, alle vier Projekte: `20261127T115627Z/vorjahr/screenshots/finanzen-vorjahr/abschluss/{desktop-dunkel,desktop-hell,mobile-dunkel,mobile-hell}/nachweis-und-wiederoffnen/02-druckansicht-2024.png`. Angesehen desktop-dunkel und mobile-hell: oben „Jahresabschluss 2024“ **ohne** Hilfe-Link rechts, „Das Geschäftsjahr 2024 ist abgeschlossen.“, dann „Gedruckt am 27.11.2026, 12:58“, Überschrift „Abschlussnachweis 2024“, Karte mit Kettenkopf/Prüfwert (am Handy sauber zweizeilig), Konto-Block K1, Erklärsatz. Schwarz auf weiß auch im dunklen Projekt, keine Leiste, kein Menü, kein Knopf. Der Rand 15 mm erscheint in der Emulation nicht (Playwright wendet `@page` nicht an), Text steht wie bisher bei x=0.
- Kern, Gruppe: `20261127T115826Z/screenshots/core/gruppen/{desktop-dunkel,desktop-hell,mobile-dunkel,mobile-hell}/druckansicht/02-druckansicht-auf-papier.png` (angesehen desktop-dunkel): „Übungsleiter“, „Stand 27.11.2026, 2 Mitglieder“, Tabelle mit schwarzen Linien, keine Navigation – unverändert gegenüber Runde 1.
- Kern, Druckliste: `20261127T115826Z/screenshots/core/posteingang/desktop-dunkel/postfach-druckliste-auf-papier/01-druckliste-auf-papier.png`: „Druckliste“ mit Leer-Text, schwarz auf weiß, keine Navigation.

Review-Punkte:
- UI 1 [mittel] Hilfe-Link auf dem Blatt – behoben (HelpLink `print:hidden` für alle Kassen-Seiten, Browsertest „ohne Link und Knopf“, vitest).
- UI 2 / UX 5 [niedrig] `@page`-Rand – behoben in finanzen und app. Server-Druckseiten anderer Module sind eigene Dokumente ohne dieses CSS, also nicht berührt.
- UI 3 [niedrig] Umbruchschutz – behoben (Überschrift bleibt bei der ersten Karte, Karte/Konto-Blöcke/`h3`/`h4`).
- UI 4 [niedrig] Gruppentabelle – `tr { break-inside: avoid }` übernommen; `width: 100%` nicht übernommen (optional, ändert das Aussehen der bestätigten Kern-Druckseite ohne Auftrag).
- UX 1 – behoben (wie UI 1). UX 3 „Gedruckt am“ – gebaut.
- UX 2 Vereinsname – **nicht gebaut**: Die Oberfläche der Kasse kennt den Vereinsnamen heute nicht (`/api/me` liefert rights/coreUrl/today/sub_cash, `/api/settings` keinen Namen, `GET /api/v1/topbar` laut `sdk/topbar.md` ebenfalls nicht; der Kern nutzt den Namen nur intern, z. B. modmail/broadcast/ropa). Folgezeile fürs Backlog: „Vereinsname im Druckkopf der Kasse (Abschlussnachweis): Kern stellt den Vereinsnamen Modulen bereit (z. B. Feld `club.name` in `GET /api/v1/topbar` oder SDK-Aufruf mit Doku in sdk/, Datenschutz-Abschnitt ergänzen), finanzen reicht ihn über `/api/me` durch, Oberfläche zeigt ihn nur auf Papier über ‚Gedruckt am‘.“
- UX 4 Zeile „Geprüft am / Unterschrift“ – nicht in diesem Auftrag, bleibt Folgezeile (optional).
- Code 1 doppelte Regeln – in finanzen beide, in app `vos-topbar` entfernt; `nav` in app bleibt (eigene Navigation der App, siehe oben). Tests belegen weiter, dass nichts auf dem Blatt steht.
- Code 2 try/finally – behoben. Code 3 zweites `until` – gestrichen. Code 4 Effekt statt setTimeout – umgesetzt (Zähler-Effekt), vitest und der e2e-Fokus-Test „Fokus am Grund nach Klick ohne Grund“ in allen vier Projekten grün.

Hinweise für Reviewer:
- `@page` in `web/app/src/index.css` gilt für jeden Druck der Kern-SPA (nicht über `:has` eingrenzbar), also auch für das Schlüsselblatt der Sicherung; das hat zusätzlich 1rem Innenabstand – auf Papier 15 mm + 1rem, unkritisch.
- `PrintedAt` nutzt `flushSync` im `beforeprint`-Handler; ohne das würde React die neue Zeit evtl. erst nach dem Layout des Druckes schreiben.
- Der Skip-Link in `web/app` hat kein `print:hidden`; die Kern-Drucktests prüfen keine Links (nicht im Auftrag). Kann bei Bedarf als Kleinigkeit folgen.

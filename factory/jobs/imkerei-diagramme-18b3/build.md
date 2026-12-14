## Runde 1
Status: FERTIG
Commits: 19cb59a imkerei: history charts on the hive page as own SVG
Geändert:
- `web/imkerei/package.json`, `web/pnpm-lock.yaml` – `date-fns` 4.4.0 exakt gepinnt, einzige neue Laufzeit-Abhängigkeit, Lockfile fügt nur `date-fns@4.4.0: {}` hinzu (keine transitiven); Begründung (Maintainer-Entscheidung, MIT, Lieferkette) in der Commit-Nachricht.
- `web/imkerei/src/lib/charts.ts` (neu) – rein: `inPeriod` (nur `COMPLETED`, aufsteigend, 6/12 Monate über `subMonths`, alle), `buildCharts` (Reihen ohne `null`, leere Reihe/leeres Diagramm entfällt, Tabellenzeilen mit `null` für fehlend), `niceTicks` (Schritt 1/2/5·10^k, höchstens 5), `withValues` (Schwelle „mindestens zwei“), `nameKey`/`CHART_NAME_KEYS` (vorhandene `score.*`/`observation.*`-Schlüssel).
- `web/imkerei/src/components/line-chart.tsx` (neu) – generisches SVG (`viewBox` 360×180, `w-full max-w-xl`), x nach Kalendertagen (`differenceInCalendarDays`), Achsen/Datum über `date-fns` `format('P')` mit `de`/`enUS`, Farben nur Token-Klassen (`stroke-/fill-primary`, `-tertiary`, `-error`, `-on-surface-variant`, Raster `stroke-outline-variant`), je Reihe eigenes Punktsymbol (Kreis/Quadrat/Dreieck/Raute) und Strichmuster, Legende als `<ul>`; `role="img"` mit `<title>`/`<desc>` über `aria-labelledby`.
- `web/imkerei/src/components/hive-charts.tsx` (neu) – `<section aria-labelledby>` mit h2 „Verlauf“, Radiogruppe Zeitraum (Standard 12 Monate, Labels ≥ 48 px), je Diagramm h3 + Diagramm + `<details>` „Als Tabelle zeigen“ (`th scope=col/row`, `–` für fehlend, eigener `overflow-x-auto`-Container); Hinweis bei < 2 Durchsichten mit Werten; `HiveChartsOffline` mit „Verläufe gibt es nur mit Netz.“.
- `web/imkerei/src/pages/hive-detail.tsx` – nur eingebunden: unter der Durchsicht-Liste aus `inspections.data`; ohne Daten und `lost` der Hinweis; in `OfflineHiveView` (Schnappschuss) der Hinweis.
- `web/imkerei/src/locales/de.json`, `en.json` – Block `charts` (Titel, Zeitraum, Diagrammnamen, Beschreibung mit Plural, Tabelle, Hinweise).
- `web/imkerei/src/lib/charts.test.ts` (neu) – AK 1, tabellengetrieben.
- `web/imkerei/src/charts.test.tsx` (neu) – Volk-Seite mit Fake-Server: AK 2–7 (inkl. Englisch, `lost` ohne Antwort, Liste vor Netzverlust bleibt).
- `web/imkerei/src/i18n.test.tsx` – Diagramm-, Zeitraum- und Reihennamen-Schlüssel in der Namensprüfung de/en (AK 9).
- `web/e2e/flows/imkerei/verlauf.spec.ts` (neu), `docs/browserpruefung.md` – Ablauf `imkerei/verlauf` (AK 10).
- `modules/imkerei/README.md` – Zeile `/hives/:id` um „Verlauf“ (Quelle, Diagramme, ohne Netz) ergänzt.
- `modules/imkerei/NOTICE` – Lizenztext von date-fns (MIT verlangt den Hinweis in gebündelten Kopien).
Prüfungen: ./scripts/check – grün. Zwei Läufe davor rot nur durch Zeitüberschreitung in `web/app/src/pages/admin-modules-manage.test.tsx` (5000 ms) bei Last ~40 durch den parallelen Job; der Test ist von dieser Änderung unberührt und allein grün; nach Abklingen der Last kompletter Lauf grün.
Browsercheck: voller Lauf `./scripts/browsercheck` (ohne parallelen check): 68 von 72 Läufen grün, alle 4 von `imkerei/verlauf` rot wegen eines Selektorfehlers im neuen Ablauf (der Name von „Bewertung“ enthält in der Beschreibung auch „Volksstärke“; „Als Tabelle zeigen“ gibt es mehrfach). Selektoren korrigiert, danach `./scripts/browsercheck --flow imkerei/verlauf` grün in allen 4 Projekten (360 px/Desktop, hell/dunkel), keine Befunde für axe, CSP, Konsole, Überlauf. Hinweise (kein Fehler): axe „color-contrast ungeprüft“ für die SVG-Achsentexte (axe kann SVG-Text nicht messen; Token `on-surface-variant`), „Ziel < 48 px“ für das 20-px-Radio – das klickbare Ziel ist das umgebende Label mit `min-h-12` (Muster wie `apiary-sharing.tsx`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Linien verbinden die vorhandenen Punkte einer Reihe; `null` erzeugt keinen Punkt und keinen erfundenen Wert, der Abstand folgt den Kalendertagen, so ist eine Lücke als längere Strecke sichtbar. Wer „keine Linie über Lücken“ strenger meint (Linie unterbrechen), bitte melden.
- Bewertung fest 0–10 (Teilstriche 0/5/10), Stärke Untergrenze 10, Rähmchen Untergrenze 5.
- `<desc>`: „3 Durchsichten, letzte 12 Monate. Zuletzt: Gesamt 7,5 am 20.10.2026; …“ – je Reihe ihr letzter Wert mit Datum.
- Die Datumsformatierung der neuen Komponenten nutzt `date-fns`; `lib/format.ts` (Intl) bleibt für den Rest der App unverändert.
- Umfang: ca. 770 Zeilen neue Dateien + ~100 Zeilen Änderungen (Locales, README, NOTICE-Lizenztext).
- Nicht angefasst: `lib/insp-local.ts`, Aktionen/Ableger, `GET /api/hives`, Freigaben, Go-Code, Migrationen.

## Runde 2
Status: FERTIG
Commits: f8ec527 imkerei: break chart lines over gaps, neutral third series colour
Geändert:
- `modules/imkerei/README.md` – im Offline-Absatz über wartende Einträge wieder die Formulierung von `main` („… mit Link auf `/queue` und „Weitere Angaben zum Volk gibt es nur mit Netz.““); beim Verlauf ergänzt „über mehr als 60 Tage ohne Wert keine Linie“.
- `web/imkerei/src/components/line-chart.tsx` – `LOOKS[2]` nutzt `stroke-outline`/`fill-outline` statt `error`; Kommentar zu `LOOKS` (vier, weil das größte Diagramm vier Reihen hat; kein Fehlerton); je Reihe eine `polyline` pro Abschnitt aus `segments`.
- `web/imkerei/src/lib/charts.ts` – `MAX_GAP_DAYS = 60` und `segments(points)`: teilt die Punkte, wo zwischen zwei mehr als 60 Kalendertage liegen.
- `web/imkerei/src/lib/charts.test.ts` – tabellengetriebener Test für `segments` (leer, ein Punkt, 60 Tage verbunden, 61 Tage getrennt, Winterpause).
- `web/imkerei/src/charts.test.tsx` – im Zeitraum-Test: Februar → September (7 Monate) ergibt eine Linie aus nur zwei Punkten, der Februar-Punkt steht allein.
Prüfungen: ./scripts/check – grün. Erster Lauf rot nur durch Zeitüberschreitung (5000 ms) in `web/app/src/pages/admin-modules-manage.test.tsx` unter Last (danach wurde der imkerei-Testlauf per SIGKILL abgebrochen); unverändert wiederholt → grün. Protokolle: `.cache/check-r2.log` (rot), `.cache/check-r2b.log` (grün).
Browsercheck: voller Lauf `./scripts/browsercheck` über alle Abläufe – Exit 0, 97 von 97 Läufen grün, darunter `imkerei/verlauf` in allen 4 Projekten (mobil/Desktop, hell/dunkel). Selbsttest erkennt axe, console, csp, overflow. Nur Hinweise (kein Fehler): axe ungeprüft 66, Ziele < 48 px (mobil) 47 – wie bisher. Bericht: `.cache/browsercheck/20261103T181359Z`, Protokoll `.cache/browsercheck-r2.log`.
Review-Punkte:
- UX 1 (mittel, README-Satz verrutscht) – behoben.
- UI 1 (niedrig, `error`-Ton für normale Reihe) – behoben: `outline` (M3-Ton 50/60, gegen `surface` hell etwa 4:1, dunkel etwa 6:1, also über 3:1 für Grafik nach WCAG 1.4.11). Den Ton `secondary` gibt es in `web/ui` nur als Container-Variante (`--color-secondary` = secondary-container, zu blass), daher `outline`. `no-fixed-colors` grün.
- UX 2 (niedrig, Linien über große Lücken) – umgesetzt mit fester Grenze von 60 Tagen statt „2× üblicher Abstand“: Das ist einfacher, bei wenigen Punkten verlässlicher und trennt die Winterpause sicher. Die Punkte bleiben; die Tabelle ist unverändert.
- Code 1 (niedrig, `withValues` global) – nicht geändert: entspricht wörtlich Spec und AK 5 (siehe Code-Review „kein Blocker“).
- Code 2 (niedrig, `LOOKS` genau vier) – als Kommentar behoben.
- Code 3 (niedrig, Quellenangabe) – nur Feststellung, nichts zu tun.
Hinweise für Reviewer:
- Eine Reihe, die nur aus voneinander isolierten Punkten besteht (alle > 60 Tage auseinander), zeigt nur Punkte, keine Linie.
- Die 60 Tage gelten zwischen zwei Werten derselben Reihe; Durchsichten ohne Wert dieser Reihe zählen nicht.

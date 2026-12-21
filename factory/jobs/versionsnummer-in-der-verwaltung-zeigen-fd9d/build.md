## Runde 1
Status: FERTIG
Commits: 0c61a9e19 web: show the core version in the administration rail and club page
Geändert:
- `web/app/src/lib/core-version.ts` (neu): `loadCoreVersion`/`useCoreVersion` auf `fetchHealth`, gemeinsamer Abruf in Arbeit, Erfolg für die Lebensdauer der Seite gespeichert, Fehler nicht; `resetCoreVersion` für Tests.
- `web/app/src/lib/core-version.test.ts` (neu): ein Abruf für mehrere Aufrufer, Fehler wird nicht gespeichert, nach „Neuladen“ neue Version.
- `web/app/src/components/navigation.tsx`: Block `Version` nur in der Verwaltung und nur ab 600 px direkt über dem Einklapp-Knopf; er trägt `medium:mt-auto`, der Knopf nur noch außerhalb der Verwaltung. Mit Beschriftung markierbarer Text (`text-label-small`, `[overflow-wrap:anywhere]`, `select-text`), ohne Beschriftung `Info`-Symbol in `span tabIndex=0 role="img" aria-label` mit `Tooltip mode="label"`. Laden: leerer Block mit `min-h-12`; Fehler: kein Block (nur ein leerer Abstandshalter ohne Inhalt, damit der Knopf unten bleibt).
- `web/app/src/components/navigation.test.tsx`: Text mit Beschriftung, Info-Symbol ohne, Entwicklungsversion wörtlich, Mitgliederbereich ohne Version und ohne Abruf, Laden/Fehler.
- `web/app/src/pages/admin-club.tsx`: `<dl>` „Version“ unter den Kacheln und über „Gäste erlauben“ mit Wert, Ladetext (`role="status"`) und Fehlertext.
- `web/app/src/pages/admin-club.test.tsx` (neu): Zeile mit Version und Position, Entwicklungsversion, Laden → Fehler (Leiste dann ohne Block), Rail + Seite zusammen genau ein Abruf von `/vos/health` (AK 7).
- `web/app/src/pages/club-wizard.test.tsx`: der Test „Startseite nie gezeigt“ prüfte das Fehlen von `GET /vos/health`; die Rail der Verwaltung fragt das jetzt selbst, daher prüft er jetzt das Fehlen von `GET /api/v1/desk`.
- `web/app/src/test/setup.ts`, `web/app/src/test/render.tsx`: Zwischenspeicher nach jedem Test und nach `warmUp` zurücksetzen (sonst hielt das Aufwärmen die Version `v` fest).
- `web/app/src/locales/{de,en}.json`: `nav.version.text`, `admin.club.version.{label,value,loading,error}` wortgleich zur Spec.
- `web/e2e/flows/core/seitenleiste.spec.ts`: zweiter Test „Version in der Verwaltung“ (Desktop: Text über dem Knopf innerhalb der Rail, markierbar, ohne Überlauf; eingeklappt Info-Symbol mit Namen, ohne `title`, Tooltip bei Tastaturfokus über Umschalt+Tab; Handy: keine Version in der Leiste; beide: Zeile auf `/verwaltung/verein`).
- `docs/verein.md`: Abschnitt „Version von VereinOS“; `docs/browserpruefung.md`: Zeile `core/seitenleiste` um den neuen Test ergänzt.
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --core – grün (216/216 Abläufe×Projekte, 340 Tests, Exit 0).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Übernommen aus dem abgebrochenen Bau: `core-version.ts`, Navigation, Seite Verein, i18n, Navigations-Tests; ergänzt: Tests der Seite Verein, AK-7-Test, e2e, Doku, Testhilfen, Anpassung `club-wizard.test.tsx`.
- Tooltip bei Fokus: Der Tooltip öffnet nur bei `:focus-visible`; `locator.focus()` nach einem Mausklick reicht nicht, daher Umschalt+Tab im e2e-Test.
- AK 6 Browserprüfung: Der Testkern meldet die Version `browsercheck` (12 Zeichen), nicht `dev+abc1234.dirty` (17). Der e2e-Test prüft Überlauf mit dieser Version; die längste Entwicklungsversion deckt der Vitest ab (wörtlich) und `[overflow-wrap:anywhere]` bricht sie notfalls um. Eine Browserprüfung mit genau 17 Zeichen bräuchte eine Änderung am Testkern (außerhalb des Umfangs „kein Go“).
- Bei Fehler bleibt in der Rail ein leerer `div` (`max-medium:hidden medium:mt-auto`, kein `data-core-version`, kein Text) als Abstandshalter, damit der Einklapp-Knopf wie bisher unten steht.
- Keine Abweichung von den Textvorschlägen.

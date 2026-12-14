# Security-Review Runde 1
## Befunde
1. [niedrig] web/e2e/src/check.ts:104-109 und 135-139 – `folderOf()` übernimmt die Ordnernamen aus `<out>/shot-folders.json` ungeprüft, und der Konstruktor ruft damit `rmSync(dir, { recursive: true, force: true })` auf. Ein Eintrag wie `"../../../.."` in einer veränderten oder liegengebliebenen Datei (bei `--out` auf einen alten Ordner und einem anderen Reporter, der die Datei nicht neu schreibt) würde Ordner außerhalb von `screenshots/` rekursiv löschen. Ausnutzbar ist das nur für jemanden, der ohnehin als derselbe Benutzer in den Ausgabeordner schreiben kann. Deshalb kein Blocker. → Beim Lesen nur Werte übernehmen, die `/^[a-z0-9-]+$/` erfüllen, sonst `slug(info.title)` nehmen. Optional vor dem `rmSync` prüfen, ob `path.resolve(dir)` unter `path.resolve(env.out, 'screenshots')` liegt.

## Ohne Befund geprüft
- Slug, Path Traversal und Sonderzeichen: `slug()` liefert nur `[a-z0-9-]`, höchstens 48 Zeichen, nie leer (Ersatz `schritt`). Mit den Suffixen `-2`, `-3` … bleibt der Zeichensatz gleich, und die Länge wächst nur um wenige Zeichen. `..`, `/`, `\` und NUL sind ausgeschlossen. Schrittnamen laufen weiter durch `slug()`.
- Übrige Pfadteile: `flowOf()` und `info.project.name` stammen aus festen Repo-Dateien und der Playwright-Konfiguration (`flows/`, Projektnamen `core-setup`, `selftest` und die Ansichten). Da Ablauf, Projekt und Testordner im Pfad stehen, trifft das Leeren immer nur den Blattordner eines Tests.
- Leeren beim Retry, Symlinks: `rmSync` mit `recursive` folgt Symlinks innerhalb des Ordners nicht, es entfernt nur den Link. Der Ausgabeordner ist je Lauf neu (`.cache/browsercheck/<Zeitstempel>`), im Container `/out`. Fremde Symlinks im Pfad wären nur durch denselben Benutzer anzulegen.
- `shot-folders.json`, Inhalt: Test-ID → Slug des Testtitels. Keine Geheimnisse und keine Personendaten, die Titel sind fest im Code. Die Datei wird in `onBegin` vor dem ersten Test neu geschrieben. Fehlt sie oder ist sie kaputt, gilt der Fallback `slug(info.title)`, und `JSON.parse` ist in `try` gefasst.
- Schwärzung (`redact.ts`) und die Regel „keine Screenshots bei Einrichtung/Anmeldung“ sind unverändert. `report.ts` übernimmt die Pfade unverändert.
- `admin-terminal.test.tsx` und `render.tsx` (`warmUp` mit `ready`, Schranke bei 10 000 Takten): reiner Testcode ohne Produktwirkung.
- Keine neuen Abhängigkeiten. Kein Kern-Code, keine Endpunkte, Rechte oder Migrationen betroffen.
- Doku `docs/browserpruefung.md` beschreibt das neue Schema ohne sicherheitsrelevante Angaben.

Urteil: OK

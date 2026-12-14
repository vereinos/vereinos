# UX-Review Runde 1

Geprüft: Diff main...HEAD, spec.md, build.md, Foto "Meine Spenden, leer" (360 px hell).

## Wortlaut D1 bis D4 (wie entschieden?)
- D1: de und en wie entschieden (`mine.empty`, `mine.emptyNext`). Foto: h1, Einleitung, Hinweiskasten, Leerzustand lesbar, kein Überlauf, kein "Kein Zugriff". Umgesetzt.
- D2: de und en wie entschieden, Versions- und Kernsatz weg. Umgesetzt.
- D3: Satz in `coreNameDiffers` de/en angehängt, dazu Vergleich ohne Leerzeichen, Punkte und Groß-/Kleinschreibung (`sameClubName`). Umgesetzt.
- D4: `setup.club.prefilled` endet de/en wie entschieden. Umgesetzt.

## Weitere Prüfpunkte
- Rücksprung: `loginHref()` hängt Pfad und Query an, `/` ohne `next`. Server nimmt nur Seiten aus fester Liste, sonst still `/`. Ein ungültiges Ziel führt also nie zu einer Fehlerseite, nur zur Startseite. Für Nutzer gut. Auch der Link "Anmelden" im blockierten Fall nutzt das.
- Hilfe-Links am Mail-Schalter: "Hilfe zu dieser Einstellung" und "E-Mail-Versand einrichten (Administration)" (en analog) sind unterscheidbar und sagen, wohin sie führen. Ziele unverändert.
- Live-Region am Vereinsnamen: Hinweis, der spät kommt, wird vorgelesen; leere Region erzeugt keinen Abstand. Gut.
- Fokus nach Klick im App-Raster: Überschrift nimmt nach Neuladen nicht mehr den Fokus. Richtig für Tastatur- und Screenreader-Nutzer.
- Zustände: leer (Meine Spenden) bedacht; Fehler/ohne Rechte/Laden unverändert.

## Befunde
1. [niedrig] `settings.club.coreNameDiffers` – Der Satz sagt zweimal, dass der Name zum Freistellungsbescheid passen muss ("muss passen" und "Passt der Name ... nichts zu tun"). Das ist der freigegebene Wortlaut, daher nur Hinweis → bei Gelegenheit den Mittelsatz kürzen, ohne den entschiedenen Satz zu ändern.
2. [niedrig] `spenden-bestaetigungen.md` – "Verwaltung" im neuen D2-Satz, die Oberfläche sagt an anderer Stelle "Vereinsverwaltung". Der Backlog führt die Angleichung bereits → dort mit erledigen.

Urteil: OK

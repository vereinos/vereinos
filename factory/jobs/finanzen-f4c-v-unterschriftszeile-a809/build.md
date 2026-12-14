# Build: finanzen-f4c-v-unterschriftszeile-a809

## Runde 1
Status: FERTIG
Commits: 1d56022f finanzen: club name heads the closing record, line to sign on paper
Geändert:
- `web/finanzen/src/pages/closing.tsx`: `ClosingPage` rendert `ClubName` (jetzt selbst `hidden print:block`) vor dem `PageHeader`, wenn `useClosing(year)` `CLOSED` meldet (dieselbe Abfrage wie `YearView`, keine neue Anfrage); in `ClosedYear` bleibt nur `PrintedAt`; neue Komponente `SignLine` (`data-print-sign`, `mt-12 hidden gap-8 print:flex`, zwei Felder `flex-1 border-t border-current pt-1`) als letztes Kind von `[data-print-closing]` unter dem Erklärsatz.
- `web/finanzen/src/index.css`: `[data-print-sign]` mit `break-inside: avoid` (bei den Karten-Regeln), Kommentar ergänzt.
- `web/finanzen/src/locales/{de,en}.json`: `closing.proof.signPlace` („Ort, Datum“ / „Place, date“) und `closing.proof.sign` („Unterschrift“ / „Signature“).
- `web/finanzen/src/closing.test.tsx`: Vereinsname-Test prüft jetzt „vor der `<h1>`“ (compareDocumentPosition) und die Klassen am Element; Test ohne Namen wartet auf /api/me; neu: Unterschriftszeile (zwei Abschlüsse → genau eine, Klassen, beide i18n-Texte, direkt nach dem Erklärsatz, letztes Element) und offenes Jahr (weder Namenszeile noch Unterschriftszeile, trotz `clubName`).
- `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts`: „Druckansicht mit Vereinsname“ prüft „über der Überschrift Jahresabschluss {Jahr}“ (`printView` gibt das Jahr zurück); neu „Druckansicht mit Unterschriftszeile“: im Druck sichtbar, beide Beschriftungen sichtbar, unter dem Erklärsatz, innerhalb der Blattbreite, Screenshot, am Bildschirm verborgen.
- `docs/browserpruefung.md`: neun → zehn kurze Tests, Ablaufzeile und Abschnitt „Druck und Fokus“.
- `docs/hilfe/{de,en}/finanzen-abschluss.md` `#nachweis`: Name ganz oben, Platz für Ort, Datum und Unterschrift „der Person, die den Abschluss gemacht hat“; Prüfer unterschreiben den Prüfbericht.
- `docs/finanzen-verfahren.md`: Satz in Abschnitt 12 „Oberfläche“ und Zeile im Änderungsverzeichnis (2026.11.34, F4c-v).
- `modules/finanzen/module.json`, `modules/finanzen/README.md`: Version 2026.11.34 (F11 hebt parallel ebenfalls an; Abgleich beim Merge durch den Orchestrator).

Prüfungen:
- `./scripts/check` – grün (`✓ all checks passed`, `# skipped 0`, kein „skipped [1-9]“).
- `./scripts/browsercheck --module finanzen` – grün, Exit 0, ohne bekannte Fehler: `Tests: 163 bestanden` · `Durchgänge: Abläufe grün (Exit 0, 68 s) · Vorjahr grün (Exit 0, 85 s, vorjahr/report.md)` (Ordner `.cache/browsercheck/20261127T202401Z`).
- Gegenprobe vitest: Mit dem alten `closing.tsx` (git HEAD) scheitern „heads the sheet with the name of the club above the page heading“ und „has one empty line to sign …“ (2 failed | 60 passed); mit dem neuen alle 62 grün.

Druck-Screenshots (`vorjahr/screenshots/finanzen-vorjahr/abschluss/<projekt>/…`, `02-druckansicht-2024.png` und `druckansicht-mit-unterschriftszeile/01-druckansicht-unterschriftszeile.png`):
- desktop-hell und desktop-dunkel: von oben „Musterverein Testhausen e. V.“ als erste Zeile, darunter „Jahresabschluss 2024“, „Das Geschäftsjahr 2024 ist abgeschlossen.“, „Gedruckt am 27.11.2026, 21:19“, „Abschlussnachweis 2024“ mit der Karte (Kettenkopf, Prüfwert, B1/K1), Erklärsatz, dann nach rund 3 rem zwei gleich breite Linien nebeneinander mit „Ort, Datum“ und „Unterschrift“ darunter. Dunkel auf hell auch im dunklen Projekt, keine Leiste, kein Menü, kein Link, kein Knopf, nichts abgeschnitten.
- mobile-hell und mobile-dunkel (360 px): dieselbe Reihenfolge; Hashes umbrechen in der Karte wie bisher. Im Screenshot nach Scrollen zur Zeile stehen beide Felder nebeneinander (je knapp halbe Breite), Linie und Beschriftung „Ort, Datum“ / „Unterschrift“ gut lesbar, nichts über den Rand (zusätzlich per Test geprüft: Box innerhalb `clientWidth`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Abweichung von der Spec nach Entscheidung des Maintainers (2026-11-27): Schlüssel `closing.proof.sign` mit neutralem „Unterschrift“ / „Signature“ statt `signTreasurer` „Unterschrift Kassenwart/in“; Hilfe und Verfahrensdoku sprechen von „der Person, die den Abschluss gemacht hat“.
- Linie mit `border-current`: im Druck setzt `index.css` `color: CanvasText` auf alles in `#main`, die Linie folgt also CanvasText wie `.sign` in `printout/report.css`; keine feste Farbe.
- `ClubName` steht jetzt außerhalb von `[data-print-closing]`, aber innerhalb von `#main`; die Druckregeln (`body:has([data-print-closing]) #main *`) greifen weiter.
- `useClosing(year)` in `ClosingPage` teilt sich Schlüssel und Cache mit `YearView` (gcTime 0, zwei Beobachter, eine Anfrage).

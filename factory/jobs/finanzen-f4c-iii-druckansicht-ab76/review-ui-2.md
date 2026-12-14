# UI-Review Runde 2
Geprüft: Commit 67b5c950 (web/), build.md Runde 2, Druck-Screenshots Kasse (desktop-dunkel, mobile-hell), Bildschirm-Screenshot 01 (desktop-hell), Kern Gruppe (desktop-dunkel).

## Befunde
1. [niedrig] web/app/src/index.css (Gruppentabelle) – Tabelle auf Papier nur ca. 60 % breit (768 px), links bündig (Runde 1, Punkt 4, bewusst offen). Lesbar, kein Blocker. → optional `width: 100%`.
2. [niedrig] web/finanzen/src/pages/closing.tsx (PrintedAt) – Die Zeile steht zwischen Statussatz und Überschrift und gehört optisch eher zum Kopf. Nach Screenshot sauber (body-medium, gleicher Abstand wie die Blöcke, links bündig), kein Handlungsbedarf. Kein `break-after: avoid` nötig, da sie auf der ersten Seite oben steht.

## Beurteilung
- Link weg: Screenshot 02 in allen geprüften Projekten ohne „Hilfe“, ohne Knopf, ohne Leiste. `HelpLink` trägt jetzt zentral `print:hidden` (page.tsx:42; die Variante schlägt `inline-flex`, der Browsertest „ohne Link und Knopf“ belegt es mit `a:visible, button:visible`), Sprunglink ebenfalls. Mittel-Befund aus Runde 1 erledigt.
- „Gedruckt am 27.11.2026, 12:58“: steht klein (body-medium), schwarz, links bündig, mit gleichem Abstand wie die anderen Blöcke zwischen Statussatz und „Abschlussnachweis 2024“; am Handy bricht nichts. Am Bildschirm unsichtbar (Screenshot 01 hell: kein „Gedruckt am“; `hidden print:block`, Test prüft Bildschirm und Papier). Zeit wird bei `beforeprint` per flushSync erneuert, Text über i18n (de/en), Zeitzone/Sprache des Browsers. Gut.
- `@page { margin: 15mm }`: im @media-print-Block beider SPAs, syntaktisch richtig und im gebauten CSS erhalten (laut build.md). Passt zu body/#main mit padding 0, sonst klebte der Text am Rand. In der Emulation nicht sichtbar, wie erwartet; am Code in Ordnung.
- Umbruchschutz: `break-after: avoid` für die Überschriftzeile des Abschnitts und h3/h4, `break-inside: avoid` für article und li (Konto-Blöcke), `tr` in der Gruppentabelle. Selektoren treffen die Struktur (Section: div:first-child > h2; Karte in [data-print-closing]). Richtig; Karte höher als eine Seite bricht trotzdem, unvermeidbar.
- Bildschirmansicht unverändert: Screenshot 01 zeigt Leiste, Rail, Hilfe-Links, Knöpfe wie zuvor; alle neuen Regeln liegen in @media print bzw. `print:`-Varianten. Gruppen-Druck (Kern) unverändert gut: schwarze Linien, keine Navigation.
- Entfernte doppelte `vos-nav/vos-topbar`-Regeln: begründet, beide blenden sich selbst aus (Tests belegen es). Fokus per Effekt statt setTimeout: sauber.

Urteil: OK

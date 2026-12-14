# UX-Review Runde 1

## Befunde

1. [niedrig] `web/app/src/pages/admin-records.tsx` – Der Hinweis „Angaben zum Verantwortlichen ergänzen“ und die Statuswörter für fehlende Module (`records.status.*`) sind fachlich knapp formuliert („nicht erreichbar“, „ungültige Antwort“), aber für einen Vorstand ohne IT-Hintergrund bleibt unklar, was konkret zu tun ist, außer dem allgemeinen Hinweis „Prüfe, ob die Module laufen“. Das ist akzeptabel, da die Hilfeseite den nächsten Schritt (Modul-Seite prüfen, neu laden, Anbieter melden) ausführlich erklärt und von der Warnung aus nicht direkt verlinkt werden muss, aber ein Link zur Hilfeseite direkt im Warnfeld (neben dem Link zu den Modulen) würde den Weg noch kürzer machen. → Erwägen, im Warnfeld zusätzlich auf `/hilfe/verarbeitungsverzeichnis#fehlende-module` zu verlinken.
2. [niedrig] `core/internal/ropa/markdown.go` – Der Markdown-Kopf erklärt die leeren Zeilen nur mit dem knappen Satz „Anschrift, Vertretung und Datenschutzbeauftragten bitte ergänzen.“ direkt unter den Feldern; das ist für sich verständlich, aber anders als auf der Seite (eigener erklärender Infokasten) wirkt es im Ausdruck wie eine Anweisung ohne Kontext, warum VereinOS das nicht selbst weiß. Unkritisch, da die begleitende Hilfeseite den Grund nennt und der Satz selbst schon sagt, was zu tun ist.
3. [niedrig] Stand-Datum – Die Seite zeigt den Stand in der lokalen Zeit des Browsers (`Intl.DateTimeFormat` mit `dateStyle: long, timeStyle: short`), das Markdown/JSON dagegen in UTC. Für ehrenamtliche Nutzer ist das nicht unmittelbar sichtbar und könnte beim Vergleich von Bildschirm und ausgedrucktem/heruntergeladenem Stand zu Verwirrung führen (z. B. abweichende Uhrzeit). Kein Korrektheitsproblem, nur ein möglicher Verständnisstolperstein; eine kurze Erwähnung in der Hilfeseite (die es schon über „Stand beim Aufruf“ andeutet, aber nicht explizit auf UTC vs. lokal eingeht) wäre eine Idee, aber nicht nötig für diese Runde.

## Würdigung (nicht Mängel, zur Einordnung)
- Assistent/„Später“/„Jetzt nicht“: Spec sieht explizit keinen Assistenten vor (reine Ansicht), das ist konsistent umgesetzt und begründet.
- Ablauf: Ein Klick zur Seite, Werte sind vorausgefüllt (Sprache der Seite, Stand automatisch), keine Doppel-Eingabe, drei klare Aktionen (Drucken, Markdown, JSON) als Buttons mit Icon und Text.
- Zustände: leer (Modul ohne Records → „Keine Verarbeitungen gemeldet.“), lädt (Hinweis auf bis zu 30 s), Fehler (`LoadError` mit erneut-Versuchen), ohne Rechte (`Forbidden`), Modul nicht erreichbar/ungültig/zu groß (Warnfeld mit Namen und Status, plus Link zu Modulen) – alle bedacht.
- Texte: durchgängig über i18n, de/en vollständig und sprachlich konsistent mit vorhandenen Bereichen (z. B. Löschungen, Auskunft); Fehlermeldungen sagen, was zu tun ist („Prüfe, ob die Module laufen, und lade die Seite dann neu“).
- Druck: Infotext zum Verantwortlichen ist nur auf dem Bildschirm sichtbar (`print:hidden`), die leeren Zeilen nur im Druck (`hidden print:contents`) – klare Trennung, im Markdown zusätzlich erklärt.
- Hilfeseite `/hilfe/verarbeitungsverzeichnis`: de und en vollständig, verständlich, ohne Fachjargon, mit konkreten Handlungsschritten bei fehlenden Modulen und einem Hinweis, was der Verein selbst ergänzen muss.
- Kachel: eigener Eintrag auf der Verwaltungs-Startseite mit Icon, Titel und erklärendem Hint-Text, hinter dem passenden Recht.
- CLI: nicht betroffen, keine neuen CLI-Befehle oder -Ausgaben.

Urteil: OK

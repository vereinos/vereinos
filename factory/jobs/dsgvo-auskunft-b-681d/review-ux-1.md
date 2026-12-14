# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/components/data-export-panel.tsx` – `dataExport.error.rateLimitedLater` (Fallback ohne `Retry-After`-Header) nennt keine Uhrzeit, nur „Versuche es später erneut“. Das ist für Vorstände am Handy ok, da der Fall selten ist (Header fehlt nur bei defekten Proxys), aber der Text unterscheidet sich kaum vom allgemeinen `generic`-Fehler und könnte den Eindruck erwecken, es handle sich um einen normalen Fehler statt um eine bewusste Wartezeit. Vorschlag: optional ergänzen „in 24 Stunden“ als groben Anhaltspunkt, falls keine genaue Zeit vorliegt. Keine Blockade, nur eine Idee für später.
2. [niedrig] `docs/datenschutz/auskunft.md` – Die Tabelle der Status-Codes vermischt jetzt Modul- und Bereichs-Bedeutungen in denselben Zeilen (z. B. „error“ mit zwei Sätzen: einer für Module, einer für Kern-Bereiche). Für Vereinsvorstände, die die Doku querlesen, ist das noch verständlich, aber zwei getrennte Tabellen (Module / Kern-Bereiche) wären übersichtlicher. Keine Änderung nötig für dieses Review.

## Prüfung der geforderten Punkte
- **Bericht (bericht.html/report.html, neue Bereiche und Anzahlen):** `report.go` rendert je Bereich einen eigenen Abschnitt mit Status, Anzahl (`Counts`), Dateien-Tabelle und Verarbeitungsverzeichnis; Texte sauber in der de/en-Tabelle (`section.*`, `sstatus.*`, `count.*`). `html/template` escapt automatisch, damit `<script>` in Titeln/Kachel-Inhalten als Text erscheint (Akzeptanzkriterium 6) – passt.
- **Hinweis „kein Versandprotokoll“ bei E-Mail:** Eigener Abschnitt „Kern: E-Mail“ mit Text `noMailLog`, klar und ohne Fachjargon, verweist auf `mail.*` im Prüfprotokoll. Gut verständlich für Laien.
- **429-Text mit Uhrzeit im Panel:** `data-export-panel.tsx` zeigt bei `err.retryAfter` die Uhrzeit über `Intl.DateTimeFormat`, sonst einen Fallback-Text (Befund 1). de/en-Texte sind freundlich und sagen genau, was zu tun ist („Die nächste kannst du ab … anfordern“). Vitest deckt beide Sprachen ab.
- **„Kern: …“ in der Problemliste:** Fällt ein Kern-Bereich aus, erscheint statt leerem Modulnamen „Kern: <Status>“ mit eigenen, laienverständlichen `coreStatus`-Texten statt der technischeren Modul-Texte (z. B. „ein Bereich ließ sich nicht lesen“ statt „Fehler im Modul“). Das ist eine durchdachte Anpassung für Nicht-Techniker.
- **Doku:** `docs/datenschutz/auskunft.md` wurde umfassend überarbeitet (Hinweis „Teil a“ entfernt, alle Bereiche erklärt, ZIP-Tabelle ergänzt, Grenze/429 dokumentiert, PDF-Zugriff ohne `inbox.document_read` klargestellt). Die Verweise in `benachrichtigungen.md`, `kalender.md`, `postfach.md`, `push.md`, `kacheln.md`, `zaehler.md`, `e-mail.md`, `schreibtisch.md` sind konsistent angepasst. Gut für ehrenamtliche Vorstände nachvollziehbar, da an bekannte Konzepte (Verarbeitungsverzeichnis, Fristen) angeknüpft wird.
- **Assistent:** Kein neuer Assistent nötig (laut Spec), bestehendes Panel bleibt die einzige Oberfläche; „Später“/„Jetzt nicht“ sind hier nicht einschlägig, da es sich um einen Fehlertext und keinen mehrstufigen Assistenten handelt.
- **Zustände:** Leer/Lädt/Fehler/ohne Rechte bereits im bestehenden Panel abgedeckt, neu hinzugekommen ist nur der 429-Fall, der saniert ist. „Ohne KI“ nicht einschlägig (kein KI-Bezug in diesem Job).
- **CLI:** Nicht betroffen (laut Spec explizit ausgeschlossen).
- **i18n:** Alle neuen Texte (`dataExport.core`, `coreStatus.*`, `error.rateLimited`, `error.rateLimitedLater`) sind in de.json und en.json vorhanden, keine fest codierten Strings im TSX gefunden.

Urteil: OK

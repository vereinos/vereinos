# Code-Review Runde 1
Prüfungen: ./scripts/check – grün ("all checks passed", im Worktree ausgeführt)

## Befunde
1. [niedrig] web/app/src/vocabulary.test.ts (MONEY_RULES) – Die Konto-Regel für Beiträge/Imkerei ist eine Wendungsliste; neue Zugangs-Wendungen mit „Konto“ fallen evtl. nicht auf (im Build offen benannt) → akzeptabel, bei der nächsten Etappe prüfen.
2. [niedrig] packaging/module-images.json – `{}` ist die kanonische leere Form (pins_test grün); bis zum nächsten Release haben die vier Module keine Pins. Das ist gewollt und passt zu den neuen Versionen (spenden .21, chat .11, beitraege .25, imkerei .22; mcptool_test mitgezogen) → kein Handlungsbedarf.

Geprüft ohne Beanstandung: Go-Records (nur `De`, Fristen/Zwecke/Empfänger unverändert, „Rolle im Gespräch“ → „Leitung oder Mitglied“ sachlich korrekt), neue records_vocabulary_test.go je Modul mit Tabellentest der Prüffunktion, Vokabeltest per import.meta.glob mit Vollständigkeits- und Verwaisungstest, Imkerei-en-Ausnahmen mit Begründung, englische Texte unverändert außer „board“ (Rechtevergabe), Versionen/README-Zeilen, Hilfe-keptPhrase entfernt, kein Dateiänderung außerhalb des Umfangs von Etappe 3.

Urteil: OK

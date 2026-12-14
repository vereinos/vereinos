# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (inkl. 65 Unit-Tests der e2e-Helfer)
## Befunde
Befund Code 1 (Sperre) ist behoben:
- (a) Fehlende oder leere Owner-Datei: `tryLock` schreibt `owner` synchron (`owner.new`, dann rename), nach `mkdir` gibt es keinen Event-Loop-Wechsel. Fehlt `owner` doch (Prozess getötet), wird die Sperre nach `NO_OWNER_MS` gebrochen. Beide Fälle haben Tests (fehlt, leer, jeweils frisch und alt).
- (b) Doppeltes Brechen: Es läuft unter `<name>.lock.break` (mkdir) und per rename auf einen eindeutigen Namen. Ein Breaker-Ordner, der älter als 5 s ist, wird entfernt.
- (c) `finally` löscht nur bei eigenem Token. Test: „taken over by another“.
- (d) Der Pfad liegt unter `CORE_DIR`, nicht mehr unter `/tmp`.
- Kein Brechen nach Alter: Test „living holder never broken, even 1 h“. Toter Halter wird gebrochen, ebenfalls mit Test.
- Ursache: Der Build belegt sie mit `module.log` (Halter über 60 s, Bruch nach Alter, ENOENT beim Freigeben, überlappende POSTs). Das ist schlüssig. Drei grüne Browserprüfungs-Läufe sind angegeben.

Core-Abläufe (`passkey-admin`, `auth-bucket` usw.): Ein hängender Halter blockiert die Wartenden nicht dauerhaft. Das Playwright-Testlimit (120 s, `playwright.config.ts`) beendet den Worker, damit ist die PID tot, und die Sperre wird nach höchstens etwa 100 ms Abfrageintervall gebrochen. Vorher wurde nach 60 s gebrochen. Ein Wartender mit eigenem 120-s-Limit kann hinter einem hängenden Halter im ungünstigen Fall mit ausfallen. Das ist ein Fehlerfall und ändert keinen grünen Lauf. Der Build nennt es offen. Alle Prozesse laufen im selben Container (PID-Raum), daher ist `process.kill(pid, 0)` korrekt.

1. [niedrig] web/e2e/src/core.ts:`lockIn` – 100-ms-Polling beim Warten. Bei höchstens 4 Wartenden und Testprozessen ist das vertretbar, ein Ereignis gibt es für Verzeichnis-Sperren nicht. → Kein Handlungsbedarf.

Gesamtstand gegen main: 47 Dateien. Die übrigen Runde-2-Punkte (blockiertes Pop-up ohne POST, Texte, Hilfe, Kommentare) sind laut Build umgesetzt und durch Tests gedeckt. Die Prüfung ist grün.
Urteil: OK

# UX-Review Runde 1

## Geprüft
- Rückfrage „Löschen auf Antrag“ (`member-erase-section.tsx`, `member-edit.tsx`)
- Seite `/verwaltung/loeschungen` (`admin-erasures.tsx`) mit „Jetzt erneut versuchen“
- Kachel auf der Verwaltungs-Startseite (`destinations.ts`)
- CLI `vos members erase <id> --yes` (Hilfe, Rückfragen, Fehlertexte)
- Texte de/en (`locales/de.json`, `locales/en.json`)
- Doku (`docs/mitglieder.md`, `docs/datenschutz/loeschung.md`)

## Befunde
Keine Befunde der Schwere hoch oder mittel.

1. [niedrig] `member-erase-section.tsx` – Der Button, der die Rückfrage öffnet, trägt ein Papierkorb-Symbol (`Trash2`) mit `variant="outline"`, wirkt also schon vor der eigentlichen Bestätigung leicht alarmierend; passt aber zum Ablauf (erst Vorschau, dann erst die wirklich gefährliche, rot hervorgehobene Aktion im Dialog) und ist für ehrenamtliche Admins eindeutig verständlich. Kein Änderungsbedarf, nur zur Kenntnis.
2. [niedrig] `docs/mitglieder.md` / `docs/datenschutz/loeschung.md` – Die Doku ist inhaltlich vollständig und für Vereinsvorstände verständlich (Ablauf in Schritten, Beispiel „Bestandsbuch der Imkerei“ statt abstrakter Paragraphen). Keine Beanstandung.

## Würdigung
- **Ablauf:** Ein Klick öffnet die Rückfrage mit Vorschau (`erase-preview`), die klar benennt, was gelöscht wird (Mitglied, Konto, Module) und was bleibt (gesetzlich Aufzubewahrendes, Prüfprotokoll ohne Namen). „Abbrechen“ hat den Fokus (per Test abgesichert), Escape schließt ohne Aufruf. Danach folgt die frische Bestätigung (Passkey/TOTP) wie bei vergleichbaren, sicherheitskritischen Aktionen (Rollen, Konto löschen) – konsistentes Muster, keine doppelte Dateneingabe.
- **Texte:** Klar, ohne Fachjargon; „Art. 17 DSGVO“ wird erklärt statt vorausgesetzt. Fehlertexte (`self`, `last_admin`, `forbidden`, `gone`) sagen jeweils, was zu tun ist (z. B. „Gib die Administration zuerst einem anderen Konto“). Alle Schlüssel sind in `de.json` und `en.json` parallel vorhanden und werden per vitest-Test auf fehlende Schlüssel geprüft.
- **Protokollseite:** Zeigt leer/geladen/Fehler/ohne Rechte (`Forbidden`) korrekt; „Jetzt erneut versuchen“ erklärt in einem Hinweistext, was der Knopf tut und was er nicht tut (Teile ohne Modul-Route warten weiter); die 429-Meldung bei zu schnellem erneutem Klick ist freundlich formuliert statt technisch. Namen/Subjects erscheinen nirgends, nur IDs – per Test abgesichert.
- **Kachel statt Navigationseintrag:** Begründet und konsistent mit bestehendem Muster (Module, Posteingang sind ebenfalls nur Kacheln, da die Navigationsleiste unter 600 px höchstens fünf Einträge fasst). Kein neuer Bruch im Muster.
- **CLI:** Hilfetext in `main.go` ist sauber ausgerichtet und deckungsgleich mit dem Ablauf der Oberfläche; ohne `--yes` nennt der Befehl in der Fehlermeldung bereits, was gelöscht würde, und bricht mit Exit 2 ab, ohne etwas zu tun. Die Rückfrage per TOTP folgt dem etablierten `roles assign`-Muster. Fehlertexte (`self`, `last_admin`, `forbidden`) sind in `client.go#describe` bereits vorhanden und decken auch den neuen Fall sinnvoll ab.
- **Zustände:** Ohne Konto wird im Dialog weder „Konto“ noch „bleibt erhalten“ genannt (testabgesichert); ohne Recht fehlt der Abschnitt vollständig, ohne Nebenwirkung (kein API-Aufruf). Zustand „lädt“/„Fehler“ auf der Protokollseite ist vorhanden. Die Funktion ist unabhängig von KI, daher kein KI-Sonderfall nötig.

Urteil: OK

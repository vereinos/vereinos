# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (der Aufruf wurde von der Berechtigungsprüfung verweigert); build.md meldet grün (`# skipped 0`). Durch Diff-Lesung geprüft, nicht durch Lauf bestätigt.

Geprüft: Commit 183fca1b gegen build.md „Runde 2“, review-security-1.md und review-code-1.md.

## Befunde
1. [niedrig] modules/spenden/internal/store/settings.go:`unsafeRune` – Die Ablehnung aller Cf-Zeichen trifft auch legitimes ZWNJ/ZWJ (U+200C/U+200D) in Namen mit persischer oder indischer Schrift und in Emoji-Sequenzen. Für Vereinsname, Finanzamt und Unterzeichner ist das vertretbar, die Sicherheitsbefunde haben es so verlangt. → Als bekannte Einschränkung im README oder in `docs/` erwähnen, kein Handlungsbedarf für S1a.
2. [niedrig] Die Tabellenfälle in `api_test.go` und `exemptions_test.go` decken `club_name`, `signer_name`, `tax_number`, `office` und `purposes` ab, aber nicht jedes Textfeld (zum Beispiel `club_address.*`, `tax_office`). Alle Felder laufen durch dieselbe Funktion `text()`, das Risiko ist gering. → Optional ein Fall für `club_address.street`.

Zu den Runde-1-Punkten:
- security 1 (TOM im Präsens): behoben. `records.go` (De/En) und `docs/datenschutz/spenden.md` sagen jetzt, dass S1a nur den Schlüsselprüfwert anlegt und die Verschlüsselung ab S1b/S2a gilt. Beide Sprachen sind gleichwertig.
- security 2 (Cf-Zeichen): behoben. `text()` lehnt Control und Cf ab, auch für Bescheide. Die Tests prüfen Verhalten über die HTTP-Schnittstelle (`400 invalid`) für U+202E, U+200B, U+FEFF, U+2066, U+00AD und U+200D. Das README ist angepasst.
- code 1 (TestToday): behoben. Die Fälle für Jahreswechsel und beide Zeitumstellungen 2026 stimmen mit den Berliner Umstellterminen überein (29.3. und 25.10.). Jeweils eine Sekunde vor und nach der Tagesgrenze.
- code 2 (TestStatus, Warnbeginn am Monatsende): behoben. Die Fälle `2026-02-27` (OK), `2026-02-28` und `2026-03-01` (Expiring) für `valid_until` 2026-08-31 sind plausibel.
- code 3 (Wiederholung nach Fehler): wie empfohlen hingenommen und im README dokumentiert.
- code 4: kein Handlungsbedarf.

Das Verhalten hat sich nur durch die zusätzlich abgelehnten Formatzeichen geändert. Einfachheit und Namen sind in Ordnung (eine kleine Hilfsfunktion, keine neue Abhängigkeit). Es gibt keine Stabilitäts- oder Ressourcenprobleme.

Urteil: OK

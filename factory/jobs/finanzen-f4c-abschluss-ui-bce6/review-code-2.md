# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/finanzen/src/pages/closing.tsx:83 – `closingYear` nimmt die Browseruhr (`new Date().getFullYear()`), der Server rechnet in Europe/Berlin. Um Silvester kann das Standardjahr um ein Jahr abweichen (z. B. Browser in einer Zeitzone hinter Berlin am 01.01. früh). Folgenlos: Das ist nur die Vorauswahl ohne `?year=`, der Server prüft `year_ended` selbst, und die Seite zeigt das Jahr in Titel und Prüfpunkt an. → Keine Änderung nötig; höchstens einen Satz im Kommentar.
2. [niedrig] web/finanzen/src/closing.test.tsx (Test „without ?year“) – hängt an der echten Uhr (2026 offen, 2025 vorbei). Bleibt ab 2026 stabil; die Regel selbst ist mit injiziertem `thisYear` tabellarisch geprüft. → Kein Handlungsbedarf.
3. [niedrig] closing.tsx:402ff – Der Zeitpunkt „gesehen am“ (`seen`) wird einmal beim Einhängen der Karte festgehalten, nicht bei Neuladen der Prüfliste. Für die Weitergabe ausreichend. → Keine Änderung.

Geprüft ohne Befund:
- `closingYear`: gefragtes Jahr gewinnt; sonst das älteste offene Jahr vor dem laufenden Kalenderjahr, sonst das jüngste offene, sonst das jüngste; leere Liste gibt null. Acht Testfälle decken Randfälle ab (Gleichstand mit dem laufenden Jahr, Zukunft, nur geschlossene, leer).
- `Row`: nowrap nur mit `amount`, Quelle und Konfliktwort brechen um (`break-words`, `min-w-0`); Betrag im Quellenfeld steckt in eigenem nowrap-Span; Test prüft das Verhalten (Klassen am DOM, Text).
- Kasten bei gebrochener Kette/Zählung: enthält nur Jahr, Prüfpunkt-Titel und Uhrzeit, keine Personendaten, keine Konto- oder Buchungsinhalte; Test prüft Text und dass „Barkasse“ fehlt; Weiterbuchen ist erklärt.
- Bankabweichung: Hinweis nur ohne Sperrgrund, über `aria-describedby` verbunden, Server entscheidet weiterhin.
- de/en: alle neuen Schlüssel (`sourceNote`, `bankOff`, `checks.support`, `checks.report`, `proof.explain`, `confirm` mit `{{year}}`) in beiden Dateien vorhanden; alter Schlüssel `currentValue` nicht mehr verwendet. Druck: `break-inside: avoid` für Nachweiskarten.
- Kein Panic-/Ressourcen-/Polling-Problem, keine neue Abhängigkeit.
Urteil: OK

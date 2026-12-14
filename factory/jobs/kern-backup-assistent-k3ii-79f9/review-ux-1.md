# UX-Review Runde 1
## Befunde
1. [niedrig] docs/hilfe/de/backup-ausser-haus.md Zeile 24 – Im deutschen Text steht die englische CLI-Meldung „the connection works“ in Anführungszeichen; für ältere Ehrenamtliche verwirrend. → Entweder die CLI-Ausgabe (core/cmd/vos-core/offsite.go) für Menschen verständlicher halten und in der Hilfe nur sagen „Der Befehl meldet am Ende, dass die Verbindung klappt (englisch: the connection works)“, oder die Meldung nicht zitieren.
2. [niedrig] Assistent „Später“ – merkt Adresse, Benutzer, Aufbewahrung nur im Browser-Tab (sessionStorage); eine eigentliche Erinnerung gibt es nur über den bestehenden Hinweis im Abschnitt. Datensparsam und nachvollziehbar, in der Hilfe auch so beschrieben. → Optional im Dialog nach „Später“ kurz sagen, dass das Passwort neu eingegeben werden muss.
3. [niedrig] Fehlertext `failed`/`not_taken` – „Protokoll des Servers“ und „Dienst fehlt“ sind Fachsprache; der Verweis auf die Person, die den Server betreut, und auf die Hilfe ist aber vorhanden und handlungsleitend. → Kein Muss.
4. [niedrig] Kopier-/Terminal-Befehle in der Hilfe: `sudo`/`read` werden erklärt (Passwort erscheint nicht), gut. → Kein Muss.

## Bewertung gegen spec.md
- Ablauf Ziel → Zugang → Test → Speichern mit Beispielen (Nextcloud, Storage Box, NAS), Standard 30 Tage eingeklappt, Speichern erst nach Test: erfüllt. Passwort-Hinweis „zeigt der Server nie wieder“ ist klar.
- Fehlercodes: alle K3-i-Codes plus address_refused, rate_limited, pending, locked, exists, invalid, not_taken, failed haben deutschen/englischen Text mit konkretem Handlungshinweis (Ordner anlegen, Adresse prüfen, Minute warten, Seite neu laden).
- „Später“ und „Jetzt nicht“ vorhanden (auf jedem Schritt), Start bleibt über Verwaltung → Backup möglich; „Jetzt nicht“ blendet nur den Hinweis aus.
- Zustände: nicht eingerichtet, eingerichtet (Host, Tage mit Singular/Plural), gesperrt (nur Hinweis), Test läuft, wird übernommen, Fehler, ohne Recht/frische Bestätigung (reauthDetail): bedacht.
- Abschalten mit Bestätigungsdialog, ehrlich zu den Kopien am Ziel.
- Hilfe de/en und docs/backup.md: Browser zuerst, Terminal als Alternative, Sperrdatei erklärt; „Was ein übernommener Kern sieht“ ist ehrlich und mit Empfehlungen (Unterkonto, Papierkorb, Terminal + Sperre). Die Hilfe sagt dasselbe in Laiensprache.
- Alle UI-Texte über i18n (de + en vorhanden).

Keine Befunde „hoch“ oder „mittel“.
Urteil: OK

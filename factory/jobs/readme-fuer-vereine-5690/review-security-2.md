# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (mittel) behoben: README.md:9 knüpft das nächtliche Backup an die einmalige Einrichtung des Backup-Schlüssels. Laut docs/backup.md:12, :16–23 geht das im Browser über den Assistenten „Backup einrichten“ unter Verwaltung → Backup. README.md:12 sagt jetzt, dass der Vorstand den Schlüssel aufbewahrt (Passwortmanager und Papier) und dass sich ohne ihn kein Backup öffnen lässt. Das deckt sich mit docs/backup.md:20 und :56. README.md:23 sagt nur noch „Die Backups“.
- Befund 2 aus Runde 1 (niedrig) behoben: README.md:23 sagt jetzt, dass neue Updates nur kämen, wenn jemand den offenen Code weiterpflegt.
- Der neue Ablauf der Fabrik (README.md:35) stimmt mit factory/README.md:45 überein. Danach wird automatisch nur übernommen, wenn kein Befund „hoch“ oder „mittel“ offen ist. Heikle Jobs (Bezahlung, Rechte, Nutzerdaten, Installation) kommen danach unter „Nachträglich prüfen“, bis ein Mensch sie abhakt. Der Text verspricht keine Prüfung durch einen Menschen vor dem Merge. Der Anker `#nachträglich-prüfen` zeigt auf die Überschrift factory/backlog.md:171.
- „Wiederherstellen heute per Befehl“ (README.md:29) stimmt mit docs/backup.md, Abschnitt Wiederherstellen, überein. „Im Browser“ steht weiter nur unter „Als Nächstes“.
- Modul-Updates lassen sich laut README.md:27 im Browser zurücknehmen. Das ist durch „Vorige Version“ gedeckt (docs/backup.md:149). Die Grenze von 7 Tagen gehört in die Doku, nicht in die Kurzfassung.
- Einrichtung über SSH durch eine Person mit Technikerfahrung (README.md:19) ist ehrlich und überdehnt „auch ohne IT-Kenntnisse“ (README.md:11) nicht, weil das dort nur für die Assistenten im Alltag gilt.
- SECURITY.md: Der Absatz „Lücken melden“ nennt keine festen Fristen. Meldeadresse, unterstützte Versionen, CRA und Signatur sind unverändert. Die Aussagen „koordiniert offengelegt“, „Sicherheitsupdates getrennt“ und „Rückweg“ stehen schon im Rest der Datei bzw. in der Doku.
- Keine Klarnamen, keine persönlichen Adressen, keine Geheimnisse. Kein Code und keine Abhängigkeiten im Diff (nur README.md und SECURITY.md). Damit entfallen Zugriff, Modulgrenzen, Eingaben, Lieferkette und Härtung.
Urteil: OK

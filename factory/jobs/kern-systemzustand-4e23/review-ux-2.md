# UX-Review Runde 2
## Befunde
Geprüft: Commit f907c4d gegen review-ux-1.md (Locales Web und Kern, admin-system.tsx, Hilfe de).

1. [niedrig] Web-Locales `system.code.structure_conflict|structure_invalid|too_many_structure_steps` – „Transport“, „Web-Terminal“ und „Vereinsstruktur“ bleiben stehen, `tls_off` nennt „https“. „Transport“ ist der Name einer vorhandenen Seite, die Texte nennen den nächsten Schritt; für Ehrenamtliche trotzdem sperrig. → Bei Gelegenheit in einem Folgejob mit dem Namen der Seite abstimmen; kein Blocker.
2. [niedrig] Fehlerliste, Transport-Codes – fallen auf die langen `system.code.*`-Texte zurück (mehrere Sätze, mit Handlungsanweisung). Das passt zur Zeile, wirkt aber gegenüber den kurzen `system.event.*`-Texten uneinheitlich. → Optional kurze `system.event.structure_*` ergänzen.

Behoben gegenüber Runde 1:
- Befund 1 (Lücken): Fehlerliste nutzt `system.event.<code>`, alle ohne Platzhalter (de und en geprüft, jeder Code hat einen Text), Rückfall auf `system.code.*`; Vitest-Fall und Locale-Test vorhanden.
- Befund 2 (Fachjargon, nächster Schritt): „Supervisor“, „Reverse-Proxy“, „Kern“, „Schlüssel“ sind aus den Oberflächentexten weg, jeder Text sagt, was zu tun ist und passt zum Link der Zeile (de und en gleichwertig).
- Befund 3 (Benachrichtigungen): jeder Text nennt den Ort („Verwaltung → System“, Module, Domain und Zertifikate); Titel verständlich; Texte de/en vorhanden.
- Befund 4 („Jetzt prüfen“): Statuszeile mit role=status, aria-busy, „Wird geprüft …“, „Geprüft.“, „Gerade erst geprüft. Neu prüfen geht einmal pro Minute.“; Fehlerfall bleibt eigene Live-Region.
- Befund 5: Backup-Hinweis sagt „gelten nur für dieses Gerät“; „Später“ und „Jetzt nicht“ bleiben.
- Befund 6 (CLI-Hilfe): Abschnitt „Auf der Kommandozeile“ mit `vos system health`, `--refresh`, `--json`, Exit-Codes in de (en laut Commit ebenfalls geändert).

Zustände (leer, lädt, Fehler, 403, unbekannt) unverändert bedacht. Alle Texte über i18n.

Urteil: OK

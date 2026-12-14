# UX-Review Runde 2
Geprüft: Commit 87b4e3e0 gegen review-ux-1.md und build.md „Runde 2“ (de.json, Hilfe de, issue-dialog).

## Befunde
1. [erledigt] Befund 1 (Jargon „Kern“): `hint.address_ignored`, `lock.*` und Restore-Texte jetzt in Alltagssprache („Schlüssel dieser VereinOS-Installation“, Administration fragen).
2. [erledigt] Befund 2 (Haftung): `issue.liabilityPlain` steht als Klartext-Satz vor dem unveränderten Häkchen R14.
3. [erledigt] Befund 3 (Fachbegriffe): Bescheid, Veranlagungszeitraum, Zweitschrift, Sicherung (Backup) und die Mitgliedsbeitrag-Frage sind in Oberfläche und Hilfe erklärt.
4. [erledigt] Befund 4 (Pop-up-Satz, Begriff): Satz neu formuliert, „Zuwendungsbestätigung (kurz Bestätigung)“ in der Hilfe eingeführt.
5. [erledigt] Befund 5: „Anschrift ändern“ führt zurück ins Formular, Eingaben bleiben; Hinweis, dass Abbrechen die Anschrift verwirft.
6. [erledigt] Befunde 6 und 7: Widerrufsgrund und Mindestwert-Text wie vorgeschlagen. Zusätzlich beginnen die Aria-Labels mit dem sichtbaren Wort („Drucken: Nr. …“), was für Screenreader und Sprachsteuerung gut ist.
7. [niedrig] locales/de.json Zeilen ca. 83/84, 103, 263–267, 425, 442–446, 458 – in älteren Bereichen (Spender, Einstellungen, Fehlercodes) steht weiter „Kern“, „Kern-Backup“ und „core.key“ (z. B. `backup_unconfirmed`, `coreUnavailable`, `setupText`). Die Begriffe passen nicht zu den neu geglätteten Sperrtexten → bei Gelegenheit vereinheitlichen („Der Server antwortet gerade nicht“, „Sicherung des Servers samt Schlüsseldatei“); die Fehlercodes in der README sind Quelle und müssten mit angepasst werden.

Positiv: Texte de und en parallel gepflegt, Tests für neue Labels und für das Behalten der Anschrift, Restore-Knopf erst bei bekanntem Datum, Browsercheck 24/24 grün. Kein Befund hoch oder mittel offen.

Urteil: OK

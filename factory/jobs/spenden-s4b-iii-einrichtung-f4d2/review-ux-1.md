# UX-Review Runde 1
Geprüft: `setup.tsx`, `settings.tsx`-Teile, `locales/de|en.json`, Hilfe `#einrichtung`, Diff gegen main.

Positiv: Assistent mit 4 Schritten plus Zusammenfassung, „Schritt n von 5“, Zurück/Weiter, „Später“ und „Jetzt nicht“ auf jedem Schritt, „Fertig“ auch mit Lücken (Zusammenfassung und Meldung nennen, was fehlt). Fehler stehen am Feld mit Fokus, alle Knöpfe sind während eines Aufrufs gesperrt, Enter wirkt als „Weiter“. Frage zum Beitrag darf offen bleiben. Ohne Recht gibt es eine freundliche Sperrseite mit Hinweis, wen man fragen kann. Die Texte „Sicherung“ und „Schlüsseldatei“ sind verständlich, de und en entsprechen sich, `core.key` steht nur noch in der Hilfe als Hinweis für die Administration. Die Hilfe `#einrichtung` ist kurz und erklärt alle drei Knöpfe.

## Befunde
1. [niedrig] `error.code.core_unavailable` / `coreUnavailable` (de/en) – „Der Kern antwortet gerade nicht“ nennt noch den Fachbegriff, den der Job sonst entfernt → „VereinOS antwortet gerade nicht – bitte gleich noch einmal.“ (wenn der Job das nicht abdeckt, als Nachfolgepunkt notieren).
2. [niedrig] `setup.club.refused` – „Der Verein nimmt die Vereinsdaten so nicht an“ klingt, als lehne der Verein ab (eigentlich das System) → „Die Vereinsdaten wurden nicht gespeichert. Bitte die Angaben prüfen, etwa auf unsichtbare Sonderzeichen aus einer kopierten Vorlage.“ Zeigt außerdem nur am Feld „Name“; ein Hinweis oben am Formular wäre klarer.
3. [niedrig] „Später“ – merkt nur den Stand, es gibt keine Erinnerung. Die Meldung nach dem Schließen und die Karte unter Verwaltung → Module tragen das ausreichend; als spätere Verbesserung eine Erinnerung nach einigen Tagen erwägen.
4. [niedrig] `setup.fee.intro` – „Eine Frage für den Text der Bestätigungen“ sagt nicht, worum es geht (Mitgliedsbeitrag als Spende?) → ein halber Satz Beispiel oder Verweis auf den Hilfelink, der schon da ist.
5. [niedrig] `setup.exemption.intro` – „Gemeinnützigkeit“ und „Bescheid“ sind für Neulinge Jargon; der Hilfelink fehlt in diesem Schritt (nur im Fuß) → Link „Was ist ein Bescheid?“ auf `#bescheide`.

Keine Befunde mit „hoch“ oder „mittel“.
Urteil: OK

# UX-Review Runde 2
## Befunde
1. [niedrig] charge-run.tsx, Hinweis-Links – Die Links führen weg von der Vorschau; der gewählte Zeitraum geht dabei vermutlich verloren (Zeitraum steckt nur in der Seite). → Optional: Zeitraum als Suchparameter halten, damit „Zurück“ ihn behält.
2. [niedrig] Bestätigungstext – „Angelegte Posten lassen sich nicht löschen.“ ist klar und ohne Fachjargon; ob Stornieren möglich ist, steht nun nirgends. → Falls Stornieren existiert, einen Hinweis in der Hilfe ergänzen.

Geprüft: Links nur bei den beiden auflösbaren Hinweisen, Ziele /rates und /payers existieren in app.tsx, Zielhöhe 48 px, Texte in de und en über i18n (inkl. Einzahl/Mehrzahl), Link-Beschriftungen sagen, wohin es geht. Die Cache-Änderung im Backend betrifft nur Datenschutztexte (de/en konsistent), keine neue Oberfläche.
Urteil: OK

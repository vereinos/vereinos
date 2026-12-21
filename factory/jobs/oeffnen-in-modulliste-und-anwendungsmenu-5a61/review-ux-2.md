# UX-Review Runde 2
## Befunde
1. [behoben] Live-Region (Befund 1 aus Runde 1) – „erreichbar“ wird nur bei echtem `ready` gesagt. Bei Fensterende ohne `ready` kommt der neutrale Satz `modules.finish.address.released` (de und en, über i18n), die Hilfe bleibt sichtbar, bei `paused` bleibt der Domain-Link. Ein Test prüft, dass „erreichbar.“ dann nicht auf der Karte steht.
2. [behoben] `stuck` (Befund 2 und 6) – Die Sperre hält bis zum Fensterende, es gibt nur eine Freigabe. Nach 5 Minuten wechselt der Text von „bis zu 5 Minuten“ auf `lockedStuck`, also keine gebrochene Zusage mehr.
3. [niedrig] `lockedStuck` – „Die Seite ist noch nicht erreichbar.“ ist verständlich und ohne Fachjargon. Es sagt nicht, was man tun kann. Der Hilfe-Link darunter trägt das, ein Zusatz wie „Schau in der Hilfe nach oder versuche es später noch einmal.“ wäre freundlicher. Kein Muss.
4. [niedrig] `released` – „Öffnen ist jetzt wieder möglich. Falls die Seite nicht lädt, warte kurz oder schau in der Hilfe nach.“ ist ehrlich und klar. Der Text steht sichtbar auf der Karte, nicht nur in der Ansage. Gut.
5. [niedrig] Offen aus Runde 1, unverändert und nicht blockierend – Anwendungsmenü als Folgejob, Rechtehinweis beim Domain-Link, kurzes Flackern beim Laden des Katalogs.

Die mittleren Befunde 1 und 2 aus Runde 1 sind behoben. Befund 3 (Anwendungsmenü) war bewusst verschoben und bleibt ein Folgejob.

Urteil: OK

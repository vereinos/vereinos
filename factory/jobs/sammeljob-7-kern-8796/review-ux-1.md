# UX-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/pages/sign-in.tsx` – Der Hinweis „Du hast VereinOS unter einer anderen Adresse geöffnet“ erscheint, aber der Passkey-Knopf bleibt aktiv und ohne Querverweis auf den Hinweis (keine `aria-describedby`-Verknüpfung). Wer den Hinweis überliest und trotzdem auf „Mit Passkey anmelden“ klickt, bekommt weiterhin nur das normale Fehlgeschlagen-Verhalten des Browsers. Das entspricht der Spec (kein Blockieren, nur Hinweis) und ist bewusst so gewählt – kein Änderungsbedarf, nur als Beobachtung für eine spätere Runde.
2. [niedrig] `web/app/src/components/navigation.tsx` – „Mehr“ öffnet mit Fokus auf den ersten Listeneintrag, ohne dass Screenreader-Nutzer vorher hören, wie viele Ziele die Liste hat (kein `aria-live`/Ansage „3 weitere Ziele“). Für die Zielgruppe (ältere Mitglieder, seltene Nutzung) wäre eine kurze Ansage hilfreich, ist aber kein Pflichtkriterium aus der Spec.
3. [niedrig] `web/app/src/components/module-update-dialog.tsx` – Der Backup-Schlüssel-Hinweis erscheint nur, wenn `backupKey` vom Server bekannt ist (`undefined` wird stillschweigend übersprungen). Das ist ausdrücklich so vorgesehen („Der Knopf bleibt aktiv, denn der Supervisor entscheidet“), aber für eine ehrenamtliche Kassiererin, die zum ersten Mal ein Update startet und keinen Hinweis sieht, bleibt der Fehlerfall weiterhin erst nach dem Supervisor-Lauf sichtbar (dann aber jetzt mit klarem Text statt „Fehler auf dem Server“ – das Kernproblem aus dem VM-Test ist damit behoben).

## Würdigung
Die drei im Hintergrund genannten VM-Probleme sind behoben und gut für die Zielgruppe umgesetzt:
- **Stiller Fehlschlag bei fremdem Host:** Die Umleitung auf `public_url` greift für die Oberfläche; wo sie aus Sicherheitsgründen nicht greifen darf (leerer Host, vertrauter Proxy), zeigt die Anmeldeseite einen klaren, verständlichen Hinweis mit Link („Zur richtigen Adresse wechseln“) statt eines stillen Scheiterns.
- **„Fehler auf dem Server“ bei Modul-Update:** Der neue Code `recipients_unreadable` hat eigene Texte in de/en, mit konkretem Befehl (`sudo chmod 644 …`), sowohl im Job-Ergebnis als auch vorab im Update-Dialog (`modules.update.backupKey.*`) und in der CLI (`vos stand apply`). Der Hilfelink erscheint konsistent wie bei `no_recipients`.
- **Navigation unter 600 px:** „Mehr“ folgt dem M3-Muster, ist per Tastatur bedienbar (Escape, Fokus-Rückgabe, Klick außerhalb, Schließen bei Navigation), markiert sich als aktiv, wenn Verein oder Rollen die aktuelle Seite sind, und die Leiste ab 600 px bleibt unverändert.

Alle neuen Texte liegen unter i18n (de + en, eigene Schlüssel `auth.signIn.*`, `nav.more`, `modules.jobCodes.recipients_unreadable`, `modules.update.backupKey.*`), ohne Fachjargon, mit konkreten Handlungsanweisungen für die Person, die den Server betreut. Zustände „unbekannt“/fehlend werden überall defensiv behandelt (unbekannter `backup_key`-Wert wird ausgelassen statt falsch angezeigt).

Ein Assistent im engeren Sinn (mit „Später“/„Jetzt nicht“) ist hier nicht einschlägig – es handelt sich um Hinweise und eine Navigationsänderung, kein mehrschrittiger Assistent; das deckt sich mit „Bedienung“ in der Spec.

Urteil: OK

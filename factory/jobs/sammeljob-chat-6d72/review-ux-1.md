# UX-Review Runde 1

## Befunde
1. [niedrig] `add-members.tsx` – Die sichtbare Bestätigung „{{name}} ist jetzt in der Gruppe.“ bleibt als leerer Absatz dauerhaft im DOM (8 px Abstand laut Build-Hinweis) und wird erst bei der nächsten Suche/Aktion geleert, nicht beim Verlassen der Seite. Für Erstbesucher ohne vorherige Aktion ist das unauffällig, kein Blocker.
2. [niedrig] `group-info.tsx` – Nach „Leitung übergeben“ meldet nur die unsichtbare Liveregion (`sr-only`) den Erfolg; anders als bei „Mitglieder hinzufügen“ gibt es keinen sichtbaren Text. Für ehrenamtliche Nutzer, die den Bildschirm beobachten statt den Screenreader zu hören, ist der einzige sichtbare Hinweis das Verschwinden von „Bearbeiten“ und die geänderte Leitungs-Markierung in der Liste – das ist indirekt, aber nachvollziehbar und laut Spec („Nach Erfolg kommt eine Meldung über die Liveregion“) genau so vorgesehen. Keine Änderung nötig.
3. [niedrig] Backoff mit Jitter (`chat.ts`) – Die Wartezeit beim Reconnect ist nun unsichtbar für die Nutzerin (kein UI-Text), das ist korrekt so, da es sich um reines Netzwerkverhalten handelt; es gibt ohnehin keinen sichtbaren Warte-Hinweis, also keine Auswirkung auf die Oberfläche.

## Einschätzung
- **Anwesenheit/Benachrichtigung:** Rein serverseitige/Netzwerk-Logik ohne eigene Oberfläche; die Folge für Nutzer ist nur, dass offene, aber inaktive Tabs nach 60 s wieder Benachrichtigungen auslösen – unsichtbar und ohne Text, passend zum Vorbild (Zulip) und der Spec. Nichts zu bemängeln.
- **Leitung übergeben:** Rückfrage über den vorhandenen `ConfirmDialog` mit klarem, warnendem Text („Du kannst dann nichts mehr bearbeiten.“), passende `destructive`-Variante für eine nicht umkehrbare Handlung. Fokus kehrt nach Dialogende an den Menüknopf oder, wenn die Zeile verschwunden ist (eigene Leitung endet, alle Menüs verschwinden), an die Überschrift „Mitglieder“ zurück (`fallback={() => membersHeading.current}`) – entspricht der Vorgabe im Abschnitt „Bedienung“.
- **Menü statt Textknopf „Entfernen“:** Löst das Platzproblem bei 360 px, Menü ist über die WAI-ARIA-„Menu Button“-Tastatursteuerung bedienbar (Pfeiltasten, Home/End, Escape, Tab), `aria-label` „Aktionen für {{name}}“ ist klar und konsistent mit dem Gesprächsmenü.
- **Rollengruppen – Bearbeiten:** Die Leitung einer Rollengruppe kann jetzt wie bei normalen Gruppen Name/Beschreibung ändern; Hinzufügen/Entfernen/Verlassen bleiben korrekt ausgeblendet (`plain`-Prüfung). Texte und Bedienung sind konsistent zur normalen Gruppe.
- **„Gruppe anlegen“ – Doppel-Absenden:** Knopf-Text wechselt zu „Wird angelegt …“ (de) / „Creating …“ (en), zusätzliche `sending`-Ref verhindert einen zweiten Request, bevor der disabled-Zustand gerendert ist. Gute, einfache Lösung für langsame Verbindungen auf dem Land.
- **Fehlertext `unknown_subject`:** Ergänzung „… und deine Auswahl bereinigt; prüfe sie und lege die Gruppe noch einmal an.“ sagt jetzt klar, was zu tun ist (Konsistenz de/en gegeben).
- **i18n:** Alle neuen Texte ausschließlich in `de.json`/`en.json`, keine Hartkodierungen gefunden; ungenutzter Schlüssel `removeNamed` korrekt entfernt.
- **Zustände:** Leer („nobody“), lädt, Fehler (`forbidden`, `not_member`, `directory_unavailable`, `rate_limited`, `network`, `generic`), ohne Rechte (`!lead` blendet Aktionen aus) sind bedacht. Kein KI-Bezug in diesem Umfang.
- **Assistent:** Für diesen Umfang nicht einschlägig (keine mehrstufige Einrichtung); „Später“/„Jetzt nicht“ sind hier nicht gefordert und auch in der Spec nicht vorgesehen („Kein Assistent“).
- **CLI:** Keine CLI-Berührung in diesem Job.

Urteil: OK

# UX-Review Runde 1

Job 1 liefert nur die Kern-API; Assistent, Ablauf-Schritte und Zustände (leer/lädt/Fehler) der Oberfläche kommen erst in Job 2. Geprüft wurden die bereits nutzersichtbaren Teile: Rechtename, i18n-Texte (Benachrichtigungen, Fehlerseite), CLI-Hinweis und Datenschutz-Doku.

## Befunde

1. [niedrig] `core/cmd/vos-core/recover.go` (`guestHint`) – Der CLI-Hinweis nennt für Administratoren schon den Oberflächen-Pfad „Meine Helfer → Neuen Link senden“, obwohl dieser Menüpunkt erst in Job 2 entsteht. → In Runde 2/Job 2 prüfen, ob Beschriftung und Pfad in der echten Oberfläche genauso lauten; sonst den CLI-Text anpassen.
2. [niedrig] `docs/datenschutz/gaeste.md` (Abschnitt „Auskunft“) – Verweist auf „Mein Gastzugang → Meine Daten“, eine Seite, die laut Spec erst in Job 2 kommt. Für Leser der Doku heute ohne Oberfläche leicht verwirrend, inhaltlich aber korrekt als Zielbeschreibung. → Optional einen Klammerhinweis „(Oberfläche folgt)“ ergänzen, kein Blocker.
3. [niedrig] i18n `guests.notify.passkey.text` (de/en) – Der Hinweis „setze den Zugang unter „Meine Helfer“ zurück“ nennt ebenfalls schon den künftigen Menünamen. Stimmt inhaltlich mit dem Rechtenamen/Spec überein, sollte aber mit Job 2 auf Konsistenz re-geprüft werden.

Positiv: Rechtename `core.guests.invite` lautet wie gefordert „Gäste und Helfer einladen“ und ist in `web/app/src/locales/{de,en}.json` sowie `docs/rollen.md` konsistent und verständlich (ohne Fachjargon, mit klarer Einschränkung „nur für Mitglieder“). Die Benachrichtigungstexte (Annahme, neuer Anmeldelink, Anmeldung, neuer Passkey) sind freundlich, nennen Gerätename und Grund und sagen, was zu tun ist (Zugang zurücksetzen). Die OIDC-Fehlerseite für Gäste (`oidc.error.guest_not_allowed`) ist klar und handlungsleitend („Frag die Person, die dich eingeladen hat“), ohne Fachjargon oder interne Codes. `docs/datenschutz/gaeste.md` ist für ehrenamtliche Vorstände verständlich formuliert, mit Tabellen für Datenarten und Ende/Löschung, nennt Fristen konkret (7 Tage, 24 Stunden, 180 Tage) und erklärt Fachbegriffe wie „Haupt-Gastgeber“ im Fließtext. Alle neuen Texte liegen in den i18n-Dateien (de/en) vor, keine fest codierten Strings gefunden.

Da dieser Job keine Oberfläche, keinen Assistenten und keine CLI-Hilfetexte für Endnutzer einführt (nur einen internen Admin-Hinweis in `vos-core recover`, der bereits dem Stil der bestehenden Hinweise folgt), entfällt die Prüfung von Assistent-Schritten, „Später“/„Jetzt nicht“ und UI-Zuständen für diese Runde; das gehört in die Review von Job 2.

Urteil: OK

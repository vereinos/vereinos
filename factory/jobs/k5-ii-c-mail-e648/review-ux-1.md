# UX-Review Runde 1
## Befunde
1. [niedrig] `locales/{de,en}.json` `admin.mail.preset.relay` – „Eigener Server/Relay“ ist Fachjargon für Laien → Beim nächsten Anfassen „Eigener Mailserver (Relay)“ / „Own mail server (relay)“; Inhalt aus der Spec bleibt.
2. [niedrig] `preset.freemail` – Zwei Klammern hintereinander („(GMX, web.de, …) (5 pro Minute, …)“) lesen sich holprig → Zahlen mit Gedankenstrich oder Komma abtrennen. Der Hinweis „Stand 2026, beim eigenen Anbieter prüfen.“ steht wie verlangt und ist verständlich.
3. [niedrig] `accounts.inviteDialog.mail.timedOut` – Der Text sagt, wo das Ergebnis steht, aber nicht, dass der Link trotzdem gilt → Zusatz „Link und QR-Code gelten trotzdem.“ (Link und QR bleiben sichtbar; die Hilfe sagt es schon.)
4. [niedrig] Einladungsdialog `retrying` – „VereinOS versucht es gleich erneut“ ohne Zeit ist ungenau, wenn `retry_at` fehlt oder schon vergangen ist → Bei fehlendem/vergangenem `retry_at` „in Kürze“ statt „gleich“ erwägen. Mit Zeitangabe („Neuer Versuch um {{time}}“) ist der Text gut.
5. [niedrig] `rundmail.abbestellen.admin.notFound` – „Dieses Mitglied liegt nicht in deinem Bereich“: Das Wort „Bereich“ kennen Abteilungsleitungen als „Abteilung“ → Wortwahl mit den Rollen-Texten abgleichen. Die Oberfläche zeigt den Knopf im Bereich ohnehin nur bei `editable`, der Fall ist selten.

## Bewertet ohne Befund
- Einladungsmail: Die Texte queued/retrying/revoked/interrupted/unknown sind klar, freundlich und sagen, was passiert ist. Fehlerfälle zeigen weiter „Gib den Link selbst weiter“ (außer bei `revoked`, dort sinnvoll). Link und QR bleiben immer sichtbar. `role=status/alert` und `aria-busy` vermeiden Vorlesen bei jeder Abfrage.
- Anhalten/Fortsetzen: Das Kennzeichen „Angehalten“, „Angehalten seit …, nach 30 Tagen bricht VereinOS die Rundmail ab“ und die Rückmeldungen sind verständlich. Anhalten braucht keine Rückfrage (Rückgängig über Fortsetzen). Die Hilfe erklärt den automatischen Abbruch und das Löschen von Betreff und Text. Der Assistentenpunkt ist vorhanden.
- Abbestellen durch die Verwaltung: Der Bestätigungstext entspricht der Spec. Die Fehlermeldung `notAdminSource` erklärt, wer es zurücknehmen kann. Die Doku trennt Abteilungs- und Vereinsrecht gut.
- Vorlagen: Die Vorlage steht vor den Zahlenfeldern, „Eigene Werte“ ist der Rückfall, Speichern wie gewohnt. Die Hilfe nennt Werte und Stand und rät, beim Anbieter zu prüfen.
- i18n: de und en sind inhaltlich deckungsgleich. Begriffe stimmen mit der Oberfläche überein („Rundmail“/„club mail“, „Prüfprotokoll“/„audit log“). Der Job hat keine CLI-Änderung.
- Zustände: leer, Fehler, ohne Recht (`forbidden`), 404 und Neustart (`unknown`) sind bedacht. „Ohne KI“ ist hier nicht betroffen.

Urteil: OK

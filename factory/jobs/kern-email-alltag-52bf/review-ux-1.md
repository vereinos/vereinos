# UX-Review Runde 1
Geprüft: Einladungsdialog (zwei Schritte, Ergebnis-Texte), Mailtext de/en (Golden), Gast-Link per mailto, Hilfe e-mail/gaeste, gegen spec.md.

Gut: Schalter standardmäßig an, Schritt entfällt ohne Postfach/Adresse (kein Mehrklick), Link/QR/Kopieren bleiben immer sichtbar, jede Fehlermeldung nennt den Weg („Gib den Link unten selbst weiter“), Fachfehler nur für `core.club.write`, Link zur Einrichtung nur mit Recht, Texte in de/en über i18n, Mailtext schlicht und ohne Jargon, mailto ohne Empfänger.

## Befunde
1. [niedrig] Dialog, `password_missing` bei Vorab-Abfrage – meldet `not_configured`, der Text sagt „nicht eingerichtet“ und der Link „einrichten“, obwohl das Postfach eingerichtet, nur das Passwort unlesbar ist → bei diesem Fall den Text „Passwort neu eintragen“ zeigen (Reason `password_missing` auch in der Abfrage zulassen).
2. [niedrig] Dialog, `no_address` – „Trag sie am Mitglied ein“ steht auf der Mitgliederseite selbst; unklar, wo. Ist das Feld E-Mail ausgeschaltet, hilft der Text nicht → „Trag sie oben bei den Angaben des Mitglieds ein“; bei ausgeschaltetem Feld Hinweis auf die Hilfe.
3. [niedrig] Dialog, `rate_limited` – „sehr viele Einladungen“ ohne Zeitangabe → „Bitte versuche es in einer Stunde wieder“.
4. [niedrig] Mailtext – Empfänger erfährt nicht, wer einlädt (bewusst laut Spec, Datensparsamkeit). Wirkt für ältere Mitglieder evtl. wie Phishing; Vereinsname und „Hallo,“ ohne Namen mildern es nur → in der Hilfe den Hinweis ergänzen, dass Mitglieder vorher informiert werden sollten.
5. [niedrig] Dialog, Wartezeit – Versand kann bis 45 s dauern; Text „Wird erstellt …“ nennt das Senden nicht → bei aktivem Schalter „Wird erstellt und gesendet …“.

Keine hohen oder mittleren Befunde. Zustände (leer, lädt, Fehler, ohne Recht, ohne Postfach, ältere Kern-Version) sind bedacht. CLI nicht betroffen.

Urteil: OK

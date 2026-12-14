# UX-Review Runde 1

## Befunde

CLI: Nicht betroffen (keine neuen CLI-Befehle oder -Ausgaben).

1. [niedrig] `apiary-form.tsx`, Hinweistext „Lädt Kartenbilder von {{host}} …“ – In den Browserprüfungs-Screenshots steht dort der Test-Host `tiles-test2345.localhost:8399`; das ist korrekt für den Testlauf, aber im echten Betrieb sollte geprüft werden, dass dort ein für Laien verständlicher Name steht (z. B. `tile.openstreetmap.org`), nicht nur ein Platzhalter. Aus dem Diff geht hervor, dass `host` aus der echten Kachel-URL kommt – passt, kein Änderungsbedarf, nur als Hinweis für die Abnahme mit echtem OSM-Host.
2. [niedrig] Reihenfolge der Knöpfe im Formular – „Meinen Standort übernehmen“ erscheint vor „Ort auf der Karte wählen“ (siehe Screenshot `mobile-hell/02`). Für die Zielgruppe (Handy, oft am Stand unterwegs) ist das sinnvoll: der schnellste Weg (GPS) kommt zuerst, das Nachjustieren per Karte danach. Keine Änderung nötig.
3. [niedrig] Fehlertexte bei Geolocation-Ablehnung/-Fehlschlag sind klar und sagen, was zu tun ist („… trage die Koordinaten von Hand ein“) – vorbildlich für ältere/seltene Nutzer. Kein Befund.

## Eindruck aus den Screenshots (Handy, hell)
- Platzhalter vor dem Laden zeigt nur den Knopf „Ort auf der Karte wählen“ – keine Karte, kein Kachel-Abruf vor Klick, wie gefordert.
- Nach Klick: Karte mit großen Zoom-Knöpfen (+/-) und Marker, gut mit dem Daumen bedienbar (≥48 px laut Build-Notiz); Ziehen des Markers und Tippen auf die Karte setzen die Koordinatenfelder, direkt darunter ein kurzer, verständlicher Erklärtext.
- „Ort entfernen“ ist sichtbar und eindeutig beschriftet, sobald ein Ort gesetzt ist.
- Stand-Seite: „Karte anzeigen“ unter den Koordinaten, nach Klick nur-lesende Karte mit Marker und sichtbarer Attribution (Leaflet | © OpenStreetMap-Mitwirkende) – Pflichtangaben vorhanden, Link funktioniert.
- Der Datenschutzhinweis direkt am Knopf ist kurz, konkret und verständlich: nennt Host, IP-Adresse und Kartenausschnitt, ohne Fachjargon. Für eine ehrenamtliche Zielgruppe gut nachvollziehbar.

## Texte/i18n
- de/en vollständig für alle neuen Strings (`apiary.map.*`), Ton passt zur Du-Form der übrigen Imkerei-Oberfläche (begründete Abweichung von der Spec-Formulierung „Ihre“, nachvollziehbar und konsistent).
- Fehlermeldungen (Geolocation abgelehnt/fehlgeschlagen, Karte nicht ladbar) sagen jeweils, was als Nächstes zu tun ist.

## Zustände
- Leer (keine Koordinaten): kein Kartenknopf, nur Felder – passt.
- Ohne Netz / `map: null`: kein Kartenknopf, Koordinaten bleiben sichtbar (laut Build-Notiz durch Vitest abgedeckt).
- Fehler beim Laden der Karte: eigener Hinweistext, Koordinatenfelder bleiben nutzbar.
- Ohne Rechte: Ortsetzen bleibt wie bisher an die Schreibrechte gebunden, keine neue Oberfläche für Leserechte nötig.
- Kein Assistent vorgesehen (Spec: „Kein Assistent“) – passt, daher keine „Später“/„Jetzt nicht“-Prüfung nötig.

Urteil: OK

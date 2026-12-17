# Oberfläche hinter dem Ingress

Der Browser erreicht die Oberfläche eines Moduls nur über den Ingress-Proxy des Kerns (`<id>-<zufall>.<kern-host>`). Was der Proxy an Anfragen und Antworten ändert und welche Grenzen gelten, steht in [Ingress](../docs/ingress.md). Für Modul-Autoren am wichtigsten:

- **Größe:** höchstens 10 MiB Body je Anfrage; große Dateien in Stücken von höchstens 4 MiB übertragen (wie der Chat).
- **Dauer:** Abbruch nach 30 Sekunden ohne ein Byte in beide Richtungen, spätestens nach 10 Minuten ([Zeitlimits](../docs/ingress.md#zeitlimits-und-störungen)).
- **Event-Streams** (`text/event-stream`): 60 Sekunden Leerlauf, höchstens 30 Minuten, 256 offene Streams je Modul. Höchstens alle 30 Sekunden eine Kommentarzeile `:` schicken, den Stream nach höchstens 25 Minuten selbst beenden und nur nach der Anmeldung öffnen ([Event-Streams](../docs/ingress.md#event-streams)).
- **Gleichzeitig:** höchstens 512 laufende Anfragen je Modul, Event-Streams eingeschlossen; darüber `503` mit `Retry-After: 5` ([Zeitlimits](../docs/ingress.md#zeitlimits-und-störungen)).
- **CSP:** Der Kern hängt an jede Antwort eine zweite `Content-Security-Policy` als Obergrenze; eine eigene CSP kann nur weiter einschränken. Bilder und Anfragen an fremde Adressen (Kartenkacheln, Adresssuche) gehen nur an die Ziele aus `browser_origins` im Manifest: höchstens 4, jeweils `https://<DNS-Name>[:Port]` ohne Pfad, `*`, IP-Adresse und `localhost`; jede Änderung braucht beim Update die Zustimmung der Verwaltung. Berichte (`report-uri`, `report-to`, `Report-To`, `NEL`) und `1xx`-Antworten wie `103 Early Hints` entfernt der Kern ([CSP der Modul-Seiten](../docs/ingress.md#csp-der-modul-seiten)).
- **Keine Service Worker:** Fremde Module dürfen vorerst keine Worker nutzen (`worker-src 'none'`); eine Anfrage nach einem Worker-Skript beantwortet der Kern selbst mit einem Skript, das den Worker abmeldet. Ausgenommen sind nur die Module `beitraege`, `finanzen`, `imkerei` und `spenden` des Projekts ([Service Worker](../docs/ingress.md#service-worker)).
- `/vos/*` ist von außen gesperrt ([Pflicht-Endpunkte](pflicht-endpunkte.md)), WebSockets gibt es nicht (`501`).

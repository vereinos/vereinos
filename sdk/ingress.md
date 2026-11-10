# Oberfläche hinter dem Ingress

Der Browser erreicht die Oberfläche eines Moduls nur über den Ingress-Proxy des Kerns (`<id>-<zufall>.<kern-host>`). Was der Proxy an Anfragen und Antworten ändert und welche Grenzen gelten, steht in [Ingress](../docs/ingress.md). Für Modul-Autoren am wichtigsten:

- **Größe:** höchstens 10 MiB Body je Anfrage; große Dateien in Stücken von höchstens 4 MiB übertragen (wie der Chat).
- **Dauer:** Abbruch nach 30 Sekunden ohne ein Byte in beide Richtungen, spätestens nach 10 Minuten ([Zeitlimits](../docs/ingress.md#zeitlimits-und-störungen)).
- **Event-Streams** (`text/event-stream`): 60 Sekunden Leerlauf, höchstens 30 Minuten, 256 offene Streams je Modul. Höchstens alle 30 Sekunden eine Kommentarzeile `:` schicken, den Stream nach höchstens 25 Minuten selbst beenden und nur nach der Anmeldung öffnen ([Event-Streams](../docs/ingress.md#event-streams)).
- **Gleichzeitig:** höchstens 512 laufende Anfragen je Modul, Event-Streams eingeschlossen; darüber `503` mit `Retry-After: 5` ([Zeitlimits](../docs/ingress.md#zeitlimits-und-störungen)).
- `/vos/*` ist von außen gesperrt ([Pflicht-Endpunkte](pflicht-endpunkte.md)), WebSockets gibt es nicht (`501`).

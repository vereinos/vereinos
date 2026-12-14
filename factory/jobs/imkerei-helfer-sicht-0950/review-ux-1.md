# UX-Review Runde 1

## Befunde
1. [niedrig] `apiary-list.tsx`/`apiary-detail.tsx` – „Stand von {{name}}“ und „Halterin/Halter: {{name}}“ erscheinen nur, wenn `ownerName` gesetzt ist; ohne Namen (z. B. Verzeichnis nicht frisch) fehlt jeder Hinweis darauf, dass der Stand trotzdem fremd ist. Das ist laut Spec gewollt (kein „Unbekannt“), für Helfer am Handy aber möglich verwirrend, wenn der Rollen-Badge die einzige Spur bleibt. Kein Handlungsbedarf, nur zur Kenntnis.
2. [niedrig] `treatment-lot-field.tsx` – Bei Fehler oder fehlendem Netz zeigt das Feld für Helfer stillschweigend Freitext ohne jeden Hinweis, warum keine Chargen-Auswahl erscheint. Spec fordert das explizit so (AK 6), daher kein Befund im eigentlichen Sinn, nur Hinweis: eine ehrenamtliche Helferin am Stand könnte sich fragen, warum mal ein Auswahlfeld da ist und mal nicht. Keine Änderung nötig, da Spec-konform und die Fehlermeldung „ohne sichtbaren Fehler“ ausdrücklich gewünscht ist.

Texte sind klar, kurz, ohne Fachjargon, konsistent in de/en, beide Locale-Dateien aktualisiert. Der Futtersorten-Link entfällt im Kopf von `/apiaries`, das Menü führt weiterhin zur Route; Browserprüfung bestätigt dies über alle Abläufe (80/80 grün, keine neuen Befunde bei axe/console/csp/overflow). Die Chargen-Auswahl für Helfer nutzt dieselbe `<select>`-Komponente wie bei der Halterin, ohne Lagerhinweis ("Im Lager"/"Keine offene Charge"), wie in der Spec gefordert – das vereinfacht die Oberfläche für Helfer korrekt. Kein Assistent vorgesehen (laut Spec auch nicht nötig), keine zusätzlichen Schritte, kein Doppel-Eingeben der Charge. Rollen-/Rechte-Zustände (OWNER/EDITOR/VIEWER, offline, Fehler) sind im Feld abgedeckt.

Urteil: OK

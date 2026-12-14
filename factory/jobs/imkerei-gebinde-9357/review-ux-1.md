# UX-Review Runde 1
## Befunde
Begriffe: „Gebinde“ (Handelsbegriff, Imker kennen ihn), „Stück“ für die Anzahl und „Lagerbehälter“ für das Charge-Feld sind stimmig und werden durchgehend verwendet (de, en, Druck, Rückverfolgung). „Hobbock“ und „Bär“ sind Imkersprache, die Beispiele im Hinweistext („Hobbock 1 oder Eimer blau“, „Eimer 12 kg“) helfen. Einführung mit „Später“/„Jetzt nicht“ bleibt, de/en haben dieselben Schlüssel, Bedienelemente haben Beschriftung.

1. [niedrig] pages/honey/jar-types.tsx – Die Einheit steht immer auf „g“. Wer „Eimer 12 kg“ anlegt, muss die Einheit umstellen; vergisst er das, sendet er 12 g und erhält eine Meldung. → Beim Wechsel der Gebindeart auf Eimer oder Hobbock die Einheit auf „kg“ vorbelegen (nur solange das Gewicht noch leer ist).
2. [niedrig] locales/de.json `honey.error.fillingOutOfStock` – „Stück dieser Abfüllung sind nicht mehr im Bestand“ klingt holprig. → „Ein Teil dieser Abfüllung ist nicht mehr im Bestand; löschen geht nicht mehr.“
3. [niedrig] locales/de.json `honey.jarType.fillWeightHint` – „auf ganze Gramm“ ist kleinteilig und bei kg-Eingabe („2,5“) irritierend. → „Von 10 g bis 40 kg.“ genügt.
4. [niedrig] pages/honey/jar-types.tsx – Beim Ändern eines schon benutzten Gebindes ist die Art änderbar, das Füllgewicht nicht; nur das Gewicht hat einen Hinweis. → Kurzer Hinweis, dass eine Änderung der Art auch schon abgefüllte Ware betrifft (Etikett, Anzeige).
5. [niedrig] Technisch gebliebene Schlüssel (`jars_one`, `jarType`) sind nur intern; für Nutzende ohne Wirkung. Kein Handlungsbedarf, nur Hinweis.

Zustände (leer, Fehler, ohne Rechte, offline) sind unverändert behandelt; leere Liste und „Noch kein Gebinde. Lege zuerst eins an.“ sind klar. Das Etikettenformat 105×74 für Eimer/Hobbock ist sinnvoll vorbelegt und bleibt änderbar. Keine Befunde „hoch“ oder „mittel“.

Urteil: OK

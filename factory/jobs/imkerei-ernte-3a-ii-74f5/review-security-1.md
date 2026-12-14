# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: Nur Oberfläche, kein Go-Code; Rechte und Rollen prüft weiter der Server (`/api/harvests`, README „Ernten“). Die Oberfläche blendet Schreibknöpfe für `VIEWER` bzw. ohne `imkerei.staende.schreiben` nur aus (AK 6 getestet). Der Stand-Filter `apiaryId` aus der URL geht nur als `x-apiary-id` an den Server, der autorisiert. Header-Injection ist ausgeschlossen, weil `fetch` CR/LF in Headern ablehnt.
- Pfade: Alle Harvest-IDs gehen über `id()` (encodiert) in `lib/api.ts`, Abfrageparameter über `URLSearchParams`. Interne Links (`/apiaries/${apiaryId}`, `/harvests/${harvestId}`) bleiben In-App-Routen ohne Open Redirect.
- Modulgrenzen: Aufrufe nur an `/api` des Moduls über das bestehende `request`; kein Zugriff auf Kern-Pakete, Docker oder fremde Daten.
- Eingaben/XSS: Sorte, Notiz, Volk-, Mittel- und Standnamen werden nur als React-Text gerendert; kein `dangerouslySetInnerHTML`, `innerHTML` oder `window.open`. `maxLength` steht an Sorte und Notiz, Zahlenfelder werden vor dem Senden geprüft; die verbindliche Prüfung macht der Server.
- Fehlermeldungen: `harvestErrorKey` nutzt die Servermeldung nur zum Abgleich mit festen Texten und zeigt sie nie an (`harvest-error.tsx`).
- Geheimnisse: keine Schlüssel, Tokens oder Zufallsquellen im Diff; `module-images.json` entfernt nur den `imkerei`-Pin.
- DSGVO: Es gibt keine neuen Datenarten. Ernten landen nicht in IndexedDB, Schnappschüssen oder `lib/save.ts`, und der Query-Cache wird nicht gespeichert. „Jetzt nicht“ hält nur Ernte-IDs im Speicher des Tabs. Es gibt keine `console`-Ausgaben. Das Notizfeld trägt den Hinweis „Bitte keine Personen nennen.“ Export und Löschung deckt das Backend aus 3a-i ab, unverändert.
- Lieferkette: keine neuen Abhängigkeiten (kein `package.json`/`go.mod` im Diff).
- Härtung: CSP ist unverändert. Der Browsercheck läuft laut Build mit Exit 0 (CSP, Konsole). Container und Header sind nicht berührt.
- Tests: `vitest run src/harvest.test.tsx src/lib/harvests.test.ts`: 85/85 grün.

Urteil: OK

# UX-Review Runde 1

## Befunde

Geprüft: `place-search.tsx`, `lib/geocoder.ts`, `api/hooks.ts`, Texte (de/en), README, Browserbericht `.cache/browsercheck/20261103T154433Z` (Screenshot der Adresssuche online, mobil/hell/dunkel/desktop, 0 Befunde in allen vier Projekten für `imkerei/karte`).

Keine Befunde mit Schwere „hoch“ oder „mittel“. Die Umsetzung folgt dem Vorbild der Kartenkacheln (2h-i) konsequent und passt gut zu Ehrenamtlichen am Handy:

- Knopf „Adresse online suchen“ ist zweitrangig (outlined) und klar von „Suchen“ (Ortsindex) abgesetzt; Hinweistext mit Host steht immer sichtbar darüber, auch vor dem ersten Klick (Screenshot bestätigt).
- Kein automatischer Online-Aufruf: Tippen und die Index-Suche lösen nichts aus; bei „Keine Orte gefunden“ verweist der Text freundlich auf den Online-Knopf, statt selbst nachzufragen (`apiary.map.search.noneOnline`, de/en).
- Fehlertext „Die Adresssuche hat nicht geklappt. Versuche es gleich noch einmal oder wähle den Ort direkt auf der Karte.“ sagt konkret, was zu tun ist.
- Namensnennung (OpenStreetMap-Mitwirkende, ODbL, Nominatim) mit Link direkt unter der Trefferliste, `rel="noopener noreferrer"`.
- Zustände bedacht: ohne `me.geocoder` kein Knopf (z. B. `off` oder Karte `off`), Sperre während/kurz nach einer Anfrage über `aria-disabled` (Fokus bleibt erreichbar, Screenreader liest weiterhin), eigene `aria-live`-Zeile für Trefferzahl/Fehler getrennt von der Index-Suche.
- Alle neuen Texte über i18n, de und en vorhanden und sachlich konsistent mit dem bestehenden Wortschatz („Ort“, „Suchen“ vs. „Adresse online suchen“ klar unterschieden).

## Kleinanmerkungen (niedrig, kein Änderungsbedarf)

1. [niedrig] `place-search.tsx` – Die Trefferliste zeigt `display_name` unverändert von Nominatim (z. B. „Waldweg, Kaßberg, Chemnitz, Sachsen, 09112, Deutschland“), ein langer, technisch anmutender Rohtext. Spec verlangt genau das (reiner Text, keine eigene Aufbereitung); für Vorstände ohne Ortskenntnis bleibt der erste Teil (Straße, Ort) meist ausreichend lesbar, da er vorne steht. Kein Änderungsbedarf, nur als Beobachtung für eine spätere Zusammenfassung vermerkt.
2. [niedrig] `report.md` des Browserberichts listet nur 3 der getesteten Abläufe (`am-stand`, `bearbeiten-offline`, `behandlungen`), der Ablauf `imkerei/karte` mit der neuen Adresssuche fehlt in der Tabelle, obwohl `report.json` ihn mit 0 Befunden in allen vier Projekten enthält. Das ist ein Darstellungsproblem des Berichts, nicht der Oberfläche selbst – für diese Runde ohne Auswirkung auf die Nutzer, aber als Hinweis an die Bauphase/Prüfung wert (Report-Tabelle scheint nicht alle Abläufe aufzulisten).

Urteil: OK

# Spenden: Vereinsname aus dem Kern vorbelegen, Hinweis bei Abweichung

## Ziel
Wer Spenden einrichtet, tippt den Vereinsnamen bisher ein zweites Mal ein, obwohl der Kern ihn kennt. Danach steht der Name beim ersten Einrichten schon im Feld. Weicht der gespeicherte Name später vom Kern ab, zeigt die Seite einen dezenten Hinweis. Der Name auf der Zuwendungsbestätigung bleibt eine bewusste Eingabe im Modul und wird nie automatisch überschrieben.

## Umfang
- **Kern-Abruf** `modules/spenden/internal/coredir/club.go`: `(*Client).ClubName(ctx) string` nach dem Vorbild `modules/finanzen/internal/coredir/club.go` (Stand nach F11): `GET /api/v1/module/club` (vos-club.v1), Zeitlimit 2 s, Cache mit `If-None-Match`, höchstens ein Abruf gleichzeitig (`fetching` per `defer` zurücksetzen), Pause nach Fehler ab Ende des Abrufs, Warnung höchstens alle 10 min. `404` (Kern älter als K-S2) gilt wie „kein Name“: nur Debug-Log, erneuter Versuch erst nach der Cache-Dauer. Abbruch durch den Aufrufer setzt keine Pause. Eigene Konstanten (`ClubMaxAge`, `ClubRetryAfter` …), denn `RetryAfter` hat im Spenden-`coredir` schon eine andere Bedeutung. Der Name kommt nie ins Log.
- **Fake-Kern** `modules/spenden/internal/fakecore`: Route `/api/v1/module/club` mit Setzern für Name, 404, Status und Rumpf (wie bei finanzen).
- **Endpunkt** `GET /api/settings/core-club`, Recht `spenden.einrichten`. Antwort immer `200 {"name": "<Name>"}` oder `{"name": null}`, wenn der Kern keinen Namen hat, nicht antwortet, `404` gibt oder nicht verdrahtet ist. Getrennt von `GET /api/settings`, damit die Einstellungen nie auf den Kern warten.
- **Oberfläche** `web/spenden`: Hook `useCoreClub()` (eigener Query-Key, keine Wiederholung bei Fehler, Fehler zählt wie `null`). Zwei Stellen:
  - *Vorbelegung* im Assistenten, Schritt „club“ (`pages/setup.tsx`): Nur wenn `settings.club_name === null` (nie gespeichert) und das Entwurfsfeld noch leer ist, wird der Kern-Name in den Entwurf übernommen, auch wenn er erst nach dem Laden eintrifft. Unter dem Feld steht dann der Hinweis „vorbelegt“ (siehe Mensch-Prüfpunkte). Gespeichert wird erst mit „Weiter“ wie bisher.
  - *Abweichung* in `ClubFields` (`pages/settings.tsx`, damit Einstellungen und Assistent ihn zeigen): Ist ein Name gespeichert, liefert der Kern einen nicht leeren Namen und unterscheiden sich beide nach `trim()` (exakter Vergleich), steht ein dezenter Hinweis mit dem Kern-Namen am Feld. Kein Knopf, keine Änderung am Entwurf.
- i18n-Schlüssel in `web/spenden/src/locales/de.json` und `en.json`. Kurzer Absatz in `docs/konzept-spenden.md` (Vereinsdaten), Version `modules/spenden/module.json` 2026.11.14 → 2026.11.15.
- Annahmen: kein neues Recht, keine Migration, kein neuer Eintrag unter `permissions` (die Route braucht keine Berechtigung). Der Kern-Name ist höchstens 100 Zeichen, das Spenden-Limit 200, also passt er immer ins Feld.

## Nicht im Umfang
- Modul beitraege: dort gibt es keinen Vereinsnamen, nur den SEPA-Gläubigernamen (`store/creditor.go`, max. 70 Zeichen, Kontoinhaber). Der ist fachlich etwas anderes und wird nicht vorbelegt.
- Automatisches Übernehmen oder Überschreiben, Knopf „Kern-Namen übernehmen“, Abgleich von Anschrift oder Steuerdaten.
- Speichern des Kern-Namens im Modul (Architektur: kein dauerhaftes Speichern).

## Akzeptanzkriterien
1. Go-Test `coredir`, tabellengetrieben gegen den Fake-Kern: `200` liefert den Namen. `""`, `404`, `500`, ein Rumpf außerhalb des Vertrags und ein Zeitlimit liefern `""`. Nach `404` und nach einem Fehler gibt es bis zum Ablauf der Pause keinen weiteren Abruf (Zähler im Fake-Kern), und die Pause beginnt erst am Ende des Abrufs (Uhr im Test). Parallele Aufrufe lösen nur einen Abruf aus (`-race`). Kein Log enthält den Namen.
2. API-Test: `GET /api/settings/core-club` liefert ohne `spenden.einrichten` `403`. Mit dem Recht kommt `200` und der Name, bei Kern `404`/`503`/ohne Directory `200 {"name":null}`. `GET /api/settings` ruft den Kern-Namen nicht ab.
3. vitest Assistent: Mit `club_name: null` und Kern-Name „TSV Muster e. V.“ steht der Name im Feld, der Hinweis „vorbelegt“ ist sichtbar, und „Weiter“ sendet ihn per `PUT /api/settings`. Hat der Nutzer vor Eintreffen der Antwort schon getippt, bleibt seine Eingabe.
4. vitest: Bei gespeichertem Namen wird nie vorbelegt, auch wenn das Feld geleert wird. Bei Kern-Antwort `null`, Netzfehler oder hängender Anfrage bleibt das Feld leer, es erscheinen weder Fehler noch Hinweis, und Assistent und Einstellungen sind voll bedienbar.
5. vitest Einstellungen: Gespeicherter Name ≠ Kern-Name → Abweichungshinweis mit Kern-Namen, Feld unverändert. Gleich (nach `trim`) oder Kern `null` → kein Hinweis.
6. `./scripts/check` grün (inkl. i18n-Vollständigkeit de/en, keine festen Farben). `./scripts/browsercheck` für spenden ohne neue Befunde (360 px, hell/dunkel, axe). Version 2026.11.15.

## Sicherheit & Datenschutz
- Der Vereinsname ist öffentlich und nicht personenbezogen. Trotzdem steht er nicht im Log (Konvention wie finanzen).
- Endpunkt nur mit `spenden.einrichten`, wie das Schreiben der Vereinsdaten. Kein neues Recht. Modulgrenze: nur Rückweg-Route über HTTP, kein Import von Kern-Paketen.
- Rechtlich: Der gedruckte Name muss dem Freistellungsbescheid entsprechen. Darum gibt es nur eine Vorbelegung, die der Mensch bestätigt, und einen Hinweis. Die Daten des Moduls ändern sich nie ohne Eingabe.
- Ausfall des Kerns blockiert nichts: getrennter Endpunkt, 2 s Zeitlimit, immer `200`.

## Bedienung
- Der Assistent behält „Später“/„Jetzt nicht“ unverändert. Hinweise stehen als Hilfstext am Feld (Material-3-Tokens, kein Alert, kein Fehlerton), mit `aria-describedby` am Feld.

## Mensch-Prüfpunkte
- Hinweis Vorbelegung, empfohlen: de „Aus der Vereinsverwaltung übernommen. Bitte mit dem Freistellungsbescheid abgleichen, so wird er auf Zuwendungsbestätigungen gedruckt.“ / en „Taken from the club settings. Please check it against your tax exemption notice; receipts print it exactly like this.“
  Alternative: de „Vorschlag aus der Vereinsverwaltung, bitte prüfen.“ / en „Suggested from the club settings, please check.“
- Hinweis Abweichung, empfohlen: de „In der Vereinsverwaltung heißt der Verein „{{name}}“. Auf Zuwendungsbestätigungen steht der Name hier, er muss zum Freistellungsbescheid passen.“ / en „The club settings call the club “{{name}}”. Receipts use the name entered here, and it must match the tax exemption notice.“
  Alternative: de „Weicht ab vom Namen in der Vereinsverwaltung: „{{name}}“.“ / en „Differs from the name in the club settings: “{{name}}”.“

## Vorbild
- finanzen `coredir/club.go` (Abruf, fail-soft, 404 wie fehlender Name) und Home Assistant Onboarding (Vorschlag aus vorhandenen Daten, Mensch bestätigt).

## Später
- Backlog-Zeile: „Beiträge: SEPA-Gläubigername beim ersten Einrichten aus GET /api/v1/module/club vorbelegen (auf 70 Zeichen und SEPA-Zeichensatz prüfen, sonst nicht vorbelegen), Hinweis bei Abweichung“.
- Knopf „Namen aus der Vereinsverwaltung übernehmen“ im Abweichungshinweis (nur in den Entwurf, nicht speichern).

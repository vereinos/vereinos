# Beiträge: Gläubigername aus dem Kern vorbelegen, Hinweis bei Abweichung

## Ziel
Wer Beiträge einrichtet, tippt im Schritt „Gläubiger“ den Vereinsnamen ein zweites Mal ein, obwohl der Kern ihn kennt. Danach steht er beim ersten Einrichten schon im Feld, aber nur, wenn er unverändert in die SEPA-Lastschriftdatei passt. Weicht der gespeicherte Gläubigername später vom Kern ab, zeigt die Seite einen Hinweis. Gespeichert wird nur, was der Mensch bestätigt.

## Umfang
- **Kern-Abruf** `modules/beitraege/internal/coredir/club.go`: `(*Client).ClubName(ctx) string` als Kopie von `modules/spenden/internal/coredir/club.go` (Zeitlimit 2 s, `If-None-Match`, ein Abruf gleichzeitig, Pause nach Fehler ab Ende des Abrufs, `404` wie „kein Name“ nur mit Debug-Log, Warnung höchstens alle 10 min, Name nie im Log). Eigene `Club…`-Konstanten, denn `RetryAfter` ist in beitraege schon belegt. `Directory`-Interface in `internal/api/server.go` um `ClubName` erweitern, Test-Fakes anpassen.
- **Fake-Kern** `internal/fakecore`: Route `/api/v1/module/club` mit Setzern für Name, 404, Status und Rumpf (wie spenden).
- **SEPA-Prüfung** (vorhandene Regeln, keine neue Zeichenliste): Heute prüft das Modul den Namen beim Speichern nur mit `store.validText(name, MaxCreditorNameLen)` (1–70 Zeichen, keine Steuerzeichen) und wandelt ihn erst beim Erzeugen der Datei mit `sepa.Text` um (Zeichensatz `sepa.IsBasicLatin`, Umlaute über `replacements`, alles andere wird `.`, Kürzung auf 70). Neu in `internal/sepa/translit.go`: `Fits(s string, max int) bool` = jedes Zeichen außer Leerraum ist `IsBasicLatin` oder steht in `replacements`, und `sepa.Text(s, ∞)` ist höchstens `max` Zeichen lang. „Passt“ heißt: `validText(name, 70)` **und** `sepa.Fits(name, sepa.MaxNameLen)`. So wird nichts zu `.` und nichts abgeschnitten (Annahme, siehe Mensch-Prüfpunkt 1). Dafür `store.ValidCreditorName(s) bool` exportieren (ruft `validText`).
- **Endpunkt** `GET /api/settings/core-club`, Recht `beitraege.einrichten`. Antwort immer `200 {"name": "<Name>"|null, "fits": bool}`. `fits` wird im Server berechnet, `false` bei `name: null`. `null` heißt: Kern hat keinen Namen, antwortet nicht, gibt `404` oder ist nicht verdrahtet. Der Endpunkt ist von `GET /api/settings` getrennt, damit die Einrichtung nie auf den Kern wartet.
- **Oberfläche** `web/beitraege`: Hook `useCoreClub(enabled)` in `api/hooks.ts` (eigener Query-Key, keine Wiederholung, Fehler zählt wie `null`). In `CreditorStep` (`pages/setup.tsx`):
  - *Vorbelegung*: Nur wenn `settings.creditor === null`, das Formular offen ist, das Namensfeld leer ist und `fits` gilt, kommt der Kern-Name in den Entwurf, auch wenn er erst nach dem Laden eintrifft. Unter dem Feld steht dann der Hinweis „vorbelegt“. Gespeichert wird wie bisher mit „Weiter“ (PUT `/api/settings/creditor`).
  - *Abweichung*: Ist ein Gläubiger gespeichert und unterscheidet sich der Kern-Name exakt vom gespeicherten Namen (nach `trim()`, kein Normalisieren), steht ein Hinweis mit dem Kern-Namen bei der gespeicherten Ansicht. Wenn `fits` gilt, gibt es dazu den Knopf „Übernehmen“: Er öffnet das Formular wie „Ändern“, setzt den Kern-Namen in den Entwurf und speichert nichts. Die IBAN muss wie beim Ändern neu eingegeben werden. Gilt `fits` nicht, erscheint der Hinweis mit Begründung und ohne Knopf (siehe Mensch-Prüfpunkt 2).
- i18n-Schlüssel in `web/beitraege/src/locales/de.json` und `en.json`. In `docs/hilfe/de/beitraege.md` und `docs/hilfe/en/beitraege.md` einen Satz bei Schritt (3) ergänzen. Version `modules/beitraege/module.json` von 2026.11.18 auf 2026.11.19.
- Annahmen: kein neues Recht, keine Migration, kein Eintrag unter `permissions` (die Club-Route braucht keinen, wie bei spenden). Der Kern-Name wird nicht gespeichert.

## Nicht im Umfang
- Automatisches Überschreiben, Übernehmen der Anschrift, eine Prüfung des Gläubigernamens auf den SEPA-Zeichensatz beim Speichern (die Umwandlung in der Datei bleibt, wie sie ist).
- Kürzen oder Umschreiben eines zu langen Kern-Namens als Vorschlag.

## Akzeptanzkriterien
1. Go-Test `coredir`, tabellengetrieben gegen den Fake-Kern, wie bei spenden: `200` liefert den Namen. `""`, `404`, `500`, ein Rumpf außerhalb des Vertrags und ein Zeitlimit liefern `""`. Die Pausen werden eingehalten (Zähler im Fake-Kern, Uhr im Test). Parallele Aufrufe lösen nur einen Abruf aus (`-race`). Kein Log enthält den Namen.
2. Go-Test `sepa.Fits` und Endpunkt, tabellengetrieben: „TSV Muster e. V.“ und „Sportfreunde Köln“ ergeben `fits: true`. 71 Zeichen, „Verein ★“, ein Name aus 70 Zeichen mit Umlauten, der umgewandelt länger als 70 wird, und ein Name mit Steuerzeichen ergeben `fits: false`, der Name kommt trotzdem mit. Ohne `beitraege.einrichten` antwortet der Endpunkt mit `403`. Bei Kern `404`/`503` oder ohne Directory kommt `200 {"name":null,"fits":false}`. `GET /api/settings` ruft den Kern nicht ab.
3. vitest Assistent: Ohne Gläubiger und mit `fits: true` steht der Name im Feld, der Hinweis „vorbelegt“ ist sichtbar, und „Weiter“ sendet ihn per PUT. Hat der Nutzer schon getippt, bleibt seine Eingabe. Mit `fits: false`, `null`, Netzfehler oder hängender Anfrage bleibt das Feld leer, es erscheint kein Hinweis, und der Schritt bleibt voll bedienbar.
4. vitest gespeicherter Gläubiger: Weicht der Name ab und gilt `fits`, erscheinen Hinweis und „Übernehmen“. Der Knopf öffnet das Formular mit Kern-Name, gespeicherter Anschrift, Gläubiger-ID und leerer IBAN und sendet keinen Request. Gilt `fits` nicht, erscheint der Hinweis mit Begründung und ohne Knopf. Gleicher Name oder Kern `null`: kein Hinweis. Mit gespeichertem Gläubiger wird nie vorbelegt.
5. `./scripts/check` ist grün (i18n de/en vollständig, keine festen Farben). `./scripts/browsercheck --module beitraege` bringt keine neuen Befunde (360 px, hell/dunkel, axe). Version 2026.11.19.

## Sicherheit & Datenschutz
- Der Vereinsname ist öffentlich und nicht personenbezogen. Trotzdem steht er nicht im Log.
- Der Endpunkt braucht `beitraege.einrichten`, wie das Schreiben des Gläubigers. Modulgrenze: nur die Rückweg-Route über HTTP (`sdk`-Vertrag vos-club.v1), kein Import von Kern-Paketen.
- Der Gläubigername steht in Lastschriftdateien und auf Mandaten. Darum gibt es nur Vorschläge, die der Mensch bestätigt, und keine Vorbelegung, die die Datei verändern würde. Fällt der Kern aus, blockiert das nichts: 2 s Zeitlimit, immer `200`, „nicht vorbelegen“.

## Bedienung
- „Später“/„Jetzt nicht“ des Assistenten bleiben unverändert. Hinweise stehen als Hilfstext am Feld bzw. unter dem Namen (Material-3-Tokens, kein Fehlerton), am Feld per `aria-describedby`. Alle Texte laufen über i18n.

## Mensch-Prüfpunkte
1. **Was heißt „SEPA-Zeichensatz“?** Das Modul hat heute keine Zeichensatz-Prüfung beim Speichern, nur die Umwandlung in der Datei. Option A (empfohlen): Der Name passt, wenn ihn `sepa.Text` verlustfrei umwandelt (Umlaute als ae/oe/ue, kein `.`, nicht gekürzt). „Sportfreunde Köln“ wird dann vorbelegt. Option B: nur Zeichen nach `IsBasicLatin`. Dann wird jeder Name mit Umlaut oder „&“ nicht vorbelegt, und das betrifft viele deutsche Vereine.
2. **Abweichung bei nicht passendem Kern-Namen.** Option A (empfohlen): Der Hinweis erscheint ohne „Übernehmen“ und nennt den Grund: Ein Knopf würde einen Namen vorschlagen, den die Datei verändern müsste, und die Abweichung soll trotzdem sichtbar sein. Nachteil: Der Hinweis bleibt dauerhaft stehen. Option B: kein Hinweis.
   Texte, empfohlen: Vorbelegt de „Aus der Vereinsverwaltung übernommen. Bitte prüfen: So steht er auf Mandaten und in Lastschriftdateien.“ / en „Taken from the club settings. Please check: mandates and direct debit files use it like this.“ Abweichung de „In der Vereinsverwaltung heißt der Verein „{{name}}“.“ / en „The club settings call the club “{{name}}”.“ Zusatz ohne Knopf de „Der Name ist länger als 70 Zeichen oder enthält Zeichen, die Lastschriftdateien nicht kennen, darum wird er nicht angeboten.“ / en „The name is longer than 70 characters or has characters direct debit files do not allow, so it is not offered.“

## Vorbild
- Job vereinsname-vorbelegen-6b87 (spenden, Commit aaed097c): Abruf, Endpunkt, Hook, Hinweise. Home Assistant Onboarding: Vorschlag aus vorhandenen Daten, der Mensch bestätigt.

## Später
- Prüfung auf den SEPA-Zeichensatz schon beim Speichern des Gläubigernamens, mit Vorschau, was in der Datei steht.

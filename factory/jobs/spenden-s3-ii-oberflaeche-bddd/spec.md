# Spenden S3-ii: Sachspende in der Oberfläche erfassen und bestätigen

## Ziel
Seit S3-i kann das Backend Sachspenden aus dem Privatvermögen speichern und nach dem Sachmuster bestätigen. Die Kassenwartin kommt in `web/spenden` aber nicht heran: Der Erfassungsdialog kennt nur Geld, die Liste zeigt die Art nicht, und Nachweis, Sammelbestätigung und Ausstellen schicken Sachspenden ins Leere (`400`/`409`). Danach erfasst sie eine Sachspende im gewohnten Dialog. Die typischen Haftungsfehler (Betriebsvermögen, Wert über dem Kaufpreis, Zeit/Nutzung, keine Wertunterlagen) zeigt der Dialog an, bevor sie gespeichert werden. Die Einzelbestätigung stellt sie über den vorhandenen Ausstell-Dialog aus.

## Umfang
**Vorschlag: gestuftes Formular statt Assistent.** Erfassen ist ein einziger, unveränderlicher Vorgang im bestehenden `DonationDialog` (die R11-Fragen stehen schon dort). „Später“ hieße, einen Entwurf mit Freitexten aufzubewahren, die Art. 9 berühren können (etwa „Pflegebett“), und zwar im Browser oder per Migration im Backend. „Jetzt nicht“ ergibt bei einer Erfassung keinen Sinn. Die Regel „Assistenten haben Später/Jetzt nicht“ (Architektur Abschnitt 7) gilt für einführende Prozess-Assistenten wie `/setup`, nicht für Eingabedialoge. Deshalb gibt es wie bei allen Dialogen „Abbrechen“. Die Einrichtung bleibt unverändert. [Annahme, Maintainer bestätigt beim Review]

- **`components/donation-dialog.tsx`**: Die erste Frage ist „Art der Zuwendung“ (Radiogruppe Geld/Sache, ohne Vorauswahl, als Pflichtangabe). Bei **Geld** bleibt alles wie heute. Bei **Sache** erscheinen die Abschnitte der Reihe nach, ausgeblendete Felder werden nicht gesendet:
  1. Herkunft: Ja/Nein „Stammt die Sache aus einem Betriebsvermögen?“. Bei Ja erscheint der Hinweis (tertiär), dass das Modul diese Sache erfasst, aber nicht bestätigt; dazu der Rat, die Steuerberatung zu fragen, und der Satz, dass der Entnahmewert später unterstützt wird.
  2. Pflicht-Ankreuzfeld „Es ist eine Sache – keine Zeit und keine Nutzung“ (`not_service`). Darunter steht der Hinweis „Zeit und Nutzungen (Arbeitsstunden, überlassene Räume, Fahrzeuge) sind keine Spende; Aufwandsspenden kommen später.“
  3. Bezeichnung (≤ 300), Alter (≤ 50), Zustand (≤ 100), dazu Tag und Spender wie bei Geld.
  4. Ja/Nein „Weniger als ein Jahr im Besitz?“. Bei Ja wird der Kaufpreis (Euro) Pflicht, und eine Warnung (tertiär) erklärt, dass der Wert den Kaufpreis nicht übersteigen darf. Liegt der Wert darüber, prüft das schon das Formular (Fehler am Wertfeld), noch vor dem Server.
  5. „Wert (Euro)“ statt „Betrag“ (`amount_cents`); keine Zahlungsart (das Feld `method` wird nicht gesendet, der Server speichert `OTHER`).
  6. Wertgrundlage (Select: Rechnung, Vergleichspreise, Gutachten, Sonstiges), Notiz zur Wertermittlung (≤ 200, Pflicht bei Sonstiges), Ja/Nein „Liegen Unterlagen zur Wertermittlung vor?“. Bei Nein erscheint der Hinweis „ohne Unterlagen keine Bestätigung“.
  7. Zweckbindung, Gegenleistung und Pflichtzahlung (R11) wie bei Geld.
  Serverfehler mit `field` (`in_kind.*`, `amount_cents`) erscheinen am passenden Feld, und der Fokus springt zum ersten Fehler.
- **`types.ts`/`lib/limits.ts`**: `Donation.kind` wird `'MONEY' | 'IN_KIND'`, dazu `in_kind` (Typ `InKind`, `null` bei Geld oder fehlendem Schlüssel) und `DonationInput` als Union Geld/Sache. `NOTICES` bekommt `in_kind_business_assets` und `in_kind_valuation_missing`. In `LIMITS` kommen die neuen Längen hinzu.
- **`lib/receipts.ts`**: `canProve` und `openYears` nehmen nur `MONEY`. Damit bieten „Vereinfachter Nachweis“, die Sammelbestätigung beim Spender und der Ersatz im Jahresmodus keine Sachspenden an. Den Massenlauf filtert schon der Server.
- **`components/issue-dialog.tsx`**: Für eine Sachspende (einzeln oder als Ersatz) sendet der Dialog `kind: "SINGLE_IN_KIND"` und zeigt den Titel „Bestätigung über Sachzuwendung“. Im Text stehen Wert und Bezeichnung.
- **`components/donation-list.tsx`** (Tabelle und Karten 360 px): Bei einer Sachspende zeigt die Spalte bzw. Zeile die Art „Sache“ samt Bezeichnung (gekürzt, `break-words`) statt der Zahlungsart. Ist `in_kind` `null`, steht dort „Angaben gesperrt“. Die Badges zu beiden neuen Hinweisen kommen dazu.
- **i18n (de + en, `locales/*.json`, `lib/errors.ts`)**: Alle neuen Texte. `value_above_cost` und `not_money` (S3-i-Kleinkram) kommen in `ERROR_CODES`/`RECEIPT_CODES` und in die README-Tabelle, wortgleich (wie die vorhandenen Tests es verlangen). `notice.*` und `donations.state.notice.*` kommen für beide Hinweise dazu.
- **Fake-Server (`test/fake-server.ts`)**: `IN_KIND` mit denselben Regeln wie im README (S3-i).
- **Hilfe**: neu `docs/hilfe/{de,en}/spenden-sachspende.md` (≤ 60 Zeilen). Der Dialog verlinkt sie mit `HelpLink`, `spenden-bestaetigungen.md` bekommt einen Satz mit Link.
- **Browserprüfung**: Der neue Ablauf `web/e2e/flows/spenden/sachspende.spec.ts` erfasst eine Sachspende, stellt die Bestätigung aus (360 px und Desktop, hell/dunkel, axe). `./scripts/browsercheck --module spenden` ist grün.
- `modules/spenden/module.json` Version `2026.11.11`. Kein Go-Code, keine Migration.

## Nicht im Umfang
Backend-Änderungen und Migration (S5 läuft parallel mit 2026.11.12/0008 und wird nicht berührt). Ebenfalls nicht: Entwurf speichern, Betriebsvermögen mit Entnahmewert (E7), Belegdateien (E6), Sachspenden in Auswertungen/CSV (S4b), Aufwandsspenden (S6), Prüfung des Sachmuster-Wortlauts gegen 034123, CSV-Import von Sachspenden.

## Akzeptanzkriterien
1. `./scripts/check` grün (Typen, vitest, i18n-Vollständigkeit, keine festen Farben). `git diff main -- modules/spenden/internal` ist leer.
2. Ohne gewählte Art lässt sich nicht speichern (Fehler an der Radiogruppe). Die Geld-Erfassung sendet denselben Body wie vor diesem Job (bestehende Tests unverändert grün).
3. Bei Sache und leeren Pflichtfeldern zeigt der Dialog an Bezeichnung, Alter, Zustand, Wertgrundlage, den drei Ja/Nein-Fragen und `not_service` je einen Fehler, und der Fokus liegt auf dem ersten (vitest).
4. Bei „weniger als ein Jahr“ ist der Kaufpreis Pflicht, und die Warnung ist sichtbar. Ein Wert über dem Kaufpreis wird nicht gesendet (Fehler am Wertfeld). Antwortet der Server `400 value_above_cost`, steht der Text am Wertfeld (vitest mit Fake-Server).
5. Bei Betriebsvermögen = Ja bzw. Unterlagen = Nein sind die Hinweise sichtbar. Nach dem Speichern sagt die Meldung `notice.in_kind_*`, die Liste zeigt das passende Badge, und „Bestätigung ausstellen“ fehlt.
6. Der gesendete Body für Sache enthält `kind: "IN_KIND"`, `in_kind` vollständig und kein `method`. Bei Wertgrundlage ≠ Sonstiges und leerer Notiz fehlt `valuation_note` (vitest prüft den Body).
7. In der Liste (Tabelle und Karte) und auf der Spender-Seite steht bei Sachspenden „Sache“ mit Bezeichnung. Ist `in_kind` `null`, steht dort „Angaben gesperrt“, und nichts stürzt ab.
8. Für eine Sachspende gibt es kein „Vereinfachter Nachweis“. Die Jahresauswahl der Sammelbestätigung enthält kein Jahr, das nur Sachspenden hat. Der Ersatz im Jahresmodus nimmt keine Sachspenden (vitest). `409 not_money` hat einen eigenen Text.
9. Ausstellen einer Sachspende sendet bei Vorschau und Ausstellen `kind: "SINGLE_IN_KIND"`, auch als Ersatz einer widerrufenen Sachbestätigung. Bei Geld bleibt der Body ohne `kind` (vitest).
10. i18n-Test: Jeder neue Schlüssel existiert in de und en. Die Texte zu `value_above_cost` und `not_money` stimmen wortgleich mit der README-Tabelle überein.
11. Die Hilfeseiten de/en haben je ≤ 60 Zeilen, und der Link im Dialog zeigt auf `/hilfe/spenden-sachspende`.
12. `./scripts/browsercheck --module spenden --flow sachspende` endet mit Exit 0 (360 px/Desktop, hell/dunkel, CSP, Konsole, axe ohne Verstöße).

## Sicherheit & Datenschutz
Rechte bleiben serverseitig. Erfassen erfordert `spenden.verwalten`, Ausstellen `spenden.bestaetigen`, und die Oberfläche blendet die Knöpfe danach aus, wie bisher. Die Sachangaben sind personenbezogen und können Art. 9 berühren. Sie liegen nur im Zustand des Dialogs und im Query-Cache. Es gibt kein `localStorage`, keinen Entwurf und keine Ausgabe in Konsole oder Logs; der Service Worker cacht keine API-Antworten (bestehender Test). Frist und Löschung regelt das Backend (S3-i), und es entsteht keine neue Datenart. Die Modulgrenze bleibt gewahrt, weil nur die Modul-API aufgerufen wird.

## Bedienung
Gestuftes Formular im bestehenden Dialog (Begründung unter Umfang), mobil zuerst (360 px, einspaltig, Ziele ≥ 48 px). Hinweise und Warnungen nutzen Material-3-Tokens (`tertiary-container`, `error`) und sind mit `aria-describedby` an ihre Frage gebunden. Alle Texte laufen über i18n (de + en) und sprechen die Nutzerin mit „du“, wie die vorhandenen Texte. Den Dialog kann man jederzeit mit „Abbrechen“ verlassen; dabei wird nichts gespeichert.

## Vorbild
OpenJVerein (Sachspende: Bezeichnung, Herkunft, Unterlagen zur Wertermittlung als Ankreuzzeilen). Wir übernehmen die Reihenfolge und die Ankreuzlogik, sperren aber das Betriebsvermögen.

## Später
Betriebsvermögen mit Entnahmewert und Umsatzsteuer (E7), Belegdateien zur Wertermittlung (E6), Sachspenden in Auswertungen (S4b), Aufwandsspenden (S6), Wortlautprüfung des Sachmusters gegen 034123.

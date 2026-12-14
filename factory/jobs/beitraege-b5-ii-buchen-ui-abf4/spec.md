# Beiträge B5-ii: Oberfläche Buchen und Zurückweisen von Einzugsläufen

## Ziel
Seit B3a-2 kann das Backend eingereichte Läufe buchen (`SUBMITTED → BOOKED`, legt die `DEBIT`-Zahlungen an) oder zurückweisen (`SUBMITTED → REJECTED`, nur mit Pflicht-Häkchen „Kontoauszug geprüft“). Kassenwarte können das aber nur über die API. Danach schließen sie einen Lauf in `web/beitraege` ab, sehen den gebuchten Betrag, und die Hilfe zu Mandaten und Einzug steht auf einer eigenen, kürzeren Seite.

## Umfang
Nur Oberfläche, Hilfe und Browserprüfung, keine Änderung an den Go-Routen des Moduls. Annahmen:
- **`/collection?id=` bei `SUBMITTED`** (nur mit `collect`): zwei Knöpfe.
  - **„Als gebucht vermerken“**: Bestätigungsdialog mit Ausführungstag, Anzahl und Summe. Er nennt die Folgen: Je Posten entsteht eine Zahlung „Lastschrift“, und ein Zurückweisen ist danach nicht mehr möglich. Danach `POST /api/collections/{id}/state {to:"BOOKED"}`. Vor dem Ausführungstag (`collection_date > today` aus `/api/me`) ist der Knopf gesperrt, und daneben steht „ab <Tag> möglich“. Der Server antwortet in diesem Fall `409 not_due`, das bekommt einen eigenen Text.
  - **„Von der Bank zurückgewiesen“**: Dialog mit Pflicht-Häkchen „Kontoauszug geprüft: nichts abgebucht“. Er nennt die Folgen: keine Zahlung, die Posten sind wieder offen, endgültig. Ohne Häkchen bleibt „Zurückweisen“ gesperrt. Gesendet wird `{to:"REJECTED", statement_checked:true}`.
  - Beide senden genau einmal (Muster `sending`-Ref aus B5-i). Nach dem Erfolg lädt die Seite neu, und die Meldung erscheint in `role="status"`. `409 invalid_transition` oder `invalid_state` lädt neu.
- **Restore-Sperre:** Bei `restore.locked` sind beide Knöpfe gesperrt, und es gibt einen Hinweis auf das vorhandene Banner (`RestoreBanner`). `409 restore_unconfirmed` zeigt den Text aus B5-i.
- **`booked_cents`:** Bei `BOOKED` zeigt der Kopf „Gebucht“ mit dem Betrag. Weicht er von `ctrl_sum_cents` ab, steht dort ein Hinweis (sollte nicht vorkommen, wäre aber ein Fall für die Kassenprüfung). Bei `REJECTED` nennt ein Hinweis, dass die Posten wieder offen sind. Die Liste `/collections` bleibt unverändert, denn `booked_cents` gibt es nur im Detail.
- **Fehlercodes** in `lib/errors.ts`: `not_due` neu, `invalid` mit Kontext `statement_checked`.
- **Mandatsliste:** Die Tabellenspalte „Unterschrift“ erscheint erst ab 1024 px, zwischen 840 und 1023 px fehlt sie. Die Karten bleiben unverändert.
- **`setup_missing`/`creditor_missing` ohne `beitraege.einrichten`:** `collect.askSetup` nennt die Rolle („meist die Kassenwartin oder der Kassenwart, jemand mit dem Recht ‚Beiträge einrichten‘“) und bekommt einen Hilfe-Link auf `/hilfe/beitraege#einrichtung`. Die Seite schlägt keine Personen nach, denn dafür gibt es keine Kern-API (Datensparsamkeit).
- **Hilfe teilen:** Neue Seite `docs/hilfe/{de,en}/beitraege-einzug.md` mit dem Titel „Lastschrift: Mandate und Einzug“ bzw. „Direct debit: mandates and collections“. Sie hat die Abschnitte `#mandate`, `#einzug` (beide verschoben), `#buchen` und `#zurueckweisen` (beide neu) und `#wiederherstellung` (der Restore-Absatz). In `beitraege.md` bleibt ein Satz mit Link auf die neue Seite.
  - Links auf der Oberfläche: `mandates.tsx` und `mandate.tsx` → `/hilfe/beitraege-einzug#mandate`. `collections.tsx`, `collection-new.tsx` und `collection.tsx` → `#einzug`. Die Dialoge zu Buchen und Zurückweisen → `#buchen` bzw. `#zurueckweisen`. Der Banner → `#wiederherstellung`.
  - `docs/hilfe/hilfe_test.go`: `required` bekommt die Einträge `beitraege` ohne `mandate`/`einzug` und `beitraege-einzug` mit den fünf Abschnitten. Die Titelliste in `TestList` bekommt die neue Seite. `maxLines` fällt für `beitraege.md` auf den Standard 60, dafür wird der Text gestrafft. Reicht das nicht, gilt eine Ausnahme von höchstens 65 Zeilen mit Kommentar.
- **Tests:** `fake-server.ts` bekommt die Übergänge `BOOKED`/`REJECTED`, `booked_cents` und `not_due`. Das vitest kommt in `collections.test.tsx`, die Spalte und `askSetup` in `mandates.test.tsx`.
- **Browserprüfung:** `web/e2e/flows/beitraege/einzug.spec.ts` geht weiter mit „eingereicht → zurückweisen (Häkchen)“. Buchen geht dort nicht, weil der früheste Ausführungstag in der Zukunft liegt, deshalb prüft nur vitest das Buchen.

## Nicht im Umfang
- Rücklastschrift, Wiedereinzug und Vorabankündigung (Backend B3b-1/B3b-2, Oberfläche B5-iii). Bei `BOOKED` gibt es keine Knöpfe an den Posten.
- Eine Uhr für die Browserprüfung, um das Buchen dort durchzuspielen, Go-Routen und Änderungen am Kern.

## Akzeptanzkriterien
1. Rechte: Mit nur `beitraege.lesen` zeigt `/collection` bei `SUBMITTED` weder „Als gebucht vermerken“ noch „Von der Bank zurückgewiesen“. Mit `beitraege.einziehen` sind beide da, bei allen anderen Zuständen nicht (vitest, `rights.test.tsx`).
2. Buchen: Erst nach der Bestätigung (Ausführungstag, Anzahl, Summe, Folgen) geht `{to:"BOOKED"}` genau einmal hinaus, auch bei einem Doppelklick. Danach zeigt die Seite den Zustand „gebucht“ und den Betrag aus `booked_cents`. „Abbrechen“ sendet nichts (vitest).
3. Vor dem Ausführungstag ist „Als gebucht vermerken“ gesperrt und nennt den Tag. Kommt trotzdem `409 not_due`, zeigt die Seite den eigenen Text in de und en (vitest).
4. Zurückweisen: Ohne das Häkchen ist der Knopf im Dialog gesperrt, und es wird nichts gesendet. Mit dem Häkchen geht genau `{to:"REJECTED", statement_checked:true}` einmal hinaus. Danach steht „zurückgewiesen“ mit dem Hinweis „Posten wieder offen“ da (vitest).
5. Restore-Sperre: Bei `restore.locked` sind beide Knöpfe gesperrt, und der Hinweis verweist auf das Banner. Nach „Bestätigen“ im Banner sind sie wieder frei. `409 restore_unconfirmed` und `409 invalid_transition` zeigen ihren Text bzw. laden neu (vitest).
6. `booked_cents`: Bei `BOOKED` steht „Gebucht“ mit `formatCents`. Weicht der Betrag von `ctrl_sum_cents` ab, erscheint der Hinweis. Bei anderen Zuständen fehlt die Zeile (vitest).
7. Mandatsliste: Bei 900 px fehlt die Spalte „Unterschrift“ in der Tabelle, bei 1280 px ist sie da. In der Karte bei 360 px steht sie weiterhin (Browserprüfung und Prüfung der Klassen per vitest).
8. Ohne `beitraege.einrichten` nennt der Hinweis bei `setup_missing` und `creditor_missing` die Rolle bzw. das Recht und verlinkt `/hilfe/beitraege#einrichtung`. Mit dem Recht bleibt der Link auf `/einrichten?step=3|4` (vitest).
9. Hilfe: `beitraege-einzug.md` gibt es in de und en mit `#mandate`, `#einzug`, `#buchen`, `#zurueckweisen` und `#wiederherstellung`. `beitraege.md` hat höchstens 60 Zeilen (sonst höchstens 65 mit Begründung im Test), und `go test ./docs/hilfe/...` ist grün, auch `TestUILinks` ohne tote Links.
10. Alle Hilfe-Links der Mandats- und Einzugsseiten zeigen auf `/hilfe/beitraege-einzug#…`, und kein Link der Oberfläche zeigt mehr auf `beitraege#mandate` oder `beitraege#einzug` (grep im Test bzw. `TestUILinks`).
11. Qualität: Alle neuen Texte sind in de und en vorhanden (`i18n.test.tsx`, `scripts/i18ncheck`), ohne feste Farben. `./scripts/check` ist grün.
12. `./scripts/browsercheck --module beitraege` endet mit Exit 0 (360 px und Desktop, hell und dunkel, axe, CSP, Konsole). Der Ablauf `einzug.spec.ts` endet mit „eingereicht → zurückgewiesen“, und der Lauf zeigt danach „zurückgewiesen“.

## Sicherheit & Datenschutz
- Die Oberfläche blendet nur aus, entscheiden tut der Server (Recht `beitraege.einziehen`, Restore-Sperre, `not_due`). Schreibende Anfragen gehen über `lib/api.ts`.
- Es gibt keine neue Datenart und keinen neuen Speicher. Die IBAN erscheint weiter nur verdeckt (`••••1234`). URLs enthalten nur die Lauf-ID. Jeder Zustandswechsel schreibt serverseitig `STATE_CHANGED`.
- Der `askSetup`-Hinweis nennt keine Personen, nur die Rolle bzw. das Recht.

## Bedienung
- `ConfirmDialog` und `Modal` aus B5-i mit Fokus auf dem ersten Element. Das Häkchen ist ein echtes `<input type="checkbox">` mit Label. Die Knöpfe sind am Handy volle Breite, ab `sm` nebeneinander. Gesperrte Knöpfe nennen den Grund im Text, nicht nur über `title`.
- Kein Assistent. Die i18n-Schlüssel liegen unter `collection.book*`, `collection.reject*`, `collection.booked`, `error.notDue` und `collect.askSetup` (geändert).

## Vorbild
OpenJVerein: Abschluss eines Lastschrift-Laufs erst nach dem Kontoauszug. Muster im Haus: die Zustandsknöpfe aus B5-i (`collection.tsx`) und das Pflicht-Häkchen des Restore-Banners.

## Später
- B5-iii: Rücklastschrift je Posten, Wiedereinzug in der Vorschau, Vorabankündigung (nach B3b-1/B3b-2).
- Eine echte Ansprechperson bei `setup_missing` braucht eine Kern-API „wer hat Recht X“ (Kern-Job), außerdem eine einstellbare Uhr der Browserprüfung für das Buchen im Ablauf.

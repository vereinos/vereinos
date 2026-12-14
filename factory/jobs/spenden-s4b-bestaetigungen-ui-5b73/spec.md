# Spenden S4b-i: Oberfläche Bestätigungen (Einzeln, Sammel je Spender, Druck/Zweitschrift, Widerruf/Ersatz, Restore)

## Ziel
Der Kassenwart kann Zuwendungen erfassen (S4a), Bestätigungen aber nur per API ausstellen. Mit S4b-i stellt er Einzel- und Sammelbestätigungen in der Oberfläche aus (Vorschau, Haftungshinweis R14, Anschrift von Hand als Rückfall), druckt erneut (Zweitschrift), widerruft und ersetzt sie und bestätigt nach einer Wiederherstellung die Nummern. Damit ist der Alltag „eine Spende – eine Bestätigung“ ohne Werkzeugwechsel bedienbar.

**Teilung (S4b hat > 12 AK):** S4b-i (dieser Job) = Bestätigungen und Restore. S4b-ii = Sammellauf, vereinfachter Nachweis, Nummernliste, Einrichtungs-Assistent, Freigabe (siehe „Später“).

## Umfang
- **Backend, klein (modules/spenden):** `GET /api/donations` bekommt das berechnete Feld `covered` (`null`, `{"kind":"receipt","id","number"}` über aktive `receipt_items` einer gültigen Bestätigung, oder `{"kind":"proof","id"}` über `simple_proofs`), damit die Oberfläche nicht raten muss. Keine Migration, keine neue Route. README und Tabellentest. Modulversion **2026.11.7** (`module.json`, `packaging/module-images.json` falls dort geführt).
- **web/spenden:** neuer Menüeintrag „Bestätigungen“ (`/receipts`, Symbol `description`; Import bekommt ein anderes passendes Symbol aus sdk/nav.md, falls nötig), Seite `pages/receipts.tsx`; Komponenten `issue-dialog.tsx` (Einzel und Sammel, auch als Ersatz), `revoke-dialog.tsx`, `restore-banner.tsx` (ersetzt den Restore-Hinweis in `banners.tsx`); `lib/files.ts` um `openPrintout`/`PopupBlockedError` aus web/beitraege ergänzt (kopiert, nicht importiert), `lib/api.ts` um `requestBlob` (liest `X-Receipt-Id`, `X-Receipt-Number`, `X-Receipt-Hints`); Hooks, Typen, Fake-Server (`test/fake-server.ts`) für alle genutzten Routen.
- **Einstiege:** Zuwendungsliste (Seite `/` und Spender-Detail): bei `receiptable && !covered` „Bestätigung ausstellen“, sonst Chip „Bestätigt Nr. …“; Spender-Detail: Abschnitt „Bestätigungen“ (`GET /api/receipts?donor_id=`) und „Sammelbestätigung“ mit Jahresauswahl (Jahre mit offenen bestätigungsfähigen Zuwendungen).
- **Seite `/receipts`:** Jahr als Filter (Vorgabe: aktuelles Jahr), Tabelle/Karten (360 px) mit Nummer, Art, Spender (Externe mit Name, Mitglieder mit Namen nur bei `spenden.verwalten`, sonst „Mitglied“), Datum, Betrag, Zustand, Anschriftquelle; Mehrfachauswahl bis 50 zum Drucken; Aktionen je Zeile nach Recht.
- **Ablauf Ausstellen:** (1) Vorschau: `POST …/preview` öffnet die Seite per Blob in neuem Fenster; kommt `409 address_missing`, erscheint das Anschriftformular (`recipient`, Land Vorgabe DE) und die Vorschau läuft erneut. (2) Ausstellen: Dialog mit Pflicht-Häkchen R14 (Text aus README) und „Ich habe die Vorschau geprüft“ → `confirm`/`liability_ack` → Seite im neuen Fenster, Meldung mit Nummer und ggf. Hinweis `address_ignored`. Die eingegebene Anschrift lebt nur im Dialogzustand.
- **Druck/Zweitschrift:** `POST /api/receipts/print` für eine oder mehrere (≤ 50) gültige Bestätigungen, Bestätigungsdialog mit dem Satz, dass schon gedruckte als „Zweitschrift“ erscheinen; widerrufene sind nicht wählbar.
- **Widerruf/Ersatz:** Dialog mit Grund (1–200 Zeichen, Zähler) und Häkchen; danach Meldung `reclaim_original`. Bei `REVOKED` ohne Nachfolger „Ersatz ausstellen“: wählt eine offene Zuwendung desselben Spenders (Einzel) oder ein Jahr (Sammel) und läuft wie Ausstellen mit `replaces_id`.
- **Restore:** Banner bei `restore_pending` (alle Seiten, wie `RestoreBanner` in web/beitraege); mit `spenden.bestaetigen` Dialog mit je einem Feld „Höchste Nummer auf Papier“ für jedes Jahr vom Jahr von `restored_at` (Europe/Berlin) bis heute, Mindestwert `next_numbers[jahr] − 1`, gesendet wird Wert + 1, `restored_at` unverändert vom Server. Solange gesperrt: Ausstellen/Widerruf deaktiviert mit Begründung, Drucken geht.
- **Sperren vorab:** fehlt etwas aus `setupIncomplete`, ist der Schlüssel nicht `ok` oder der Bescheid abgelaufen, sind die Ausstell-Knöpfe deaktiviert mit Text und Link zu `/settings`; der Server bleibt maßgeblich.
- **Texte:** alle Codes und Hinweise der README-Tabellen „Zuwendungsbestätigungen“ in `locales/de.json`/`en.json` (Wortlaut der README), Zustände `ISSUED`/`REVOKED`, Arten, Anschriftquellen.
- **Hilfe:** neue Seite `docs/hilfe/{de,en}/spenden-bestaetigungen.md` (≤ 60 Zeilen, Abschnitte `#ausstellen`, `#zweitschrift`, `#widerruf`, `#wiederherstellung`), Links aus Seite und Dialogen; `spenden.md` nur Verweis (bleibt ≤ 60 Zeilen). README „Oberfläche“ ergänzt.

## Nicht im Umfang
Massenlauf, vereinfachter Nachweis (UI), Nummernliste, Einrichtungs-Assistent, Entfernen aus `packaging/unreleased-modules` (alles S4b-ii); Sachspenden (S3), Auswertungen, Mail (S5). Keine Änderung an Muster, Nummernkreis oder Sperrlogik des Backends. Keine Berührung von modules/finanzen oder web/finanzen.

## Akzeptanzkriterien
1. `GET /api/donations` liefert `covered` korrekt für: offen, gültig bestätigt, widerrufen (wieder `null`), nachgewiesen – Tabellentest in Go; README beschreibt das Feld; `./scripts/check` grün.
2. Menü zeigt „Bestätigungen“ für `spenden.lesen`; `/receipts` listet je Jahr mit allen Spalten, leerer Zustand mit Text; nur mit `spenden.lesen` gibt es keine Aktion (vitest mit Fake-Server, Rechte-Tabelle in `rights.test.tsx` erweitert).
3. Einzelbestätigung aus der Zuwendungsliste: Vorschau öffnet neues Fenster per Blob (Fenster vor dem `await` geöffnet, `opener = null`, Blob-URL wird widerrufen); blockiertes Popup ergibt verständliche Meldung und keinen Aufruf ans Backend (vitest).
4. Ausstellen sendet `confirm: true, liability_ack: true` erst, wenn beide Häkchen gesetzt sind; der R14-Text steht wörtlich (de/en) im Dialog; danach Meldung mit Nummer, Zuwendung zeigt „Bestätigt Nr. …“ (vitest).
5. `409 address_missing` bei Vorschau oder Ausstellen öffnet das Anschriftformular mit Fokus auf dem ersten Feld; mit Anschrift wird `recipient` gesendet; `address_ignored` erscheint als Hinweis; bei Externen wird nie `recipient` gesendet (vitest).
6. Sammelbestätigung aus dem Spender-Detail mit Jahresauswahl sendet `donor_id`/`year`; `409 nothing_to_receipt` zeigt den README-Text (vitest).
7. Drucken einer bzw. mehrerer (≤ 50) Bestätigungen ruft `POST /api/receipts/print` mit `confirm: true`; widerrufene sind nicht auswählbar; mehr als 50 lässt sich nicht wählen (vitest).
8. Widerruf: ohne Grund oder ohne Häkchen kein Senden; nach Erfolg Zustand „widerrufen“ und Hinweis `reclaim_original`; „Ersatz ausstellen“ sendet `replaces_id` und erscheint nicht bei schon ersetzten (vitest).
9. Restore: Banner bei `restore_pending`; Dialog bietet genau die Jahre von `restored_at` bis heute, lehnt Werte unter `next_numbers − 1` am Feld ab, sendet Wert + 1 und `restored_at` unverändert; ohne `spenden.bestaetigen` nur Text; Ausstellen/Widerruf bis dahin deaktiviert, Drucken nicht (vitest).
10. Jeder Fehlercode und Hinweis der README-Tabellen hat de- und en-Text (Test über die Liste der Codes); `i18n.test.tsx` und `no-fixed-colors.test.ts` grün; keine festen Farben, nur Material-3-Tokens.
11. Hilfe-Seiten de/en ≤ 60 Zeilen, `docs/hilfe`-Tests grün, Links aus der Oberfläche zeigen auf existierende Anker.
12. Browserprüfung: neuer Flow `web/e2e/flows/spenden/bestaetigung.spec.ts` (Einzel ausstellen, Sammel, Zweitschrift, Widerruf + Ersatz, Restore-Dialog über Fake- oder echte Daten wie die übrigen Spenden-Flows) läuft in `./scripts/browsercheck spenden` mit 360 px/Desktop, hell/dunkel, ohne CSP-/Konsolenfehler, axe ohne Verstöße; Modulversion 2026.11.7.

## Sicherheit & Datenschutz
- Rechte nur ausgeblendet; der Server entscheidet (`spenden.bestaetigen` für Vorschau, Ausstellen, Druck, Widerruf, Restore; `spenden.lesen` für die Liste).
- Bestätigungsseiten (Name, Anschrift) nur als Blob im neuen Fenster, nie im Query-Cache, Service Worker oder `localStorage`; Blob-URL wird widerrufen; Mutation-Cache `gcTime: 0` wie in S4a. Von Hand eingegebene Anschrift nur im Dialogzustand.
- Widerrufsgrund wird nur gesendet, nie angezeigt oder geloggt. Keine personenbezogenen Daten in Konsole oder Logs.
- Popup vor dem `await` öffnen; blockiert → kein Aufruf, damit kein `ADDRESS_SHOWN`/`RECEIPT_ISSUED` ohne sichtbare Seite entsteht.
- `covered` gibt nur Nummer und ID preis, die `GET /api/receipts` ohnehin mit `spenden.lesen` zeigt. Löschfristen unverändert.

## Bedienung
Kein Assistent in diesem Job (Einrichtungs-Assistent kommt mit S4b-ii). Ausstellen ist ein zweistufiger Dialog (Vorschau → Ausstellen) mit „Abbrechen“ in jedem Schritt, Fokus nach jedem Wechsel auf der Überschrift, Fehler am Feld mit Fokus. Alle Texte über i18n (de + en), Material-3-Tokens aus `web/ui`, bedienbar mit Tastatur, 360 px und Desktop.

## Vorbild
web/beitraege B5-i (`openPrintout`, `requestBlob`, Druckdialoge) und `RestoreBanner`/`RestoreDialog` in `web/beitraege/src/components/collect.tsx`; Haftungshäkchen wie die Bestätigungen in S4a. OpenJVerein trennt ebenso Einzel- und Sammelbestätigung und kennzeichnet Zweitschriften.

## Später
- **S4b-ii (nächster Job):** Massenlauf zum Jahresende (`runs/preview`, Nachtragsliste mit Anschrift von Hand, Blöcke bis 500, `remaining`/`stopped`, Druck der Ausgestellten); vereinfachter Nachweis (Ausstellen, Zweitschrift, Liste; nur `TRANSFER`/`DEBIT`/`BANK_DEPOSIT` bis 300 €); Nummernliste mit Kettenstatus und Druck; Einrichtungs-Assistent über `vos-setup.v1` (`provides.setup`, `GET /vos/setup`, `GET`/`PUT /api/setup`, Tabelle `setup`, Schritte Vereinsdaten, Beitragsfrage, Kern-Backup, Bescheid; Vorbild beitraege B4b-ii); als letztes AK `spenden` aus `packaging/unreleased-modules` entfernen (Image-Pin, Katalog) mit Release-Notes-Hinweis im Backlog-Eintrag – erst nach den Mensch-Prüfpunkten R8/R9/R14 und VM-Abnahme.
- Sachspenden (S3, Backend fehlt), Auswertungen, Mail „Bestätigung liegt bereit“ (S5).

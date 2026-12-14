# Spenden S4a: Oberfläche Einstellungen, Bescheide, Spender, Zuwendungen, Import

## Ziel
Seit S1a–S2b kann `spenden` Vereinsdaten, Bescheide, Spender, Zuwendungen und den CSV-Import verwalten, aber nur über die API. Die Kassenwartin kann damit noch nicht arbeiten. Danach hat das Modul eine eigene Oberfläche `web/spenden` (Handy und Desktop): Einrichtung mit Fristanzeige, Spender, Zuwendungen mit den R11-Pflichtfragen, Storno und Import des Altbestands. So können Spenden für 2026 erfasst werden, bevor im Januar 2027 Sammelbestätigungen gebraucht werden (Konzept `docs/konzept-spenden.md`, Job S4a, E14).

## Umfang
- **`web/spenden`** (`@vereinos/spenden`) nach dem Muster `web/beitraege`: Vite/React, `<vos-nav>`, Topbar, `@vereinos/ui`, `locales/{de,en}.json` und `lib/` (`api.ts`, `rights.ts`, `errors.ts`, `money.ts`, `limits.ts`, `format.ts`). Was aus beitraege gebraucht wird, wird kopiert (z. B. `member-picker`, `confirm-dialog`, `modal`). Der Service Worker cacht nur die Shell. Gebaut wird nach `modules/spenden/internal/webui/static`, das nicht in Git liegt.
- **Go, nur das Nötigste:** `modules/spenden/internal/webui` wird aus beitraege kopiert (Shell `no-store`, `assets/` immutable, CSP, ohne Build `404 ui_not_built`). Dazu kommt `GET /api/me` (`spenden.lesen`) mit `rights`, `coreUrl` und `today` wie in beitraege, und der Server liefert die Shell aus. `Dockerfile` und `Dockerfile.inputs` bekommen die Web-Stufe (`pnpm --filter @vereinos/spenden...`), npm-Lizenzen und die SBOM. Die Kommentare „no web UI yet (S4a)“ werden angepasst. Version in `module.json`: **2026.11.6**.
- **Seiten:**
  - `/` **Zuwendungen**: Jahr wählen (Vorgabe: aktuelles Jahr), nach Spender filtern. Je Zeile Tag, Spender, Betrag, Zahlart, Zweck, „bestätigungsfähig“ oder `notice`, storniert bzw. Stornozeile, Quelle (Hand/Import). Mit `spenden.verwalten` gibt es „Zuwendung erfassen“ und je Zeile „Stornieren“ (Dialog mit Grund `ENTRY_ERROR`/`RETURNED`/`OTHER`).
  - **Erfassen** (Dialog): Spender aus der Liste der Spender oder „neuen Spender anlegen“, dazu Eingangstag (heute − 8 Jahre bis `today`), Betrag in Euro, Zahlart (alle fünf, auch `BANK_DEPOSIT`) und Zweck. Die Fragen R11 stehen wörtlich wie in der README als Ja/Nein-Auswahl **ohne Vorbelegung**. `member_obligation` erscheint nur bei Mitgliedern. Nach dem Speichern wird `notice` mit dem Text aus der README angezeigt. Ein Hinweis erklärt, dass die Antworten nicht mehr änderbar sind und Korrekturen über Storno und neue Erfassung gehen.
  - `/donors` **Spender**: Liste mit Art, Name, PLZ/Ort, Anzahl der Zuwendungen und „gelöschter Spender“ bei `blocked`, dazu eine Suche im Client. Mitglieder tragen ihren Namen aus `GET /api/members`, das braucht `spenden.verwalten`. Mit nur `spenden.lesen` steht dort „Mitglied“. Anlegen geht als Mitglied (`member-picker`; bei `200` öffnet sich der vorhandene Spender) oder als Externer (Name, Anschrift frei, aber vollständig, Land als Vorgabe DE). Nach dem Anlegen erscheinen `possible_duplicates` als Hinweis mit Links. Bei Externen gibt es Ändern, Löschen gibt es nur bei 0 Zuwendungen.
  - `/donor?id=` **Spender-Detail**: Kopf und Zuwendungen dieses Spenders. Mit `spenden.bestaetigen` gibt es „Anschrift anzeigen“: Erst kommt der Hinweis, dass der Abruf protokolliert wird, nach der Bestätigung `GET …/address`. Die Anschrift steht dann nur im Dialog.
  - `/import` **Import** (`spenden.verwalten`): Datei wählen (im Client höchstens 1 MiB), eine Tabelle der erwarteten Spalten mit Link auf die Hilfe, dann `preview`. Angezeigt werden die Zählwerte, die Zeilen (Zeile, Art, Zuordnung, Tag, Betrag, Zahlart), die Fehlerliste (Zeile, Feld, übersetzter Code, auch „… und n weitere“ bei `error_count` > 100) und die Hinweise. Bei `unanswered` > 0 kommen die R11-Fragen einmal je Import, ohne Vorbelegung und mit dem Zusatz „… für alle Zeilen ohne eigene Angabe“. „Übernehmen“ geht nur ohne Fehler und mit allen nötigen Antworten und sendet `digest`. Weitere Codes: `preview_stale` erzeugt eine neue Vorschau, `already_imported` zeigt Import-ID und Datum, `import_invalid` zeigt die Fehlerliste und `invalid_file` den Dateicode mit Zeile.
  - `/settings` **Einstellungen**:
    - Vereinsdaten mit allen Feldern aus `GET /api/settings`. `notify_role` ist ein Textfeld mit dem Platzhalter `vorstand`. `fee_clause` ist eine Ja/Nein-Frage ohne Vorbelegung, solange sie `null` ist.
    - Das Häkchen „Kern-Backup mit `core.key` eingerichtet“ steht mit dem Hinweis da, solange `backup_confirmed_at` leer ist, danach das Datum.
    - Bescheide: Liste, Eintragen (Art, Finanzamt, Datum, letzter Veranlagungszeitraum, 1–20 Zwecke) und Löschen mit Rückfrage.
    - Die Fristanzeige aus `GET /api/exemptions/status` erscheint als Banner (`missing`/`expiring`/`expired` mit `valid_until`) auch oben auf `/`.
    - Mit nur `spenden.lesen` ist alles nur zum Lesen.
- **Banner:** Bei `key_state` ≠ `ok` erklärt ein Banner, dass Externe gesperrt sind (Text `key_unavailable` bzw. `key_changed`). Bei `restore_pending` sagt ein Hinweis nur, dass die Bestätigung mit S4b kommt.
- **Fehlertexte** in `lib/errors.ts` und den Locales, wörtlich aus den Code-Tabellen der README (Routen S1, Import), dazu `unknown_role`, `question_unanswered` und `in_use`.
- **Tests:** `test/fake-server.ts` mit allen genutzten Routen. Vitest-Dateien: `rights`, `donations`, `donors`, `import`, `settings`, `i18n`, `sw`, `no-fixed-colors`.
- **Prüfungen und Doku:**
  - `scripts/check`: `i18ncheck` nimmt `web/spenden/src/locales` dazu.
  - `scripts/browsercheck --module spenden` mit allen vier Rechten und einer frischen Datenschlüssel-Datei, aber ohne Restore-Markierung.
  - Abläufe unter `web/e2e/flows/spenden/`: `einrichtung`, `spender`, `zuwendung` (mit Storno) und `import`, letzterer mit einer erfundenen CSV.
  - Hilfe `docs/hilfe/{de,en}/spenden.md` mit den Ankern `#einstellungen`, `#bescheide`, `#spender`, `#zuwendungen`, `#import`, `#import-spalten`.
  - README „Oberfläche“ und eine Zeile in `docs/datenschutz/spenden.md` zur Anzeige der Mitgliedernamen.
- **Annahmen:**
  - `spenden` bleibt in `packaging/unreleased-modules`, bis S4b die Bestätigungen bedienbar macht.
  - Beim Import gibt es keine eigene Spaltenzuordnung, nur die festen Kopfzeilen de/en. Den Satz dazu in der README korrigieren.
  - `PUT /api/settings` sendet immer alle Felder, sonst fiele `fee_clause` auf „unbeantwortet“ zurück.

## Nicht im Umfang
Bestätigungen (einzeln, gesammelt, Massenlauf), Druck, Widerruf, vereinfachter Nachweis, Nummernliste, Restore-Dialog, Einrichtungs-Assistent über `vos-setup.v1`/`provides.setup` (alle S4b). Sachspenden (S3), Aufwandsspenden (S6/EA4c). Rollenauswahl für `notify_role` (braucht eine neue Route). Neue Fachrouten oder Migrationen. Freigabe im Katalog. `modules/finanzen` wird nicht angefasst.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Dazu gehören Typen und vitest von `web/spenden`, `i18ncheck` mit den Spenden-Locales, `vos module validate` (2026.11.6), `TestDockerfileInputs` und `epoch_test`.
2. `docker build -f modules/spenden/Dockerfile .` baut das Image mit Oberfläche, und `LICENSE-3RD-PARTY` und SBOM enthalten die npm-Pakete. Der Image-Test liefert `/` als Shell mit CSP. Der webui-Tabellentest prüft: Shell `no-store` mit CSP, `assets/*` immutable, `/api/x`, `/vos/x` und `/login` liefern nie die Shell, ohne Build kommt `404 ui_not_built`.
3. Der Rollentest deckt `GET /api/me` ab: ohne Sitzung 401, ohne `spenden.lesen` 403, sonst genau `rights`, `coreUrl` und `today`.
4. Vitest Rechte: Mit nur `spenden.lesen` gibt es auf keiner Seite einen Knopf zum Anlegen, Ändern, Löschen, Stornieren, Importieren oder Speichern, kein „Anschrift anzeigen“ und keinen Aufruf von `/api/members`. Ohne Recht erscheint „Kein Zugriff“. Jedes Zusatzrecht blendet genau seine Knöpfe ein.
5. Vitest R11 beim Erfassen: Keine Antwort ist vorausgewählt, und ohne Antwort wird nichts gesendet, der Fehler steht am Feld. Bei Externen fehlt `member_obligation` in Formular und Body. Bei „ja“ erscheint nach `201` der `notice`-Text (`sponsoring` bzw. `member_obligation`). Betrag `12,5` ergibt 1250 Cent, `0,005` einen Fehler, ein Tag in der Zukunft einen Fehler.
6. Vitest Storno: Der Dialog verlangt einen Grund und sendet genau einmal. Danach zeigt die Liste das Original als storniert und die Stornozeile. `already_cancelled`, `is_cancellation`, `donation_receipted` und `already_proven` zeigen ihre Texte. Bei Stornozeilen und stornierten Zuwendungen gibt es keinen Knopf.
7. Vitest Spender: Ein Mitglied, das schon da ist (`200`), öffnet den vorhandenen Spender. Bei einem Externen mit `possible_duplicates` erscheint der Hinweis mit Links. Eine unvollständige Anschrift wird nicht gesendet. `in_use`, `is_member`, `donor_blocked`, `key_unavailable` und `key_changed` zeigen ihre Texte. Die Anschrift wird erst nach der Bestätigung abgerufen. Nach dem Schließen steht sie weder im DOM noch im Query-Cache.
8. Vitest Import: Eine Datei über 1 MiB wird nicht gesendet. Die Vorschau zeigt Zählwerte, Fehler mit Zeile, Feld und übersetztem Code sowie die Hinweise. Die Fragen erscheinen nur bei `unanswered` > 0 (Pflichtzahlung nur bei Mitgliederzeilen) und ohne Vorbelegung. „Übernehmen“ ist bei Fehlern oder fehlender Antwort gesperrt und sendet sonst `digest` und `answers`. `preview_stale` lädt die Vorschau neu, `already_imported`, `import_invalid` und `invalid_file` mit `code`/`line` zeigen ihre Texte. Für jeden Datei-, Zeilen- und Hinweis-Code aus der README gibt es einen Text in de und en.
9. Vitest Einstellungen: Ein PUT enthält immer alle Felder, `fee_clause` auch nach Änderung eines anderen Felds. `unknown_role` steht am Feld. Das Backup-Häkchen sendet `{"confirm": true}` und zeigt danach das Datum. Für die Bescheide gilt:
   - Ein Datum in der Zukunft und 0 oder 21 Zwecke werden nicht gesendet.
   - Löschen fragt nach, `in_use` zeigt seinen Text.
   - Das Fristbanner zeigt für `missing`, `expiring` und `expired` je den eigenen Text mit `valid_until`.
10. Datenschutz in der Oberfläche: URLs enthalten nur IDs und das Jahr. Die Importdatei und ihr Base64 liegen nur im Zustand der Seite und sind nach Übernahme oder Abbruch weg. Der Service Worker cacht und beantwortet nichts unter `/api`, auch kein POST (`sw.test.ts`). Es gibt keine festen Farben, und jeder sichtbare Text kommt über `t()` (`i18n.test.tsx`).
11. `./scripts/browsercheck --module spenden` endet mit Exit 0, mit den Abläufen `einrichtung` (Vereinsdaten, Backup-Häkchen, Bescheid, Fristbanner verschwindet), `spender` (Mitglied, Externer, Anschrift anzeigen), `zuwendung` (erfassen mit beiden Fragen, Storno) und `import` (Vorschau mit Fehler, korrigierte Datei, Antworten, Übernahme). Geprüft wird bei 360 px und am Desktop, hell und dunkel, ohne Befund bei CSP, Konsole, axe oder Überlauf.
12. Die Hilfe `docs/hilfe/{de,en}/spenden.md` hat alle sechs Anker, und jede Seite verlinkt ihren Anker. Die Linkprüfung bzw. `guide_test` ist grün. README und Verarbeitungsverzeichnis sind ergänzt.

## Sicherheit & Datenschutz
- Die Oberfläche blendet nur aus, entscheiden tut der Server wie bisher je Route. Schreibende Anfragen gehen über `lib/api.ts` mit dem Origin des Moduls.
- Volle Anschrift: Sie kommt nur über `GET /api/donors/{id}/address`, das `ADDRESS_SHOWN` schreibt und `no-store` setzt. Sie steht nie im Query-Cache, in `localStorage`, in URLs oder in der Konsole. Listen zeigen nur PLZ und Ort.
- Mitgliedernamen kommen live aus `/api/members`, nur mit `spenden.verwalten`, und werden nie gespeichert. Gelöschte Mitglieder erscheinen als „gelöschter Spender“.
- Die Importdatei bleibt im Browser nur im Arbeitsspeicher. Der Server speichert wie bisher nur den SHA-256. Die Vorschau zeigt keine Namen.
- Es gibt keine neue Datenart und keine neue Frist. Die Datenschlüssel-Datei der Browserprüfung ist zufällig, liegt im Temp-Ordner und wird gelöscht. Die Testdaten sind erfunden.
- Modulgrenzen: nur die Kern-API und `@vereinos/ui`, die CSP ohne fremde Hosts und ohne `unsafe-inline` bei Skripten.

## Bedienung
- Material-3-Tokens, bei 360 px Karten und ab 840 px Tabellen. Der Fokus springt auf die Überschrift bzw. den ersten Fehler, Meldungen stehen in `role="status"`.
- Kein Assistent: Der Einrichtungs-Assistent mit „Später“/„Jetzt nicht“ kommt mit S4b. Stattdessen führt ein leerer Zustand auf `/` bei unvollständiger Einrichtung zu `/settings`.
- Der Import läuft in zwei Schritten (Vorschau, dann Übernehmen) mit „Abbrechen“.
- Alle Texte über i18n (de, en), die Fragen R11 und die Fehlertexte wörtlich aus der README. Beträge und Daten werden nach der Sprache formatiert.

## Vorbild
- OpenJVerein: Spendenerfassung am Mitglied und Import mit Vorschau.
- Im Haus: `web/beitraege` (B4a: Aufbau, webui, Dockerfile-Web-Stufe, Browserprüfung; B5-i: protokollierter Abruf nur im Dialog, Datenschlüssel in `browsercheck`).

## Später
- S4b: Bestätigungen (einzeln, Sammellauf), Druck, Widerruf, Ersatz, vereinfachter Nachweis, Nummernliste, Restore-Dialog, Einrichtungs-Assistent (`provides.setup`), Freigabe des Moduls.
- Spaltenzuordnung beim Import, Rollenauswahl für `notify_role` (Route über `core.roles.read`).
- Gemeinsames webui-, Money- und Dialog-Paket statt Kopien aus beitraege.

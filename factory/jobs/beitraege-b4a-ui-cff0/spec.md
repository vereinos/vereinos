# Beiträge B4a: Oberfläche Sollliste, Sätze, Ermäßigungen, Zahler

## Ziel
Seit B1a/B1b kann das Modul `beitraege` Sätze, Ermäßigungen, Zahler und die Sollstellung verwalten. Bisher geht das aber nur über die API, darum kann die Kassenwartin damit nicht arbeiten. Danach hat das Modul eine eigene Oberfläche, die auch am Handy funktioniert: Sollliste mit geführter Sollstellung, Beitragssätze, Ermäßigungen und Zahler. Außerdem kommt das Modul damit in Katalog und Release (Konzept `docs/konzept-beitraege.md`, Abschnitt 10, Zeile B4a; E1–E13).

## Umfang
- **`web/beitraege`** (`@vereinos/beitraege`) nach dem Muster `web/imkerei`: Vite/React, `<vos-nav>`, Topbar, Material-3-Tokens aus `web/ui`, i18n mit `locales/de.json` und `en.json`, Service Worker nur für die Shell (keine API-Antworten im Cache, kein Offline-Schreiben), Build nach `modules/beitraege/internal/webui/static`.
- **`modules/beitraege/internal/webui`**: eine Kopie von imkerei/webui ohne Karten-Hosts. Die Shell ist `no-store`, `assets/` ist immutable, eine CSP gilt für Shell und App-Routen. `/api`, `/vos`, `/login`, `/callback` und `/logout` fallen nie auf die Shell zurück. Ohne Build antwortet `/` mit `404 ui_not_built`.
- **Seiten**:
  - `/` **Sollliste**: Zeitraum wählen (Jahr/Halbjahr/Quartal/Monat) und nach Abteilung und Beitragsart filtern. Je Zeile stehen Name (live), Beitragsart, Abteilung, Zeitraum, Soll, Ist, Saldo und fällig am. Gesperrte oder unbekannte Pseudonyme erscheinen als „gelöschtes Mitglied“. Mit „Mehr laden“ kommen weitere Zeilen.
  - **Sollstellung** (nur `beitraege.verwalten`): Vorschau mit Anzahl, Summe, Summen je Abteilung und Hinweisen (`fee_type_without_rate`, `member_without_payer_row`, `proof_missing_or_old`, `held_skipped`) samt Namen. Danach ein Bestätigungsdialog („Sollstellung für 2027 anlegen: 412 Posten, 24 680,00 €“) und der Lauf mit `expect`. Bei `409 preview_changed` heißt es „Seit der Vorschau hat sich etwas geändert“, und es kommt eine neue Vorschau, nichts wird angelegt. Für `409 pseudonyms_unresolved`, `503 core_unavailable` und `400 invalid` gibt es je einen eigenen, verständlichen Text.
  - `/rates` **Beitragssätze**: Beitragsarten gruppiert nach Abteilung, je Art der aktuelle Satz und der Verlauf. Anlegen, Ändern und Löschen gehen mit Betrag in Euro, Rhythmus, „gilt ab“ (Monat) und „fällig nach Tagen“.
  - `/reductions` **Ermäßigungen**: Arten anlegen, ändern und löschen (`409 in_use` wird erklärt). Dazu die Zuordnung je Mitglied mit Suche nach Namen, Zeitraum und „Nachweis geprüft am“ (`409 overlap` wird erklärt).
  - `/payers` **Zahler**: Mitglieder mit Zahler und Zahlweg (Überweisung/Lastschrift), Suche, Bearbeiten im Dialog (`409 payer_chain` wird erklärt).
  - Ohne `beitraege.verwalten` zeigen alle Seiten nur Daten zum Lesen, ohne Knöpfe zum Ändern. Ohne `beitraege.lesen` erscheint eine Seite „Kein Zugriff“.
- **Neue Lese-Endpunkte** (alle mit `beitraege.lesen`):
  - `GET /api/me`: Rechte der Sitzung (keine Namen).
  - `GET /api/fee-types`: Beitragsarten des Kerns mit Abteilungsname und dem Satz, der heute gilt (B1a „Später“).
  - `GET /api/members`: `member`, `given_name`, `family_name`, `member_number` aus dem Register-Cache von `coredir`, live, nichts wird gespeichert (E2).
- **`OpenItems`** (Befund aus den B1b-Reviews): `department` und `state` werden in SQL gefiltert, dazu kommen eine Seitengrenze (`limit`, Vorgabe 100, höchstens 500) und ein Cursor `after`, die Antwort trägt `next`. Die Sortierung ist stabil (fällig, Mitglied, Beitragsart, Zeitraum).
- **Release:**
  - Die Zeile `beitraege` aus `packaging/unreleased-modules` entfernen.
  - **Die Mechanik bleibt** für künftige Module: die Datei nur mit Kommentar, die drei `unreleased()`-Funktionen und `unreleased_test.go` bleiben. Ein Test deckt die leere Liste ab.
  - In `Dockerfile` und `Dockerfile.inputs` kommen eine Web-Stufe wie bei imkerei, npm-Lizenzen und SBOM dazu.
  - Version in `module.json` auf **2026.11.3**. `module-images.json` bleibt ohne Pin.
  - README des Moduls, Kommentare „until B4a“ in Dockerfile, `server.go` und `session/oidc.go` aktualisieren.
- **Browserprüfung:**
  - `scripts/browsercheck --module beitraege` mit allen vier Rechten.
  - `vos-testcore` bekommt feste Testdaten für `/api/v1/module/departments`, `/register` und `/memberships` (Testwerkzeug, keine Kern-Migration).
  - Abläufe unter `web/e2e/flows/beitraege/`: `sollstellung` (Vorschau, Bestätigung, Liste), `saetze`, `ermaessigungen`, `zahler`.
- **Hilfe:** `docs/hilfe/de/beitraege.md` und `docs/hilfe/en/beitraege.md` mit Ankern `#sollstellung`, `#saetze`, `#ermaessigungen`, `#zahler`, verlinkt von den Seiten. Dazu eine Zeile in `docs/datenschutz/beitraege.md` zur Anzeige der Namen.
- **Annahmen:**
  - Beträge werden in Euro mit Komma eingegeben und als Cent gesendet, ohne Gleitkomma. Die Anzeige formatiert nach Sprache.
  - Eine Seite „Einstellungen“ gibt es nicht. `proration` usw. bleiben auf den Vorgaben, bis B4b sie einrichtet.

## Nicht im Umfang
Zahlungen, Verrechnung, Erstattung, Storno/Korrektur und eine eigene Seite „Offene Posten“ (B4b). Einrichtungs-Assistent und `provides.setup` (B4b/V2). Mandate und Einzug (B5). CSV, Druck und Abrechnung je Abteilung (B6). Weitere Sprachen außer de/en. Offline-Bearbeitung. Kern-Migrationen.

## Akzeptanzkriterien
1. `./scripts/check` ist grün, auch mit Typen und Tests von `web/beitraege`, `vos module validate` (Version 2026.11.3), `TestDockerfileInputs`, epoch_test und `pins_test`/`unreleased_test` mit leerer Liste. `write-catalog` nimmt `beitraege` in den Katalog auf.
2. `docker build -f modules/beitraege/Dockerfile .` baut das Image mit Oberfläche. `LICENSE-3RD-PARTY` und die SBOM enthalten auch npm-Pakete. Der Image-Test (`VOS_BEITRAEGE_IMAGE_TEST=1`) liefert `/` als Shell mit CSP. Der Import-Test erlaubt weiter nur Standardbibliothek, `modernc.org/sqlite` und `sdk/vosauth`.
3. webui-Test (Tabelle): Shell und App-Routen bekommen `no-store` und eine CSP, `assets/*` ist immutable, `/api/x`, `/vos/x` und `/login` liefern nie die Shell, ohne Build gibt es `404 ui_not_built`.
4. Der Rollen-Tabellentest umfasst die neuen Routen: ohne Sitzung 401, ohne `beitraege.lesen` 403. `GET /api/members` liefert nur die vier Felder. Ist der Kern nicht erreichbar und der Cache leer, kommt `503 core_unavailable`.
5. Store/API-Test `OpenItems`: Abteilungs- und Zustandsfilter in SQL, `limit` außerhalb 1–500 ergibt `400 invalid`. Ein Durchlauf mit `after` über 250 Schlüssel bei `limit=100` liefert jede Zeile genau einmal, das letzte `next` ist `null`.
6. Vitest Sollstellung: Die Vorschau zeigt Anzahl, Summe und Hinweise. Bestätigen sendet `expect` aus der Vorschau. Bei `409 preview_changed` erscheint der Hinweistext, eine neue Vorschau wird geladen, und es gibt keinen zweiten Lauf ohne neue Bestätigung. `pseudonyms_unresolved` und `core_unavailable` zeigen ihre Texte.
7. Vitest Rechte: Mit nur `beitraege.lesen` gibt es auf keiner Seite einen Knopf zum Anlegen, Ändern, Löschen oder für die Sollstellung. Ohne Recht erscheint „Kein Zugriff“.
8. Vitest Formulare: Eingaben in Euro (`12,5` → 1250 Cent, `0,005` → Fehler). `409 in_use`, `409 overlap`, `409 payer_chain`, `409 conflict` und `422` zeigen Texte am Feld oder im Dialog, und das Formular bleibt offen.
9. i18n-Test: Jeder Schlüssel aus `de.json` steht auch in `en.json` und umgekehrt. Im Quelltext stehen keine sichtbaren Texte ohne `t()`. Der Test „no fixed colors“ wie bei imkerei ist grün.
10. `./scripts/browsercheck --module beitraege` endet mit Exit 0: die vier Abläufe und `sdk/nav` in allen Projekten (360 px und Desktop, hell und dunkel), ohne CSP-, Konsolen-, axe- oder Überlauf-Befund.
11. `docs/hilfe/{de,en}/beitraege.md` gibt es mit den vier Ankern. `guide_test` bzw. die Linkprüfung ist grün, und jede Seite verlinkt ihren Anker.
12. Ein Log-Test fängt `slog` bei `GET /api/members` und bei der Sollstellung ab: Darin stehen keine Namen, Pseudonyme oder Beträge. Der Service Worker legt keine Antwort von `/api/*` in den Cache (Vitest `sw`).

## Sicherheit & Datenschutz
- Namen aus dem Register werden nur durchgereicht (Cache im Arbeitsspeicher wie bisher), nie gespeichert und nie geloggt. Sie gehen nur an Sitzungen mit `beitraege.lesen` und nur mit Name und Mitgliedsnummer, ohne Ein- und Austritt. Das Verarbeitungsverzeichnis wird um die Anzeige ergänzt, eine neue Datenart entsteht nicht.
- Rechte kommen aus dem ID-Token. Die Oberfläche blendet nur aus, der Server prüft jede Route wie bisher. Schreibende Anfragen prüfen `Origin`.
- Die Sollstellung legt nichts ohne `expect` an. Ein Doppelklick oder eine veraltete Vorschau ergibt `409` statt doppelter Posten.
- Die CSP ist ohne fremde Hosts, ohne `unsafe-inline` bei Skripten. Der Service Worker cacht keine personenbezogenen Daten.
- Modulgrenzen: Das Modul nutzt nur die Kern-API. Die Testdaten des `vos-testcore` sind erfunden.

## Bedienung
Das Layout ist zuerst für den Desktop gebaut, die Listen sind bei 360 px als Karten lesbar. Die Sollstellung ist ein Ablauf in zwei Schritten (Vorschau → Bestätigen) mit „Abbrechen“, ohne Assistent: Der Einrichtungs-Assistent mit „Später“/„Jetzt nicht“ kommt in B4b. Jeder Text kommt über i18n (de, en), Beträge und Daten werden nach der Sprache formatiert. Leere Zustände führen weiter, etwa „Noch keine Sätze – lege für jede Beitragsart einen Satz an“.

## Vorbild
- **OpenJVerein:** Sollbuchung erst als Vorschau, dann bestätigen; Beitragsgruppen mit Verlauf.
- **Technisch:** `modules/imkerei` + `web/imkerei` (webui, vos-nav, sw.js, Dockerfile-Web-Stufe, Browserprüfung).

## Später
- B4b: Zahlungen, offene Posten, Storno/Korrektur in der Oberfläche, Einstellungen und Einrichtungs-Assistent.
- Weitere Sprachen (wie imkerei 24).
- Gemeinsames webui- und Session-Paket unter `sdk/` statt Kopien.
- Druckansicht und CSV der Sollliste (B6).

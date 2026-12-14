# Spenden S5-ii: Mail „Zuwendungsbestätigung liegt bereit“ und eigene Daten nur mit frischem Register

## Ziel
Seit S5-i kann ein Mitglied unter „Meine Spenden“ (`/mine`) eine Abschrift seiner Bestätigungen abrufen. Es erfährt aber nicht, dass eine neue Bestätigung da ist, und findet die Seite ohne Link nicht. Nach diesem Job schickt das Modul nach dem Ausstellen (einzeln oder im Jahreslauf) über `core.mail.send` eine kurze Mail mit Link auf `/mine`, wenn der Verein das einschaltet. Dazu kommt ein kleiner Befund aus S5-i: Eigene Daten werden nur noch mit frischem Register ausgeliefert. Die Erreichbarkeit im Kern (Teil B) ist ein eigener Kern-Job, siehe „Später“. Die Mail funktioniert ohne ihn.

## Umfang
- **`module.json`:** `version` → `2026.11.13`. `permissions` bekommt zusätzlich `core.mail.send`, `provides.mail` bekommt `[{kind: "spenden.receipt-ready", name: {de: "Zuwendungsbestätigung liegt bereit", en: "Donation receipt ready"}}]`. Die neue Berechtigung löst beim Update die Zustimmung aus.
- **Migration `0008_receipt_mail.sql`** (nur Zusätze):
  - `settings.member_mail INTEGER NOT NULL DEFAULT 0 CHECK (0,1)`: Vereinsschalter, ab Werk **aus**. So schickt das Update allein keine Mail.
  - Tabelle `receipt_mails`: `receipt_id` PK, FK `receipts`, `ON DELETE CASCADE`. Dazu `state` mit `CHECK IN ('PENDING','QUEUED','FAILED','SKIPPED')`, `code TEXT` (z. B. `no_account`, `revoked`, `invalid`, `forbidden`), `message_id`, `attempts`, `not_before`, `updated_at`. Bestehende Bestätigungen bekommen keine Zeile, rückwirkend geht also nichts raus.
- **Ausstellen** (`IssueReceipt`, einzeln und im Lauf): Ist `member_mail` an und der Spender ein Mitglied (`donors.member`), entsteht in **derselben Transaktion** eine Zeile `PENDING`. Externe Spender bekommen nie eine Zeile.
- **Widerruf** (`RevokeReceipt`): Er setzt in derselben Transaktion `PENDING` → `SKIPPED/revoked`. Ist die Mail schon `QUEUED`, bleibt sie dort; der Kern holt sie nicht zurück (siehe Mensch-Prüfpunkt).
- **Neues Paket `internal/receiptmail`:** Sender nach dem Muster von `notify` (`POST <VOS_CORE_URL>/api/v1/module/mail`, Basic-Auth, 5 s Zeitlimit, nichts im Log außer Status). Dazu `Loop` mit Takt 1 min, je Takt höchstens 50 Zeilen `PENDING` mit `not_before ≤ jetzt`. Je Zeile:
  1. Bestätigung nicht `ISSUED` → `SKIPPED/revoked`.
  2. Mitglied im Register ohne Konto (`sub`) oder nicht mehr im Register → `SKIPPED/no_account`.
  3. Register nicht frisch zu bekommen → Zeile bleibt, Backoff.
  4. Sonst Aufruf mit `to.member` = Pseudonym, `kind` = `spenden.receipt-ready`, `key` = `receipt-ready/<receipt-id>`.
  - Antwort `202` → `QUEUED` mit `message_id` und Protokoll `RECEIPT_MAIL_QUEUED` (object = Bestätigung, sub leer, ohne detail).
  - `429`, `5xx` oder kein Netz → Backoff `not_before` 1/5/15/60 min. Nach 10 Versuchen `FAILED/unavailable`.
  - `400`/`401`/`403`/`404` → `FAILED` mit Code.
  - Ohne `VOS_MODULE_URL`, Core-URL oder Secret läuft der Loop nicht, und die Zeilen bleiben `PENDING`.
- **`coredir`:** Neu ist `AccountOf(ctx, member) (hasAccount bool, err)`. **Kleinkram S5-i:** `MemberOfSub` und `AccountOf` antworten nur aus einem Register, das höchstens `FreshFor` (30 s) alt ist. Ist es älter, fragen sie den Kern. Scheitert das, gibt es `ErrUnavailable` statt des veralteten Caches, und `/api/my*` antwortet `503 core_unavailable`. `Members`/`MemberKnown` behalten `StaleFor`.
- **Mailtext** (`internal/receiptmail/text.go`, de/en, fest im Code, weil der Kern die Sprache des Kontos wählt). Ohne Betrag, ohne Nummer, ohne Namen, ohne Anhang:
  - de, Betreff „Deine Zuwendungsbestätigung liegt bereit“. Text: „Hallo,\n\nder Verein hat dir eine Zuwendungsbestätigung ausgestellt.\n\nEine Abschrift für deine Unterlagen findest du nach der Anmeldung unter „Meine Spenden“:\n<VOS_MODULE_URL>/mine\n\nDas unterschriebene Original bekommst du vom Verein.“
  - en, Betreff „Your donation receipt is ready“. Text: „Hello,\n\nthe club has issued a donation receipt for you.\n\nAfter signing in, you can view a copy for your records under “My donations”:\n<VOS_MODULE_URL>/mine\n\nThe club will give you the signed original.“
  - Den Fuß mit Modul- und Vereinsname setzt der Kern.
- **API/Oberfläche:** `GET`/`PUT /api/settings` bekommen das Feld `member_mail` (bool, Recht `spenden.einrichten`, Protokoll wie die übrigen Einstellungen). `web/spenden/src/pages/settings.tsx` bekommt einen Schalter „Mitglieder per E-Mail informieren, wenn eine Bestätigung ausgestellt ist“ mit Hilfetext. Texte unter `settings.memberMail.*`.
- **Pflicht-Endpunkte:**
  - `/vos/export` des Mitglieds nennt je Bestätigung `mail_state`.
  - `/vos/erase` folgt der Bestätigung (CASCADE). Die Löschfrist der Bestätigungen ändert sich nicht.
  - `/vos/records` bekommt den Zweck „Hinweis an das Mitglied, dass eine Bestätigung bereitliegt“ mit Empfänger Kern/Vereinspostfach und Frist wie die Bestätigung.
  - `fakecore` bekommt `POST /api/v1/module/mail` (zählt Aufrufe je `key`).
- **Doku:** `modules/spenden/README.md`, `docs/datenschutz/spenden.md` und die Hilfe `docs/hilfe/{de,en}/spenden.md` (Schalter, Mail, Zeitpunkt, Widerspruch).

## Nicht im Umfang
Status-Abfrage beim Kern (`sent`/`no_address`) und deren Anzeige. Mail bei Widerruf oder Ersatz. Erinnerungen. Abbestellen je Mitglied. Original als Download. Sichtbarkeit von `/mine` im Raster und auf dem Schreibtisch (Kern-Job, siehe „Später“).

## Akzeptanzkriterien
1. `vos module validate` akzeptiert das Manifest (`core.mail.send`, `provides.mail`, `2026.11.13`). Die Migration 0008 läuft auf einer Datenbank mit Daten aus 0007 und legt für vorhandene Bestätigungen keine Zeile an.
2. Mit `member_mail` = an legt das Ausstellen für ein Mitglied genau eine Zeile `PENDING` an, einzeln und im Jahreslauf. Bei einem externen Spender oder mit `member_mail` = aus entsteht keine Zeile (Tabellentest). Scheitert das Ausstellen, entsteht auch keine Zeile.
3. Ein Widerruf vor dem Takt setzt `SKIPPED/revoked`, und `fakecore` bekommt keinen Aufruf.
4. Ein Mitglied ohne Konto im Register bekommt `SKIPPED/no_account` und keinen Aufruf. Mit Konto gibt es genau einen Aufruf mit `kind` `spenden.receipt-ready` und `key` `receipt-ready/<id>`, danach `QUEUED` und `RECEIPT_MAIL_QUEUED`.
5. Idempotenz: Stürzt der Worker nach dem `202` vor dem Commit ab (Test-Hook) und wiederholt den Aufruf, nutzt er denselben `key`. Pro Bestätigung zählt `fakecore` genau einen `key`.
6. `429`/`503`/Netzfehler lassen die Zeile `PENDING` mit wachsendem `not_before`. `403` ergibt `FAILED/forbidden`. Je Takt gehen höchstens 50 Aufrufe raus (Test mit 120 Zeilen).
7. Golden-Test für den Betreff und Text in de und en: Der Body enthält den Link `<VOS_MODULE_URL>/mine` und weder Nummer noch Betrag noch Namen der Testdaten. Es gibt keinen Anhang und kein HTML.
8. Kleinkram: Ist der Kern nicht erreichbar und das Register älter als `FreshFor`, antworten `GET /api/my` und `POST /api/my/receipts/{id}/copy` mit `503 core_unavailable`. Der S5-i-Test AK8 ist entsprechend umgestellt. `GET /api/members` nutzt weiter `StaleFor`.
9. `PUT /api/settings` mit `member_mail` geht nur mit `spenden.einrichten` und schreibt das Protokoll. vitest: Der Schalter steht auf der Einstellungsseite, alle Texte kommen aus i18n de und en, es gibt keine festen Farben.
10. `/vos/export` nennt `mail_state`, `/vos/records` den neuen Zweck. `sdk/vosconform` ist grün. Nach einem Erase gibt es keine `receipt_mails` des Mitglieds mehr.
11. Die Logs des Workers enthalten nur Anzahlen und Status-Codes, kein Pseudonym, keine Bestätigungs-ID und keinen Key (Test mit Log-Puffer).
12. `./scripts/check` und `./scripts/browsercheck --module spenden` (Einstellungsseite) sind grün. README, Verarbeitungsverzeichnis und Hilfe de/en sind nachgezogen.

## Sicherheit & Datenschutz
- **Empfänger:** Mails gehen nur an Mitglieder mit Konto. Das Modul nennt nur das Pseudonym, die Adresse kennt nur der Kern, und Externe bekommen nie eine Mail. Die Prüfung auf ein Konto läuft fail-closed mit frischem Register.
- **Inhalt:** Kein Betrag, keine Nummer und kein Anhang, nur der Hinweis und der Link. Wer die Mail mitliest, erfährt nur, dass eine Zuwendung bestätigt wurde. Die Daten selbst sieht man erst nach der Anmeldung (S5-i).
- **Speicherung:** `receipt_mails` enthält keine Personendaten außer dem Bezug auf die Bestätigung und folgt deren Frist. `RECEIPT_MAIL_QUEUED` folgt `AuditYears`.
- **Modulgrenzen:** Nur die Kern-API (`core.mail.send`, `core.register.read`), Zustimmung beim Update. Kein Kern-Code in diesem Job.
- **Mensch-Prüfpunkte:**
  1. **Wortlaut** de/en wie oben. Vorschlag: Du-Form wie im Kern und „Zuwendung“ statt „Spende“, weil Sammelbestätigungen auch Mitgliedsbeiträge enthalten können.
  2. **Pflichtmitteilung oder widersprechbar:** Empfohlen ist eine *Einzelmitteilung ohne Abmeldelink*, wie jede Modulmail (`sdk/mail.md`). Begründung: Sie gehört zum Zuwendungsverhältnis (Art. 6 Abs. 1 lit. b DSGVO, Bestätigung nach § 50 EStDV) und ist keine Werbung. Der Verein schaltet sie bewusst ein (Schalter ab Werk aus). Ein Widerspruch je Mailart folgt mit Kern K5-ii-f. Bis dahin richtet ein Mitglied einen Widerspruch formlos an den Verein, und der schaltet aus. `core.mail.mandatory` passt nicht, denn das ist ein Kern-Recht für Rundmails.
  3. **Zeitpunkt:** Empfohlen ist der Versand sofort nach dem Ausstellen, asynchron über den Worker. Im Jahreslauf erhält jeder Spender ohnehin nur eine Sammelbestätigung, höchstens 500 je Lauf. Der Takt des Kerns verteilt den Versand, und die Grenze von 2 000 offenen Mails wird nicht erreicht. Gesammelt zu senden brächte nichts.
  4. **Widerruf nach `QUEUED`:** Die Mail geht trotzdem raus, und der Link zeigt dann keine Abschrift mehr (S5-i: widerrufen = `404`). Ist das hinnehmbar?

## Bedienung
Kein neuer Assistent. Unter *Einstellungen* gibt es einen Schalter mit dem Hilfetext „Mitglieder mit Konto bekommen eine kurze E-Mail ohne Betrag mit Link auf ‚Meine Spenden‘. Gilt für Bestätigungen, die ab jetzt ausgestellt werden.“ Nur Material-3-Tokens, alle Texte über i18n (de und en).

## Vorbild
- Benachrichtigungen bei Home Assistant: Das Modul meldet die Mailart an, der Kern stellt zu.
- hitobito „Rechnung verschickt“: Die Mail enthält einen Link statt des Belegs.
- Im eigenen Code: `notify` und `daily` (Schlüssel erst nach Annahme durch den Kern) sowie `sdk/mail.md`.

## Später
- **Kern-Job (Teil B), Vorschlag für die Backlog-Zeile:**
  - „Kern K?: Selbstbedienung der Module – `provides.self_service` `{path, name{de,en}}` im Manifest (Schema additiv, höchstens ein Eintrag, Pfad wie `provides.setup`).
  - Neue Funktion `access.SelfServiceVisible`: jedes Konto mit Mitglied, keine Gäste, Modul aktiv. `ModuleVisible` bleibt unverändert.
  - `GET /api/v1/topbar` bekommt additiv `self_service` (Einträge „Meine …“ im App-Raster unter ‚Für mich‘) und eine Kachel `core.selfservice` auf dem Schreibtisch.
  - Keine Migration (gespeichertes Manifest). Keine neue Berechtigung, aber ein Hinweis im Update-Dialog.
  - Danach setzt spenden `provides.self_service: {path: "/mine", name: „Meine Spenden“}` (Image-Sprung).“
- **Modul:**
  - Status-Abfrage `GET /api/v1/module/mail/{id}` mit Anzeige von `sent`/`no_address` in der Bestätigungsliste. Bei `no_address` wird ein Brief vorgeschlagen.
  - Abbestellen je Mailart (nach K5-ii-f).
  - Hinweis bei Widerruf einer schon gemeldeten Bestätigung.
  - Original als Download (nach R8).

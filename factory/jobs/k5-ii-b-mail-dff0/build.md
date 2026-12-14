## Runde 1
Status: FERTIG
Commits:
- 4e6467ce core: retry and pace mail, mandatory notices, core.mail.send
- e9737921 web: mandatory notices, pace, own objection, invite hints
- 1447517f docs: mail delivery, mandatory notices and module mail
- 008b8ebf browsercheck: mandatory notice, club mail switch, e-mail settings
Geändert:
- `core/internal/store/migrations/0049_mail_delivery.sql` – Drosselung in `mail_settings`; `mail_broadcasts`/`mail_broadcast_recipients`/`mail_objections` neu aufgebaut unter `foreign_keys(1)` (neue Tabellen anlegen, kopieren, alte Warteschlange vor alten Läufen löschen, dann umbenennen; `RENAME` biegt den FK der neuen Warteschlange um); neue `mail_module_messages`.
- `core/internal/store/maildelivery_test.go` – AC 4: offener Lauf, Warteschlange, Widerspruch überleben; FK zeigt danach auf `mail_broadcasts`, Kaskaden funktionieren, `foreign_key_check` leer, neue CHECKs.
- `core/internal/mail/{send.go,pacer.go,mail.go,http.go}` – `SendError.Temporary` (timeout/unreachable/4xx), `Backoff`, `MaxAttempts`, gemeinsamer `Pacer` (Abstand je Minute, Fenster je Stunde, `Hold`), `Limits`, `per_minute`/`per_hour` in GET/PUT.
- `core/internal/broadcast/*` – Wiederholung mit `attempts`/`not_before` und Hold, Worker nimmt nur fällige Einträge, endgültige Fehler zählen für „5 in Folge“; Pflichtmitteilung (`mandatory`, Ziel `club`, nur vereinsweit, ohne Widerspruchsfilter/Abmeldelink, eigener Fuß); `retry_at`/`mandatory` in der Liste; `fields.max` bei 429; `GET/PUT/DELETE /api/v1/me/mail-objection`, `GET /api/v1/mail/objections/{member_id}`; Prüfeinträge `mail.objection_withdrawn`, `mandatory` an `mail.broadcast`.
- `core/internal/modmail/*` (neu) – `core.mail.send`: Back-Channel-Handler (Basic, Manifest, 64 KiB, Grenzen 2 000 offen/5 000 pro Tag), Auflösung des Pseudonyms über alle Mitglieder, Sprache des Kontos, Idempotenz je `key` 90 Tage, Worker mit Pacer/Backoff, Aufräumlauf, Auskunft, `mail.module_send`.
- `core/internal/invitemail`, `core/internal/auth` – `password_missing` in der Vorab-Abfrage; `Retry-After` und `fields.retry_after` bei `rate_limited` (optionale Schnittstelle `auth.InviteRetrier`).
- `core/internal/manifest/manifest.go` – Konstante `MailSend`.
- `core/internal/records/records.go` – neuer Eintrag `mail_module`, `mail_broadcast` ergänzt (Pflichtmitteilung, `self`, Wiederholung).
- `core/internal/i18n/locales/{de,en}.json` – Fuß der Pflichtmitteilung und der Modulmail, Abschnitt `module_mails`, Satz zum Versandprotokoll; Report-Goldens neu.
- `core/cmd/vos-core/*` – gemeinsamer Pacer, Modmail-Service/Worker/Aufräumlauf/Back-Channel-Route, Auskunftsabschnitt `module_mails`, neue Broadcast-Routen; Wiring-Tests.
- `sdk/contracts/mail-message.v1.json`, `mail-status.v1.json`, `sdk/mail.md`, `sdk/kern-erreichen.md`, `sdk/vosconform/validate_test.go` – Verträge und Doku.
- `web/app/src/...` – Pflichtmitteilung im Rundmail-Formular, Limit-Texte mit `{{max}}`, Wiederholungs-Hinweis, Drosselfelder unter „Erweitert“, Schalter „Rundmails“ unter Meine Daten (`components/mail-objection.tsx`), Hinweis am Mitglied, Einladungsdialog (password_missing, beide Ursachen mit Link, Wartezeit, Wartetext); vitest.
- `web/e2e/flows/core/{rundmail,meine-daten,mitglieder,e-mail}.spec.ts`, `docs/browserpruefung.md` – browsercheck für Pflichtmitteilung, Rundmail-Schalter, Hinweis am Mitglied, E-Mail-Einstellungen (neuer Flow `core/e-mail`).
- `docs/e-mail.md`, `docs/datenschutz/{rundmail,modulmail,auskunft}.md`, `docs/rollen.md`, `docs/hilfe/{de,en}/{e-mail,rundmail}.md` – Doku.
Prüfungen: ./scripts/check – grün (inkl. Verträge, i18ncheck, vitest 2348/2348 in web/app ohne `--testTimeout`-Anpassung). `./scripts/browsercheck --core` – grün, 144/144 (36 Abläufe × 360 px/Desktop × hell/dunkel), keine axe-/CSP-Befunde; neu `core/e-mail`, erweitert `core/rundmail`, `core/meine-daten`, `core/mitglieder` (Bericht .cache/browsercheck/20261121T140147Z).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Backoff-Semantik: Nach dem 1.–4. vorübergehenden Fehler wartet ein Empfänger 1/5/15/60 min; der 5. vorübergehende Fehler ist endgültig (`mail.MaxAttempts = 5`, AC 2 „nach 5 vorübergehenden Fehlern failed“). `Backoff(5) = 240 min` existiert wie in AC 1 verlangt, wird aber nicht gebraucht – die Spec ist hier in sich nicht ganz eindeutig; `attempts` bleibt so ≤ 4 (CHECK erlaubt 0–5).
- `Hold` setzt den Pacer bis zum `not_before` des fehlgeschlagenen Eintrags (wächst also mit dessen Backoff). Ein Server, der länger als ~81 min gestört ist, lässt die betroffenen Empfänger endgültig scheitern.
- Pacer: Minute als gleichmäßiger Abstand (60/per_minute s), Stunde als gleitendes Fenster; nach Neustart wartet die erste Mail einen Abstand, die Stundenzählung beginnt neu (dokumentiert).
- Abgebrochener Worker (Kontext beendet) gilt als `timeout`, also vorübergehend: der Empfänger kommt mit `attempts+1` zurück statt als failed zu zählen.
- `mandatory` geht mit jedem Ziel (auch Abteilung/Gruppe), nur `club` verlangt `mandatory`; Pflichtmitteilung immer nur vereinsweit (403 mit genanntem Recht `core.mail.broadcast`).
- `PUT /api/v1/me/mail-objection` lässt einen vorhandenen Widerspruch (`link`/`admin`) unverändert; nur ein neuer bekommt `source=self`.
- Modulmail ohne eingerichtetes Postfach endet als `failed`/`not_configured` (kein Retry). Modulname im Fuß aus dem registrierten Manifest (Sprache der Mail, sonst de/en, sonst ID).
- Rate-limit bei Einladungen: Antwort bleibt `201`; `fields.retry_after` steht in diesem 201-Body (Spec verlangt `fields.retry_after`).
- `scripts/check` meldet einen schon vorher vorhandenen gofmt-Befund in `sdk/vosconform/conformtest/conformtest_test.go` nicht (sdk liegt außerhalb der gofmt-Prüfung); nicht angefasst.
- Oberfläche: Die übrigen 23 Sprachdateien haben in `broadcast.error.limit.*` noch feste Zahlen (kein `{{max}}`); de/en sind umgestellt. Der Hinweis am Mitglied fragt `GET /api/v1/mail/objections/{id}` bei jedem Aufruf der Mitgliedsseite und schweigt bei 403/404. Die Wartezeit-Meldung der Einladung nutzt i18next-Plurale mit `{{count}}` (`rateLimitedWait_one/_other`). Ein Lauf mit Ziel `club` heißt in der Liste „Alle Mitglieder“.
- Die Web-Teile hat ein Sub-Agent nach meiner API-Beschreibung gebaut; ich habe Diff, Tests und browsercheck geprüft.

## Runde 2
Status: FERTIG
Commits:
- 9555e2a9 core: hold mail only for server failures, drop mail of removed modules
- ad2ab34a web: retry texts, "unsubscribed" wording, retry button for club mail
- ab9217a4 docs: server hold, stop during send and module_removed
Geändert:
- `core/internal/mail/send.go` – `SendError.Server` (timeout, unreachable, 421 oder 4xx vor RCPT) und `SendError.MaybeAccepted` (Fehler beim Warten auf die Antwort zum Datenende, neue Stufe `stageDataEnd`).
- `core/internal/mail/pacer.go` – `MaxHold = 5 min`, `HoldFor(err, attempts)` (0 bei empfängerbezogenen Fehlern, sonst `min(Backoff, MaxHold)`), `Retry(err, attempts, stopped)`; Kommentar zu `MaxAttempts`/`Backoff(5)`.
- `core/internal/broadcast/worker.go`, `core/internal/modmail/worker.go` – Hold nur noch über `HoldFor`; bei Abbruch des Workers (ctx beendet) nur Wiederholung, wenn die Mail nicht angenommen sein kann.
- `core/internal/modmail/{modmail,worker}.go` – Pflicht-Option `MaySend`; vor jeder Mail prüft der Worker sie, sonst `failed`/`module_removed`, Inhalt geleert, Prüfeintrag.
- `core/cmd/vos-core/modmail_wiring.go` – `MaySend` aus den registrierten Clients (installiert und `core.mail.send` im Manifest).
- Tests: `mail` (`TestFailScope`, `TestHoldFor`, `TestRetry`), `broadcast` (`TestServerFailureHolds` 421/unreachable bei Versuch 4 hält 5 statt 60 min; `TestRecipientFailureHoldsNothing` 452 hält weder andere Empfänger noch eine Pflichtmitteilung auf; `TestStopDuringSend`; `TestTemporaryFailureRetried` ohne Hold angepasst), `modmail` (`TestHoldOnlyForTheServer`, `TestModuleRemoved`), Wiring-Test (Client entfernt → `module_removed`).
- `web/app/src/locales/{de,en}.json` – `broadcast.rules.retry` passend zum Verhalten (1/5/15/60 min, fünfter Versuch endgültig); „abbestellt“ statt „widersprochen“ (`objection.member`); Art.-6-Verweis aus `mandatory.hint` entfernt; `error.rate_limited` ohne feste Zahlen; `passwordMissing` mit `{{path}}`; `objection.retry`.
- `web/app/src/components/invite-dialog.tsx` – Menüpfad aus `nav.admin`, `nav.club`, `mail.menu`.
- `web/app/src/components/mail-objection.tsx` (+ Test) – Knopf „Erneut versuchen“, wenn das Laden fehlschlägt.
- `docs/e-mail.md`, `docs/hilfe/{de,en}/{e-mail,rundmail}.md`, `docs/browserpruefung.md`, `sdk/mail.md`, `sdk/contracts/mail-status.v1.json` – Hold-Regel samt Spec-Abweichung, Abbruch/Zeitüberschreitung, `module_removed`, Wiederholungstexte, Rechtsgrundlage der Pflichtmitteilung in Klammern in der Hilfe.
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core --flow core/rundmail`, `core/e-mail`, `core/meine-daten`, `core/mitglieder` – je 4/4 grün (Berichte .cache/browsercheck/20261121T141924Z, …142001Z, …142016Z); einziger Hinweis: axe „color-contrast ungeprüft“ im Bestätigungsdialog der Rundmail (Overlay, kein Befund, unverändert).
Review-Punkte:
- Code 1 / Security 2 (Hold): behoben. **Abweichung von der Spec (AK 2 „451 beim 2. Empfänger … hält den Versand an“):** Hold gibt es nur noch bei Störungen von Server oder Verbindung (timeout, unreachable, 421, 4xx vor RCPT) und höchstens 5 min (`mail.MaxHold`). Empfängerbezogene 4xx (450/451/452 bei RCPT oder nach DATA) verzögern nur diesen Empfänger über `not_before`. Grund: Sonst hielte jedes volle Postfach den ganzen Kernversand bis zu 60 min an, auch Pflichtmitteilungen und Modulmails. Der AK-2-Test prüft den 451 jetzt ohne Hold, die Hold-Wirkung prüft `TestServerFailureHolds`.
- Code 2 (Herunterfahren): behoben. Wiederholung nach Abbruch nur, wenn der Fehler vor der Antwort auf das Datenende lag (`MaybeAccepted` falsch); sonst `failed` wie früher. Eine echte Zeitüberschreitung nach dem Datenende wird weiter wiederholt (AK 1: timeout ist vorübergehend); die Restgefahr einer doppelten Mail steht in docs/e-mail.md.
- Code 3 (`Backoff(5)`): Kommentar ergänzt; `Backoff(5)` bleibt, weil AK 1 `Backoff(1..5)` = 1/5/15/60/240 verlangt.
- Code 4 (`memberOf`): nicht geändert, als Folge. Das Pseudonym ist ein HMAC aus Modul und Mitglied und lässt sich nicht umkehren. „Gezielt einmal berechnen“ ginge nur mit einer gespeicherten Zuordnung Pseudonym → Mitglied (eigene Tabelle oder Cache je Modul, zu pflegen bei neuen und gelöschten Mitgliedern). Das ist kein kleiner Eingriff. Bei der heutigen Größe ist O(Mitglieder) tragbar, das Review sagt „beobachten“.
- Security 1 (Modul entfernt): behoben (`MaySend`, `module_removed`, Inhalt geleert, Tests im Paket und im Wiring).
- UX 1 (Wiederholungstexte): behoben (Oberfläche de/en, Hilfe de/en, docs/e-mail.md, sdk/mail.md).
- UX 2 (abbestellt/widersprochen): behoben in der Oberfläche; „Widerspruch“ bleibt nur in Datenschutz- und Entwicklerdoku als Rechtsbegriff (Art. 21).
- UX 3 (Artikel im Schalterhinweis): behoben, Rechtsgrundlage steht in Klammern in der Hilfe zur Pflichtmitteilung.
- UX 4 (rate_limited): Feste Zahlen entfernt, **ohne** `{{max}}`. Der allgemeine Text erscheint nur, wenn die Antwort kein bekanntes `fields.limit` mit Zahl `fields.max` hat. Dann gibt es keinen Wert für `{{max}}`, und die Fälle mit Zahl decken `limit.*` schon ab. Der Hinweis auf „23 weitere Sprachdateien“ trifft nicht zu: Außer de/en hat keine Sprache `broadcast.*`, sie fallen auf Englisch zurück.
- UX 5 (Menüpfad): behoben, der Pfad wird aus `nav.admin`, `nav.club` und `mail.menu` gebaut.
- UX 6 (Erneut versuchen): behoben, mit vitest.
- UI-Niedrigbefunde: laut Vorgabe nicht bearbeitet.
Hinweise für Reviewer:
- `SendError.Server`/`MaybeAccepted` setzt nur `mail.fail`; Tests anderer Pakete bauen `SendError` direkt und setzen die Felder selbst.
- Die Schranke „Server länger als ~81 min gestört → failed“ gilt jetzt je Empfänger. Mit dem 5-min-Hold kommt jeder Empfänger nach seinem eigenen Backoff dran.
- `MaySend` liest bei jeder Modulmail die Client-Liste (wenige Zeilen). Ein Lesefehler gilt als Fehler des Schritts, nicht als „entfernt“.

## Merge mit main
Status: FERTIG
Commits: 3b1a462b Merge branch 'main' into factory/k5-ii-b-mail-dff0
Konflikte (beide Seiten vereinigt):
- `core/cmd/vos-core/main.go`: `authSvc.SetAddressFromScope(membersSvc.AddressFromScope)` (4-iv) plus gemeinsamer `mailPacer` und `newBroadcast(…, mailPacer)` (K5-ii-b).
- `web/app/src/lib/accounts.ts`: `InviteMailStatus.reason` mit `password_missing` (K5-ii-b) und `addressFromScope` (4-iv); der Parser kannte schon beides.
- `docs/e-mail.md`: Vorab-Abfrage nennt `password_missing` und `address_from_scope`; den Satz von main „Postfach mit unlesbarem Passwort zählt hier als `not_configured`“ gestrichen, weil K5-ii-b dafür jetzt `password_missing` meldet.
- `docs/browserpruefung.md`: `core/mitglieder` und `core/rundmail` mit den Ergänzungen von K5-ii-b (Abbestellt-Hinweis, Pflichtmitteilung, `retry_at`), `core/einladung` mit dem Schritt „Neuer Link“ mit `address_from_scope` aus 4-iv.
Nachgezogen: `web/app/src/components/mail-objection.test.tsx` erwartet bei `password_missing` jetzt auch `addressFromScope: false` (Parser von 4-iv liefert das Feld immer).
Inhaltlich geprüft (automatisch gemergt): `invite-dialog.tsx`/Test, `member-edit.tsx`, `auth/invitemail.go`, `http_accounts.go`, Locales de/en. Die Hinweise schließen sich im Ablauf aus: `address_from_scope` erscheint im Schritt „ask“ (nur wenn Versand möglich), `password_missing` als Ergebnis nach dem Anlegen, wenn kein Versand möglich war. Beide Texte in de/en vorhanden.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core --flow core/einladung – exit 0; ./scripts/browsercheck --core --flow core/rundmail – exit 0.

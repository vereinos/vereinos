## Runde 1
Status: FERTIG
Commits: 825535e1 spenden: mail "receipt ready" over core.mail.send (S5-ii)
Geändert:
- `modules/spenden/module.json` – Version 2026.11.13, `core.mail.send`, `provides.mail` mit `spenden.receipt-ready` (AK 1).
- `internal/store/migrations/0008_receipt_mail.sql` – nur Zusätze: `settings.member_mail` (Default 0) und `receipt_mails` (FK mit CASCADE, CHECKs auf state/code/message_id), Index für fällige Zeilen; 0001–0007 unverändert.
- `internal/store/settings.go` – `member_mail` lesen/schreiben; im PUT `nil` = gespeicherter Wert bleibt (der Einrichtungs-Assistent und alte Clients schalten nichts versehentlich aus).
- `internal/store/receiptmail.go` (neu) – Zeile anlegen in der Ausstell-Transaktion, `PendingMails`, `MailQueued` (+ `RECEIPT_MAIL_QUEUED` ohne sub/Detail), `MailDone`, `MailRetry`.
- `internal/store/receipts.go`, `revoke.go`, `audit.go`, `subjects.go` – Ausstellen legt `PENDING` an (nur Mitglied + Schalter an), Widerruf `PENDING` → `SKIPPED/revoked`, Export `mail_state`, Erase löscht die `receipt_mails` des Mitglieds.
- `internal/coredir/coredir.go` – `AccountOf`; `MemberOfSub`/`AccountOf` nur aus höchstens `FreshFor` altem Register, sonst `ErrUnavailable`; `Members`/`MemberKnown` behalten `StaleFor`.
- `internal/receiptmail/` (neu) – `text.go` (Betreff/Text de/en, einzige Stelle), `sender.go` (Muster notify, 5 s), `worker.go` (Takt 1 min, 50 je Takt, Backoff 1/5/15/60 min, 10 Versuche, 4xx → FAILED mit Code, Fehler des Kerns beendet den Takt, Test-Hook `accepted`).
- `cmd/spenden/main.go` – Worker nur mit Modul-URL, Core-URL und Secret.
- `internal/fakecore/fakecore.go` – `POST /api/v1/module/mail` (gleicher key → gleiche id, `MailKeys` zählt je key), `SetMailStatus`, `SetNoAccount`.
- `internal/api/records.go` – Eintrag `receipt_mails` (Empfänger Kern, Frist wie Bestätigung), Audit- und Register-Zweck ergänzt.
- `web/spenden` – Schalter (role=switch) im Formular Vereinsdaten mit Hinweis und Hilfe-Link, ohne `spenden.einrichten` nur Text; Texte `settings.memberMail.*` de/en; Typen, Fake-Server, Tests.
- `web/e2e/flows/spenden/einrichtung.spec.ts`, `docs/browserpruefung.md` – Ablauf prüft den Schalter (aus), Hinweis und Hilfe.
- Doku: `modules/spenden/README.md` (Abschnitt „Mail an Mitglieder“, API, Audit, Pflicht-Endpunkte), `docs/datenschutz/spenden.md` (Zeile `receipt_mails`, Absatz S5-ii, frisches Register), Hilfe de/en (`spenden-bestaetigungen.md#mail`, Verweis in `spenden.md`).
Tests (Auswahl): store `TestIssueQueuesMail` (Tabelle: Mitglied/extern/aus, einzeln/Sammel), `TestIssueFailsNoMail`, `TestRevokeSkipsMail`, `TestMailRows`, `TestMailFollowsReceipt`, `TestMigration0008`; receiptmail `TestText` (Literal-Golden de/en + Body ohne Nummer/Betrag/Namen/HTML), `TestRun`, `TestCrashAfterAccept`, `TestBackoff`, `TestRegisterDown`, `TestBatch` (120 Zeilen → 50), Log-Prüfung in allen; coredir `TestAccountOf`, `TestMemberOfSub` umgestellt; api `TestSettingsMemberMail`, `TestRunQueuesMails` (Lauf, Export mit vosconform, Erase, Records), `TestMineStale` umgestellt (S5-i AK 8); vitest Schalter de/en/nur lesen; main `TestMailWorker`.
Prüfungen: ./scripts/check – grün (`# skipped 0`); ./scripts/browsercheck --module spenden – grün (40/40), danach `--flow spenden/einrichtung` mit dem neuen Schalter-Schritt grün (4/4).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Erase: Die Spec sagt „/vos/erase folgt der Bestätigung (CASCADE)“, AK 10 verlangt aber „nach einem Erase keine receipt_mails des Mitglieds mehr“. Da die Bestätigungen eines gelöschten Mitglieds bleiben, löscht `EraseMember` die Zeilen ausdrücklich (keine Mail nach Löschung); CASCADE greift zusätzlich beim Fristlauf.
- Ein Ausfall des Registers zählt wie ein Ausfall des Mail-Endpunkts als Versuch (Backoff, nach 10 Versuchen `FAILED/unavailable`), und jeder Fehler des Kerns beendet den Takt, damit bei Ausfall nicht 50 Aufrufe ins Leere gehen.
- Codes bei 4xx: 400/413/415 `invalid`, 401 `unauthorized`, 403 `forbidden`, 404 `not_found`; ein 2xx ohne gültige `id` wird wie ein vorübergehender Fehler behandelt.
- Der Schalter wird mit „Speichern“ der Vereinsdaten gespeichert (PUT verlangt die Pflichtfelder); der Assistent zeigt ihn nicht, reicht den Wert aber unverändert durch.
- Hilfe: `docs/hilfe/de/spenden.md` war schon an der Grenze von 60 Zeilen, daher steht der Abschnitt in `spenden-bestaetigungen.md#mail` (ein Absatz).
- Wortlaut steht nur in `internal/receiptmail/text.go`; `TestText` vergleicht wörtlich. Mensch-Prüfpunkte 1–4 sind offen beim Maintainer.

## Runde 2
Status: FERTIG
Commits: da391387 Merge branch 'main' into factory/spenden-s5-ii-mail-589c · 1fb69a09 spenden: honest mail switch, counts and member 503 text (S5-ii r2)
Geändert:
- `web/spenden/src/components/switch.tsx` (neu): Material-3-Schalter, es gibt keinen in `web/ui` (web/app und imkerei nutzen auch nur native Checkboxen); nativer Checkbox-Input mit `role="switch"` über gezeichneter Spur, ganze Zeile ≥ 48 px klickbar, Daumen wandert/wächst und zeigt ein Häkchen (nicht nur Farbe), Fokusring über `peer-focus-visible`, nur Tokens.
- `web/spenden/src/pages/settings.tsx`: Schalter links vor dem Text; Hinweise „Externe/ohne Konto keine Mail, Original weiter von der Kasse“, „setzt eingerichteten E-Mail-Versand von VereinOS voraus, sonst geht keine hinaus; ob eine einzelne Mail hinausging, zeigt VereinOS hier noch nicht“, „wirkt erst nach Speichern“; Hilfe-Links `spenden-mail` und `/hilfe/e-mail` (über coreUrl via `HelpLink`); Zähler vorgemerkt/übergeben/entfallen/fehlgeschlagen (nur mit `spenden.einrichten`, nur wenn > 0).
- `modules/spenden/internal/store/receiptmail.go`, `internal/api/{server,handlers}.go`: `MailCounts` und `GET /api/settings/mail` (`spenden.einrichten`), nur Anzahlen je Stand, kein Personenbezug.
- `web/spenden/src/{api/hooks.ts,lib/api.ts,types.ts,test/fake-server.ts}`: Abfrage der Zähler.
- `web/spenden/src/pages/mine.tsx`, `components/states.tsx`: `ErrorView` nimmt einen eigenen 503-Text; `/mine` sagt „VereinOS kann deine Angaben gerade nicht prüfen. Versuch es gleich noch einmal.“ (de/en, ohne „Kern“), Wiederholen-Knopf bleibt.
- `web/spenden/src/locales/{de,en}.json`: neue Texte `settings.memberMail.{requires,save,mailHelp,counts,countsHint}`, `mine.unavailable`; `hint` ergänzt.
- `modules/spenden/internal/receiptmail/worker.go`: Abbruch beim Herunterfahren (Register oder Send) zählt nicht als Versuch und loggt nichts; `Loop` fängt einen Panic je Takt ab (Log mit Stack, ohne Werte) und läuft weiter.
- `docs/hilfe/{de,en}/spenden-mail.md` (neu): Hilfe in kurzen Abschnitten (Wer, Voraussetzung mit Link `/hilfe/e-mail`, Was du siehst, Widerruf, Widerspruch, Zustimmung beim Update), ohne „Takt des Vereinspostfachs“. Eigene Seite, weil `spenden-bestaetigungen.md` schon an der 60-Zeilen-Grenze von `hilfe_test.go` stand; dort bleibt `#mail` als kurzer Verweis (alte Links bleiben gültig). `spenden.md` verweist direkt auf die neue Seite; `hilfe_test.go` kennt die neue Seite.
- `modules/spenden/README.md`: neue Route, Zustimmung/Schalter, `not_configured` wird nicht abgefragt, Worker-Verhalten beim Herunterfahren, Stand-Anzeige.
- `web/e2e/flows/spenden/einrichtung.spec.ts`, `docs/browserpruefung.md`: Flow prüft zusätzlich Voraussetzungshinweis und beide Hilfe-Links.
- Tests: `TestShutdown`, `TestLoopRecovers` (receiptmail), `MailCounts` in `TestMailRows` (store), Zähler in `TestRunQueuesMails` und Recht in `TestRights` (api), vitest für Hinweise/Links/Zähler/ohne Recht keine Abfrage und `/mine` 503 + Wiederholen.
Prüfungen: ./scripts/check – grün (# skipped 0). ./scripts/browsercheck --module spenden – erster Lauf 38/40 (einrichtung desktop-hell: Status „gespeichert“ nach 10 s nicht sichtbar, der PUT war laut module.log 200; jahreslauf mobile-hell: `ERR_CONTENT_LENGTH_MISMATCH` auf `/api/receipts/print`, nicht angefasst – beides Last), Wiederholung voll grün 40/40 (.cache/browsercheck/20261126T155240Z).
Review-Punkte:
- UX 1 (Mailversand muss eingerichtet sein): behoben, Text am Schalter + Hilfe + Link `/hilfe/e-mail`. Einen letzten Fehlgrund zeigt das Modul nicht: `core.mail.send` antwortet auch ohne eingerichtetes Postfach `202`, `not_configured` erfährt nur die Status-Abfrage `GET /api/v1/module/mail/{id}`, die die Spec ausnimmt. Offen für eine Folge (Status-Abfrage).
- UX 2 (kein sichtbarer Stand): behoben mit ehrlichem Text und Zählern aus `receipt_mails` (vorgemerkt/übergeben/entfallen/fehlgeschlagen). Offen: Zustellstatus je Mail (Status-Abfrage beim Kern).
- UX 3 (Zustimmung): behoben in Hilfe (`spenden-mail#zustimmung`) und README. Release-Hinweis: „Spenden 2026.11.13 fragt beim Update nach der Berechtigung, E-Mails über VereinOS zu senden. Nötig für den neuen Schalter ‚Mitglieder per E-Mail informieren‘; er ist ab Werk aus, ohne Einschalten verschickt das Modul nichts.“
- UX 4 (/mine 503 ohne „Kern“): behoben, de+en, Test.
- UX 5 (Externe im Hinweis): behoben.
- UX 6 (Hilfe in Absätze, ohne „Takt des Vereinspostfachs“): behoben (eigene Seite).
- UX 7 (Widerruf nach Versand): geprüft – der Mail-Link führt auf die Liste `/mine`, nicht auf eine Abschrift; die widerrufene Bestätigung steht dort als „ungültig (zurückgezogen) – frag bei der Kasse nach“ ohne Knopf „Abschrift ansehen“. Der Text aus S5-i passt also; Hilfe sagt es jetzt so.
- UX 8 (Rücksprung nach Anmeldung): geprüft – die Modul-Anmeldung kennt kein Rücksprungziel (`session/oidc.go` Callback → `/`). Ein Mitglied ohne `spenden.lesen` landet über `/` automatisch auf `/mine` (app.tsx), der Normalfall passt also. Wer zugleich `spenden.lesen` hat (Kasse), landet auf „Zuwendungen“ und findet „Meine Spenden“ im Menü. Ein echtes Rücksprungziel wäre eine Änderung der Modul-Anmeldung → Backlog.
- UX UI Schalter: behoben (eigene Switch-Komponente, links, „wirkt nach Speichern“). Hinweis: eine gemeinsame Switch-Komponente in `web/ui` wäre sinnvoll (web/app, imkerei nutzen native Checkboxen) → Backlog.
- Code 1 (Abbruch beim Herunterfahren): behoben, `TestShutdown`.
- Code 2 (recover im Loop): behoben, `TestLoopRecovers`. (`daily.Loop` hat selbst kein recover; nicht angefasst, gehört nicht zum Job.)
- Code 3: kein Handlungsbedarf (dokumentiert).
- Code 4 (voller Browserlauf): erledigt, 40/40.
Hinweise für Reviewer: Mailwortlaut in `text.go` unverändert. Switch im Screenshot `spenden/einrichtung/*/03-vereinsdaten-ausgefullt.png` ansehen (hell/dunkel, mobil). Der Panic-Log enthält einen Stack (nur Adressen, keine Werte). `GET /api/settings/mail` gibt nur vier Zahlen.

## Runde 3
Status: FERTIG
Commits: 936e4e56 spenden: keep save/delete feedback when the page remounts (S5-ii r3)
Geändert:
- `web/spenden/src/pages/settings.tsx` – ClubForm speichert mit `mutateAsync(...).then(...)` statt `mutate(..., { onSuccess })`, damit „Vereinsdaten gespeichert.“ auch nach dem Neu-Einhängen erscheint.
- `web/spenden/src/pages/donor.tsx` – Löschen eines Spenders ebenso (dieselbe Falle, s. u.).
- `web/spenden/src/test/fake-server.ts` – `holdOnly(method, path)`: hält passende Aufrufe bis zur Freigabe, um eine Antwort nach der anderen zu geben.
- `web/spenden/src/settings.test.tsx`, `web/spenden/src/donors.test.tsx` – je ein Test, der das Rennen nachstellt.
Ursache (Befund des Orchestrators bestätigt): `useChange` wartet im Hook-`onSuccess` auf das Neuladen aller `refresh`-Schlüssel; `keys.settings` trifft per Präfix auch `keys.mailCounts` (`['settings','mail']`). Kommt GET /api/settings vor GET /api/settings/mail zurück, hängt `key={updated_at}` ClubForm neu ein. TanStack Query 5.104 ruft die Aufruf-Callbacks von `mutate` nur, solange der MutationObserver Listener hat (`mutationObserver.js`: `this.#mutateOptions && this.hasListeners()`) – nach dem Unmount also nie. Das Promise von `mutateAsync` hängt dagegen an der Mutation selbst und erfüllt sich auch dann; `onSaved` ist `setMessage` der weiter eingehängten SettingsPage.
Dieselbe Falle anderswo: Ja, beim Löschen eines Spenders (`donor.tsx`): das Neuladen von `keys.donors` macht aus `['donors', id]` ein 404 → DonorPage zeigt „nicht gefunden“, DonorView ist ausgehängt, bevor die Liste `['donors']` zurück ist → die Navigation zu /donors mit „Spender gelöscht.“ ging verloren. Test war vor dem Fix rot. Nicht betroffen: `setup.tsx` (eigener async-Ablauf ohne `useChange`), Backup (schon `mutateAsync`), Bescheide, Zuwendungs-, Spender-, Storno- und Widerrufsdialoge (deren Neuladen läuft im Hintergrund auf vorhandenen Daten, kein Eltern-`key` hängt an den Daten, nichts wird ausgehängt).
Prüfungen:
- Neue Tests vor dem Fix rot (Meldung bzw. Navigation blieb aus), danach grün.
- ./scripts/check – grün (spenden 433 Tests, `# skipped 0`).
- ./scripts/browsercheck --module spenden – exit 0, 40/40 grün (Bericht .cache/browsercheck/20261126T161354Z), einrichtung in allen vier Varianten grün.
Review-Punkte: Browserbefund des Orchestrators (einrichtung.spec.ts:49 sporadisch rot) – behoben.
Hinweise für Reviewer: Fehlerpfade unverändert: ClubForm fokussiert bei `unknown_role` weiter das Feld (Fehler kommt ohne Neuladen, also ohne Unmount); beim Löschen steht ein Fehler wie bisher über `remove.error` im Dialog, die Ablehnung des Promises wird bewusst geschluckt. Keine Änderung am Go-Teil, keine Versionsänderung.

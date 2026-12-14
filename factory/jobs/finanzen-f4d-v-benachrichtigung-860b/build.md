## Runde 1
Status: FERTIG
Commits: 1f0f3664 finanzen: notify notify_role when an approval waits (F4d-v)
(`git merge main` vorher: „Bereits aktuell“.)

Geändert:
- `modules/finanzen/module.json`: Art `finanzen.approval` („Freigabe wartet“ / „Approval waiting“), Version 2026.11.51; keine neue Berechtigung, keine Migration.
- `internal/notify/notify.go`: `Notification.URL` (`json:"url,omitempty"`) wie `imkerei/internal/tasknotify`.
- neu `internal/approvalnotice/` (+Test): Text je Aktion (de/en im Go-Code, „Offen bis TT.MM.JJJJ“ in Europe/Berlin, beim Abschluss das Jahr nur bei 4 Ziffern), Schlüssel `finanzen-approval-<id>`, `url` = Modul-Adresse + `/approvals`; `Notice` hält `approval_notice` nur im Speicher (Start `true`, `400/401/403` → `false`, jede andere Antwort → `true`, ohne Antwort unverändert). Eigenes Paket, weil Anfrage und täglicher Lauf denselben Zustand teilen müssen (`daily` darf `api` nicht importieren).
- neu `internal/api/approvalnotify.go` (+Test): `notifyApproval` nach dem Commit in `requestReverse`, `putSettings` (FOUR_EYES_OFF) und `closeYear` (CLOSE_YEAR); `context.WithoutCancel` + `notify.CallTimeout` (5 s); Log nur `route` und ggf. `status`.
- `internal/api/approvals.go`, `handlers.go`, `closing.go`: `notified` in `approvalView` und `settingsRequested`.
- `internal/api/server.go`: `Config.ModuleURL` und `Config.Approvals` (geteilt mit dem täglichen Lauf; ohne baut `newServer` eine aus `Notifier` + `ModuleURL`).
- `internal/api/ui.go` (+`ui_test.go`): `approval_notice` in `GET /api/me`.
- `internal/daily/daily.go` (+neu `approvals_test.go`): nach `ExpireApprovals` sendet `notifyApprovals` jede `PENDING`e Freigabe mit demselben Schlüssel erneut, Log nur `sent`/`failed`; `Run`/`Loop` bekommen den `*approvalnotice.Notice` (bestehende Tests mit `nil`).
- `cmd/finanzen/main.go`: eine `Notice` für API und täglichen Lauf, `ModuleURL` aus `VOS_MODULE_URL`.
- `internal/fakecore/fakecore.go`: `HoldNotify` (hängender Kern) und `DedupNotify` (Entdoppelung nach Schlüssel wie der Kern) für die Tests.
- `web/finanzen`: neu `lib/approval-notice.ts` (`noticeKey`, `useApprovalNotice`); Locales de/en: alle 11 Sätze „Sag ihr Bescheid – sie bekommt noch keine Nachricht.“ / „Tell them – they get no message yet.“ und der Satz der Karte („Sie bekommt noch keine Nachricht: Wer etwas beantragt, sagt ihr selbst Bescheid.“) → Platzhalter `{{notice}}`, neue Schlüssel `approvalNotice.sent` / `approvalNotice.tell`; `reverse-dialog.tsx`, `four-eyes-card.tsx`, `pages/closing.tsx`, `pages/approvals.tsx` (`mineText` je Aktion, auch `unknown`), `pages/ledger.tsx` (Kassenbuch-Meldung); `types.ts` (`approval_notice`, `notified`); Storno-Dialog invalidiert jetzt auch `keys.me`.
- Tests Oberfläche: `test/fake-server.ts` (`approvalNotice`, `notified`), `approvals.test.tsx`, `closing.test.tsx` (beide Fassungen je Stelle, Meldung folgt `notified`, Test „kein ‚noch keine Nachricht‘ mehr“ in de und en).
- E2E `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts`: Texte mit `notice` = „bekommt eine Nachricht“, dazu `pageFetch` auf `/api/me` → `approval_notice: true`.
- Doku: `modules/finanzen/README.md` (Stand, Rechte-Absatz, Antworten 202, `/api/me`, neuer Abschnitt „Benachrichtigung ‚Freigabe wartet‘ (F4d-v)“ mit Kasten „Nach dem Update auf 2026.11.51“), `docs/hilfe/de|en/finanzen-freigaben.md` (neuer Abschnitt „Wer bekommt Bescheid?“ `#bescheid` mit Tipp, Abschalten und Handgriff für die Administration; 47 Zeilen), `docs/hilfe/de|en/finanzen-einrichten.md` (54 Zeilen), `docs/finanzen-verfahren.md` (Abschnitt 16 „Benachrichtigung (F4d-v)“, „Später“, Änderungsverzeichnis), `docs/datenschutz/finanzen.md` (Absatz zur Benachrichtigung, 90 Tage im Kern; bewusst keine neue Tabellenzeile, weil die Tabelle `/vos/records` spiegelt und `TestRecordsDocumented` das prüft), `docs/browserpruefung.md` (Ablauf freigaben).

Stellen mit dem pauschalen Satz (Suche „keine Nachricht“ / „Bescheid“ / „no message“ im ganzen Repo), jetzt bedingt:
- `web/finanzen/src/locales/de.json` und `en.json`: `reverse.fourEyes`, `reverse.requested`, `settings.fourEyes.text`, `settings.fourEyes.offText`, `settings.fourEyes.offRequested`, `settings.fourEyes.waiting`, `closing.close.fourEyes`, `closing.close.requested`, `approvals.mineText`, `approvals.fourEyesOff.mineText`, `approvals.closeYear.mineText`, `approvals.unknown.mineText`.
- Verwendet in `components/reverse-dialog.tsx` (Storno-Dialog), `pages/ledger.tsx` (Kassenbuch-Meldung, nach `notified`), `components/four-eyes-card.tsx` (Karte, Rückfrage, Meldung nach `notified`), `pages/closing.tsx` (Dialog, Meldung nach `notified`), `pages/approvals.tsx` (`mineText`).
- `docs/hilfe/de|en/finanzen-freigaben.md` (#beantragen), `docs/hilfe/de|en/finanzen-einrichten.md` (#vier-augen).
- Tests: `approvals.test.tsx`, `closing.test.tsx`, E2E `freigaben.spec.ts`.
- Nicht betroffen (anderer Sinn): `docs/hilfe/de/finanzen-teilkasse.md` („sag dem Kassenwart Bescheid“), Fehlertext `checklist_changed_approval` („sag der Person … Bescheid“), `docs/finanzen-verfahren.md` Z. 384 („damit ihr Storno-Dialog Bescheid weiß“), `audit.test.tsx` (Kommentar „no message yet“).
- `grep` nach „noch keine Nachricht“/„no message yet“ findet danach nur noch den neuen Test, der genau das verbietet.

Annahme Entdoppelung am Kern geprüft: `core/internal/notify/notify.go` – `KeyTTL = 7 * 24 * time.Hour` (Z. 45) und `deliver` (ab Z. 375): `INSERT INTO notification_keys … ON CONFLICT (source, key) DO UPDATE … WHERE notification_keys.created_at <= now-KeyTTL`; kein betroffener Satz → `duplicate`, nichts gespeichert, Antwort trotzdem `202` (`module.go` Z. 152). Zusatz: Erreicht ein Aufruf niemanden (Rolle ohne sichtbares Konto), löscht `deliver` den Schlüssel wieder – der tägliche Lauf stellt dann zu, sobald jemand die Rolle hat. Ablauf der Freigabe nach 7 Tagen + `ExpireApprovals` vor dem Senden: keine Doppelnachricht nach Ablauf der Schlüsselfrist. Handgriff nach dem Update geprüft: Zustimmung `provides` in `core/internal/modules/jobs.go` (`consentKinds`), Manifest-Übernahme `oidc.SetManifestTx` aus `core/cmd/vos-core/modules_wiring.go:227`.

Prüfungen:
- `./scripts/check` auf dem committeten Stand 1f0f3664: grün („✓ all checks passed“, „# skipped 0“), finanzen-vitest 33 Dateien / 1039 Tests. Vorher drei Läufe rot nur unter Last (Load 60–80 durch parallele Jobs), jeweils fremde oder unveränderte Tests mit Zeitlimit: `web/app` `admin-modules-update.test.tsx` (34× „Test timed out in 5000ms“), `web/spenden` `receipts.test.tsx` (9×, „condition not met within 5000 ms“/Timeout), `web/finanzen` `book.test.tsx` „a split books the sum and takes at most 20 lines“ (15 s Timeout; einzeln grün, 19/19); die übrigen Pakete brach pnpm danach mit SIGKILL ab. Wiederholt bei Load < 12: grün.
- `./scripts/browsercheck --module finanzen` (volle Läufe, Commit 1f0f3664): Exit 0, 92/92 grün (4 Projekte × 23), 191 Tests bestanden, Abläufe 292 s + Vorjahr 273 s, keine `networkidle`-Hinweise, „axe ungeprüft 59“ als Hinweis wie bisher. Ordner `.worktrees/finanzen-f4d-v-benachrichtigung-860b/.cache/browsercheck/20261130T165424Z`. Fotos mit dem neuen Satz „Wer die Rolle für Benachrichtigungen hat, bekommt eine Nachricht.“ (je Projekt `mobile-hell`, `mobile-dunkel`, `desktop-hell`, `desktop-dunkel`) unter `vorjahr/screenshots/finanzen-vorjahr/freigaben/<projekt>/`:
  - `freigaben-mit-zweiter-person/03-storno-dialog-mit-vier-augen.png` (Storno-Dialog)
  - `freigaben-mit-zweiter-person/05-freigaben-eigener-antrag-offen.png` (eigener Antrag, `mineText`)
  - `freigaben-mit-zweiter-person/10-einrichten-ausschalten-beantragt.png` (Karte Vier-Augen, wartet)
  - `abschluss-mit-freigabe/01-jahr-2025-abschluss-beantragt.png` (Meldung nach Abschluss-Antrag)

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Wortlaut: Die Spec nennt „Rolle für Hinweise“; die Oberfläche heißt das Feld „Rolle für Benachrichtigungen“ (`settings.role`, Hilfe). Ich habe den Satz deshalb „Wer die Rolle für Benachrichtigungen hat, bekommt eine Nachricht.“ (en „Whoever has the role for notifications gets a message.“) genannt, damit er zum Feld passt.
- Browser: Der Testkern nimmt jede Benachrichtigung mit `202` an (`docs/browserpruefung.md`), deshalb ist im Browser nur der Fall „bekommt eine Nachricht“ beobachtbar (plus `approval_notice: true` per `pageFetch`). Den Fall „Sag ihr Bescheid – sie bekommt keine Nachricht.“ decken vitest (`approvalNotice=false` und `notified=false` je Stelle) und die Go-Tests ab; Testkern ändern hätte den Kern berührt.
- `TestApprovalNotificationFails/reverse/hangs` wartet einmal das volle Zeitlimit (5 s) ab; nur für Storno, nicht für alle drei Aktionen.
- `/api/me` wird bis zum Laden als `approval_notice !== false` gelesen (Startwert des Servers `true`).
- Nur die Abschlussseite lädt `/api/me` nach einem Antrag nicht neu (sie hatte bisher keine Invalidierung von `keys.me`); ihre Meldung folgt ohnehin `notified`.

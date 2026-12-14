# Code-Review Runde 1
Prüfungen: ./scripts/check – grün ("all checks passed", eigener Lauf auf dem Stand 1f0f3664)

## Befunde
1. [niedrig] docs/finanzen-verfahren.md:386 – Der Absatz "Oberfläche (F4d-ii)" endet mit "Jeder Antrag sagt: „Sag ihr Bescheid – sie bekommt noch keine Nachricht.“". Das ist der einzige Rest des alten Satzes im Repo (Suche nach "noch keine Nachricht"), steht aber im Abschnitt zu F4d-ii, und der neue Absatz F4d-v folgt direkt darunter. → Optional "(bis F4d-v)" ergänzen oder Satz auf "siehe Benachrichtigung (F4d-v)" verweisen, damit niemand ihn als geltend liest.
2. [niedrig] modules/finanzen/internal/daily/daily.go (notifyApprovals) – Bei Antwort 5xx wird jede offene Freigabe einzeln gesendet (je bis 5 s). Das ist begrenzt, weil Freigaben nach 7 Tagen ablaufen und die Zahl klein ist; nur ein Hinweis, keine Änderung nötig.
3. [niedrig] Wortlaut: Die Spec nennt "Rolle für Hinweise", das Feld heißt in der Oberfläche "Rolle für Benachrichtigungen" (locales `settings.role`, de.json:422). "Rolle für Benachrichtigungen" ist richtig und passt zum Feld; Abweichung von der Spec ist begründet. Kein Handlungsbedarf.

Keine Befunde "hoch" oder "mittel".

## Geprüft, ohne Befund
- Korrektheit: Alle drei Antragswege (`requestReverse`, `putSettings` FOUR_EYES_OFF, `closeYear` CLOSE_YEAR) rufen `notifyApproval` erst nach dem Commit auf. Kontext `context.WithoutCancel` plus 5 s (`notify.CallTimeout`, zusätzlich im `Sender`). Fehler von Einstellungen, Sender oder Status ≠ 202 geben `notified:false`. Der Antrag bleibt 202. Das Log hat nur `route` und ggf. `status`, keine ID, Rolle oder Text.
- Nebenläufigkeit: `Notice.refused` ist ein `atomic.Bool`, sonst kein veränderlicher Zustand. Antrag und täglicher Lauf teilen eine `Notice` (main.go). Ein gleichzeitiges Senden unter demselben Schlüssel ist harmlos (Entdoppelung im Kern). Das nil-sichere `Sends`/`Reaches` und die Typed-nil-Vorsicht in main.go und `newApprovalNotice` stimmen.
- Inhalt der Nachricht: nur Aktion, Ablaufdatum (Europe/Berlin) und beim Abschluss das Jahr (nur bei 4 Ziffern, sonst allgemeiner Text). Kein Name, `sub`, Betrag, Grund oder Beleg. Ein Test mit Markern liegt vor. `url` = Modul-Adresse + `/approvals`, ohne Adresse entfällt `url`. Art, Wichtigkeit, Schlüssel `finanzen-approval-<id>` und Titel stimmen mit der Spec überein.
- `approval_notice`: Start `true`, `400/401/403` → `false`, jede andere Antwort → `true`, ohne Antwort unverändert, ohne Notifier `false`. Das deckt Spec AK 5 ab.
- Täglicher Lauf: `ExpireApprovals` läuft vor `notifyApprovals`, und `store.Approvals(PENDING)` lässt ohnehin fällige zuerst ablaufen (`expireDue`). Gesendet werden also nur PENDING-Freigaben. Bei einem Fehler ohne Antwort bricht die Schleife ab (kein 5-s-Stau je Freigabe). Das Log hat nur Zähler. Test mit demselben Schlüssel, `DedupNotify`, zwei Läufen und allen Zuständen (EXPIRED, CONFIRMED, DECLINED, WITHDRAWN) liegt vor.
- fakecore: `HoldNotify` und `DedupNotify` sind klein und nur für Tests. `DedupNotify` merkt sich einen Schlüssel nur bei Erfolg (status 0), wie der Kern.
- Tests: Go-Tests für alle drei Aktionen, Kern 500/400/hängt/kein Notifier (nur Storno wartet das volle Zeitlimit, 5 s, vertretbar), `/api/me`, Daily. vitest für jede Stelle in beiden Fassungen. Das E2E prüft nur "bekommt eine Nachricht" (Testkern nimmt alles mit 202), die Begründung steht in `docs/browserpruefung.md`.
- Oberfläche: `{{notice}}` an allen 12 Stellen in de und en, einschließlich `unknown.mineText` und der Kassenbuch-Meldung. Die Gegenprüfung per `git grep` findet keine Stelle mit dem pauschalen Satz in Locales, Komponenten oder Hilfe. Treffer mit "Bescheid" in anderem Sinn (Teilkasse, `checklist_changed_approval`) sind unberührt. Die Meldung nach dem Antrag folgt `notified` und lädt `/api/me` nicht neu (Abschlussseite). Storno-Dialog und Kassenbuch invalidieren `keys.me`. Die i18next-Interpolation mit `{{notice}}` ist unkritisch, der Text enthält keine HTML-Zeichen.
- Abhängigkeiten: keine neuen. Das Paket `approvalnotice` ist begründet (gemeinsamer Zustand für `api` und `daily`, `daily` darf `api` nicht importieren).
- Doku: Hilfe 47 und 54 Zeilen (≤ 60), de und en gleich, Kasten "Nach dem Update auf 2026.11.51" in README und Hilfe. Version 2026.11.51 und Art `finanzen.approval` stehen im Manifest. `vos module validate` läuft im check.

## Absehbare Konflikte mit F8-i (Worktree finanzen-f8-eingangskorb-9c67, 2026.11.52)
- `daily.Loop`/`daily.Run`: F4d-v fügt `ap *approvalnotice.Notice` ein, F8-i einen `InboxFetcher` an derselben Stelle (Parameterliste, `go daily.Loop(...)` in `cmd/finanzen/main.go`, `env`-Hilfen der daily-Tests, Aufrufe mit `nil`). Das sind Textkonflikte, aber leicht zu lösen: beide Parameter behalten (Reihenfolge festlegen) und Tests nachziehen. Auch `daily.Store` (Interface) wird von beiden erweitert.
- `cmd/finanzen/main.go`: Neben dem Block `sender`/`apiCfg.Notifier` ergänzen beide Zeilen (`approvals`/`ModuleURL` und `fetcher`/`Inbox`). Außerdem ändern beide `TestImports`/`main_test.go` nicht gemeinsam (nur F8-i).
- `api/server.go`: `Config` (ModuleURL, Approvals gegen Inbox), `Store`-Interface und Struct `server` werden von beiden erweitert. Reine Textkonflikte, keine fachlichen.
- `fakecore.go`: F8-i fügt `ledger.go` und Änderungen in `fakecore.go` hinzu, F4d-v ändert `notify()` und die Felder. Konflikt möglich, prüfen, ob die Entdoppelung (`dedup`/`keys`) zu F8-i-Benachrichtigungen (`finanzen.inbox`) passt: Sie ist an die Schlüssel gebunden und für F8-i unschädlich.
- `module.json`: Version (.51 gegen .52) und `provides.notifications` (neue Art je Job). F8-i muss nach F4d-v rebasen und .52 behalten. Reihenfolge der Merges also F4d-v zuerst.
- `modules/finanzen/README.md`, `docs/finanzen-verfahren.md` (Abschnittsnummern, Änderungsverzeichnis), `api/env_test.go`: Textkonflikte.
- `internal/notify/notify.go`: F4d-v ergänzt `Notification.URL`. F8-i ändert `notify` laut Auftrag ebenfalls (im Diff gegen main aber nicht sichtbar). Falls F8-i ein eigenes `URL` einführt, doppelt, dann das von F4d-v nehmen.
- Migration: F4d-v hat keine, F8-i legt 0019 an. Kein Konflikt.

Urteil: OK

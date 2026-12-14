## Runde 1
Status: FERTIG
Commits: 68ea7a07 finanzen: four eyes for the role for notifications (F4d-ix) · 98b09124 finanzen: UI, docs and e2e for four eyes on the notify role (F4d-ix) · 430c1cd6 finanzen: role change of an approval on a line of its own (F4d-ix)

**Migration: vorläufig `0026_approvals_setting_change.sql` – beim Merge ggf. in `0027` umbenennen** (0026 gehört F8-ii-e). Der Test findet sie über `*_approvals_setting_change.sql`; README und Verfahrensdoku nennen schon 0027.
**Version: 2026.11.65** nach Vorgabe des Auftrags (die Spec nennt .66; F8-iv mit .64 mergt vorher). Bei einer anderen Merge-Reihenfolge Version in `module.json`, README-Kopf und Änderungsverzeichnis nachziehen.

Geändert:
- `modules/finanzen/internal/store/migrations/0026_approvals_setting_change.sql` – Umbau `approvals` wie 0025 (Spalten, Indizes, Trigger wörtlich), neue Aktion `SETTING_CHANGE`, `object_id IN ('notify_role')`, `$.field IS object_id`, `before`/`after` Text oder null.
- `store/settings.go` – `PutSettings` mit Rollen-Gate (Schalter vor dem Aufruf, wirksame Rolle, `null`≙`vorstand`), `400 invalid (settings)` bei Ausschalten + Rollenänderung, `applySettingChange` (Prüfwert wirksam verglichen → `ErrSettingChanged`, dann `SETTINGS_CHANGED/NOTIFY_ROLE` auf der anfragenden Person), `RequestedNotifyRole` für die API.
- `store/approvals.go` – Zweig `SETTING_CHANGE` in `ConfirmApproval`, Doku. `store/audit.go` – Detail `NOTIFY_ROLE` erlaubt (ohne Rollennamen: Details tragen nie Werte).
- `api/approvals.go` – `mayDecide` {bestaetigen}/{einrichten}; `mayAct` gibt die Freigabe zurück; `confirmApproval` prüft die neue Rolle (≠ null) erneut beim Kern, nur wenn die Bestätigung wirken könnte (nicht für die anfragende Person oder einen falschen Hash). `api/server.go` – `409 setting_changed`. `api/handlers.go` – Doku. `api/records.go` – `/vos/records` (Zweck, Kategorien, Empfänger, Nachweis). `api/testdata/may_decide.json` – sechs Fälle.
- `approvalnotice/approvalnotice.go` – Text ohne Rollennamen (de/en), Fallback für andere Felder.
- Tests Go: `store/settingchange_test.go` (Migration über alle 7 alten Aktionen × 5 Zustände, CHECKs; Tabellentest 2×3×3×4 jeder Weg über `PutSettings` mit Zustand vorher/nachher; Bestätigung, zweiter Antrag, setting_changed inkl. „null ↔ vorstand zählt nicht als Änderung“, same_person/payload_mismatch/expired/closed/Zurückziehen/Ablehnen; Wettlauf 2×3 Durchgänge mit eigener DB und Invariante), `api/settingchange_test.go` (Routen-Tabelle, `approvalVisible`-Tabelle inkl. Teilkasse+einrichten, Sichtbarkeit/403/404 je Recht, genau eine Nachricht an die **bisherige** Rolle ohne Rollennamen/Subject, unknown_role/core_unavailable/setting_changed lassen PENDING, Bestätigen mit bestaetigen und einrichten, Log ohne Payload, export/erase/records), `approvalnotice_test.go`, `store_test.go` (TestSchema), `approvals_test.go` (siehe Hinweis).
- Oberfläche: `settings-form.tsx` (FourEyesHint am Rollenfeld, Knopf „Speichern und Rolle beantragen“ nur bei wirksamer Änderung, nicht rot; 202 → Wartemeldung mit `approvalNotice.sent/tell` über `noticeKey(notified)`, Feld zeigt wieder die geltende Rolle; `approval_pending` Kontext `settings`), `pages/settings.tsx` (Link „Zu den Freigaben“ in der Meldung), `pages/setup.tsx` (202 = erledigt, weiter zur Zusammenfassung mit Meldung, Link und Satz „Du kannst weitermachen …“), `pages/approvals.tsx` (Karte/Dialog „Einstellungen: Rolle für Benachrichtigungen“, Zeile „Rolle für Benachrichtigungen: vorher → nachher“ als eigene Zeile, `null` als „vorstand (Standard)“, Kontexte `approvalSetting`/`approvalSettingMine`), `four-eyes-card.tsx` (Zeile Wer bestätigt was), `lib/rights.ts`, `lib/errors.ts` (`setting_changed`, `unknown_role` je Person), `types.ts`, Locales de+en (auch Prüfprotokoll-Detail), `test/fake-server.ts`, neue `setting-approval.test.tsx` (17 Fälle), `approvals.test.tsx`, `i18n.test.tsx`.
- E2E `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts`: neuer Ablauf „Rolle für Benachrichtigungen mit Freigabe“ (Sperre `finanzen-vorjahr-y1`, dann `FOUR_EYES`; Rolle `kasse` des Testkerns; setting_changed provoziert über Aus- und Einschalten per API; Ole lehnt ab, Anna beantragt neu, Ole bestätigt, Einrichten zeigt `kasse`; im `finally` Schalter aus und die Ausgangsrolle zurück). Nur `pageFetch`, keine Zeitlimits angehoben.
- Doku: `docs/finanzen-verfahren.md` Abschnitt 16 (Kurzfassung, Aktionstabelle, Unterpunkt mit Feldtabelle aus Entscheidung 1, Routentabelle, Benachrichtigung, Oberfläche F4d-ix, Änderungsverzeichnis), `docs/datenschutz/finanzen.md` (approvals, audit_log, Benachrichtigung), Hilfe de/en `finanzen-vier-augen` (#umfang ehrlich: frei bleiben Kleinunternehmer, Kategorie-Vorlage, Einschalten; neuer Abschnitt #rolle; 39 Zeilen), `finanzen-einrichten#einstellungen` (ein Satz; 54 Zeilen), `finanzen-freigaben` unverändert (60 Zeilen), README (Kopf, PUT /api/settings, Einrichten, Freigaben, eigener Abschnitt, Prüfprotokoll), `module.json` 2026.11.65.

Prüfungen:
- ./scripts/check auf 430c1cd6 – grün, „✓ all checks passed“, `# skipped 0`. Ein Lauf davor scheiterte an 9 Zeitüberschreitungen in `web/spenden` (`receipts.test.tsx`, „Test timed out in 15000ms“; Modul unberührt, Rechner durch parallele Jobs ausgelastet); die Wiederholung war grün. `TestFetchStorageNotified` ist nicht gescheitert.
- ./scripts/browsercheck --module finanzen auf 430c1cd6 – grün, Exit 0, Ordner `.cache/browsercheck/20261201T173423Z`, Summe 100/100 grün, 223 Tests bestanden, Vorjahr grün. Fotos des neuen Ablaufs (mobile-hell/-dunkel, 6 je Projekt): Einstellungen mit Hinweis und Knopf, Wartemeldung, eigene Karte, fremde Karte, Bestätigungsdialog, Fehler setting_changed.

Review-Punkte: – (Runde 1)

Entscheidungen (nachträglich prüfen), wie in der Spec festgelegt:
1. Felder von `PUT /api/settings`: `notify_role` Freigabe; `four_eyes` true→false bleibt FOUR_EYES_OFF; false→true frei; `small_business` frei.
2. Neue Aktion `SETTING_CHANGE` mit `object_id` = Feldname statt FOUR_EYES_OFF zu erweitern (Migration 0027).
2a. Auch erstmaliges Setzen und Leeren sind freigabepflichtig.
3. Gemischter `PUT` speichert freie Felder und beantragt die Rolle; nur FOUR_EYES_OFF + Rolle → 400.
4. Bestätigen: `bestaetigen` oder `einrichten`.
5. Neue Rolle wird beim Bestätigen erneut beim Kern geprüft (anders als ACCOUNT_CHANGE).
6. Neuer Fehlercode `setting_changed` (409); Benachrichtigung ohne Rollennamen.
Eigene Festlegungen in diesem Bau:
- Der Prüfwert `before` wird über die **wirksame** Rolle verglichen (`null` ≙ `vorstand`), passend zur Regel „null ↔ vorstand bleibt frei“; ein freies Umstellen null ↔ "vorstand" macht eine wartende Freigabe nicht ungültig.
- Die erneute Kernprüfung beim Bestätigen läuft nur, wenn die Bestätigung wirken könnte (anderes Konto, Hash passt, PENDING); sonst antworten `same_person`/`payload_mismatch` wie bisher ohne Kernabfrage. Eine Rolle `null` (zurück zur Vorgabe) wird nicht beim Kern geprüft (wie beim sofortigen PUT).
- Die Bestätigung setzt nur `notify_role`, nicht `updated_at`/`updated_by_sub` (wie FOUR_EYES_OFF); der Nachweis ist `SETTINGS_CHANGED/NOTIFY_ROLE`.
- Prüfprotokoll-Detail `NOTIFY_ROLE` **ohne** Rollennamen: `audit_log` kennt nur feste Codes als Detail, kein Muster trägt Werte.

Hinweise für Reviewer:
- Bestehender Test `TestFourEyesSettings` (store/approvals_test.go) schickte mit eingeschaltetem Schalter `four_eyes:false` **und** eine neue Rolle `kasse` – das ist jetzt bewusst `400`. Er nutzt nun `"vorstand"` (gleiche wirksame Rolle) und prüft, dass sie gespeichert wird.
- Die Test-Helfer `fourEyes()` (API) und `setFourEyes()` (Store) schicken keine Rolle, also `null`; in den neuen Tests wird die Ausgangsrolle deshalb nach dem Einschalten per SQL gesetzt.
- Die Oberfläche vergleicht `role.trim() || 'vorstand'` mit `settings.notify_role` (GET liefert immer die wirksame Rolle) und nutzt `settings.four_eyes` statt `me.four_eyes` (dieselbe Quelle, im Formular schon geladen).
- Der Bestätigen-Knopf „Rolle übernehmen“ ist wie bei jeder Freigabe rot (endgültig); nicht rot ist der Antragsknopf.
- 360 px: die Zeile „vorher → nachher“ steht auf eigener Zeile unter dem Label (Runde-1-Foto zeigte sonst Umbruch „vorstand (Standard) / → kasse“).

## Runde 2
Status: FERTIG
Commits: c1bdccf8 finanzen: clearer texts for the requested notify role (F4d-ix) · 4edf6812 finanzen: photograph the role hint centred on the note (F4d-ix)
Version 2026.11.65 und Migration `0026_approvals_setting_change.sql` unverändert (Umbenennung erst beim Merge).

Geändert:
- `web/finanzen/src/locales/de.json`, `en.json` – `settingChange.hint` mit Warum, kürzer (ohne Kleinunternehmer-Satz, 6 Zeilen bei 360 px inkl. „Vier-Augen-Prinzip ist an:“), `requested`/`card.mineText`/`card.othersDecide` mit „Kasse einrichten“; neue Schlüssel `settingChange.notice.sent`/`tell`.
- `web/finanzen/src/lib/approval-notice.ts` – `settingNoticeKey()` und `useApprovalReaches()`; `useApprovalNotice()` nutzt den Hook.
- `components/settings-form.tsx` – Wartemeldung mit `settingNoticeKey(notified)`.
- `pages/approvals.tsx` – Karte nimmt bei `SETTING_CHANGE` den eigenen Satz; der Dialog wiederholt `card.what` nicht mehr (`setting && !number`).
- `pages/settings.tsx` – Meldung mit `focus={link}`: Nach einem Rollenantrag nimmt sie den Fokus und rollt in Sicht.
- `store/settings.go` – `applySettingChange` setzt `updated_at`/`updated_by_sub` (anfragende Person, wie ein PUT ohne Vier-Augen); `settingchange_test.go` prüft beides mit vorgestellter Uhr.
- `setting-approval.test.tsx` – Hinweis (Warum, „Kasse einrichten“ de/en), Fokus auf der Meldung (und kein Fokus beim normalen Speichern), eigener Satz mit und ohne Nachricht in Meldung und Karte, en-Wortlaute, Assistent: Meldung steht auf der Zusammenfassung und bleibt nach dem Neuladen von `/api/setup`, Dialog ohne `card.what`. 21 Fälle (vorher 17).
- E2E `freigaben.spec.ts` – eigener Satz (`settingChange.notice.sent`), Fokus/Sicht der Meldung, Dialog ohne `card.what`; Schritt 5 beantragt jetzt im Einrichtungs-Assistenten (Foto „Einrichtungs-Assistent, Rolle beantragt“); Foto 01 zentriert auf den Hinweis (sonst lag das Ja/Nein darüber halb unter der Kopfleiste → axe target-size); Kommentar im `finally`.
- Hilfe de/en `finanzen-vier-augen` (#reihenfolge „Am besten“ und „Schon eingeschaltet?“ nennen die Rolle; #rolle in zwei Absätze, „Kasse einrichten“, en typografische Anführungszeichen; 41 Zeilen), `finanzen-einrichten` („Bevor du einschaltest“ ein Halbsatz; 54 Zeilen).
- `docs/finanzen-verfahren.md` (Henne-Ei-Satz, Oberfläche F4d-ix, `updated_at`, veralteter Satz „Die Rolle … folgt als eigene Aktion“ unter „Später“ entfernt), `modules/finanzen/README.md` (Meldung, Fokus, eigene Sätze, `updated_at`).

Prüfungen:
- ./scripts/check auf 4edf6812 – grün, „✓ all checks passed“, `# skipped 0`; keine wackligen Tests gescheitert (auch der Lauf auf c1bdccf8 grün).
- ./scripts/browsercheck --module finanzen – Exit 0, Ordner `.cache/browsercheck/20261201T181437Z`, Summe 100/100 grün, 223 Tests bestanden. Der Lauf davor (`20261201T180612Z`, 98/100) fand axe target-size am Ja/Nein über dem Hinweis im Foto 01 (mobile) – Ursache Bildausschnitt, behoben in 4edf6812.

Review-Punkte:
- UX 1 (mittel): behoben – Rolle in „Am besten“/„Schon eingeschaltet?“ und „Bevor du einschaltest“, de/en.
- UX 2 (mittel): behoben – Warum-Satz wörtlich, Kleinunternehmer-Satz weg, „Kasse einrichten“ in Hinweis, Karte (mineText, othersDecide) und Meldung; ohne „binnen 7 Tagen“ (steht auf der Karte „Läuft ab“).
- UX 3 (mittel): behoben – eigene Sätze in Wartemeldung und eigener Karte, vitest je Fall (mit/ohne Nachricht, Meldung und Karte, de/en).
- UX 4: behoben – Fokus auf der Meldung (vitest + E2E `toBeFocused`/`toBeInViewport`). Kennzeichnung „beantragt: X“ am Feld bleibt Backlog.
- UX 5: Doppelung im Dialog behoben. Verweis „Verwaltung → Rollen“ nicht übernommen: Die Seite verlangt `core.roles.read`, wer mit `finanzen.bestaetigen`/`einrichten` entscheidet, hat das nicht sicher → Offen für später.
- UX 7: behoben – vitest prüft die Meldung auf der Zusammenfassung (auch nach Neuladen), E2E-Foto mobile-hell/-dunkel.
- UX 9: behoben (en „…“ typografisch, #rolle in zwei Absätzen, de und en gleich gegliedert).
- UX 6, 8, 10: ohne Änderungsbedarf.
- Code 1: übernommen (eine Zeile im Store plus Test, keine Aussage verloren).
- Code 2: `fourEyesOff` im `finally` zieht schon alle eigenen offenen Anträge Annas zurück (auch SETTING_CHANGE), bevor es ausschaltet; ein Kommentar sagt das jetzt ausdrücklich. Keine zusätzliche Prüfung im `finally`, damit ein Fehler dort nicht den ursprünglichen Fehler verdeckt.
- Code 3: nur zur Kenntnis.

Offen für später:
- Dialog „Rolle bestätigen“: Hinweis, wo man sieht, wer in einer Rolle ist – nur für Personen mit Zugang zu Verwaltung → Rollen (`core.roles.read`); bräuchte eine Rechte-Abfrage oder einen allgemeinen Satz.
- Karte „Vier-Augen-Prinzip“ → „Wer bestätigt was“ nennt das Recht in allen Zeilen kurz „Einrichten“; einheitlich auf „Kasse einrichten“ umstellen (betrifft auch die anderen Aktionen und deren Fehlertexte).
- Kennzeichnung „beantragt: X“ am Rollenfeld (aus Runde 1).

Hinweise für Reviewer:
- Die Karte nimmt den Satz nach `approval_notice` aus `GET /api/me` (wie alle Karten), die Wartemeldung nach `notified` der Antwort.
- Neue Wortlaute de: Hinweis „Vier-Augen-Prinzip ist an: Diese Rolle bekommt die Nachrichten über Freigaben; deshalb prüft eine zweite Person die Änderung. Bis jemand mit „Bestätigen“ oder „Kasse einrichten“ zustimmt, gilt die bisherige Rolle.“; Satz „Die Nachricht geht an die bisherige Rolle.“ / „Es geht keine Nachricht hinaus. Sag der zweiten Person Bescheid: Sie findet den Antrag unter „Freigaben“.“

## Merge mit main
Status: FERTIG
Commits: 3376d28d Merge branch 'main' into factory/finanzen-f4d-ix-notify-role-2d6f (main = 181cf09b, F8-iv, Finanzen 2026.11.64)
Konflikte und Auflösung:
- `modules/finanzen/module.json`: Version dieses Jobs 2026.11.65 behalten.
- `modules/finanzen/README.md`: Kopf mit 2026.11.65, Eintrag F4d-ix vor dem Eintrag F8-iv von main; Migration dort von 0027 auf 0026 korrigiert.
- `docs/finanzen-verfahren.md`: Änderungsverzeichnis mit beiden Zeilen (.64 F8-iv, dann .65 F4d-ix); Migration in der Zeile .65 von 0027 auf 0026 korrigiert. `git grep 0027` findet in Finanzen-Dateien nichts mehr; höchste Migration ist `0026_approvals_setting_change.sql`.
- `web/finanzen/src/locales/de.json`, `en.json`: beide Blöcke behalten (`settingChange` dieses Jobs, `reconciliation` von main); JSON gültig, de/en deckungsgleich (Schlüsselabgleich ohne Differenz).
Prüfungen: `./scripts/check` auf 3376d28d – grün („✓ all checks passed“, `# skipped 0`, finanzen-Web 1354 Tests). `./scripts/browsercheck --module finanzen`: 1. Lauf Exit 1 (`.cache/browsercheck/20261201T183200Z`, 99/100, 222/223: finanzen/einrichtung desktop-dunkel, Fokus auf „Anfangsbestand von E3 für 2026 setzen“ nach dem Dialog nicht gesetzt – Kontenseite von diesem Job unberührt, andere drei Projekte grün, parallele Builds), 2. Lauf Exit 0 (`.cache/browsercheck/20261201T184418Z`, 100/100, 223 Tests).

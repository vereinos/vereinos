# Finanzen F4d-ix: Vier-Augen für die Rolle für Benachrichtigungen

## Ziel
Mit eingeschaltetem Vier-Augen-Prinzip kann eine Person mit Einrichten heute allein `notify_role` auf eine Rolle stellen, die niemand liest. Danach erreichen Freigabe-Nachrichten, Zähl-Erinnerungen und Störungsmeldungen niemanden mehr, und ihre eigenen Anträge fallen keiner zweiten Person auf. Mit diesem Job wird der Wechsel der Rolle zum Antrag, den eine zweite Person bestätigt. Ist der Schalter aus, ändert sich nichts.

## Umfang
- **Was unter Vier-Augen fällt:** jede wirksame Änderung von `notify_role`, also auch das erstmalige Setzen und das Leeren. Verglichen wird die wirksame Rolle (`NULL` gilt als `vorstand`). `null` → `"vorstand"` oder umgekehrt bleibt frei und wird ohne Antrag gespeichert. Maßgeblich ist der Schalter **vor** dem Aufruf: Wer Vier-Augen und die Rolle im selben `PUT` einschaltet bzw. ändert, ändert sie sofort.
- **Migration 0027** `0027_approvals_setting_change.sql`: `approvals` wird umgebaut wie in 0025 (Spalten, Indizes und Trigger wörtlich). Neue Aktion `SETTING_CHANGE` mit `object_id` = Name der Einstellung, `$.field IS object_id`, `object_id IN ('notify_role')`. Der Index `approvals_pending (action, object_id)` sorgt dafür, dass je Einstellung höchstens ein Antrag offen ist. Fehlt 0026 (F8-ii-e) beim Bau, wird lückenlos nummeriert und beim Merge umbenannt. Der Test findet die Datei über `*_approvals_setting_change.sql`.
- **Payload** kanonisch: `{"action":"SETTING_CHANGE","field":"notify_role","before":<gespeicherter Wert oder null>,"after":<Rolle oder null>}`. **Prüfwert** ist `before`. Weicht der gespeicherte Wert beim Bestätigen ab, gibt es `409 setting_changed`, und die Freigabe bleibt PENDING.
- **Store** (`settings.go`, `approvals.go`): `PutSettings` liefert bei `was` und wirksamer Rollenänderung zusätzlich `insertApproval(SETTING_CHANGE)` in derselben Transaktion. Die freien Felder werden gespeichert, `notify_role` bleibt alt, `SETTINGS_CHANGED/UPDATED` wird wie heute geschrieben. `four_eyes:false` (FOUR_EYES_OFF) und eine wirksame Rollenänderung im selben Aufruf ergeben `400 invalid` mit Feld `settings`, ohne jede Änderung. `ConfirmApproval` bekommt einen Zweig: zuerst den Prüfwert prüfen, dann `UPDATE settings SET notify_role` und `SETTINGS_CHANGED/NOTIFY_ROLE` auf die anfragende Person schreiben. Das neue Detail kommt in die Liste der erlaubten Details in `audit.go`.
- **API:** `putSettings` antwortet bei einer Freigabe wie heute `202 {…settings,"approval","notified"}`. Die Nachricht über **diesen** Antrag geht an die bisherige Rolle, denn sie wird vor der Wirkung gelesen (das ergibt sich von selbst). Beim Bestätigen prüft der Handler eine neue Rolle ≠ `null` erneut beim Kern (`checkRole`). `422 unknown_role` und `503 core_unavailable` lassen die Freigabe PENDING. `mayDecide`, `may_decide.json` und `lib/rights.ts` bekommen `{bestaetigen}` oder `{einrichten}`. Die Teilkasse sieht den Antrag nie (kein Konto). `/vos/records` wird ergänzt.
- **Benachrichtigung** `approvalnotice` (bestehende Art `finanzen.approval`), de und en, ohne Rollennamen: „Eine Änderung der Einstellungen (Rolle für Benachrichtigungen) wartet auf die Bestätigung durch eine zweite Person.“
- **Oberfläche** (`web/finanzen`):
  - `settings-form.tsx`: Bei `me.four_eyes` steht `four-eyes-hint` am Rollenfeld. Ändert sich die Rolle wirksam, heißt der Knopf „Speichern und Rolle beantragen“ (nicht rot). Nach `202` erscheint die Wartemeldung im Wortlaut der anderen Freigaben mit dem Satz aus `approval-notice.ts` und dem Link „Zu den Freigaben“. Das Feld zeigt wieder die gültige Rolle. Im Einrichtungs-Assistenten gilt `202` als erledigt, mit derselben Meldung.
  - `approval_pending` und `setting_changed` (Kontext `approvalSetting`, Text je nach `mine`) bekommen eigene Texte.
  - `approvals.tsx` und der Bestätigungsdialog zeigen die Karte „Rolle für Benachrichtigungen: alt → neu“. Gezeigt werden Rollen-IDs, `null` als „vorstand (Standard)“, keine Personen. Dazu kommt der Satz „Nachrichten über Freigaben gehen danach an diese Rolle.“
  - `four-eyes-card.tsx` bekommt die Zeile „Rolle für Benachrichtigungen: ‚Bestätigen‘ oder ‚Einrichten‘“.
- **Doku:**
  - `docs/finanzen-verfahren.md` Abschnitt 16 (Aktionen, Routen, Feldtabelle aus Entscheidung 1), Änderungsverzeichnis.
  - `docs/datenschutz/finanzen.md` (Eintrag `approvals`).
  - Hilfe de/en: `finanzen-vier-augen#umfang` (Rolle unter „braucht eine zweite Person“, frei bleiben „Kleinunternehmer“ und das Einschalten), `finanzen-einrichten#einstellungen` (ein Satz). `finanzen-freigaben` hat schon 60 Zeilen und wird nur geändert, wenn dafür an anderer Stelle gekürzt wird.
  - finanzen **2026.11.66** in `module.json` (nur die Version) und README.

## Nicht im Umfang
Vier-Augen für `small_business` oder Kategorie-Vorlagen. Eine Nachricht an die neue Rolle nach der Bestätigung. Eine Kennzeichnung „Änderung wartet“ am Feld. Neue Rechte, neue Benachrichtigungsart.

## Akzeptanzkriterien
1. Migration 0027 übernimmt alle bisherigen Zeilen und Trigger unverändert. Eine SETTING_CHANGE-Zeile mit `$.field` ≠ `object_id` oder `object_id` ≠ `notify_role` scheitert am CHECK. `TestSchema` ist angepasst.
2. Store/API (Tabellentest Zustand vorher und nachher):
   - Mit `four_eyes = 0` und beim Einschalten im selben `PUT` wirkt die Rolle sofort. Die bestehenden Tests bleiben grün.
   - Mit Schalter an ergeben Setzen, Wechseln und Leeren je `202` mit unveränderter Rolle und `APPROVAL/REQUESTED`. Ein mitgeändertes `small_business` wird dabei gespeichert.
   - `null` ↔ `"vorstand"` ergibt `200` ohne Antrag.
   - Ein zweiter Antrag ergibt `409 approval_pending`. Zusammen mit `four_eyes:false` kommt `400 invalid` (`settings`). `unknown_role` kommt sofort.
3. Bestätigung durch ein anderes Konto setzt die Rolle, `SETTINGS_CHANGED/NOTIFY_ROLE` steht auf der anfragenden Person. Wurde die Rolle zwischendurch anders gesetzt, kommt `409 setting_changed`. Kennt der Kern die neue Rolle nicht mehr, kommt `422 unknown_role`. In beiden Fällen bleibt die Freigabe PENDING. `same_person`, `payload_mismatch`, `expired` (7 Tage), `approval_closed` und Zurückziehen gelten.
4. Rechte (Tabellentest `mayDecide` und Routen): `bestaetigen` allein und `einrichten` allein dürfen entscheiden, `buchen`, `abschliessen` und `teilkasse` allein nicht (`403`/`404`). Genau eine Nachricht `finanzen.approval` geht an die **bisherige** Rolle, ohne Rollennamen, Person oder `sub`. `/vos/export`, `/vos/erase` und `/vos/records` decken die Aktion ab. Logs enthalten keine Payload.
5. Oberfläche (vitest, Fake-Server): Das Einstellungsformular zeigt bei `four_eyes` den Hinweis, bei wirksamer Rollenänderung „Speichern und Rolle beantragen“ und nach `202` die Wartemeldung mit Link, auch im Assistenten. Die Karte und der Bestätigungsdialog zeigen alt → neu. `setting_changed` und `approval_pending` haben eigene Texte. Alle Texte gibt es in de und en (`i18n.test.tsx`, `no-fixed-colors.test.ts`).
6. Browserablauf in `web/e2e/flows/finanzen-vorjahr/freigaben.spec.ts` (Sperre `finanzen-vorjahr-y1`, dann `FOUR_EYES`): Anna beantragt eine neue Rolle, Ole bestätigt in seiner Sitzung, danach zeigt Einrichten die neue Rolle. Es gibt Fotos bei 360 px von Hinweis **und** Knopf im Formular und vom Bestätigungsdialog. `./scripts/browsercheck --module finanzen` endet mit Exit 0. Doku, Hilfe (≤ 60 Zeilen je Seite und Sprache, `#umfang` ehrlich) und Version 2026.11.66 sind angepasst, `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Bindung an den Inhalt gilt wie in F4d-vi: Die Wirkung liest nur die gespeicherte Payload. `same_person` wird im Modul und per CHECK geprüft. Der Prüfwert verhindert, dass eine andere Rolle wirkt als die gezeigte.
- **Henne-Ei:** Der Antrag ist auch dann auffindbar, wenn die bisherige Rolle niemanden erreicht. Er steht unter Freigaben für alle mit `bestaetigen` oder `einrichten`. Bei `notified:false` sagt die Wartemeldung wie heute „Sag einer zweiten Person Bescheid“.
- Keine neuen Rechte. Beantragen braucht unverändert `einrichten`. Die Teilkasse ist ausgeschlossen.
- Payload: zwei Rollen-IDs, also Daten des Vereins ohne Personenbezug. Zweck ist die Vier-Augen-Kontrolle (lit. f), Frist 1 Jahr ab Antrag, der Nachweis liegt in `audit_log`. Nur Tabellen des Moduls und das bestehende `RoleKnown` des Kerns.

## Bedienung
Kein Assistent neu. Der bestehende Einrichtungs-Assistent behält „Später“/„Jetzt nicht“. Texte über i18n de + en, Material-3-Tokens, 360 px zuerst, Knöpfe mindestens 48 px, Antragsknopf nicht rot. Fehlertexte sprechen die Person an, die sie sieht: Wer beantragt, liest „zurückziehen und neu beantragen“, wer entscheidet, liest „ablehnen“.

## Vorbild
Eigenes Muster aus F4d-vi/vii (Prüfwert, Helfer `requested`, Karte alt → neu) und FOUR_EYES_OFF (Antrag aus `PUT /api/settings`, freie Felder werden trotzdem gespeichert).

## Später
- `- [ ] Finanzen Kleinkram (aus F4d-ix): Einrichten → Einstellungen zeigt eine wartende Rollenänderung („Rolle X beantragt, wartet auf Freigabe“, Link) und nach der Bestätigung eine Nachricht an die neue Rolle über die bestehende Art (≤ 4 AK)`

## Entscheidungen (nachträglich prüfen)
1. **Felder von `PUT /api/settings`:**

| Feld | Unter Vier-Augen | Begründung |
|---|---|---|
| `notify_role` | Freigabe (dieser Job) | Kann Freigabe-Nachrichten, Zähl-Erinnerungen und Störungsmeldungen ins Leere lenken, schwächt also die Kontrolle selbst. |
| `four_eyes` true → false | bleibt FOUR_EYES_OFF | schon geschützt |
| `four_eyes` false → true | frei | stärkt die Kontrolle |
| `small_business` | frei | Blendet USt-Felder ein oder aus, bewegt kein Geld und schwächt keine Kontrolle. Steht im Prüfprotokoll. Daraus folgt keine weitere Backlog-Zeile. |

2. Eine neue Aktion `SETTING_CHANGE` mit `object_id` = Feldname, statt FOUR_EYES_OFF zu erweitern. Dessen Payload ist per CHECK wörtlich fest, und so bleibt die Aktion für weitere Einstellungen erweiterbar, ohne `approvals` erneut umzubauen (nur die Feldliste im CHECK). Dafür braucht es die Migration 0027.
2a. Freigabepflichtig sind auch das erstmalige Setzen und das Leeren, einheitlich. Auch „nur verbessern“ kann ins Leere lenken, und die Regel bleibt einfach.
3. Bei gemischtem `PUT` werden die freien Felder gespeichert und die Rolle wird beantragt, wie bei FOUR_EYES_OFF in derselben Route und anders als beim Konto-PATCH (dort `400`). Das Formular schickt immer alle Felder, `small_business` ist Pflicht. Nur FOUR_EYES_OFF zusammen mit Rolle ergibt `400`, weil eine Antwort genau eine Freigabe trägt.
4. Bestätigen dürfen `bestaetigen` oder `einrichten`, wie FOUR_EYES_OFF und ACCOUNT_CHANGE.
5. Anders als bei ACCOUNT_CHANGE (Entscheidung 8) wird die neue Rolle beim Bestätigen erneut beim Kern geprüft. Genau das ist der Zweck dieses Jobs.
6. Neuer Fehlercode `setting_changed` (409), weil kein bestehender passt. Die Benachrichtigung nennt keinen Rollennamen (Regel von `approvalnotice`).

# Spenden S5-i: „Meine Spenden“ – Mitglieder sehen ihre Zuwendungen und Bestätigungen

## Ziel
Eine Mail „Bestätigung liegt bereit“ (S5) braucht ein Ziel, das es noch nicht gibt: Heute sieht ein Mitglied im Modul `spenden` gar nichts. Alle Routen verlangen `spenden.lesen`, auch `GET /api/me`, und ein „Meine …“ gibt es in keinem Modul. Deshalb wird S5 geteilt. **S5-i** (dieser Job) baut den Abholweg: Ein Mitglied mit Konto sieht seine eigenen Zuwendungen und Bestätigungen und lädt eine **Abschrift** seiner Bestätigung, jeder Abruf steht im Protokoll. **S5-ii** (danach) verschickt die Mail mit `core.mail.send` und einem Link auf diese Seite.

## Umfang
- **Annahme Zugang:** Die eigenen Daten brauchen kein Modulrecht (wie „Meine Daten“ im Kern). Ein neues Recht `spenden.selbst` scheidet aus, weil es eine Rolle für alle Mitglieder bräuchte, und die gibt es nicht. Nötig ist eine gültige Sitzung, deren `sub` im Mitgliederregister des Kerns (`core.register.read`, schon im Manifest) bei einem Mitglied steht, und zu diesem Pseudonym ein Spender (`donors.member`). `sub` kommt nur aus der Sitzung, nie aus der Anfrage. Gäste können sich nicht anmelden, weil `spenden` keine `guest_rights` hat.
- **Annahme Abschrift:** Die Bestätigungen tragen „Ort, Datum und Unterschrift“ (R8, Vorgabe „Unterschrift von Hand“, maschinelle Bestätigung gibt es nicht). Ein Download ist also **kein Original**. Die Seite ist das Doppel ohne Fußzeile plus eine neue Fußzeile `printout.MemberCopy`: „Abschrift für deine Unterlagen – keine Zuwendungsbestätigung · Nr. … · Prüfwert …“. Ein Abruf zählt **nicht** als Druck (`receipt_prints` bleibt unverändert). Ob der Kassenwart danach „Original“ oder „Zweitschrift“ druckt, ändert sich also nicht.
- `modules/spenden/internal/coredir`: Der Register-Cache merkt sich zusätzlich `sub → member`, nur im Speicher und mit denselben Fristen (FreshFor/StaleFor). Neue Methode `MemberOfSub(ctx, sub) (member string, ok bool, err)`. Paketkommentar anpassen.
- `internal/api/server.go`: Routen, die nur eine Sitzung brauchen (Recht `""`, Origin-Prüfung wie bisher):
  - `GET /api/me` wird zur Sitzungs-Route. Sie liefert weiter `rights`, `coreUrl`, `today`, dazu `self: bool` (Sitzung gehört zu einem Mitglied mit Spender). Nie Name, `sub` oder Pseudonym.
  - `GET /api/my`: `{"donations":[{id, received_on, kind, amount_cents, earmark, covered: null|{kind:"receipt",number}|{kind:"proof"}}], "receipts":[{id, number, kind, issued_on, total_cents, state, replaced_by_number}]}`. Ohne Stornos und Stornozeilen, neueste zuerst. Ohne Verknüpfung leere Listen, damit niemand erfährt, ob Daten existieren.
  - `POST /api/my/receipts/{id}/copy`: HTML der Abschrift mit `no-store` und der CSP der Druckseiten. Fremde, unbekannte und **widerrufene** Bestätigungen ergeben einheitlich `404 not_found`. Bei einem Datenschlüssel, der nicht `ok` ist, `409 key_unavailable`/`key_changed` wie beim Druck. Kern nicht erreichbar und kein Cache: `503 core_unavailable`.
- `internal/store`: `MyDonations(ctx, member)`, `MyReceipts(ctx, member)` und `MemberCopy(ctx, member, id, sub)`. `MemberCopy` öffnet das Doppel, prüft den Hash und schreibt in derselben Transaktion `RECEIPT_SELF_VIEWED` (sub = Mitglied, object = Bestätigung, ohne detail). **Keine Migration 0008 nötig**, weil die Tabelle `audit` jede Aktion `[A-Z_]{1,32}` annimmt.
- `web/spenden`:
  - Neue Seite `src/pages/mine.tsx` (`/mine`): zwei Listen und je Bestätigung „Abschrift ansehen“, geöffnet über `@vereinos/ui/lib/printout` wie der Druck.
  - `app.tsx`: Ohne `read`, aber mit `self` gibt es nur `/mine`, und `/` leitet dorthin. Mit `read` und `self` steht im Menü der zusätzliche Eintrag „Meine Spenden“. Ohne beides bleibt es bei `NoAccessPage`.
  - Texte unter dem eigenen Schlüssel `mine.*` in `locales/de.json`/`en.json`.
  - Änderungen an `app.tsx`/`app-nav.tsx` minimal, wegen des parallelen Jobs S3-ii.
- Doku: `modules/spenden/README.md` (Seite, API, Rechte-Abschnitt), `docs/datenschutz/spenden.md` (Zweck „Auskunft an das Mitglied über eigene Zuwendungen“, Protokollaktion, Frist), Hilfe `docs/hilfe/de/spenden.md` (Abschnitt „Meine Spenden“).
- `module.json`: nur `version` → `2026.11.12`. Keine neuen `permissions`, daher kein Zustimmungsdialog in diesem Job.

## Nicht im Umfang
- Die Mail selbst (S5-ii).
- Der Download des **Originals** und maschinelle Bestätigungen ohne Unterschrift (R8).
- Vereinfachte Nachweise und Sachspenden-Details in „Meine Spenden“.
- Sichtbarkeit des Moduls im App-Raster bzw. Schreibtisch für Konten ohne Modulrecht. Das ist eine Regel des Kerns: Er zeigt Module nur Konten mit einem Recht aus `provides.rights`. Bis dahin ist `/mine` nur per Link erreichbar.
- Externe Spender: Sie haben kein Konto.

## Akzeptanzkriterien
1. Ein Konto ohne Modulrecht, dessen `sub` im Register bei Mitglied M steht, bekommt `GET /api/me` mit `rights: []` und `self: true`. Für die übrigen `/api`-Routen bekommt es weiter `403` (Rollen-Tabellentest über alle Routen).
2. `GET /api/my` liefert genau die Zuwendungen und Bestätigungen des Spenders von M, ohne Stornos und Stornozeilen. Die Daten eines zweiten Mitglieds N tauchen nie auf (Test mit zwei Mitgliedern).
3. Ein Konto ohne Mitglied oder ein Mitglied ohne Spender bekommt `200` mit leeren Listen und `self: false`. Ein unbekanntes `sub` im Register gibt nie fremde Daten.
4. `POST /api/my/receipts/{id}/copy` für eine Bestätigung von N, eine unbekannte ID und eine widerrufene Bestätigung von M antwortet jeweils `404 not_found`, mit identischem Body.
5. Die Abschrift enthält das Doppel unverändert (Hash geprüft) und die Fußzeile „Abschrift für deine Unterlagen – keine Zuwendungsbestätigung · Nr. … · Prüfwert …“ (Golden-Test in `printout`), nie „Zweitschrift“ und keine Vorschau-Zeile.
6. Ein Abruf schreibt genau einen Eintrag `RECEIPT_SELF_VIEWED` und ändert `receipt_prints` nicht: Der nächste Druck durch den Kassenwart ist weiterhin „Original“, wenn vorher keiner gedruckt hat.
7. Ist der Datenschlüssel nicht `ok`, antwortet der Abruf `409` wie der Druck. `GET /api/my` funktioniert trotzdem.
8. Ist der Kern nicht erreichbar und kein Register im Cache: `503 core_unavailable`. Mit einem veralteten Cache (unter StaleFor) geht es weiter (Test mit `fakecore`).
9. Schreibende Route ohne passenden `Origin`: `403`. Antworten unter `/api/my` haben `Cache-Control: no-store`. Das Log enthält nur das Routenmuster, kein `sub`, keine ID und keinen Betrag.
10. Oberfläche (vitest): Ohne `read` mit `self` erscheint nur „Meine Spenden“, auch beim Aufruf von `/`. Mit `read` und `self` gibt es den zusätzlichen Menüeintrag. Ohne `self` und ohne `read` erscheint `NoAccessPage`. Alle Texte kommen aus `mine.*` (de + en), es gibt keine festen Farben (bestehender Test).
11. `./scripts/browsercheck --module spenden` mit einem neuen Ablauf `web/e2e/flows/spenden/mine` ist grün: 360 px/Desktop, hell/dunkel, axe, CSP.
12. `./scripts/check` ist grün. README, Verarbeitungsverzeichnis und Hilfe beschreiben Zugang, Abschrift und Protokoll. Version `2026.11.12`.

## Sicherheit & Datenschutz
- **Rechte:** Kein neues Recht. Die Zuordnung erfolgt nur über Sitzungs-`sub` → Register → Pseudonym → Spender. Bei jeder Unsicherheit wird nichts gezeigt (fail-closed). Die übrigen Routen sind unverändert.
- **Daten:** Das Mitglied sieht nur, was es nach Art. 15 DSGVO ohnehin bekäme. Die Zuordnung `sub → member` liegt nur im Speicher und nie in der Datenbank oder im Log.
- **Frist:** Der neue Protokolleintrag folgt der bestehenden `AuditYears`-Frist (2 Jahre). Er ist über `/vos/export` bzw. `/vos/erase` des Kontos schon abgedeckt (`audit WHERE sub`).
- **Modulgrenzen:** Nur Kern-API (`core.register.read`), keine neue Berechtigung.
- **Mensch-Prüfpunkte:**
  - **Abschrift:** Ist eine gekennzeichnete Abschrift ohne Unterschrift für das Mitglied sinnvoll und unschädlich? Ist der Wortlaut der Fußzeile richtig? (R8)
  - **Nur für S5-ii:** Mailtext. Und: Ist „Bestätigung liegt bereit“ eine Einzelmitteilung zum Mitgliedschafts- bzw. Spendenverhältnis (ohne Widerspruch, wie die Modulmail heute), oder soll das Mitglied ihr widersprechen können? Dieser Job hängt nicht davon ab.

## Bedienung
Eine Seite, kein Assistent. Leerer Zustand: „Für dich sind keine Spenden erfasst.“ Über den Listen steht der Hinweis: „Die Abschrift ist keine Zuwendungsbestätigung. Das unterschriebene Original bekommst du vom Verein.“ Alle Texte laufen über i18n (de + en) und die Material-3-Tokens.

## Vorbild
hitobito „Meine Rechnungen“ und der Selbstbereich von OpenJVerein-Mitgliedern: eigene Belege lesend, das Original bleibt beim Verein. Im eigenen Code: der Druck mit Zweitschrift (S2b) und das Protokoll `ADDRESS_SHOWN`.

## Später
- **S5-ii Mail „Bestätigung liegt bereit“:**
  - `core.mail.send` und `provides.mail` mit `{kind: "spenden.receipt-ready"}`. Das löst den **Zustimmungsdialog beim Update** aus.
  - Versand nur nach dem Ausstellen (auch im Jahreslauf), nur an Mitglieder mit Konto (`sub` im Register), nie für widerrufene Bestätigungen.
  - `key` = `receipt-ready/<receipt-id>` (idempotent).
  - Nur Text, ohne Betrag, ohne Nummer, ohne Anhang, mit Link auf `<modul>/mine`.
  - Status `no_address` wird nur gezählt. Im Protokoll steht `RECEIPT_MAIL_QUEUED` ohne Personendaten.
  - Vorbild ist `beitraege` B3b-2: Modulmail als Einzelmitteilung ohne Abmeldelink. Mehr dazu in `sdk/mail.md`.
- **Kern:** Ein Modul für alle Mitglieder mit Konto sichtbar machen (etwa `provides.self_service` oder eine Kachel ohne Modulrecht), damit „Meine Spenden“ ohne Link auffindbar ist.
- **Original als Download:** nach R8 (maschinelle Bestätigung mit Anzeige beim Finanzamt). Außerdem vereinfachte Nachweise in „Meine Spenden“.

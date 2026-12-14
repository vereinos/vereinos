# Finanzen F8-iv-b: Stand der Abstimmung im Prüfbericht festhalten

## Ziel
Kassenprüfer sehen seit F8-iv auf der Prüfseite, ob Kasse und Quellen (Beiträge, Spenden …) zusammenpassen. Das Ergebnis verschwindet aber nach etwa einer Minute, und sie müssen es von Hand notieren. Danach halten sie den Stand mit einem Knopf fest. Er steht dann mit Zeitpunkt und je Quelle mit Urteil und Zahlen im Prüfentwurf und im Prüfbericht des Jahres.

## Umfang
- **Migration `modules/finanzen/internal/store/migrations/0028_audit_reconciliations.sql`** (vorläufige Nummer, Tests finden die Datei über ihren Namen): Tabelle `audit_reconciliations` (STRICT), höchstens eine Zeile je Jahr: `year` (PK, → `fiscal_years`), `closing_id` (→ `year_closings`, letzter Abschluss beim Festhalten), `checked_at` (Zeitpunkt der Abstimmung), `recorded_at`, `verdict` (CHECK auf die fünf Urteile), `sources` (JSON-Array, `json_valid`, ≤ 64 KiB), `retain_until`. **Keine `sub`-Spalte**: Wer festgehalten hat, steht nur im Prüfprotokoll. Trigger: INSERT und UPDATE werden abgelehnt, wenn das Jahr einen Prüfvermerk (`audits`) oder einen offenen Entwurf (`audit_drafts.state='OPEN'`) hat. DELETE wird vor `retain_until` abgelehnt.
- **Gespeichert je Quelle:** `module`, `name` ({de,en} wie vom System gemeldet, sonst null), `cutoff_on`, `state` und `groups` (Anzahl, bei Gruppen der Kasse zusätzlich `in_cents`/`out_cents`; null, wenn nicht `complete`). **Nicht gespeichert:** `gone_items`, `missing_items` und `kinds`. Es gibt also keine Rohzeilen, Kennungen der Quelle oder Nummern im Eingangskorb.
- **Zwischenablage im Speicher** (`inbox` oder `api`): `GET …/audit/reconciliation` legt das eigene Ergebnis je Konto (`sub`) ab, nur das letzte und auf die Felder oben gekürzt. Das gilt auch für das Ergebnis ohne Anmeldung am System (`inbox.Unreachable`). Nach 15 Minuten verfällt es. Es wird nicht auf die Platte geschrieben und geht bei einem Neustart verloren.
- **Store** (`store/auditreconcile.go` neu): `RecordReconciliation(ctx, year, rec, sub)` läuft in einer Transaktion mit denselben Prüfungen und Fehlern wie `CreateAuditDraft`: Jahr `CLOSED` (`ErrYearOpen`), keine offene Wiederherstellung, kein Vermerk (`ErrAudited`), kein offener Entwurf (`ErrDraftOpen`), `sub` kein Buchender des Jahres (`ErrAuditorIsBookkeeper`, R13-c). Dann folgt ein UPSERT, das `verdict` wird aus den Quellen neu berechnet (`inbox.Verdict` bzw. eine gleichwertige Funktion im Store), `retain_until = retention.RecordRetainUntil(year)`, Prüfprotokoll `AUDIT_RECONCILIATION`/`RECORDED`, Objekt = Jahr. Außerdem `RecordedReconciliation(ctx, year)`.
- **API** (Rechte wie GET der Abstimmung: `finanzen.lesen` **und** `finanzen.pruefen`, nie Teilkasse):
  - `POST /api/years/{year}/audit/reconciliation/record` mit Body `{"checked_at": "…"}`. Festgehalten wird das Ergebnis aus der Zwischenablage des Kontos für dieses Jahr mit genau diesem `checked_at`, sonst `409 reconciliation_expired`. Die Quellen werden **nicht** erneut gefragt. Antwort `200` mit dem festgehaltenen Stand.
  - `GET /api/years/{year}/audit/reconciliation/recorded` liefert `200` mit dem Stand oder `{"recorded": null}`.
- **Prüfbericht** (`printout/audit.go`, `store.AuditReport` + Feld `Reconciliation`): Abschnitt „Abstimmung mit den Quellen“ zwischen „Prüfseite“ und „Stichprobe“. Er erscheint nur, wenn ein Stand mit `closing_id` = Abschluss des Entwurfs und `recorded_at ≤ draft.created_at` existiert. Inhalt: Urteilssatz, „Stand der Abstimmung vom {checked_at}, festgehalten am {recorded_at}“ und je Quelle Name, Stichtag und entweder die Gruppen mit Anzahl und Betrag oder „nicht geprüft ({Grund})“. Der Entwurfsbericht (`finanzen.pruefen`) zeigt den Abschnitt nur, wenn die Sitzung auch `finanzen.lesen` hat.
- **Oberfläche** `web/finanzen/src/pages/audit-reconciliation.tsx`: Knopf „Stand festhalten“ unter dem Ergebnis mit Bestätigungsdialog. Darunter steht der festgehaltene Stand („Festgehalten: Stand vom … – {Urteil}“). Mit offenem Entwurf oder Vermerk gibt es statt des Knopfs einen Satz, warum es nicht mehr geht. `types.ts`, `lib/api.ts`, `test/fake-server.ts`, i18n de+en.
- **Hilfe:** neue Seite `docs/hilfe/{de,en}/finanzen-abstimmung-festhalten.md` (≤ 60 Zeilen). In `finanzen-abstimmung.md` wird der Absatz „wird nicht gespeichert …“ ersetzt und verlinkt.
- **Doku:** `docs/finanzen-verfahren.md` Abschnitt 13 (der Satz „Gespeichert wird nichts …“ und „später, F8-iv-b“ werden angepasst), Abschnitt 17 (Tabelle, „Später“), Änderungsverzeichnis. `docs/datenschutz/finanzen.md`: neue Zeile `audit_reconciliations` und Prüfpunkt **R13-i** [Annahme] mit dem Wortlaut des Berichtsabschnitts. `modules/finanzen/README.md`. Version `2026.11.67` (`module.json`).

### Entscheidungen
- **Ersetzen statt Verlauf:** Je Jahr gibt es einen Stand. Erneutes Festhalten überschreibt ihn, solange kein Entwurf offen ist. Ein Verlauf brächte nichts, weil nur der Stand zählt, der mit dem Entwurf eingefroren wird; jedes Festhalten steht ohnehin im Prüfprotokoll.
- **Bis wann:** solange das Jahr abgeschlossen ist und weder ein Entwurf offen ist noch ein Vermerk existiert. Mit dem Öffnen des Entwurfs ist der Stand eingefroren, wie die Fakten der Prüfseite. Wer neu festhalten will, verwirft den Entwurf. Ein unterschriebener Bericht ändert sich nie: Trigger und `recorded_at ≤ created_at` sorgen dafür. Auch der Bericht eines verworfenen Entwurfs zeigt keinen späteren Stand. Nach einem Wiederöffnen passt `closing_id` nicht mehr, dann fehlt der Abschnitt.
- **Server statt Browser:** Die Zahlen kommen aus der Zwischenablage des Servers, nicht aus dem Body. So lassen sich keine geschönten Zahlen festhalten, und festgehalten wird genau das, was die Person gesehen hat.
- **Nicht in `facts_sha256`:** Der Stand hängt von fremden Modulen ab. Er ist über den Trigger an den Entwurf gebunden, nicht über den Hash.
- **Wortlaut der Seite** (ersetzt `notStored`, Hilfe sinngemäß): „Die Seite merkt sich das Ergebnis nur kurz (etwa eine Minute). In Prüfentwurf und Prüfbericht kommt es nur, wenn ihr es mit „Stand festhalten“ festhaltet, bevor ihr den Prüfentwurf anlegt.“

## Nicht im Umfang
Kein neues Recht. Kein automatisches Festhalten beim Abruf. Kein Verlauf mehrerer Stände. Keine Listen „fehlt in der Kasse“ oder „in der Quelle nicht mehr vorhanden“ im Bericht. Keine Änderung an `audit_drafts`, `audits` oder `facts_sha256`. Keine Anzeige im Kassenbericht (R13-h).

## Akzeptanzkriterien
1. **Store-Test (tabellengetrieben):** Festhalten klappt bei abgeschlossenem Jahr ohne Entwurf. Ein zweites Festhalten ersetzt die Zeile. Mit offenem Entwurf, mit Vermerk, bei offenem Jahr, bei offener Wiederherstellung und als Buchender des Jahres kommen die jeweils genannten Fehler. Direktes SQL-UPDATE oder -INSERT bei offenem Entwurf oder Vermerk und DELETE vor `retain_until` scheitern am Trigger. Die Migration läuft auf einer Datenbank mit Stand 0025.
2. **API-Test:** POST ohne vorherigen GET, mit fremdem `checked_at`, für ein anderes Jahr, nach mehr als 15 Minuten (Uhr injiziert) oder durch ein anderes Konto führt zu `409 reconciliation_expired`. Ohne `finanzen.lesen` oder ohne `finanzen.pruefen` sowie als Teilkasse kommt `403`. Nach Erfolg liefert `…/recorded` genau den Stand, und das Prüfprotokoll hat `AUDIT_RECONCILIATION`/`RECORDED`.
3. **Ehrlichkeit:** Ein Ergebnis mit einer Quelle `timeout`/`unavailable` lässt sich festhalten. Es wird mit `verdict=incomplete` gespeichert, und der Bericht zeigt „nicht geprüft (…)“ und nie „Kasse und Quellen passen zusammen“. Test sowohl im Store als auch im Printout.
4. **Datensparsamkeit:** Das gespeicherte JSON enthält keine `gone_items`, `missing_items`, `kinds` und keine `sub`. Ein Test prüft die Schlüssel. Logs nennen nur Jahr, Urteil und Anzahl der Quellen.
5. **Bericht:** Die Golden-Files `audit_draft.html`/`audit_note.html` ohne Stand bleiben byte-gleich. Neue Golden-Files mit Stand (darunter eine Quelle nicht geprüft) kommen dazu. Ein Stand, der nach `created_at` des Entwurfs oder zu einem anderen Abschluss festgehalten wurde, erscheint nicht. Der Entwurfsbericht ohne `finanzen.lesen` zeigt den Abschnitt nicht.
6. **Pflicht-Endpunkte:** `/vos/records` beschreibt die Aktion `AUDIT_RECONCILIATION` in `audit_log`. `/vos/export` und `/vos/erase` bleiben unverändert (keine `sub` in der Tabelle). `PurgeRecords` löscht abgelaufene Zeilen mit dem Jahr. Die Tests dazu sind grün.
7. **Oberfläche (vitest + E2E in `web/e2e/flows/finanzen/pruefung.spec.ts`):** Abgleichen, „Stand festhalten“ bestätigen und den festgehaltenen Stand sehen. Nach dem Anlegen eines Entwurfs ist der Knopf weg, der Hinweis steht da, und der Entwurfsbericht enthält den Abschnitt. Das gewollte 409 wird mit `vos.expectAnswer` geprüft. Dabei `pageFetch` verwenden, kein `route.fetch`, keine höheren Zeitlimits.
8. **`./scripts/check` und `./scripts/browsercheck`** sind grün. Die Fotos bei 360 px zeigen hell und dunkel den Hinweis und den Knopf „Stand festhalten“ samt festgehaltenem Stand, ohne Fehler in Konsole und axe. Der Satz auf Seite und Hilfe entspricht der Entscheidung oben.

## Sicherheit & Datenschutz
- Rechte unverändert: Festhalten und Lesen des Stands brauchen `finanzen.lesen` und `finanzen.pruefen` (wie die Abstimmung). Der Bericht des Vermerks braucht `finanzen.lesen`, das auch den Eingangskorb mit diesen Zahlen öffnet. Es entsteht also keine neue Sichtbarkeit. Für den Entwurfsbericht (`pruefen`) gilt die Sperre ohne `lesen`.
- Keine personenbezogenen Daten in der Tabelle. Zweck: Nachweis der Abstimmung als Teil der Kassenprüfung. Frist: wie Prüfvermerk, 31.12. + 10 Jahre (`RecordRetainUntil`), gelöscht im täglichen Fristlauf.
- Der Body wird streng dekodiert. `checked_at` wird nur verglichen, nie gespeichert oder geloggt. Die Zwischenablage hält je Konto nur einen Eintrag, ist also begrenzt.

## Bedienung
Kein Assistent, nur ein Knopf mit Bestätigung („Festhalten“ / „Abbrechen“). Texte über i18n de+en, Material-3-Tokens, 360 px ohne Querscrollen. Kein Jargon („System“, „Stand“). Ein 409 `reconciliation_expired` erscheint als „Dieser Stand ist zu alt. Gleicht erneut ab und haltet dann fest.“

## Vorbild
hitobito/OpenJVerein: Ein Prüfprotokoll hält das Ergebnis zum Prüfzeitpunkt fest, nicht den Live-Stand. Davon übernehmen wir „einfrieren mit dem Entwurf“.

## Später
- F8-iv-c: Listen „fehlt in der Kasse“ und „in der Quelle nicht mehr vorhanden“ (Kennungen) optional im Bericht, nach Datenschutzprüfung.
- F8-iv-d: Hinweis im Kassenbericht (R13-h), ob eine Abstimmung festgehalten wurde.
- F8-iv-e: Festhalten auch mit offenem, noch unsigniertem Entwurf, wenn Prüfer das wünschen.

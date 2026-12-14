# Finanzen F4d-vii: Vier-Augen für die Differenz der Kassenzählung

## Ziel
Mit eingeschaltetem Vier-Augen-Prinzip bucht heute eine Person allein einen Fehlbetrag oder Überschuss als „Kassendifferenz Zählung“ (Einzelaufzeichnung, R3-f) und lässt so Bargeld aus dem Kassenbuch verschwinden. Danach wird eine Zählung mit Differenz zum Antrag: Zählung und Differenzbuchung entstehen erst, wenn eine zweite Person auf ihrem eigenen Gerät genau diese Zählung bestätigt. Ist der Schalter aus, ändert sich nichts.

## Umfang
- **Was unter Vier-Augen fällt:** nur eine Zählung einer Kasse mit **Einzelaufzeichnung (`LEDGER`)** mit Differenz ≠ 0. Es gibt keine Betragsgrenze, weil die Regeln keine nennen. Frei bleiben Zählungen ohne Differenz und jede Zählung einer offenen Ladenkasse. Deren Plus ist laut R3-f die Tageslosung und keine Differenz, ein Minus wird nie gespeichert (`takings_negative`).
- **Grundsatz (Vorschlag aus dem Auftrag, Variante A der offenen Frage):** `cash_counts` und der Zähl-Hash bleiben unverändert. Der Antrag speichert die ganze Zählung als Payload. Erst die Bestätigung schreibt `cash_counts` und die Differenzbuchung in **einer** Transaktion über denselben Code wie `SaveCount`, mit `entry_id` im Hash, `counted_by_sub`, `COUNT_SAVED`, `ENTRY_BOOKED` und Belegnummer auf die **anfragende** Person. `created_at` und `after_seq` gelten ab der Bestätigung, `counted_on` bleibt der Zähltag. Bis dahin gilt die Kasse als **nicht gezählt**.
- **Migration 0025** `0025_approvals_count_difference.sql`: `approvals` wird umgebaut wie in 0023 (Spalten, Indizes und Trigger wörtlich). Neue Aktion `COUNT_DIFFERENCE`: `object_id` = Konto-ID (36 Zeichen) = `$.account_id`. Fehlt 0024 (F8-ii-b) beim Bau, wird wie in F4d-vi lückenlos nummeriert und beim Merge umbenannt. Der Test findet die Datei über `*_approvals_count_difference.sql`.
- **Payload** kanonisch: `{"action","account_id","counted_on","mode","denominations","counted_cents","book_cents","diff_cents","last_count_id","lines","reason"}`. `lines` hat dieselbe Form wie beim Buchen (höchstens `MaxLines`), `last_count_id` ist die letzte Zählung der Kasse oder `null`. **Prüfwert** sind `mode`, `book_cents` am Zähltag und `last_count_id`.
- **Store** (`counts.go`, neu `countapproval.go`, `approvals.go`):
  - `SaveCount` liest `four_eyes` in seiner Transaktion. Ist der Schalter an, die Kasse `LEDGER` und `diff ≠ 0`, schreibt es nichts und liefert `ErrFourEyes`.
  - Die Wirkung wird als `saveCount(tx, …)` herausgezogen.
  - `RequestCountDifference` prüft per `dryRun` (SAVEPOINT) mit denselben Fehlern (`invalid`, `not_cash`, `account_inactive`, `year_closed`, `count_order`, `count_changed`, `cash_negative`, `restore_unconfirmed`). Dabei wird keine Belegnummer verbraucht. Danach folgt `insertApproval`. Je Kasse ist höchstens ein Antrag offen (`409 approval_pending`).
  - `ConfirmApproval` vergleicht zuerst den Prüfwert. Bei Abweichung kommt `409 count_changed` (bestehender Code), danach laufen alle Prüfungen von `saveCount` erneut. In jedem Fehlerfall bleibt die Freigabe PENDING.
  - `withAccounts` setzt für `COUNT_DIFFERENCE` das Konto. So sieht eine Teilkasse den Antrag auf ihrer eigenen Kasse und kann ihn zurückziehen.
  - Die Ansicht einer Freigabe bekommt `cash_box` (Kürzel) wie CLOSE_CASH_BOX und die Namen der Kategorien der Zeilen. Diese stehen nicht in der Payload, und `bestaetigen` braucht dafür kein `lesen`.
- **API:**
  - `POST /api/accounts/{id}/counts` antwortet bei `ErrFourEyes` über den Helfer `requested` mit `202 {"approval","notified"}`.
  - `mayDecide`, `may_decide.json` und `lib/rights.ts` bekommen die Gruppen `{buchen}` oder `{bestaetigen}`, wie REVERSE: Wer zählen darf, darf auch bestätigen. Eine reine Teilkasse darf nie bestätigen.
  - `/vos/records` wird ergänzt.
- **Benachrichtigung** `approvalnotice` (bestehende Art `finanzen.approval`), de und en, nur mit dem Kürzel: „Eine Zählung der Kasse K1 mit Differenz wartet auf Freigabe.“
- **Oberfläche** (`web/finanzen`):
  - `pages/count.tsx`: Bei `me.four_eyes`, Einzelaufzeichnung und Differenz ≠ 0 steht `four-eyes-hint` direkt über dem Knopf, und der Knopf heißt „Zählung beantragen“ (nicht rot). Nach `202` erscheint „Zählung mit Differenz beantragt – wartet auf Freigabe“ mit dem Satz zur Benachrichtigung, dem Satz „Bis zur Bestätigung gilt die Kasse als nicht gezählt“ und dem Link „Zu den Freigaben“, ohne Druckknopf.
  - `approval_pending` bekommt einen eigenen Text.
  - `pages/approvals.tsx`: Karte „Kasse {Kürzel}: Zählung mit Differenz“ mit Tag, Gezählt, Laut Kassenbuch, Differenz (Überschuss/Fehlbetrag), Begründung, Bereich und Kategorie je Zeile. Der Bestätigungsdialog (`confirm-dialog`, `extra`) zeigt dasselbe und die Stückelung, nur Zeilen ≠ 0.
  - `lib/errors.ts`, Kontext `approvalCount`: `count_changed` mit zwei Texten. Die beantragende Person liest „zurückziehen, neu zählen“, die entscheidende Person liest „ablehnen oder um einen neuen Antrag bitten“ (`mine`).
  - `four-eyes-card.tsx` bekommt die Zeile „Zählung mit Differenz: ‚Buchen‘ oder ‚Bestätigen‘“, das Seitenintro von Freigaben nennt Zählungen.
- **Doku:**
  - `docs/finanzen-verfahren.md`: Abschnitt 11 (Schritt 5, Satz „Bis zum Vier-Augen-Prinzip …“) und Abschnitt 16 (Kurzfassung, Tabelle Aktionen, Routentabelle, neuer Punkt „Zählung mit Differenz“ mit der Liste aus „Sicherheit“, Später ohne F4d-vii), dazu das Änderungsverzeichnis.
  - `docs/datenschutz/finanzen.md` (Eintrag `approvals`, R3-f-Text unverändert lassen, bis die offene Frage beantwortet ist).
  - Hilfe de/en: `finanzen-vier-augen#umfang` (Zählung mit Differenz unter „braucht eine zweite Person“, ehrliche Liste des Freien), `finanzen-zaehlen#differenz`, `finanzen-freigaben`. Jede Seite höchstens 60 Zeilen, Absätze nicht zusammenziehen. `finanzen-zaehlen` hat 55 Zeilen, nötigenfalls wird dort der Satz zur Festkasse gekürzt.
  - finanzen **2026.11.60** in `module.json` (nur die Version) und README.

## Nicht im Umfang
Zeuge der Zählung (F3a-iii). Vier-Augen für gewöhnliche Buchungen oder die Tageslosung. Betragsgrenze. Sperre von Buchungen während eines offenen Antrags. Neue Rechte, neue Benachrichtigungsart. Änderungen an `cash_counts`, am Zähl-Hash, am Bericht und an der Zähl-Erinnerung.

## Akzeptanzkriterien
1. Migration 0025 übernimmt alle bisherigen Zeilen und Trigger unverändert. Eine COUNT_DIFFERENCE-Zeile mit `$.account_id` ≠ `object_id` scheitert am CHECK. `TestSchema` ist angepasst.
2. Mit `four_eyes = 0` verhält sich `POST …/counts` wie bisher. Mit Schalter an speichern eine LEDGER-Zählung ohne Differenz und jede OPEN_TILL-Zählung (auch mit Losung) sofort mit `201`. Die bestehenden Zähltests bleiben unverändert grün.
3. Mit Schalter an liefert eine LEDGER-Zählung mit Differenz (Plus und Minus) `202`. Dann gibt es keine Zeile in `cash_counts`, keine Buchung, keine verbrauchte Belegnummer und nur `APPROVAL/REQUESTED`. `invalid`, `count_order`, `count_changed`, `account_inactive` und `year_closed` kommen sofort. Ein zweiter Antrag auf dieselbe Kasse ergibt `409 approval_pending`.
4. Solange der Antrag offen ist, gilt die Kasse als nicht gezählt (Tabellentest). `last_counted_on` ist unverändert, `POST …/close` am Zähltag ergibt `not_counted`, der Jahresabschluss ergibt `cash_counted` nicht erfüllt, die Zähl-Erinnerung läuft wie ohne Zählung. Eine Zählung ohne Differenz bleibt möglich.
5. Bestätigt ein anderes Konto, entstehen in einer Transaktion Zählung und Differenzbuchung. `counted_by_sub`, `COUNT_SAVED/DIFFERENCE` und `ENTRY_BOOKED` stehen auf der anfragenden Person, `APPROVAL/CONFIRMED` auf der zweiten. Zähl-Hash, Kettenprüfung (`counts_intact`) und das Zählprotokoll sind grün. Bei Bestätigung mehr als 1 Tag nach dem Zähltag ist die Buchung `late`.
6. Prüfwert (Tabellentest Zustand vorher und nachher): Kommt zwischen Antrag und Bestätigung eine Buchung bis zum Zähltag, eine neue Zählung (auch ohne Differenz) oder eine bestätigte Kassenart-Änderung dazu, gibt es `409 count_changed`. Ist die Kasse inaktiv, kommt `account_inactive`, ist das Jahr geschlossen, kommt `year_closed`. Jedes Mal bleibt alles unverändert und die Freigabe PENDING.
7. Rechte (Tabellentest `mayDecide` und Routen): Bestätigen und Ablehnen dürfen `buchen` allein und `bestaetigen` allein. `einrichten`, `abschliessen` und `teilkasse` allein bekommen `403` bzw. `404`. Eine Teilkasse beantragt auf ihrer Kasse, sieht den Antrag und zieht ihn zurück, kann ihn aber nicht bestätigen. Auf fremden Kassen sieht sie ihn nicht. `same_person`, `payload_mismatch`, `expired` und `approval_closed` gelten.
8. Genau eine Nachricht `finanzen.approval` nennt nur das Kürzel, ohne Betrag, Begründung, Namen oder `sub`. `/vos/export`, `/vos/erase` und `/vos/records` decken die Aktion ab. Logs enthalten keine Payload.
9. Oberfläche, Zählseite (vitest, Fake-Server): Bei `four_eyes` mit LEDGER und Differenz erscheinen Hinweis und „Zählung beantragen“, nach `202` die Wartemeldung mit Link und ohne Druckknopf, auch wenn der Schalter erst nach dem Laden umgelegt wurde. Bei Differenz 0 und bei offener Ladenkasse bleibt alles wie bisher. `approval_pending` hat einen eigenen Text.
10. Oberfläche, Freigaben: Die Karte und der Bestätigungsdialog (mit Stückelung) zeigen die Angaben aus „Umfang“. Die Knöpfe folgen `mayDecide`. `count_changed` hat je nach `mine` den passenden Text. Alle Texte gibt es in de und en (`i18n.test.tsx`, `no-fixed-colors.test.ts`).
11. Browserablauf in `freigaben.spec.ts` (Sperre `finanzen-vier-augen`): Anna zählt die Vereinskasse mit Fehlbetrag und beantragt, Ole bestätigt in seiner eigenen Sitzung, danach stehen Zählung und Differenzbuchung im Kassenbuch. Es gibt Fotos bei 360 px von Hinweis und Knopf auf der Zählseite und vom Bestätigungsdialog. `./scripts/browsercheck --module finanzen` endet mit Exit 0.
12. Verfahrens- und Datenschutzdoku, Hilfe (≤ 60 Zeilen je Seite und Sprache, `#umfang` stimmt) und Version 2026.11.60 sind angepasst. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Bindung an den Inhalt gilt wie in F4d-i/viii: Die Wirkung liest nur die gespeicherte Payload. `account_id` wird gegen `object_id` geprüft. `same_person` wird im Modul und per CHECK geprüft. Der Prüfwert verhindert, dass eine andere Differenz gebucht wird als die gezeigte.
- **Andere Wege zur selben Wirkung:**
  - Kassenart ändern, Anfangsbestand setzen, Kasse deaktivieren oder schließen und die Differenzbuchung stornieren stehen schon unter Vier-Augen (ACCOUNT_CHANGE, CLOSE_CASH_BOX, REVERSE).
  - Zählungen gibt es nur über `POST …/counts`. Eingangskorb, Import und Entwurf buchen, zählen aber nicht.
  - **Bewusst frei** bleibt eine gewöhnliche Einnahme oder Ausgabe auf der Kasse vor der Zählung („Fehlbetrag“), nach der die Zählung ohne Differenz aufgeht. Buchungen stehen allgemein nicht unter Vier-Augen. Sie tragen Belegnummer, Person und Beleg, stehen im Kassenbuch, aber nicht unter `differences` der Prüfseite. Verfahrensdoku und `#umfang` sagen das ausdrücklich.
  - Ebenfalls frei bleibt die Tageslosung (R3-f). Die zweite Person sieht nur Zahlen, nicht das Geld. Die Kontrolle des Zählens selbst bringt F3a-iii.
- Keine neuen Rechte. Beantragen braucht unverändert `buchen` (eine Teilkasse auf eigenen Kassen).
- Payload: Stückelung, Beträge, Begründung (Freitext ohne Namen, laut Hilfe) und Bereich/Kategorie, also Daten des Vereins. Zweck ist die Vier-Augen-Kontrolle, lit. f. Die Frist ist 1 Jahr ab Antrag. Der dauerhafte Nachweis liegt in `cash_counts`, in der Buchung und in `audit_log`. Ein abgelehnter oder abgelaufener Antrag hinterlässt nach 1 Jahr nur die Zeilen im Prüfprotokoll.
- Nur Tabellen des Moduls, kein neuer Kernzugriff.

## Bedienung
Kein Assistent, nur die bestehende Zählseite und Karten, deshalb gibt es kein „Später“/„Jetzt nicht“. Texte über i18n de + en, Material-3-Tokens, 360 px zuerst, Knöpfe mindestens 48 px, Antragsknopf nicht rot. Praxis am Festabend: Die zählende Person beantragt, die zweite Person öffnet „Freigaben“ auf ihrem Handy (Link in der Benachrichtigung), vergleicht die Stückelung mit dem Geld auf dem Tisch und bestätigt. Fehlertexte sprechen die Person an, die sie sieht.

**Verhältnis zu F3a-iii (Zeuge, R3-k).** F4d-vii nimmt den Zeugen nicht vorweg. Bestätigen heißt „Diese Differenz darf gebucht werden“, nicht „Ich war beim Zählen dabei“. Texte sagen nirgends „bezeugen“, und es entsteht kein `witness_sub`. F3a-iii kann später den Zeugen an die Zählung hängen, ohne F4d-vii zu ändern. Bei einer Zählung mit Differenz entsteht die Zeile erst bei der Bestätigung, F3a-iii klärt dann, ob der Zeuge vorher am Antrag oder danach an der Zählung bestätigt. Ob ein Zeuge die zweite Person ersetzen darf, entscheidet F3a-iii zusammen mit R3-k, nicht dieser Job.

## Vorbild
Eigenes Muster aus F4d-viii und F4d-vi: `ErrFourEyes`, Probelauf im SAVEPOINT, Prüfwert, `requested`, Karte mit `extra`. Kassenbuch-Programme wie OpenJVerein kennen keine Freigabe von Zähldifferenzen. Übernommen ist nur die übliche Praxis „Differenz mit Begründung, gegengezeichnet“.

## Später
- `- [ ] Finanzen Kleinkram (aus F4d-vii): Kassenbuch und Zählseite kennzeichnen eine Kasse mit wartender Zählung („Zählung wartet auf Freigabe“, Link statt erneutem Zählen); Prüfseite markiert gewöhnliche Buchungen mit Kategorie „Kassendifferenz“ außerhalb einer Zählung (≤ 6 AK)`

## Entscheidungen (nachträglich prüfen)
1. Unter Vier-Augen steht nur LEDGER mit Differenz ≠ 0, ohne Betragsgrenze. Eine OPEN_TILL-Losung ist laut R3-f keine Differenz.
2. Eine Aktion `COUNT_DIFFERENCE`, Bezug ist das Konto. Je Kasse wartet höchstens ein Antrag. Eine Zählung ohne Differenz bleibt während des Antrags erlaubt und macht ihn ungültig.
3. Prüfwert `mode` + `book_cents` + `last_count_id`, Fehler ist das bestehende `count_changed` mit eigenem Text im Freigabe-Kontext. Ein neuer Code wäre nur ein Synonym.
4. Bestätigen dürfen `buchen` oder `bestaetigen` (wer selbst zählen darf, wie REVERSE). Eine Teilkasse sieht und zieht zurück, bestätigt aber nie (Entscheidung vom 2026-11-30).
5. Die Kategorienamen werden in der Ansicht ergänzt, nicht in der Payload gespeichert.
6. Die Zähl-Erinnerung bleibt unverändert, ein wartender Antrag zählt nicht als Zählung.

## Offene Fragen
1. **Blockierend, berührt R3-f (noch nicht freigegeben) und die Zeitgerechtigkeit (R4-g): Wie wird eine Kassendifferenz unter Vier-Augen festgehalten?**
   - **Empfehlung A (dieser Entwurf):** Zählung und Differenzbuchung entstehen erst mit der Bestätigung, mit dem Zähltag als Buchungstag. Bei Bestätigung nach mehr als 1 Tag ist die Buchung eine sichtbare Nachbuchung. Bis dahin (höchstens 7 Tage) weicht das Kassenbuch vom gezählten Bestand ab. Wird abgelehnt oder läuft der Antrag ab, gibt es keine Zählung. Die Zahlen bleiben 1 Jahr in der Freigabe, das Protokoll 10 Jahre (das Zählprotokoll ist laut R3-e nicht Pflicht).
   - **Alternative B:** Die Zählung wird sofort und unveränderlich gespeichert, nur die Buchung wartet. Das braucht eine neue Verknüpfungstabelle, Änderungen an Prüfseite, Bericht und `cash_counted` und passt nicht in 12 AK.
   - **Alternative C:** Die Differenz wird sofort gebucht, die zweite Person bestätigt nur nachträglich, und eine Ablehnung führt zu einem Storno über REVERSE. Das ist keine echte Vier-Augen-Sperre.
   - Antwort nötig, bevor gebaut wird. Bei B oder C wird die Spec neu geschnitten.

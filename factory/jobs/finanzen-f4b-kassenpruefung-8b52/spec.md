# Finanzen F4b: Kassenprüfung – Prüfseite, Prüfvermerk und Prüfbericht (Backend)

## Ziel
Die gewählten Kassenprüfer prüfen heute auf Papier. Sie sehen nicht gesammelt, wo sie genauer hinschauen müssen, und können nichts im Modul festhalten. Danach zeigt eine Prüfseite je Jahr alle Auffälligkeiten. Die Prüfer legen einen Prüfvermerk an, jeder unterschreibt selbst, und der fertige Vermerk ist unveränderlich. Er sperrt das spätere Wiederöffnen (R4-q), wird als Prüfbericht gedruckt, und der Kassenbericht trägt dann statt „Entwurf“ einen Hinweis auf die Prüfung.

## Umfang
- **Migration 0009** (`store/migrations/0009_audits.sql`), Modulversion **2026.11.18**. Recht `finanzen.pruefen` und Rolle `kassenpruefer` gibt es schon im Manifest, deshalb ist keine neue Zustimmung nötig.
  - `audit_drafts` (id, year, closing_id → letzte `year_closings`-Zeile, created_by_sub, created_at, audited_on, result `CLEAN|FINDINGS`, findings ≤ 2000 Zeichen, Pflicht bei `FINDINGS`, discharge `YES|NO|NONE`, auditors_expected 1–3, snapshot JSON, snapshot_sha256, sample JSON, state `OPEN|SIGNED|DISCARDED`, retain_until). Höchstens ein `OPEN` je Jahr. Trigger: Es ändert sich nur `state` (von `OPEN` weg) und `created_by_sub` → NULL.
  - `audit_signatures` (audit_draft_id, sub, display_name 1–80 Zeichen, held_rights JSON, signed_at, PK(draft, sub)) und `audits` (id, year UNIQUE, audit_draft_id, audited_on, auditors JSON `[{display_name, held_rights, signed_at}]`, result, findings, discharge, snapshot_sha256, chain_head, closing_id, created_at, retain_until). Beide sind per Trigger unveränderlich. DELETE ist erst nach `retain_until` = 31.12.year + 10 J. möglich.
- **Prüfseite** `Store.AuditPage(ctx, year)`, als Tatsachen ohne Texte der Oberfläche (feste Schlüssel). Listen haben je höchstens 1000 Einträge und `truncated`.
  `closing` (letzter Abschluss, `head_matches`: Kettenkopf heute = Kettenkopf beim Abschluss), `chain` (`ChainResult` inkl. Lücken mit `after_restore` und `counts_*`), `reversals` (Belegnummer, Konto, Tag, Betrag, stornierte Nummer, Grund), `differences` (Zählungen mit `diff_cents ≠ 0`: Konto, Tag, Differenz, Begründung, Belegnummer der Differenzbuchung, Zeuge ja/nein), `late` (Nachbuchungen: Nummer, Konto, Buchungstag, Erfassungstag, Tage), `reopenings` (Zahl und Zeitpunkte der Abschlüsse > 1; Anträge folgen mit F4a-ii), `changes` (`audit_log` vom 1.1. bis zum letzten Abschluss mit `ACCOUNT_CHANGED`, `SCOPE_CHANGED`, `OPENING_SET`, `RESTORE_ACK`, `SETTINGS_CHANGED`: Zeit, Aktion, Objekt, Detail, ohne `sub`), `imports` (Buchungen mit `source = IMPORT` je Konto: Zahl, Summe). `facts_sha256` = SHA-256 der kanonischen JSON der Tatsachen.
- **Stichprobe** [Annahme]: Sie wird beim Anlegen des Entwurfs mit `crypto/rand` gezogen, ohne Zurücklegen aus allen Buchungen des Jahres. n = min(Zahl der Buchungen, max(5, ⌈5 %⌉), 25). Sie wird als `[{account_id, number}]` in `sample` gespeichert.
- **Wer prüfen darf** `Store.AuditorConflict(ctx, year, sub)`: Ein Konflikt besteht, wenn `sub` im Jahr Buchungen erstellt hat (`entries.created_by_sub`, `booked_on` im Jahr, jede `source`), eine Kasse gezählt hat (`counted_by_sub`, nicht Zeuge), das Jahr abgeschlossen hat oder im `audit_log` zwischen 1.1. und letztem Abschluss eine Zeile `ENTRY_*`, `COUNT_SAVED`, `ACCOUNT_CHANGED`, `OPENING_SET`, `SCOPE_CHANGED`, `RESTORE_ACK` oder `YEAR_CLOSED` hat. Dann folgt `409 auditor_is_bookkeeper`. `held_rights` hält fest, welche der Rechte `finanzen.buchen`, `finanzen.abschliessen`, `finanzen.bestaetigen` und `finanzen.einrichten` die Sitzung hat.
- **API** (`api/audit.go`, Routentabelle, alles ohne `partial`, also für Teilkassen gesperrt):
  - `GET /api/years/{year}/audit` (`pruefen`): Prüfseite, `facts_sha256`, offener Entwurf mit Unterschriften, Vermerk, `me {conflict, held_rights, signed}`. Sie geht auch für ein offenes Jahr.
  - `POST /api/years/{year}/audit/drafts` (`pruefen`): `{confirm, facts_sha256, audited_on, result, findings?, discharge, auditors_expected}` → `201`.
  - `POST /api/audit-drafts/{id}/sign` (`pruefen`): `{confirm, display_name}`. Die Tatsachen werden neu gerechnet; mit der `auditors_expected`-ten Unterschrift entsteht in derselben Transaktion (`_txlock=immediate`) der Vermerk in `audits`, und der Entwurf wird `SIGNED`.
  - `POST /api/audit-drafts/{id}/discard` (`pruefen`, `{confirm}`).
  - `GET /api/audit-drafts/{id}/report` (`pruefen`, Druck mit „Entwurf“) und `GET /api/years/{year}/audit/report` (`lesen`, Prüfbericht, `404` ohne Vermerk).
  - Fehler: `400 invalid|unconfirmed`, `409 year_open`, `409 audited`, `409 draft_open`, `409 draft_closed`, `409 facts_changed`, `409 already_signed`, `409 auditor_is_bookkeeper`, `409 restore_unconfirmed`, `404`.
- **Druck** (`printout/audit.go`, Deutsch, Wortlaut nach R13-g). Der **Kassenbericht** zeigt mit Vermerk statt „Entwurf“: „Geprüft von der Kassenprüfung am {audited_on}; Ergebnis: ohne Beanstandungen / mit Feststellungen (siehe Prüfbericht).“
- `audit_log`: `AUDIT_DRAFT` (`CREATED`/`DISCARDED`) und `AUDIT_SIGNED` (`SIGNED`/`COMPLETED`), ohne Namen und Texte.
- Export, Löschen, Fristlauf und Records. Doku: `docs/finanzen-verfahren.md` mit dem Abschnitt „Kassenprüfung“ und dem Änderungsverzeichnis, `docs/datenschutz/finanzen.md` mit den Datenarten und R13-a…h.

## Nicht im Umfang
Oberfläche (F4c), Wiederöffnen (F4a-ii), Abstimmung je Quelle (F8), eigene Stichproben-Nummern der Prüfer, Vier-Augen (F4d), Vorbelegung des Namens aus dem Kern, Unterschrift außerhalb von VereinOS.

## Akzeptanzkriterien
1. Migration 0009 läuft auf 0001–0008 mit Daten. `module.json` hat 2026.11.18, und `vos module validate` ist grün. Direktes SQL: UPDATE/DELETE auf `audits` und `audit_signatures` sowie Änderungen eines `audit_drafts` außer `state`/`created_by_sub` scheitern am Trigger. Ein zweiter `OPEN`-Entwurf oder ein zweiter Vermerk je Jahr scheitern ebenfalls.
2. `GET …/audit` liefert in einem Tabellentest je Abschnitt den erwarteten Eintrag. Geprüft werden Storno, Zählung mit Differenz (mit und ohne Zeuge), Nachbuchung, Lücke nach Restore, zweiter Abschluss, Kontoänderung, Teilkassen-Änderung und Import, außerdem `head_matches = false` nach manipulierter Kette. `facts_sha256` bleibt bei gleichem Stand stabil und ändert sich nach einer neuen Buchung im Jahr.
3. Anlegen auf `CLOSED`: `201` mit Snapshot und Stichprobe (Größe nach Regel, Nummern existieren, keine doppelt). Abgelehnt werden: offenes Jahr (`409 year_open`), Vermerk vorhanden (`409 audited`), offener Entwurf (`409 draft_open`), alter `facts_sha256` (`409 facts_changed`), `FINDINGS` ohne Text oder `audited_on` vor dem Abschluss bzw. in der Zukunft (`400 invalid`), fehlendes `confirm` (`400 unconfirmed`) und offener Restore (`409 restore_unconfirmed`).
4. `auditor_is_bookkeeper` (Tabellentest, beim Anlegen und beim Unterschreiben): Wer gebucht, storniert, gezählt, importiert, Konten, Teilkassen oder Anfangsbestände geändert oder abgeschlossen hat, bekommt `409`. Der Zeuge einer Zählung und Konten mit ungenutztem `finanzen.buchen` bekommen das nicht. `held_rights` wird festgehalten.
5. Unterschreiben: Bei 2 erwarteten Unterschriften erzeugt die erste noch keinen Vermerk, die zweite erzeugt `audits` mit beiden Namen. Ein zweites Unterschreiben derselben Person (`409 already_signed`), Unterschreiben nach Verwerfen oder Fertigstellung (`409 draft_closed`) und Unterschreiben nach geänderten Tatsachen (`409 facts_changed`) werden abgelehnt.
6. Verwerfen setzt `DISCARDED`. Danach ist ein neuer Entwurf möglich, und vorhandene Unterschriften bleiben erhalten. Nach dem Vermerk sind Verwerfen und neue Entwürfe gesperrt (`409 audited`).
7. Der Prüfbericht enthält nach R13-g Jahr, Prüfungstag, Abschluss, Kettenkopf, Zahlen je Abschnitt, Stichprobe, Ergebnis, Feststellungen, die Aussage zur Entlastung, Namen mit Zeitpunkt und Rechte-Hinweis sowie Zeilen für die handschriftliche Unterschrift. Er enthält keine `sub`, keinen Buchungstext und keine Gründe. Der Entwurfsdruck trägt „Entwurf“. Golden-Tests decken beides ab.
8. Der Kassenbericht trägt ohne Vermerk weiterhin „Entwurf“, mit Vermerk den Prüfhinweis (Golden-Test).
9. Rechte (Tabellentest): Die Prüfseite, Anlegen, Unterschreiben, Verwerfen und der Entwurfsdruck gehen nur mit `finanzen.pruefen`. Mit `lesen`, `buchen`, `abschliessen` und `bestaetigen` gibt es je `403`. Den Prüfbericht gibt es mit `lesen`. Nur `teilkasse` bekommt auf allen Routen `403`.
10. `/vos/export` liefert die eigenen Unterschriften (Jahr, Zeit, Name) und Entwürfe. `/vos/erase` meldet sie `retained` und leert nur `created_by_sub`. Der Fristlauf löscht alle drei Tabellen mit dem Jahr, nicht früher. `/vos/records` nennt die Datenart „Prüfvermerk“.
11. Logs enthalten keine Namen, Feststellungen, Beträge oder Belegnummern. Das prüft ein Test über den Log-Puffer bei Anlegen, Unterschrift und Ablehnung.
12. Verfahrensdoku und R13-a…h sind geschrieben, und `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Neue personenbezogene Daten sind `display_name` und `sub` der Prüfer. Zweck ist der Nachweis gegenüber der Mitgliederversammlung, Rechtsgrundlage lit. f, Frist wie die Buchungen (E4). Feststellungen können Namen enthalten. Darauf weist F4c im Formular hin. Der Name wird beim Unterschreiben eingegeben [Annahme]: Die Sitzung hält keinen Anzeigenamen (`session.go`), und dafür soll sie nicht erweitert werden.
- Die Prüfseite zeigt keine `sub`, nur Tatsachen. Teilkassen sind fail-closed. Es gibt keinen Kern-Aufruf.
- `/vos/erase` leert `created_by_sub` u. a. auch an Konten und Anfangsbeständen. Ein gelöschtes Konto erkennt `auditor_is_bookkeeper` deshalb nicht mehr. Das steht in der Doku.

### Mensch-Prüfpunkt R13 – vom Maintainer freizugeben
- **R13-a Prüfseite:** Sie zeigt die Kette, Lücken in den Belegnummern, Stornos, Kassendifferenzen, Nachbuchungen, Wiederabschlüsse, Änderungen an Konten, Teilkassen, Anfangsbeständen und Einstellungen, Importe und eine Stichprobe. Sie ist eine Hilfe. Die Belege prüfen die Prüfer selbst.
- **R13-b Stichprobe:** zufällig, 5 % der Buchungen, mindestens 5 und höchstens 25. Sie wird beim Anlegen des Entwurfs gezogen und gedruckt [Annahme].
- **R13-c Wer prüft:** jedes Konto mit `finanzen.pruefen`. Ausgeschlossen ist, wer im Jahr gebucht, gezählt, importiert, Konten, Teilkassen oder Anfangsbestände geändert oder abgeschlossen hat. Ein Zeuge einer Zählung darf prüfen. Ob jemand im Vorstand ist, erkennt das Modul nicht. Der Bericht nennt die besessenen Rechte `buchen`, `abschliessen`, `bestaetigen` und `einrichten`. [Verein] Wählbarkeit und Unvereinbarkeit regelt die Satzung.
- **R13-d Zahl der Prüfer:** 1–3, festgelegt beim Anlegen. Der Vermerk entsteht erst, wenn alle unterschrieben haben. Das Modul kennt die Satzung nicht. [Verein] Die Zahl muss der Satzung entsprechen.
- **R13-e Unterschrift:** ausdrückliche Bestätigung im eigenen Konto mit selbst eingegebenem Namen. Sie ersetzt keine handschriftliche Unterschrift, wenn die Satzung eine verlangt. Deshalb hat der Druck Unterschriftszeilen [Annahme].
- **R13-f Bindung:** Der Vermerk bezieht sich auf den Abschluss und den Kettenkopf. Er ist unveränderlich, gilt 10 Jahre und sperrt das Wiederöffnen des Jahres. Ein Fehler im geprüften Jahr wird im offenen Jahr korrigiert.
- **R13-g Wortlaut Prüfbericht:** „Bericht der Kassenprüfung für das Geschäftsjahr {year}“. „Die Unterzeichnenden haben am {audited_on} das Kassenbuch des Geschäftsjahres {year} in VereinOS (Abschluss vom {closed_at}, Kettenkopf {head}, {n} Buchungen, {m} Zählungen) und die zugehörigen Belege geprüft.“ Ergebnis: „Die Prüfung hat keine Beanstandungen ergeben.“ bzw. „Die Prüfung hat folgende Feststellungen ergeben:“ mit dem Text. Entlastung: YES „Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands.“, NO „… empfiehlt die Entlastung nicht.“, NONE ohne Satz. Fußzeile: „Umfang, Durchführung und Bericht der Kassenprüfung richten sich nach der Satzung des Vereins. Dieser Ausdruck ersetzt keine Steuer- oder Rechtsberatung.“
- **R13-h Kassenbericht:** Mit Vermerk entfällt „Entwurf“ und der Prüfhinweis erscheint. Ohne Vermerk bleibt „Entwurf“, auch nach dem Abschluss.

## Schnittstelle für F4c/F4a-ii
- F4c: Prüfseite und Fehlercodes wie oben, Abschnitts- und Aktionsschlüssel als i18n-Schlüssel, `me.conflict` zum Sperren der Knöpfe, beide Druckrouten.
- F4a-ii: `Store.Audited(ctx, year) (bool, error)`. Der Wiederöffnungs-Antrag und dessen Bestätigung liefern `409 audited`. Die Lockerung von `fiscal_years_state` prüft zusätzlich `NOT EXISTS (SELECT 1 FROM audits WHERE year = …)`. Wiederöffnungs-Anträge kommen in `reopenings` der Prüfseite.

## Vorbild
`beitraege`, Kassenprüfungs-Liste (B3b-2): feste Schlüssel, keine IBAN und keine Namen, Abschnitte aus dem Prüfprotokoll. OpenJVerein kennt keinen Prüfvermerk im Programm. Das Modell mit Entwurf und Einzelunterschriften stammt aus Konzept D2.

## Später
CSV der Prüfseite. Eigene Stichproben-Nummern der Prüfer. Benachrichtigung „Prüfvermerk erteilt“ mit Kettenkopf als Anker. Englischer Prüfbericht. Abstimmung je Quelle (F8). Freigaben-Liste aus F4d auf der Prüfseite.

## Nachtrag Runde 2
- R13-g, Entlastung NO: Der Satz lautet „Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands nicht.“ (Entscheidung Orchestrator: ausgeschriebene Form des freigegebenen „… empfiehlt die Entlastung nicht.“, parallel zum Ja-Satz).
- R13-c: Anfangsbestände des geprüften Jahres, von Hand gesetzt, schließen unabhängig vom Zeitpunkt aus (auch vor dem 1.1.). Verwerfen eines Entwurfs prüft dieselbe Regel (`409 auditor_is_bookkeeper`).

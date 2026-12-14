# Finanzen F4a: Jahresabschluss mit Prüfliste, Sperre und Übernahme der Bestände (Backend)

## Ziel
Der Kassenwart kann ein Geschäftsjahr heute nicht abschließen: `CLOSED` gibt es nur im Schema, Anfangsbestände des Folgejahrs tippt man von Hand, und Zählungen hängen nicht an der Kette. Danach prüft das Modul vor dem Abschluss alles Prüfbare (Prüfliste), zeigt die Folgen (Vorschau), sperrt das Jahr mit einem unveränderlichen Abschlussdatensatz und übernimmt die Endbestände als `CARRIED` ins Folgejahr. Wiederöffnen mit zweiter Person folgt als F4a-ii (Schnitt, siehe „Später“).

## Umfang
- **Migration 0008** (`modules/finanzen/internal/store/migrations/0008_year_closing.sql`), Modulversion **2026.11.15** in `module.json`:
  - `year_closings` (id, year, closed_by_sub, closed_at, chain_head, entry_count, counts_sha256, count_count, balances JSON `[{account_id, closing_cents, statement_cents?}]`, checklist_sha256, retain_until = 31.12.year + 10 J.); Trigger unveränderlich (nur `closed_by_sub` darf auf NULL, wie Zählungen) und kein DELETE vor `retain_until`. Mehrere Zeilen je Jahr erlaubt (Wiederabschluss nach F4a-ii).
  - Trigger `opening_balances_year_closed`: kein INSERT/UPDATE/DELETE für ein `CLOSED`-Jahr. Trigger `fiscal_years_state`: `state` nur `OPEN`→`CLOSED` (F4a-ii lockert das in eigener Migration).
- **Store** (`store/closing.go`): `YearChecklist(ctx, year)` und `CloseYear(ctx, year, CloseInput, sub)`; `CloseYear` ist die reine Wirkung in einer Transaktion (`_txlock=immediate`) und wird später von F4d aus einer Freigabe gerufen.
- **Prüfliste** (feste Schlüssel, je Eintrag `ok` + betroffene Konten/Kennungen, keine Texte – i18n macht F4c):
  `year_ended` (heute Europe/Berlin > 31.12.), `previous_closed` (Vorjahr im Modul ist `CLOSED` oder fehlt), `restore_confirmed`, `chain_complete` (Kette `complete`; Lücken nur `after_restore`), `counts_intact` (s. u.), `cash_counted` (jede Barkasse mit Endbestand ≠ 0 hat eine Zählung am 31.12., deren `counted_cents` dem Endbestand laut Buch entspricht), `no_drafts` (kein Entwurf mit `payload.booked_on` im Jahr und keiner angelegt bis 31.12.), `carry_possible` (s. Übernahme). Dazu `bank`: je Bankkonto mit Endbestand ≠ 0 oder Buchungen im Jahr der Endbestand laut Buch – zu bestätigen im POST. `checklist_sha256` = SHA-256 der kanonischen JSON-Antwort ohne Zeitstempel.
- **Vorschau** in derselben Antwort: `locks` (feste Schlüssel `entries`, `reversals`, `counts`, `drafts`, `openings`), `carry` je Konto (`current_cents|null`, `current_source`, `carried_cents`, `conflict`), `next_year_created` (bool), `chain_head`, `entry_count`, `count_count`.
- **Übernahme:** Anfangsbestand year+1 := Endbestand year je Konto mit Bestand ≠ 0 oder vorhandenem Anfangsbestand; `source = CARRIED`. Überschreibt `MANUAL`/fehlende Werte auch, wenn year+1 schon Buchungen hat (deshalb ist `opening_locked` nur Go). **Konflikt** (blockiert `carry_possible`): abweichender Wert und (a) das Konto hat im Folgejahr schon Zählungen oder (b) die Barkasse würde im Folgejahr an einem Tag negativ (`checkCash` ab 1.1.). Fehlt year+1, legt der Abschluss es an (`YEAR_OPENED`).
- **Zählungen an der Kette (Kleinkram F3a):** `verifyChain` rechnet `countHash` jeder Zählung des Jahres nach und prüft je Zählung eine Zeile `COUNT_SAVED` mit `object_id` = Zählungs-ID (nur verlangt, solange die Zeile laut `AuditYears` noch nicht gelöscht sein darf). `ChainResult` bekommt `counts_state` (`complete|broken`), `counts_broken` (IDs, höchstens 20), `count_count`, `counts_sha256` (SHA-256 über die Hashes in Reihenfolge `counted_on, created_at, id`). `State` der Buchungskette bleibt unverändert (Monatsanker wie bisher).
- **API** (`api/closing.go`, Routentabelle; nicht `partial` → für Teilkassen gesperrt):
  `GET /api/years/{year}/closing` (`finanzen.lesen`): Prüfliste, Vorschau, `checklist_sha256`, bisherige Abschlüsse.
  `POST /api/years/{year}/close` (`finanzen.abschliessen`): `{confirm: true, checklist_sha256, bank: [{account_id, statement_cents}]}` → `200` mit Abschluss. Fehler: `400 unconfirmed`, `409 checklist_failed` (mit Schlüsseln), `409 checklist_changed`, `409 bank_mismatch` (Konten), `409 year_closed`, `409 restore_unconfirmed`, `404`.
- **Wirkung beim Abschluss:** `fiscal_years.state = CLOSED`, Zeile `year_closings`, Anfangsbestände year+1, Prüfprotokoll `YEAR_CLOSED` (object year, detail `CLOSED`) und je übernommenem Bestand `OPENING_SET` mit detail `CARRIED`.
- **Danach:** `SetOpening` auf einen `CARRIED`-Bestand → `409 opening_carried`; Entwurf anlegen/ändern/buchen mit Tag im geschlossenen Jahr → `409 year_closed`.
- **Datenschutz-Wege:** `closed_by_sub` in `/vos/export` (Liste Jahr + Zeit); `/vos/erase` behält es (`retained`, Teil der Aufzeichnung); Fristlauf löscht `year_closings` mit dem Jahr; `/vos/records` nennt die Datenart.
- **Doku:** `docs/finanzen-verfahren.md` neuer Abschnitt „Jahresabschluss“ + Änderungsverzeichnis; `docs/datenschutz/finanzen.md` Abschnitt „Prüfpunkte R4-j bis R4-r“ (Liste unten), Datenart Abschluss.

## Nicht im Umfang
Wiederöffnen (F4a-ii), Vier-Augen/`approvals` für den Abschluss (F4d), Prüfvermerk und Prüfseite (F4b), Oberfläche (F4c), Eingangskorb-Prüfpunkt (F8), Leeren der Kontoauszugsfelder beim Abschluss (F7a), Benachrichtigung „Jahr abgeschlossen“.

## Akzeptanzkriterien
1. Migration 0008 läuft auf einer Datenbank mit 0001–0007 und Daten; `module.json` hat 2026.11.15; `vos module validate` grün. Direktes SQL: UPDATE/DELETE auf `year_closings`, INSERT/UPDATE auf `opening_balances` eines `CLOSED`-Jahres und `CLOSED`→`OPEN` scheitern am Trigger (Store-Test).
2. `GET …/closing` liefert für einen Tabellentest je Prüfpunkt genau den einen roten Schlüssel mit den betroffenen Konten (Jahr nicht vorbei, Vorjahr offen, Restore offen, Kette gebrochen, Zählung manipuliert, Barkasse ohne Zählung am 31.12., Zählung ≠ Endbestand, Entwurf vorhanden, Übernahme-Konflikt).
3. Kettenprüfung: geänderte Zählung (Trigger im Test umgangen) → `counts_state = broken` mit ID; fehlende `COUNT_SAVED`-Zeile → `broken`; unveränderte Daten → `complete`; `counts_sha256` stabil bei gleichem Stand. `GET /api/years/{y}/chain` zeigt die neuen Felder.
4. Vorschau `carry`: fehlender, gleicher, abweichender (ohne Zählung) und konfliktbehafteter Anfangsbestand year+1 werden korrekt ausgewiesen; Barkasse, die durch kleineren Übertrag im Folgejahr negativ würde, ist Konflikt.
5. `POST …/close` bei grüner Liste: Jahr `CLOSED`, eine `year_closings`-Zeile mit Kettenkopf, Anzahlen, `counts_sha256`, Beständen und Bankbestätigungen; Anfangsbestände year+1 `CARRIED` mit Endbestand; fehlendes year+1 angelegt; Prüfprotokoll wie beschrieben, ohne Beträge.
6. `POST …/close` lehnt ab: ohne `confirm` (`400 unconfirmed`), rote Liste (`409 checklist_failed`), anderer `checklist_sha256` – etwa nach einer Buchung zwischen GET und POST (`409 checklist_changed`), Bankbetrag ≠ Buch oder fehlendes Bankkonto (`409 bank_mismatch`), zweiter Abschluss (`409 year_closed`), Restore offen (`409 restore_unconfirmed`); in keinem Fall ändert sich etwas.
7. Nach dem Abschluss: Buchen, Storno, Zählen, Entwurf (Tag im Jahr) und `PUT …/opening/{year}` für das Jahr → `409 year_closed`; `PUT …/opening/{year+1}` auf `CARRIED` → `409 opening_carried`.
8. Buchungen in year+1, die vor dem Abschluss gemacht wurden, bleiben gültig; Kassenbuch, Zählvorschau und Jahresübersicht year+1 rechnen mit dem übernommenen Bestand.
9. Rechte (Tabellentest): GET mit `finanzen.lesen` 200, ohne 403; POST nur mit `finanzen.abschliessen` (mit `buchen`, `einrichten`, `bestaetigen` je 403); nur `finanzen.teilkasse` → 403 auf beiden Routen.
10. `/vos/export` listet Abschlüsse des Subjekts, `/vos/erase` meldet sie `retained` und leert nichts; der Fristlauf löscht `year_closings` des Jahres zusammen mit dessen Buchungen, nicht früher.
11. Logs enthalten keine Beträge, Belegnummern oder Kennungen von Personen (Test über den Log-Puffer bei Abschluss und Ablehnung).
12. Verfahrensdoku und Prüfpunkte R4-j…r sind geschrieben; `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Rechte wie oben; Teilkassen fail-closed über die Routentabelle (keine `partial`-Markierung).
- Personenbezogen nur `closed_by_sub` (pseudonym): Zweck Nachweis der Kassenführung, lit. c, Frist 31.12. + 10 Jahre wie Buchungen (E4). Keine Namen, Texte oder Beträge im `audit_log` oder in Logs.
- Abschlusssperre zweifach (Go `409 year_closed` + Trigger); der Abschlussdatensatz ankert Kettenkopf und Zählungen in der Datei – gegen Schreibzugriff auf die Datei hilft weiterhin nur der Monatsanker (R4-i).
- Modulgrenzen: nur eigener Store, kein Kern-Aufruf nötig.

### Mensch-Prüfpunkt R4 – neu vorzulegen (R4-a…i sind freigegeben)
- **R4-j Prüfliste:** Abschluss nur, wenn das Jahr vorbei ist, das Vorjahr abgeschlossen ist, keine Restore-Bestätigung offen ist, die Buchungskette vollständig ist (Lücken nur nach Wiederherstellung), alle Zählungen unverändert sind, jede Barkasse mit Bestand am 31.12. gezählt wurde und der Bestand stimmt, kein Entwurf des Jahres offen ist und jeder Bankbestand mit dem Kontoauszug vom 31.12. bestätigt wird. Es gibt keine Übersteuerung.
- **R4-k Sperre:** Nach dem Abschluss gehen im Jahr kein Buchen, kein Storno, keine Zählung, kein Entwurf und keine Änderung von Anfangsbeständen. Korrekturen gehen als neue Buchung im offenen Jahr („Korrektur zu …“).
- **R4-l Übernahme:** Der Anfangsbestand des Folgejahres wird automatisch der Endbestand laut Buch (`CARRIED`), überschreibt einen von Hand gesetzten Wert, auch wenn im Folgejahr schon gebucht ist, und ist danach nicht mehr von Hand änderbar.
- **R4-m Konflikt:** Weicht der Wert ab und ist die Kasse im Folgejahr schon gezählt oder würde sie dadurch negativ, bleibt der Abschluss gesperrt. Einen Ausweg im Modul gibt es in F4a nicht (siehe „Später“). [Verein] Den Anfangsbestand des Folgejahres erst nach der Zählung am 31.12. setzen.
- **R4-n Abschlussdatensatz:** Er hält Kettenkopf, Zahl der Buchungen und Zählungen, Hash über alle Zählungen, Endbestände und Bankbestätigungen unveränderlich fest, 31.12. + 10 Jahre.
- **R4-o Zählungen:** Die Kettenprüfung rechnet ab jetzt auch die Zählungen nach und gleicht sie mit dem Prüfprotokoll ab.
- **R4-p Eine Person schließt ab:** Bis F4d schließt eine Person mit `finanzen.abschliessen` nach ausdrücklicher Bestätigung allein ab; mit F4d läuft der Abschluss bei eingeschaltetem Vier-Augen-Prinzip über eine Freigabe.
- **R4-q Wiederöffnen (für F4a-ii, jetzt freigeben):** Antrag mit Grund (1–140 Zeichen) durch `finanzen.abschliessen`. Wirksam erst mit der Bestätigung eines anderen Kontos mit `finanzen.abschliessen` oder `finanzen.bestaetigen` (E15), sonst verfällt der Antrag nach 7 Tagen. Möglich, solange kein Prüfvermerk existiert. Bis F4b gibt es keinen Prüfvermerk, also ist Wiederöffnen so lange immer möglich. Beim Wiederabschluss wird der Bestand neu übertragen.
- **R4-r „Zweite Person“:** Bis F4d heißt das ein anderes Konto (`sub`) im Kern. Ob dahinter ein anderer Mensch steht, prüft das Modul nicht. [Verein] Keine geteilten Konten.

## Schnittstelle für F4b/F4c
- F4c: `GET /api/years/{year}/closing` (Schlüssel aus der Prüfliste und `locks` als i18n-Schlüssel, `carry`, `bank`, `checklist_sha256`, `closings[]`), `POST /api/years/{year}/close` mit den Fehlercodes oben. `GET /api/years` zeigt `CLOSED`.
- F4b: `year_closings` (letzte Zeile je Jahr) mit `chain_head`, `counts_sha256` und `balances` für den Snapshot des Prüfvermerks; Prüfvermerk nur auf `CLOSED`; `ChainResult.counts_*` für die Prüfseite; `YEAR_CLOSED`/`OPENING_SET CARRIED` im `audit_log`.
- F4a-ii/F4d: `Store.CloseYear` ist die reine Wirkung (ohne Rechte- und Bestätigungsprüfung) und lässt sich aus einer Freigabe aufrufen. F4a-ii lockert `fiscal_years_state` (wenn kein `audits` vorhanden ist) und ergänzt `year_reopenings`.

## Vorbild
OpenJVerein: Jahresabschluss mit Übernahme der Anfangsbestände und Sperre der Buchungen. Wir übernehmen das, aber ohne „Abschluss löschen“; statt dessen Wiederöffnen mit zweiter Person.

## Später
- **F4a-ii Wiederöffnen** nach R4-q/r: Antrag, Bestätigung durch zweite Person, `same_person` 403, Ablauf 7 Tage, `YEAR_REOPENED`, sperrt ab Prüfvermerk.
- Ausweg bei Übernahme-Konflikt (R4-m), etwa Korrekturbuchung „Anfangsbestand“ im Folgejahr mit Zählung.
- Benachrichtigung „Jahr abgeschlossen“ mit Kettenkopf an die Benachrichtigungsrolle als Anker außerhalb der Datei.
- Eingangskorb-Prüfpunkt (F8), Kontoauszugsfelder leeren (F7a).

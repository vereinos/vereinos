# Finanzen F8-i: Eingangskorb – Quellen, Abholen, Vorschläge speichern (Backend)

## Ziel
Wer die Kasse führt, tippt heute Beitragseinzüge, Rücklastschriften und Spenden-Tagessummen von Hand ab, obwohl `beitraege` und `spenden` sie seit B9/S7 als `vos-ledger.v1` liefern. F8-i schließt die Kasse an diese Feeds an: Quelle mit Pflicht-Stichtag anschließen, Einträge über den Kern sicher abholen (Cursor, `epoch`, Revisionen, `reverses`, Konflikte) und als Vorschläge speichern. Gebucht wird noch nichts; F8-ii/F8-iii bauen Entscheidung und Oberfläche darauf.

## Umfang
- **Migration `0019_ledger_inbox.sql`** (STRICT, wie Konzept 4): `ledger_sources` (module PK, cutoff_on, connected_by_sub?, connected_at, cursor, epoch?, head, last_ok_at?, last_error? `invalid|unavailable|missing`, failures, failing_since?, notified_at?, reset_at?) und `ledger_inbox` (n INTEGER PK AUTOINCREMENT, source, id, rev, kind, date, direction, amount_cents, account_hint, area_hint?, category_hint?, text ≤ 140, count, bank_ref JSON?, reverses?, doc_ref?, payload_sha256, state `NEW|BOOKED|MATCHED|IGNORED|SUPERSEDED`, reason? (`before_cutoff`; SUPERSEDED: `new_rev|old_rev|reversed`), entry_id?, decided_by_sub?, decided_at?, conflict_sha256?, conflict_payload JSON? (≤ 2 KiB), conflict_at?, fetched_at, retain_until; UNIQUE(source, id, rev)). Trigger: Inhaltsspalten unveränderlich, `DELETE` nur nach `retain_until`. `seq` wird nicht gespeichert (gilt nur je `epoch`).
- **Inhalts-Hash:** SHA-256 über das kanonische JSON des Eintrags **ohne `seq`** (feste Feldreihenfolge, Go-Struct).
- **`internal/inbox/`** (neu): Client für `GET /api/v1/module/ledger` und `…/ledger/{module}?after=&limit=200` mit HTTP Basic des Modul-Clients (wie `coredir`), jede Antwort ≤ 256 KiB gelesen, strikt dekodiert und zusätzlich mit `vosconform.ValidateLedger` geprüft (Modul, Arten aus der Quellenliste). Abholen: Quellen nacheinander, je Seite eine Transaktion (Einträge + Cursor + `epoch` zusammen), 100 ms Pause zwischen Seiten, nur ein Abholen zur Zeit im Modul.
- **`internal/store/inbox.go`:** Regeln beim Speichern, in dieser Reihenfolge: (1) bekannte `(source,id,rev)`, gleicher Hash → nichts; anderer Hash → Konflikt (2). (3) `date < cutoff_on` → `IGNORED/before_cutoff`, `decided_at` = Abholzeit, ohne `sub`. (4) sonst `NEW`; ältere Revisionen derselben `id` in `NEW` oder `IGNORED` → `SUPERSEDED/new_rev`; kommt eine Revision unter der höchsten bekannten → sofort `SUPERSEDED/old_rev`. (5) `reverses = X`: hat keine Revision von X den Zustand `BOOKED`/`MATCHED`, werden alle `NEW`-Revisionen von X und der Storno-Eintrag selbst `SUPERSEDED/reversed` (heben sich auf); sonst bleibt er `NEW` (Storno-Vorschlag für F8-ii). Ein unbekanntes X → `NEW`.
- **Konflikt:** Zeile behält Zustand und Inhalt; `conflict_*` hält die abweichende Fassung (erste Abweichung, weitere gleiche nicht doppelt). Ein Konflikt sperrt die Zeile (F8-ii prüft `conflict_at`). Wird nie still verworfen.
- **`epoch`-Wechsel oder `cursor > head`:** Seite verwerfen, Cursor 0, neue `epoch`, `reset_at`, neu lesen; Idempotenz über Regel (1).
- **Restore der Kasse:** Während `409 restore_unconfirmed` gilt, kein Abholen (manuell `409`, täglich übersprungen). `AckRestore` setzt in derselben Transaktion alle Cursor auf 0.
- **Fehler:** `502` → `invalid`, `503`/Zeitlimit/Netz → `unavailable`, `404` → `missing`; Cursor bleibt, `failures+1`. `429` einmal nach 1 s wiederholen, zählt nicht. Erfolg setzt `failures=0`. Ab 3 Fehlschlägen in Folge eine Benachrichtigung je Störung (neue Art `finanzen.inbox` an `notify_role`, Schlüssel `finanzen-inbox-<modul>-<failing_since>`, Text ohne Beträge); danach holt der Tageslauf die Quelle nur noch einmal je Tag, „Jetzt abholen“ geht immer.
- **Zeitlimits/Grenzen:** je Seite höchstens 10 s (Kern 8 s); manuell keine neue Seite nach 20 s (Antwort spätestens nach ~30 s, `more: true`, wenn `head` nicht erreicht); Tageslauf höchstens 50 Seiten (10 000 Einträge) je Quelle und 5 min insgesamt, Rest am nächsten Tag; höchstens 20 angeschlossene Quellen.
- **API** (JSON, wie die übrigen Routen; Teilkasse ohne `finanzen.lesen` → `403`):
  - `GET /api/inbox/sources` (`finanzen.lesen`): angeschlossene Quellen mit Stand, Zählern je Zustand und Konfliktzahl, dazu anschließbare Quellen vom Kern (Name, Arten, `reachable`) und `cutoff_default` (1.1. des frühesten offenen Jahres). Kern-Frage höchstens 3 s; schlägt sie fehl, nur angeschlossene mit `reachable: null`.
  - `POST /api/inbox/sources` `{module, cutoff_on}` (`finanzen.buchen`): Stichtag Pflicht, zwischen 1.1. des frühesten offenen Jahres und 31.12. des spätesten Jahres (`400 invalid_cutoff`, ohne offenes Jahr `409 no_open_year`), Quelle muss in der Kernliste stehen (`404 unknown_source`), `409 already_connected`, `409 restore_unconfirmed`. Holt nicht sofort ab.
  - `POST /api/inbox/fetch` `{module?}` (`finanzen.buchen`): holt eine bzw. alle Quellen; Antwort je Quelle `{stored, ignored, superseded, conflicts, more, error?}`; läuft schon ein Abholen → `409 fetch_running`.
  - `GET /api/inbox?source=&state=&year=&conflict=&after=&limit=≤200` (`finanzen.lesen`): Vorschläge sortiert nach `n`, mit allen gespeicherten Feldern außer `decided_by_sub`.
- **Tageslauf** (`internal/daily`): am Ende Abholen aller angeschlossenen Quellen, dann Fristlauf `PurgeInbox`.
- **Prüfprotokoll** (`audit_log`, ohne Beträge/Texte): `INBOX_SOURCE` (`CONNECTED`, `RESET`), `INBOX_FETCHED` (nur bei ≥ 1 neuen Zeile; Objekt die Quelle; ohne `sub` im Tageslauf), `INBOX_CONFLICT` (Objekt `<quelle>/<id>/<rev>`).
- **Manifest:** `permissions` + `core.ledger.read`, `provides.notifications` + `finanzen.inbox`; Version **2026.11.52**. `fakecore` bekommt die drei Ledger-Routen für Tests (auch hängend, 502, 503, `epoch`-Wechsel).
- **Doku:** README (Abschnitt Eingangskorb, Release-Hinweis: braucht Kern mit K-F3, Update braucht Zustimmung), `docs/datenschutz/finanzen.md`, `docs/finanzen-verfahren.md` (Herkunft der Vorschläge, Stichtag).

## Nicht im Umfang
Buchen, Verknüpfen, Ignorieren von Hand, Konfliktentscheidung, Doppelbuchungs-Warnung, Konto-/Kategoriezuordnung der Hinweise (F8-ii); Oberfläche (F8-iii); Abstimmung über `/ids` (F8-iv); Stichtag ändern oder Quelle trennen; Kern/SDK.

## Akzeptanzkriterien
1. Migration 0019 läuft auf einer Datenbank von 2026.11.50/51; Trigger lehnen `UPDATE` der Inhaltsspalten und vorzeitiges `DELETE` ab (Test). `vos module validate` grün mit `core.ledger.read` und `finanzen.inbox`, Version 2026.11.52.
2. `GET /api/inbox/sources` liefert angeschlossene und anschließbare Quellen samt `cutoff_default`; hängt der Kern, antwortet die Route nach ≤ 3 s mit den angeschlossenen und `reachable: null` (Test mit hängendem fakecore).
3. `POST /api/inbox/sources` erzwingt Stichtag und Grenzen mit den genannten Fehlern, schreibt `INBOX_SOURCE/CONNECTED`; ohne `finanzen.buchen` `403`, als reine Teilkasse `403`.
4. Abholen mit 450 Einträgen in fakecore: drei Seiten, Cursor = `head`, Einträge vor dem Stichtag `IGNORED/before_cutoff`, übrige `NEW`; zweites Abholen ändert nichts und schreibt kein `INBOX_FETCHED`.
5. Abbruch nach Seite 2 (Fehler auf Seite 3): Seiten 1–2 und ihr Cursor sind gespeichert, nichts von Seite 3; nächstes Abholen setzt dort fort.
6. Revisionen: rev 2 macht rev 1 (`NEW`) zu `SUPERSEDED/new_rev`; eine später gelieferte rev 1 nach bekannter rev 3 wird `SUPERSEDED/old_rev`.
7. `reverses`: Storno auf eine nur `NEW` vorhandene `id` macht beide `SUPERSEDED/reversed`; ist eine Revision `BOOKED` (im Test eingefügt), bleibt der Storno `NEW`.
8. Gleiche `(id, rev)` mit anderem Inhalt (auch nach Neulesen) → Zeile unverändert, `conflict_*` gesetzt, ein `INBOX_CONFLICT`; nochmals gleich abweichend → kein zweiter Eintrag; `seq` allein erzeugt keinen Konflikt.
9. `epoch`-Wechsel und `cursor > head` setzen den Cursor auf 0, schreiben `INBOX_SOURCE/RESET` und lesen neu ohne Doppelzeilen; `AckRestore` setzt alle Cursor auf 0; während der Restore-Sperre `POST /api/inbox/fetch` → `409 restore_unconfirmed`.
10. Fehlerbild: 502/503/404/Zeitüberschreitung lassen den Cursor stehen und zählen `failures`; manuelles Abholen gegen eine hängende Quelle antwortet nach ≤ 31 s; 429 wird einmal wiederholt; nach dem dritten Fehlschlag genau eine Benachrichtigung `finanzen.inbox`, nach Erfolg `failures=0`; parallel `409 fetch_running`.
11. Tageslauf holt alle angeschlossenen Quellen nacheinander innerhalb der Grenzen (50 Seiten, 5 min) und überspringt gestörte Quellen am selben Tag; `PurgeInbox` löscht `IGNORED` 1 Jahr nach `decided_at` und alle übrigen nach 31.12. des Eintragsjahres + 10 Jahre (Uhr-Test).
12. `/vos/records` nennt `ledger_sources_connected_by` und `ledger_inbox` mit Zweck und Frist (Test hält Doku und Code gleich); `/vos/export` zeigt die vom Subject angeschlossenen Quellen, `/vos/erase` leert `connected_by_sub`; `conformtest.Run` und `./scripts/check` grün.

## Sicherheit & Datenschutz
- Abholen mit dem Modul-Recht `core.ledger.read` (Client-Anmeldung, Zustimmung der Verwaltung beim Update); in der Kasse lösen es nur Konten mit `finanzen.buchen` aus, lesen dürfen Konten mit `finanzen.lesen`. Der Kern prüft beide Seiten und protokolliert; die Kasse prüft jede Seite noch einmal selbst.
- Gespeichert wird der Eintrag ohne `seq`: Beträge, Tag, Art, Hinweise, Vorlagentext, `count`, `bank_ref` (SEPA-Kennungen, `line_key`), `doc_ref`. Kein Name, kein Mitglied: Die Einträge sind pseudonym (`personal: true`), lassen sich aber nur mit dem Nebenbuch einer Person zuordnen; deshalb nicht in Export/Erase je Person (wie `spenden`), aber im Verzeichnis mit Zweck „Vorschlag und Herkunftsnachweis einer Buchung“ und Frist.
- Logs nennen Quelle, Anzahl, Dauer, Status – nie Inhalte, Beträge, `bank_ref`.
- Eine kompromittierte Quelle kann nur Vorschläge fälschen; Konflikte machen nachträgliche Änderungen sichtbar, gebucht wird nur durch einen Menschen (F8-ii).

## Bedienung
Keine Oberfläche in diesem Job. Benachrichtigungstexte de + en im Code wie `finanzen.count`.

## Vorbild
Bank-Feeds in Buchhaltungsprogrammen (GnuCash-Import-Abgleich): Vorschläge mit stabiler Kennung, idempotentes Nachladen, Mensch bestätigt. Cursor/Epoche wie `vos-club-export.v1`; Feed-Logik passend zu `modules/beitraege` und `modules/spenden/internal/store/ledger.go` (Tagessummen als Revisionen, Summe 0 als `reverses`, Historie ab Feed-Anlage → Stichtag nötig).

## Festlegungen (nach Empfehlung)
- Abholen manuell und täglich (siehe Entscheidung 1); kein Abholen bei GET-Anfragen (keine Seiteneffekte).
- Spalten statt `payload JSON` (Konzept 4): filterbar, Grenzen per CHECK; Hash macht Abweichungen trotzdem prüfbar.
- Konflikt als Markierung neben dem Zustand statt eigenem Zustand `CONFLICT`, damit ein gebuchter Eintrag gebucht bleibt.
- Stichtag nach dem Anschließen unveränderlich (Ändern/Trennen → Später); Benachrichtigung bei Störung gleich mit, damit das Update nur eine Zustimmung braucht.
- Kein offener Mensch-Prüfpunkt (R1–R16) betrifft F8-i; R9 betrifft nur, was Quellen liefern.

## Entscheidungen für den Maintainer
1. **Automatisches Abholen ohne Zutun.** (a) nur „Jetzt abholen“, (b) täglich für angeschlossene Quellen plus Knopf, (c) zusätzlich beim Öffnen des Eingangskorbs. Empfehlung (b): Anschließen ist die bewusste Zustimmung des Kassenwarts, abgeholt werden nur Vorschläge, nie Buchungen; Fehler fallen ohne Besuch auf. Bau kann mit (b) beginnen.
2. **Gespeicherte Feed-Daten und Frist.** Empfehlung wie Konzept 4/Datenschutz-Tabelle: vollständiger Eintrag (ohne `seq`); `NEW`/`SUPERSEDED`/gebucht bis 31.12. des Eintragsjahres + 10 Jahre, `IGNORED` (auch `before_cutoff`) 1 Jahr nach Entscheidung. Alternative: nie gebuchte `SUPERSEDED`-Revisionen nur bis 1 Jahr nach Jahresabschluss (sparsamer, aber die Herkunft einer geänderten Summe fehlt dann der Prüfung). Bau kann mit der Empfehlung beginnen.

## Nicht in diesem Job
- Kein Kern-/SDK-Bedarf festgestellt. Optional (niedrig): „SDK: Go-Typen für `vos-ledger.v1` (Seite, Eintrag, `bank_ref`) in `sdk/`, damit Quellen und Kasse dieselben Strukturen nutzen.“

## Später
- Finanzen F8-ii: Eingangskorb Entscheidungen – Buchen (Vorschlag aus Hinweisen auf Konto/Bereich/Kategorie, Bereich Pflicht), Verknüpfen mit vorhandener Buchung (`line_key` → nur verknüpfen), Ignorieren mit Grund, Doppelbuchungs-Warnung (gleiche Summe ±3 Tage), keine Sammelübernahme in `CLOSED`-Jahren, Konflikt entscheiden, neue Revision/`reverses` nach dem Buchen als Storno-und-Neubuchungs-Vorschlag, Stichtag ändern/Quelle trennen solange nichts gebucht – nach F8-i (≤ 12 AK)
- Finanzen F8-iii: Oberfläche Eingangskorb – Quellen anschließen mit Stichtag (Assistent mit „Später“/„Jetzt nicht“), Liste je Quelle mit Filter, „Jetzt abholen“, Buchen/Verknüpfen/Ignorieren, Konflikte und Störungen sichtbar, i18n de/en, Browserprüfung – nach F8-ii (≤ 12 AK)
- Finanzen F8-iv: Abstimmung je Quelle über Eintrags-IDs (`/ids`) in der Prüfseite – gebucht, verknüpft, ignoriert (auch `before_cutoff`), in der Quelle nicht mehr vorhanden, fehlt in der Kasse; im Prüfbericht – nach F8-ii, F4b (≤ 12 AK)
- Finanzen F8-v (Kleinkram): Jahresabschluss-Prüfliste um „keine offenen Eingangskorb-Einträge und keine Konflikte des Jahres“ ergänzen (Konzept 5.11) – nach F8-ii (≤ 6 AK)

# Finanzen F8-ii: Eingangskorb – Entscheidungen (Buchen, Verknüpfen, Ignorieren, Konflikt, Storno-Vorschlag)

## Ziel
Seit F8-i liegen Beitragseinzüge, Rücklastschriften und Spenden-Tagessummen als Vorschläge in `ledger_inbox`, aber niemand kann sie entscheiden. F8-ii gibt dem Kassenwart die Entscheidungen im Backend: buchen (mit Vorschlag aus den Hinweisen), mit einer vorhandenen Buchung verknüpfen, ignorieren, Konflikte entscheiden, und nach dem Buchen geänderte oder stornierte Einträge über den bestehenden Storno-Weg (samt Vier-Augen-Freigabe) sauber nachziehen. Doppelte Buchungen werden dabei aktiv verhindert.

## Umfang
- **Migration `0020_ledger_inbox_decisions.sql`:** `ledger_inbox` + `conflict_decided_at`, `conflict_decided_by_sub` (nur gesetzt, wenn `conflict_at` gesetzt); `UNIQUE INDEX (entry_id) WHERE entry_id IS NOT NULL` (eine Buchung gehört zu höchstens einem Vorschlag); Index `(source, reverses)`; Trigger: `BOOKED`/`MATCHED` ⇔ `entry_id` gesetzt, und Zustand, `entry_id`, `decided_at` einer `BOOKED`/`MATCHED`-Zeile bleiben fest (`decided_by_sub` darf nur geleert werden). Datenkorrektur für den Randfall Regel 5 (unten) auf Bestandsdaten von 2026.11.52.
- **Regel 5 neu (`store/inbox.go`, `storeEntry`), Randfall aus Review F8-i Befund 2:** Kommt ein Storno S auf X und ist eine Revision von X `BOOKED`/`MATCHED`, werden alle `NEW`-Revisionen von X `SUPERSEDED/reversed`; S bleibt `NEW` als Storno-Vorschlag. Kommt nach einem nicht ersetzten Storno von X noch eine Revision von X, wird sie sofort `SUPERSEDED/reversed`. Ohne gebuchte Revision bleibt alles wie in F8-i.
- **Vorschlag** (`store.InboxProposal`, `GET /api/inbox/{n}`): Zeile wie in `GET /api/inbox` plus `proposal`:
  - `account_id`: Konto der letzten `BOOKED`-Zeile derselben Quelle und Art, wenn aktiv und Kontoart = `account_hint`; sonst das einzige aktive Konto dieser Art; sonst `null`.
  - `kind` = `direction`; `booked_on` = `date`, aber `null` mit `closed_year: true` bzw. `future: true`, wenn das Jahr `CLOSED` ist oder der Tag nach heute liegt; `text` = Vorlagentext; eine Position über den ganzen Betrag mit `category_id` (aktive Kategorie mit `key = category_hint` und passender Richtung, sonst `null`) und `area` (`area_hint`, sonst Bereich der Kategorie, sonst `null`).
  - `line_key_entry`: Buchung mit gleichem `bank_ref.line_key` (dann nur Verknüpfen); `duplicates`: nicht stornierte, nicht verknüpfte Buchungen ohne Storno-Bezug auf allen Konten mit gleicher Richtung und gleichem Betrag, `booked_on` innerhalb `date` ±3 Tage (höchstens 10; `id`, `doc_no`, `account_id`, `booked_on`).
  - `reverse`: bei Storno-Vorschlag oder neuer Revision nach gebuchter: `{entry_id, reversed_by_id, approval_id}` – die zu stornierende Buchung, ihr Storno falls schon gebucht, eine offene Freigabe `REVERSE` dazu.
  - `locked`: `decided` | `conflict` | `old_rev` | `null`.
- **Buchen** `POST /api/inbox/{n}/book` `{payload_sha256, account_id, booked_on?, text?, lines[1–20]{area, category_id, cost_center_id?, amount_cents}, confirm_duplicate?}`: `area` und `category_id` je Position Pflicht (kein Server-Vorgabewert); Summe = `amount_cents` (`400 amount_mismatch`); `booked_on` ≥ `date` (sonst `400 invalid`), Standard `date`; sonst alle Prüfungen von `BookEntries` (Jahr, Restore, Barkasse, Zähltag). Eine Transaktion: Buchung mit `source = LEDGER`, `ledger_ref = <quelle>/<id>/<rev>`, `line_key = bank_ref.line_key`, `ENTRY_BOOKED/LEDGER`; Zeile `BOOKED` mit `entry_id`, `decided_by_sub`, `decided_at`, `retain_until = max(bisher, Frist der Buchung)`.
- **Verknüpfen** `POST /api/inbox/{n}/match` `{payload_sha256, entry_id}`: Buchung nicht storniert, kein Umbuchungsteil, gleicher Betrag, Art passt (`IN`/`TAKINGS` ↔ `IN`, `OUT` ↔ `OUT`), `line_key` leer oder gleich, noch mit keinem Vorschlag verknüpft (`409 entry_linked`). Bei einem Storno-Vorschlag muss es der Storno (`reverses_id`) der Buchung einer gebuchten Revision von X sein. Auch in `CLOSED`-Jahren erlaubt (bucht nichts). Zeile `MATCHED`.
- **Ignorieren** `POST /api/inbox/{n}/ignore` `{payload_sha256, reason}` mit `reason` ∈ `booked_by_hand`, `not_ours`, `no_change`, `source_error`; Zeile `IGNORED`, Frist 1 Jahr nach Entscheidung.
- **Konflikt entscheiden** `POST /api/inbox/{n}/conflict` `{conflict_sha256, decision}`: `keep` (gespeicherte Fassung gilt, jede Zeile, auch gebuchte; Buchung bleibt) oder `ignore` (nur `NEW` → `IGNORED/conflict`). Setzt `conflict_decided_*`; die abweichende Fassung bleibt als Nachweis. Ein weiteres gleiches Abholen sperrt nicht neu.
- **Gemeinsame Regeln aller Entscheidungen:** nur Zeilen in `NEW` (Ausnahme `conflict keep`), sonst `409 inbox_decided`; `payload_sha256` muss stimmen (`409 payload_mismatch`); offener Konflikt → `409 inbox_conflict`; Restore-Sperre → `409 restore_unconfirmed`; eine Transaktion `_txlock=immediate`, parallele Entscheidungen: eine gewinnt. Storno-Vorschlag: `book` → `409 use_match`. Hat eine Revision derselben `id` eine Buchung, die noch nicht storniert ist, antworten `book` und `match` `409 reverse_first` mit `entry_id` (und `approval_id`, falls offen). `line_key` schon gebucht → `book` `409 line_key_known` mit `entry_id`. Kandidaten nach ±3 Tagen ohne `confirm_duplicate: true` → `409 possible_duplicate` mit der Liste.
- **Storno-und-Neubuchung:** Der Korb erzeugt nur den Vorschlag (`proposal.reverse`). Storniert wird über den bestehenden Weg `POST /api/entries/{id}/reverse` – mit Vier-Augen also `202` und Freigabe `REVERSE`, gebucht erst nach Bestätigung (F4d). Danach: Storno-Vorschlag per `match` mit dem gebuchten Storno, neue Revision per `book`.
- **Prüfprotokoll:** `INBOX_DECIDED`, Objekt `<quelle>/<id>/<rev>`, Detail `BOOKED|MATCHED|IGNORED|CONFLICT_KEPT|CONFLICT_IGNORED`; ohne Beträge, Texte, Grund-Freitext.
- **Export/Erase/Verzeichnis:** `/vos/export` nennt Entscheidungen des Subjects (Objekt, Zustand, Zeit); `/vos/erase` leert `decided_by_sub` bei `IGNORED` und `conflict_decided_by_sub` überall, behält es bei `BOOKED`/`MATCHED` (Nachweis zur Buchung, wie `entries.created_by_sub`); `/vos/records` ergänzt.
- **Routen** (Teilkasse → `403` wie F8-i), am Ende der Routentabelle als eigener Block:

| Route | Recht |
| --- | --- |
| `GET /api/inbox/{n}` | `finanzen.lesen` |
| `POST /api/inbox/{n}/book`, `/match`, `/ignore`, `/conflict` | `finanzen.lesen` und `finanzen.buchen` |

- **Doku:** `docs/finanzen-verfahren.md` Abschnitt 17 (Entscheidungen, Regel 5 neu, Routen, Änderungsverzeichnis), `docs/datenschutz/finanzen.md`, README-Stand. Version **2026.11.53**; keine neuen Rechte, kein Manifest-Vertrag außer Version.

## Nicht im Umfang
Oberfläche (F8-iii); Sammelübernahme; Stichtag ändern/Quelle trennen; Ignorieren zurücknehmen; Abstimmung `/ids` (F8-iv); Kern/SDK; automatisches Storno ohne Klick.

## Akzeptanzkriterien
1. Migration 0020 läuft auf einer Datenbank von 2026.11.52 (Test mit Randfall-Bestand: rev 2 danach `SUPERSEDED/reversed`); Trigger lehnen Zustandsänderung einer `BOOKED`-Zeile und zweite Verknüpfung derselben Buchung ab; `vos module validate` grün, Version 2026.11.53.
2. `GET /api/inbox/{n}` liefert den Vorschlag nach den Regeln (Konto zuletzt/einzig/`null`, Kategorie aus `key`, Bereich aus Hinweis bzw. Kategorie, `closed_year`, `future`, `line_key_entry`, `duplicates`, `locked`) – tabellengetriebener Test; unbekanntes `n` `404`, Teilkasse `403`.
3. `book` bucht: Buchung mit `source LEDGER`, `ledger_ref`, `line_key`, Kette prüft grün (`GET /api/years/{y}/chain`), Zeile `BOOKED` mit `entry_id`, `ENTRY_BOOKED/LEDGER` und `INBOX_DECIDED/BOOKED`; zwei parallele `book` auf dieselbe Zeile: genau eine Buchung, die andere `409 inbox_decided`.
4. `book` lehnt ab ohne Seiteneffekt (keine Nummer verbraucht): fehlender Bereich `400`, Summe falsch `400 amount_mismatch`, falscher Hash `409 payload_mismatch`, offener Konflikt `409 inbox_conflict`, Jahr `CLOSED` `409 year_closed` (mit `booked_on` im offenen Jahr gelingt es), Restore-Sperre `409`, ohne `finanzen.buchen` `403`.
5. Gleicher `line_key` an vorhandener Buchung: `book` `409 line_key_known` mit `entry_id`; `match` auf diese Buchung → `MATCHED`, keine neue Buchung.
6. Doppelbuchungs-Warnung: gleiche Summe/Richtung am Tag ±3 → `409 possible_duplicate` mit Liste; mit `confirm_duplicate` gebucht; bei ±4 Tagen, stornierter oder schon verknüpfter Buchung keine Warnung.
7. `match` lehnt Betrag/Art/Umbuchung/stornierte Buchung mit `409 entry_mismatch` und doppelte Verknüpfung mit `409 entry_linked` ab; im `CLOSED`-Jahr erlaubt.
8. `ignore` mit den vier Gründen → `IGNORED`, Frist 1 Jahr (Uhr-Test); `before_cutoff` oder unbekannter Grund `400`; auf `BOOKED` `409 inbox_decided`.
9. Konflikt: `keep` auf `NEW` entsperrt (danach `book` möglich), auf `BOOKED` bleibt die Buchung; `ignore` auf `NEW` → `IGNORED/conflict`; gleicher abweichender Inhalt beim nächsten Abholen sperrt nicht neu; falscher `conflict_sha256` `409`.
10. Neue Revision nach dem Buchen: rev 2 `NEW`, `proposal.reverse.entry_id` = Buchung von rev 1; `book` rev 2 → `409 reverse_first`; mit Vier-Augen gibt `POST /api/entries/{id}/reverse` `202`, `proposal.reverse.approval_id` zeigt die Freigabe, nach Bestätigung durch eine zweite Person gelingt `book` rev 2.
11. Storno der Quelle: bei gebuchtem X ist S Storno-Vorschlag (`book` `409 use_match`, `match` vor dem Storno `409 reverse_first`, danach `match` mit dem Storno → `MATCHED`). Randfall Regel 5 als Tabellentest aller Reihenfolgen (rev 1 gebucht + rev 2 `NEW` + S; S dann rev 3; nichts gebucht wie F8-i).
12. `/vos/export` zeigt Entscheidungen, `/vos/erase` leert die Subs wie beschrieben, `/vos/records`-Test hält Doku und Code gleich; Logs ohne Beträge/Texte (Test); Doku Abschnitt 17 mit Routentabelle; `./scripts/check` grün.

## Sicherheit & Datenschutz
- Keine neuen Rechte: Lesen des Vorschlags `finanzen.lesen` (zeigt nur, was `GET /api/inbox` und `GET /api/entries` schon zeigen), jede Entscheidung `finanzen.lesen` + `finanzen.buchen`; Teilkassen nie. Storno weiter über den bestehenden Weg mit Vier-Augen-Prüfung; der Korb umgeht keine Freigabe.
- Neue personenbezogene Daten: `decided_by_sub` (Zweck: Nachweis, wer einen Vorschlag gebucht/verknüpft/ignoriert hat; Frist wie die Zeile: gebucht/verknüpft 31.12. des Jahres + 10 Jahre, ignoriert 1 Jahr) und `conflict_decided_by_sub` (Zweck: Nachweis der Konfliktentscheidung; Frist wie die Zeile). Ignorier-Gründe nur als Codes, kein Freitext.
- `payload_sha256` in jeder Entscheidung: entschieden wird nur die Fassung, die angezeigt wurde. Logs: Route, Status, Dauer – nie Betrag, Text, `bank_ref`.
- Modulgrenzen: nur Modul-eigene Tabellen; keine Kern-Aufrufe in diesem Job.

## Vorbild
GnuCash-Import-Abgleich (Hinzufügen / Abgleichen / Überspringen je Zeile, Vorschlag aus früheren Zuordnungen): übernommen als `book`/`match`/`ignore` mit Konto aus der letzten Buchung derselben Quelle.

## Entscheidungen (nachträglich prüfen)
1. Regel 5 erweitert statt Sonderfall in F8-ii: nicht gebuchte Revisionen eines gebuchten, dann stornierten Eintrags werden ersetzt; so gibt es nie zwei offene Vorschläge, die sich aufheben.
2. Neubuchung erst nach gebuchtem Storno (`reverse_first`), nicht Storno und Neubuchung in einem Schritt – sonst müsste der Korb die Freigabe umgehen oder halb buchen.
3. Konfliktfassung wird nie gebucht; ändert die Quelle wirklich etwas, muss sie eine neue Revision liefern.
4. `booked_on` nur ≥ Tag des Eintrags; `late` gilt für Korb-Buchungen wie für Handbuchungen (Nachbuchung sichtbar).
5. Doppelbuchungs-Suche über alle Konten, Bestätigung per `confirm_duplicate` statt Sperre.
6. Feste Ignorier-Gründe statt Freitext (Datensparsamkeit; CHECK erlaubt nur `[a-z_]`).

## Später
- Finanzen F8-ii-b: Eingangskorb – Stichtag ändern und Quelle trennen, solange von der Quelle nichts gebucht/verknüpft ist (Trigger `ledger_sources_fixed` lockern, offene Vorschläge vor dem neuen Stichtag `IGNORED/before_cutoff`, getrennte Quelle wird nicht mehr abgeholt, Zeilen bleiben bis Frist), Ignorieren zurücknehmen (`IGNORED` außer `before_cutoff` → `NEW`), eigene Migration – nach F8-ii (≤ 10 AK)
- Finanzen F8-ii-c: Eingangskorb – Sammelübernahme „alle vollständigen Vorschläge buchen“ (nur mit Konto, Kategorie, Bereich, ohne Doppelbuchungs-Kandidaten, Konflikt, `line_key`-Treffer, nie für Einträge in `CLOSED`-Jahren, höchstens 50 je Aufruf, alles oder nichts) – nach F8-ii (≤ 8 AK)

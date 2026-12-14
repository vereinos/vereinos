# Beiträge: Sammeljob vor dem Release

## Ziel
Vor dem Release prüft dieser Job die offenen Kleinkram-Punkte zu Beiträge aus `factory/ideen.md` und dem Backlog am Code. Behoben wird nur, was nach der Regel des Maintainers vom 2026-12-02 zählt: (a) falsche Zahlen oder Aussagen, (b) Sicherheit/Datenschutz, (c) Bedienblockaden. Danach enthält die Lastschriftdatei auch nach zwei Wechseln der Gläubiger-ID die richtige alte Kennung, und die Bankgebühr einer Rücklastschrift lässt sich auch dann erfassen, wenn sich die Zahler des Mandats geändert haben.

## Umfang
Was die Prüfung am Code ergeben hat (Kosmetik = Wortlaut ohne falsche Aussage, Layout, a11y-Feinschliff, Kommentare, Tests, Performance ohne Nutzerwirkung):

| Punkt (Quelle) | Kat. | Beleg | im Job? |
|---|---|---|---|
| B3a-2: Gläubiger-ID X→Y→Z, Lauf gebucht nach Y→Z: nächste Datei meldet `OrgnlCdtrSchmeId` X statt Y | a | store/booking.go:49-57, 145; creditor.go:177 (`amend_old_creditor_id IS NULL`); Lauf speichert keine Gläubiger-ID (migrations/0006:15-29) | ja (AK 1–3) |
| B2b: Gläubiger-ID A→B→A: Datei richtig (sepa/pain008.go:179), aber Mandat zeigt „Die Änderung meldet der nächste Einzug an die Bank.“ | a | store/mandates.go:173, de.json:557 | ja (AK 4) |
| B5-iii (Backend): Gebühren-Auswahl nimmt die heutigen Zahler des Mandats statt der Mitglieder des Einzugspostens; passt der eine Zahler nicht mehr, lehnt der Server mit `invalid fee_member` ab und der Dialog bietet keine andere Wahl | c | web/beitraege/src/components/return-dialog.tsx:74-77, 189; store/returns.go:295-309; `CollectionItem` ohne Mitglieder (store/collections.go:140-147) | ja (AK 5–8) |
| B9-i: Storno einer falsch erfassten Zahlung fehlt; Ausweg Erstattung bläht Einnahmen und Ausgaben in der Kasse auf | a | keine Route in api/server.go:202-261; `payments.method`-CHECK (migrations/0002:45) | nein – neue Funktion mit Tabellenumbau und Buchungsregel, siehe Später |
| B2a: Member-Export nach Erase ohne Mandate trotz `mandate_holds` | – | erledigt: store/mandates.go:584-589 | nein |
| B2b: prenotices-Duplikate bei Mehrfachdruck | – | erledigt (B3b-2, je Tag jüngste Zeile) | nein |
| B3b-1/B5-iii: Liste mit Wiedereinzug; Rücklastschrift-Dialog nennt Unumkehrbarkeit; Fehler-/Ladehinweis Mandate; Häkchen beim Tageswechsel | – | erledigt: de.json:509; return-dialog.tsx:142, 180-188; collection-new.tsx:103 | nein |
| B3b-2: README-Satz zu `since` | – | erledigt: README.md:80 | nein |
| B5-i: Hilfe teilen, `booked_cents` anzeigen | – | erledigt: docs/hilfe/de/beitraege-einzug.md, pages/collection.tsx:167 | nein |
| B9-ii: Rückschluss aus Ermäßigungsart | – | in Datenschutz und Hilfe genannt (docs/datenschutz/beitraege.md:55, docs/hilfe/de/beitraege.md:58); nur README fehlt = Kosmetik | nein |
| B3a-2: `old_iban_enc` bei Ende ohne weiteren Lauf | – | verschlüsselt, Frist des Mandats (R5/R7) gilt, nicht in der Datei (pain008.go:188) – kein Verstoß | nein |
| B2a: Dublette zählt beendete Mandate | Kosmetik | „Trotzdem anlegen“ vorhanden (pages/mandates.tsx:292) | nein |
| B5-iii: Server nennt bei `400 invalid` kein Feld | Kosmetik | return-dialog.tsx:119; entschärft durch AK 5–8 | nein |
| B9-i: Klammer „(Überweisung, bar)“ ohne sonstigen Zahlweg | Kosmetik | module.json:37, store/ledger.go:52 (Aufzählung unvollständig, Beträge richtig) | nein |
| Rest B2a, B2b, B3a-1, B3a-2 (Tests, UPDATE), B3b-1, B3b-2, B4a, B4b-i, B4b-ii, B5-i, B5-iii, B5-iv, B6, B9-i, B9-ii, Vereinsname U+2028 | Kosmetik/Perf | Wortlaut, Layout 360 px, role=status, prettier, N+1, Kommentare, Golden-Files | nein |
| Kern-Transport: Beitragsart-Namen >256 Zeichen in der Stand-Datei (ideen.md:11) | – | Kern, gehört in den Kern-Sammeljob | nein |
| Backlog „Späteres Release“: B6-iii, B7, B8, X1b, Wortlaut, Browsercheck, 60-Zeilen-Grenze, Prüfrecht | – | blockiert, Maintainer-Prüfpunkt oder kein Fehler | nein |

Gebaut wird:
- **Modul-Migration `0010_collection_creditor.sql`** (höchste vorhandene ist 0009): `collections.creditor_id TEXT` (NULL bei alten Läufen, sonst Muster wie `amend_old_creditor_id`); Trigger `collections_immutable` neu anlegen, sodass auch `creditor_id` unveränderlich ist.
- `store/collections.go`: Beim Anlegen eines Laufs die verwendete Gläubiger-ID speichern.
- `store/booking.go`: Wurde die Gläubiger-ID nach dem Anlegen des Laufs geändert, setzt das Buchen `amend_old_creditor_id` der Mandate des Laufs auf `collections.creditor_id`. Ist das die heutige ID, wird das Feld geleert. Bei NULL (alter Lauf) bleibt alles wie heute.
- `store/creditor.go` (`PutCreditor`): `amend_old_creditor_id` leeren, wo es der neuen ID gleicht.
- `store/collections.go`, `api`: `CollectionItem.members` (Pseudonyme der Mitglieder aus `collection_item_charges` → `charges.member`, sortiert, ohne Doppelte), nur in `GET /api/collections/{id}`.
- `web/beitraege`: Typ und `return-dialog.tsx` nehmen `item.members` statt der Zahler des Mandats. Bei einem Mitglied steht der Text `returns.feeMemberOne`, bei mehreren gibt es die Auswahl. Der Fall „kein Zahler“ und die Mitgliedersuche über alle Mitglieder entfallen.
- README (Routen, Rücklastschrift), docs/datenschutz/beitraege.md (Zeile `collections`), Hilfe `beitraege-einzug.md` de/en, falls sie die Gebühren-Auswahl beschreibt.
- Version `beitraege` 2026.11.24. Keine neuen Rechte und keine neuen Datenarten.

## Nicht im Umfang
Storno von Zahlungen, alle Kosmetik-Zeilen, die Server-Feldangabe bei `400 invalid`, die Kern-Zeile zur Stand-Datei, blockierte Features (B6-iii, B7, B8) und Punkte mit Maintainer-Prüfpunkt.

## Akzeptanzkriterien
1. Store-Test: Gläubiger-ID X, Mandat, ID → Y, Lauf L1 anlegen und einreichen, ID → Z, L1 buchen. Danach hat das Mandat `amend_old_creditor_id` = Y, und die Datei des nächsten Laufs enthält `OrgnlCdtrSchmeId` Y (Golden-Vergleich oder XML-Auszug, XSD-Test grün).
2. Store-Test: Dieselbe Folge, aber L1 wird zurückgewiesen. Dann bleibt X. Ohne Wechsel nach dem Anlegen wird wie bisher geleert (bestehende Tests in booking_test.go bleiben grün).
3. Migrationstest: 0010 läuft auf einer Datenbank mit Läufen aus 0009. Alte Läufe haben `creditor_id` NULL und werden beim Buchen wie bisher behandelt. Ein `UPDATE collections SET creditor_id = …` scheitert am Trigger.
4. Store-Test A→B→A: Nach der Rückkehr zu A ist `amend_old_creditor_id` leer, `amend_pending` ist false, und `MANDATE_CHANGED` CREDITOR für B bleibt im Prüfprotokoll.
5. API-Test: `GET /api/collections/{id}` liefert je Posten `members` (Mitglieder der eingezogenen Posten, ohne Doppelte). Die Liste `GET /api/collections` liefert keine `members`.
6. Store-/API-Test: Ein Posten mit Mitglied M wurde eingezogen, danach zahlt über das Mandat nur noch N. Eine Rücklastschrift mit Gebühr für M wird angenommen, mit `fee_member` N gibt es `400 invalid`.
7. vitest `return-dialog`: Bei einem Mitglied im Posten steht dessen Name, ohne Auswahl. Bei zwei gibt es Radioknöpfe aus `item.members`, auch wenn das Mandat heute andere oder keine Zahler hat. Gesendet wird das gewählte Mitglied.
8. vitest: Der Dialog braucht für die Gebühr `/api/mandates` nicht mehr. Fällt `/api/mandates` aus, lässt sich die Gebühr trotzdem buchen.
9. README, docs/datenschutz/beitraege.md und betroffene Hilfe de/en nennen `collections.creditor_id` und `members`. `./scripts/check` ist grün, Manifest-Version 2026.11.24.
10. In `factory/ideen.md` sind die erledigten Teilpunkte (Tabelle: „ja“ und „erledigt“) gestrichen. Für das Storno von Zahlungen steht eine neue Zeile unter „Späteres Release“ in `factory/backlog.md`, mit dem Hinweis auf die nötige Entscheidung des Maintainers.

## Sicherheit & Datenschutz
- Rechte unverändert. `members` am Posten sieht, wer `beitraege.lesen` hat. Das sind dieselben Pseudonyme, die die Sollliste, der Verlauf (DEBIT-Zahlungen) und die Zahler am Mandat dieser Rolle schon zeigen. Namen kommen weiter nur aus `/api/members` (im Arbeitsspeicher).
- `creditor_id` ist die Gläubiger-ID des Vereins, kein Personenbezug. Frist wie beim Lauf (Jahr + 8). Unveränderlich per Trigger.
- Keine Pseudonyme oder IDs in Logs. Rücklastschrift bleibt nur mit `beitraege.einziehen` möglich.

## Bedienung
Nur der Rücklastschrift-Dialog ändert sich. Neue oder geänderte Texte (falls `returns.feeMemberNoPayer`/`feeMemberPick` entfallen, aus de und en löschen) laufen über i18n. Browsercheck für `/collection` mit offenem Dialog bei 360 px.

## Später
- Storno einer falsch erfassten Zahlung (B9-i, Kategorie a): neue Zahlungsart oder Gegenbuchung (Umbau der CHECK-Regel in `payments`), Wirkung auf die Tagessummen im Feed (neue Revision) und auf schon in der Kasse gebuchte Vorschläge. Das ist eine Buchungsregel, also entscheidet der Maintainer.
- Alle Kosmetik-Zeilen bleiben in `factory/ideen.md`.

# Beiträge B5-iii: Oberfläche Rücklastschrift, Wiedereinzug und Vorabankündigungs-Warnungen

## Ziel
Seit B3b-1 und B3b-2 bucht das Backend Rücklastschriften, lässt Posten gezielt wieder einziehen und prüft die Vorabankündigung. Kassenwarte erreichen das bisher nur über die API. Danach erfassen sie eine Rücklastschrift direkt am Einzugsposten eines gebuchten Laufs, haken den Wiedereinzug in der Einzugsvorschau an und sehen dort, welchen Mandaten die Vorabankündigung fehlt. Dazu kommen die offenen Kleinigkeiten aus B5-ii.

## Umfang
Nur `web/beitraege`, die Hilfe und die Browserprüfung. Die Go-Routen bleiben unverändert. Die Modulversion setzt der builder beim Merge. Annahmen:
- **Typen/API** (`types.ts`, `lib/api.ts`): `CollectionItem.returned?: {returned_on, reason}`, `MandateStatus` bekommt zusätzlich `INVALID`, `SKIP_REASONS` bekommt `returned` und `return_fee`. `CollectionPreview` bekommt `recollect: RecollectItem[]` und `prenotice_warnings: {mandate_id, mandate_reference, reason}[]`. Neu sind `api.returnItem(id, body)`, `collectionPreview(date, recollect[])` (wiederholtes `recollect=`) und `createCollection({…, recollect_item_ids?})`. Der Typ `kind: 'fee'|'return_fee'` kommt an die Posten. Zahlungen bekommen `return_reason`.
- **Rücklastschrift** (`/collection?id=` bei `BOOKED`, nur mit `beitraege.einziehen`): An jedem Einzugsposten ohne `returned` steht der Knopf „Rücklastschrift erfassen“. Er öffnet einen `ReturnDialog` (auf `Modal`) mit diesen Feldern:
  - Tag der Rücklastschrift: Vorgabe `me.today`, erlaubt vom Ausführungstag bis heute.
  - Grundcode als Auswahl mit Kurztext und Folge. AM04/MS02/SL01: „Wiedereinzug möglich“. AC06/MD06/OTHER: „kein Wiedereinzug“. MD01/AC04: „Mandat wird ungültig“, deutlich als Warnung.
  - Optional die Bankgebühr: Betragsfeld 0,01–50,00 € (`MaxReturnFeeCents`, in `lib/limits.ts`), Hinweis `returns.feeHint` und Pflicht-Häkchen `returns.feeActual` mit den Texten aus R8 (`docs/datenschutz/beitraege.md#prüfpunkt-r8`) wörtlich. Ohne Häkchen ist „Buchen“ gesperrt, sobald ein Betrag eingetragen ist. Bei MD01 ist der Gebührenteil ausgeblendet, und der Dialog nennt kurz den Grund. Es wird kein `fee_cents` gesendet.
  - **Zahler der Gebühr**: Die Kandidaten sind die `payers` des Mandats mit derselben Referenz (aus `GET /api/mandates`), angezeigt mit Namen aus `lib/members`. Bei genau einem Kandidaten ist er gewählt und wird nicht abgefragt. Bei mehreren ist eine Radiogruppe Pflicht. Ohne Kandidaten (Mandat ohne Zahler) gibt es eine `MemberPicker`-Auswahl. Der Server prüft, ob das Mitglied Posten im Einzugsposten hatte. `400 invalid` mit Kontext `fee_member` bekommt dafür einen eigenen Text.
  - Der Dialog sendet genau einmal (`sending`-Ref). Danach lädt die Seite neu, und die Zeile zeigt „Zurückgebucht am <Tag> (<Code> – Kurztext)“. Konten mit nur `beitraege.lesen` sehen diese Angabe auch.
- **Fehlercodes** in `lib/errors.ts`: `collection_not_booked`, `already_returned`, `return_too_late`, `fee_not_confirmed`, `fee_not_allowed` und `recollect_invalid`, dazu `invalid` mit den Kontexten `returned_on`, `fee_cents` und `fee_member`. Nach jedem `409` lädt der Lauf bzw. die Vorschau neu.
- **Wiedereinzug** (`collection-new.tsx`): Ist `recollect` nicht leer, zeigt ein Abschnitt „Zurückgebuchte Posten wieder einziehen“ je Eintrag ein Häkchen mit Referenz, Betrag, Code und Tag. Ohne Häkchen wird nichts angehakt. Jede Änderung lädt die Vorschau mit `recollect=` neu, sodass Anzahl und Summe stimmen. „Anlegen“ sendet genau die angehakten IDs als `recollect_item_ids`. `409 recollect_invalid` lädt neu und meldet „Auswahl hat sich geändert“.
- **Vorabankündigungs-Warnungen** in der Vorschau: Eine Liste je Mandat mit Referenz (Link `/mandate?id=`) und einem Text je `reason` (`missing`, `date`, `amount`, `iban_changed`, `too_late`). Darüber steht ein Satz, dass die Warnungen das Anlegen nicht sperren. Die Warnung ist ein Hinweis, kein Fehler, und wird mit Symbol und Text gezeigt, nicht nur über Farbe.
- **Posten** (`item.tsx`, `charges.tsx`): Gebührenposten (`kind: 'return_fee'`) heißen „Bankgebühr Rücklastschrift“ statt einer unbekannten Beitragsart. Eine Zahlung `RETURN` zeigt Code und Kurztext. Die Mandatsseiten zeigen den Status `INVALID` als „ungültig (nicht autorisiert/Konto erloschen)“.
- **Kleinkram B5-ii** (`collection.tsx`, `mandates.tsx`):
  - „Ab <Tag> möglich“ erscheint nur, wenn `/api/me` geladen ist.
  - Der Hinweis zu `restore.locked` hängt per `aria-describedby` an den gesperrten Knöpfen.
  - Offline nennen `RejectDialog` und `ReturnDialog` den Grund sichtbar.
  - Die Texte `collection.bookText` und `rejectText` werden als kurze Folgen-Sätze gefasst.
  - Die Hinweise zu REJECTED und BOOKED stehen direkt unter dem Zustand.
  - Die zweite Absicherung `checked && onConfirm()` entfällt.
  - Die Importe in `mandates.tsx` werden sortiert.
- **Hilfe** `docs/hilfe/{de,en}/beitraege-einzug.md`:
  - Neue Abschnitte `#ruecklastschrift` (Codes und Folgen, Gebühr mit R8-Hinweis) und `#wiedereinzug` (Häkchen, Vorabankündigungs-Warnungen).
  - Der doppelte Satz in `#mandate` wird gestrichen.
  - `hilfe_test.go` bekommt die zwei Abschnitte in `required`, und die Grenze von 60 Zeilen bleibt.
  - Dialoge und Abschnitte verlinken auf die passenden Anker.
- **Tests**:
  - `fake-server.ts` bekommt die Route `POST /api/collection-items/{id}/return` mit den Fehlercodes, außerdem `recollect`, `prenotice_warnings` und `recollect_item_ids`.
  - vitest-Fälle kommen in `collections.test.tsx`, `rights.test.tsx` und `item.test.tsx`.
  - `einzug.spec.ts` prüft die Vorabankündigungs-Warnung in der Vorschau. Buchen und damit die Rücklastschrift lassen sich ohne Uhr nicht durchspielen, das deckt vitest ab.

## Nicht im Umfang
- Die Vorabankündigungs-Liste (`POST /api/prenotices/list`, Druck und CSV) und die Kassenprüfung (`GET /api/audit-report`, CSV) folgen in B5-iv.
- Go-Routen, ein Feld `members` am Einzugsposten und eine Uhr für die Browserprüfung.

## Akzeptanzkriterien
1. Rechte: „Rücklastschrift erfassen“ erscheint nur mit `beitraege.einziehen`, nur bei `BOOKED` und nur an Posten ohne `returned`. Mit nur `beitraege.lesen` sieht man den Knopf nicht, die Angabe „Zurückgebucht am …“ aber schon (vitest, `rights.test.tsx`).
2. Rücklastschrift ohne Gebühr: Mit Tag und Code geht genau einmal `{returned_on, reason}` hinaus, auch bei einem Doppelklick, und ohne `fee_*`. Danach zeigt die Zeile Tag, Code und Kurztext. „Abbrechen“ sendet nichts. Ein Tag vor dem Ausführungstag oder nach heute wird am Feld abgelehnt (vitest).
3. Codes: Bei MD01 und AC04 erscheint die Warnung „Mandat wird ungültig“. Bei MD01 fehlt der Gebührenteil, und es wird nie `fee_cents` gesendet. Bei MD06 ist die Gebühr erlaubt (vitest).
4. Gebühr: Der Hinweis `returns.feeHint` und das Häkchen `returns.feeActual` stehen wörtlich wie in R8 (de und en). Mit Betrag und ohne Häkchen ist „Buchen“ gesperrt, und der Grund ist sichtbar. Mit Häkchen gehen `fee_cents`, `fee_actual:true` und `fee_member` hinaus. Beträge über 50,00 € werden am Feld abgelehnt (vitest).
5. Zahler: Hat das Mandat genau einen Zahler, gibt es keine Auswahl, und `fee_member` ist dieser Zahler. Bei zwei Zahlern ist „Buchen“ gesperrt, bis einer gewählt ist. `400 invalid` mit `fee_member` zeigt den eigenen Text (vitest).
6. Fehler: `already_returned`, `return_too_late`, `collection_not_booked`, `fee_not_confirmed` und `fee_not_allowed` haben je einen eigenen Text in de und en. Nach einem `409` lädt der Lauf neu, und der Dialog bleibt offen (vitest).
7. Wiedereinzug: Ohne Häkchen ruft die Vorschau kein `recollect=` auf, und `POST /api/collections` enthält kein `recollect_item_ids`. Mit Häkchen lädt die Vorschau mit `recollect=<id>`, Anzahl und Summe ändern sich, und das Anlegen sendet genau diese IDs. `409 recollect_invalid` lädt neu und meldet die Änderung (vitest).
8. Vorabankündigung: Jede der fünf `reason`-Arten hat einen eigenen Text mit Link zum Mandat. „Anlegen“ bleibt trotz Warnungen möglich. Ohne Warnungen fehlt der Abschnitt (vitest).
9. Posten: Ein Gebührenposten zeigt „Bankgebühr Rücklastschrift“ in der Sollliste und auf `/item`. Eine `RETURN`-Zahlung zeigt Code und Kurztext. Ein Mandat `INVALID` zeigt seinen Status-Text, und die Vorschau nennt die Sprunggründe `returned` und `return_fee` (vitest).
10. Kleinkram B5-ii: Ohne geladenes `/api/me` steht kein „Ab <Tag> möglich“ da. Bei `restore.locked` tragen beide Knöpfe `aria-describedby` auf den Hinweis. Offline zeigt der Zurückweisen-Dialog „Du bist offline“. Die REJECTED- und BOOKED-Hinweise stehen unter dem Zustand (vitest). Der doppelte Satz in der Hilfe ist gestrichen.
11. Hilfe und Qualität: `beitraege-einzug.md` hat in de und en `#ruecklastschrift` und `#wiedereinzug`, höchstens 60 Zeilen, und `go test ./docs/hilfe/...` ist grün, auch `TestUILinks`. Alle neuen Texte gibt es in de und en (`i18n.test.tsx`, `scripts/i18ncheck`), ohne feste Farben. `./scripts/check` ist grün.
12. `./scripts/browsercheck --module beitraege` endet mit Exit 0 (360 px und Desktop, hell und dunkel, axe, CSP, Konsole). `einzug.spec.ts` sieht in der Vorschau die Vorabankündigungs-Warnung und legt den Lauf trotzdem an.

## Sicherheit & Datenschutz
- Die Oberfläche blendet nur aus, entscheiden tut der Server: Recht, `BOOKED`, Frist von 13 Monaten, MD01 ohne Gebühr, Obergrenze, `fee_actual` und `fee_member`. Schreibende Anfragen gehen über `lib/api.ts`.
- Es gibt keine neue Datenart und keinen neuen Speicher. Die Gebühr hat keine Vorgabe und keine gespeicherte „Standardgebühr“ (R8). Die IBAN bleibt verdeckt, und keine Route öffnet sie. URLs enthalten nur IDs. Namen der Zahler kommen nur aus dem Zwischenspeicher des Registers und landen nie in Logs oder URLs.
- Der Grundcode ist eine Zahlungsangabe. Er wird nur auf Lauf- und Postenseiten mit `beitraege.lesen` gezeigt.

## Bedienung
- `Modal` und `ConfirmDialog` aus B5-i, mit Fokus auf dem ersten Feld. Häkchen und Radios sind echte `<input>` mit Label und `min-h-12`. Die Knöpfe sind am Handy volle Breite. Gesperrte Knöpfe nennen den Grund im Text und per `aria-describedby`. Die MD01/AC04-Warnung hat Symbol und Text.
- Kein Assistent. Die i18n-Schlüssel liegen unter `returns.*` (darunter `returns.feeHint` und `returns.feeActual`), `returns.reason.<CODE>`, `collect.recollect*`, `collect.prenotice.<reason>` und `error.<code>`.

## Vorbild
OpenJVerein und Hibiscus: Die Rücklastschrift wird je Buchung mit dem SEPA-Grundcode erfasst, die Gebühr als eigener Posten des Mitglieds. Muster im Haus sind der `RejectDialog` mit Pflicht-Häkchen und der `sending`-Ref aus B5-i/B5-ii.

## Später
- B5-iv: Die Vorabankündigungs-Liste (Druck über `openPrintout`, CSV über `saveFile` aus `lib/files.ts`, Sprache wählbar, Tag aus der Vorschau) und die Kassenprüfung (Seite `/audit` mit `since`, Tabelle und CSV-Download).
- Backend: `members` am Einzugsposten, damit die Gebühr exakt den Mitgliedern des Postens zugeordnet wird und nicht den aktuellen Zahlern des Mandats. Außerdem eine Uhr für die Browserprüfung, damit Buchen und Rücklastschrift im Ablauf laufen.

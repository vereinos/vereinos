# Build finanzen-f3c-iv-gegenkonto-deb0

## Runde 1
Status: FERTIG
Commits: cf34bb78 finanzen: pair_account_id on entries, reverse only own transfer pairs
Geändert:
- `modules/finanzen/internal/store/entries.go`: `Entry.PairAccountID` (`pair_account_id`). `queryEntries` holt es per `LEFT JOIN entries p ON p.transfer_pair_id = e.transfer_pair_id AND p.id <> e.id`. `book` und `ReverseEntry` setzen es an den frisch gebuchten Hälften im Speicher, weil sie nicht über `queryEntries` gehen. Nicht in `chainRecord`.
- `modules/finanzen/internal/store/pair_test.go`: AK 1. Umbuchung, Storno-Paar und nachgebuchte Umbuchung (`late`) haben das Feld, eine Einnahme hat `nil`. Gleiche Werte aus Antwort, `Entry` und `Entries`. Hash gespeichert = Hash berechnet = Hash ohne Feld. `VerifyChain` ist complete.
- `modules/finanzen/internal/api/entries.go`: Helfer `inScope(sc, …)` setzt `pair_account_id` auf `null`, wenn `!sc.has`. Er gilt für `GET /api/entries`, `GET /api/entries/{id}`, `POST /api/entries` (auch aus einem Entwurf) und `POST …/reverse`. Routen, Rechte und die 404-Prüfung sind unverändert.
- `modules/finanzen/internal/api/pair_test.go`: AK 2, tabellengetrieben über lesen + buchen, Mischform und reine Teilkasse. Der Test `TestPairAccountNoLeak` ruft jede Route auf, die der reinen Teilkasse offen steht (`partial != partialDeny`, ≥ 20), mit Buchungen auf K1, deren Gegenhälfte auf B1 liegt. Er sucht die ID von B1 im gesamten Antworttext. Ohne Filter schlagen beide Tests fehl (Gegenprobe gemacht).
- `web/finanzen/src/types.ts`, `lib/rights.ts`: `pair_account_id` und `mayReverse(e)`. Fail-closed: `null`/fehlt oder ohne `sub_cash` heißt nein.
- `components/entry-list.tsx`, `pages/ledger.tsx`: neue Eigenschaft `mayReverse`. Ohne Erlaubnis steht in Tabelle und Karte statt „Stornieren“ der einzeilige Text mit dem Link „Warum?“ auf `/hilfe/finanzen-teilkasse#umbuchung`. Er erscheint nur, wo `onReverse` gesetzt ist, also auf eigenen Kassen; fremde Konten zeigen weiter den Hinweis „nur lesen“.
- `components/reverse-dialog.tsx`, `locales/{de,en}.json`: `reverse.pairScoped` ist entfernt. Neu sind `ledger.reversePairForeign` und `ledger.reversePairWhy`. Die 404-Meldung `not_found_pair` bleibt.
- `test/fake-server.ts`: `pair_account_id` nach derselben Regel. Bei GET ist es mit `finanzen.lesen` immer gesetzt, sonst nur im Bereich; bei POST ist es nicht `scoped` immer gesetzt, sonst nur im Bereich.
- `lib/rights.test.ts`, `sub-cash-read.test.tsx`: AK 3–5. Mischform und reine Teilkasse werden jeweils in Karte und Tabelle geprüft, lesen + buchen bleibt unverändert. Dazu kommen 404 nach Rollenwechsel → `not_found_pair` und die Prüfung, dass der Schlüssel `pairScoped` in de/en fehlt. Die alten Tests auf `pairScoped` sind ersetzt.
- `docs/hilfe/{de,en}/finanzen-teilkasse.md`, `docs/hilfe/hilfe_test.go`: neuer Abschnitt `#umbuchung` mit Verweisen aus `#buchen` und `#mit-lesen`. Die Seiten haben 43 Zeilen, der Anker ist im Test eingetragen.
- `web/e2e/flows/finanzen/teilkasse-lesen.spec.ts`: AK 6. Anna ordnet `U<slot>` zu und bucht K1 (Girokonto) → `L<slot>`. Lea bucht `L<slot>` → `U<slot>`. Auf `L<slot>` hat die Umbuchung zu U „Stornieren“, die von K1 die Erklärung mit Hilfe-Link.
- `modules/finanzen/README.md`, `module.json`: Stand F3c-iv, `pair_account_id` in der Feldliste und Hash-Abschnitt, F3c-iii-Absatz angepasst, Version 2026.11.27. `docs/konzept-finanzen.md` bleibt unverändert, denn dort nennt kein Teilkassen-Satz `transfer_pair_id` als einziges Paarfeld.

Prüfungen:
- `./scripts/check`: grün, `# skipped 0`.
- `./scripts/browsercheck --module finanzen`: grün, 56/56 in den vier Projekten (360 px/Desktop, hell/dunkel), Bericht `.cache/browsercheck/20261127T083050Z`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Wo `Entry` serialisiert wird:** nur in `api/entries.go`, in den vier Handlern, alle über `inScope`.
  - `/vos/export` liefert nur `EntryRef` (id, doc_no), also kein Konto und kein `pair_account_id`.
  - Der Ledger-Vertrag `vos-ledger.v1` wird von finanzen nicht ausgeliefert, es gibt nur `ledger_inbox` als Datenart in records.
  - Entwürfe (`store.Draft`), Zählungen (`CountEntry`: id, doc_no, kind), Übersicht, Druck und CSV enthalten keine `Entry`.
  - `VerifyChain` nutzt `queryEntries`, hasht aber über `chainRecord` ohne das Feld.
- **Hash-Kette:** `TestChainVector` ist unverändert grün. `TestPairAccount` vergleicht den Hash mit und ohne Feld.
- **Query-Plan** (`EXPLAIN QUERY PLAN`, `Entries` auf ein Konto): `SEARCH p USING INDEX sqlite_autoindex_entries_4 (transfer_pair_id=?) LEFT-JOIN`. `e` läuft über `(account_id, year, number)`, `r` über `entries_reverses`. Messung: 5 Seiten à 500 von 2500 Umbuchungen in 54 ms (lokal, mit Zeilen-Nachladen). Der Messtest ist nicht eingecheckt.
- **Mischform bei POST:** Die Route hat das Recht `finanzen.buchen`, also gilt für lesen + Teilkasse der Teilkassen-Bereich. Das ist egal, weil `POST` nur mit eigenen Paaren gelingt (sonst 403/404).
- **gofmt:** Der Doku-Kommentar über `PairAccountID` teilt die Spaltenausrichtung des Structs in zwei Blöcke.

### Wortlaut für den Mensch-Prüfpunkt
Erklärung an der Buchung (`ledger.reversePairForeign` / `ledger.reversePairWhy`):
- de: „Gegenbuchung auf einer Kasse, die du nicht führst – stornieren kann das der Kassenwart.“ – Link: „Warum?“
- en: “The counter entry is on a cash box you don't keep – the treasurer can reverse it.” – Link: “Why?”

Hilfe-Abschnitt (de, `docs/hilfe/de/finanzen-teilkasse.md`):

> ## Umbuchung stornieren {#umbuchung}
>
> Eine Umbuchung hat zwei Hälften: die Buchung auf der einen Kasse und die **Gegenbuchung** auf der anderen. Ein Storno storniert immer beide, damit die Kassen zusammen stimmen.
>
> Liegen beide Hälften auf deinen Kassen, steht an der Umbuchung **Stornieren** wie bei jeder Buchung. Liegt die Gegenbuchung auf einer Kasse, die du nicht führst, zum Beispiel auf dem Girokonto des Vereins, steht dort statt des Knopfs „Gegenbuchung auf einer Kasse, die du nicht führst – stornieren kann das der Kassenwart.“ Du müsstest sonst auf einer fremden Kasse buchen. Sag dem Kassenwart Bescheid, welche Buchung falsch ist; er storniert sie.
>
> Hat sich deine Rolle gerade geändert, kann der Knopf noch kurz zu sehen sein. Dann sagt der Dialog beim Stornieren, dass die Gegenbuchung auf einer Kasse liegt, die du nicht führst, und es wird nichts storniert.

## Runde 2
Status: FERTIG
Commits: b39bfd60 finanzen: shorter transfer note, named "Warum?" link, clearer help
Geändert:
- `web/finanzen/src/locales/{de,en}.json`: `ledger.reversePairForeign` hat jetzt den Wortlaut des Maintainers (de „Diese Umbuchung kann nur der Kassenwart stornieren.“, en “Only the treasurer can reverse this transfer.”). Neu ist `ledger.reversePairWhyLabel` („Warum? (Buchung {{number}})“ / “Why? (entry {{number}})”).
- `web/finanzen/src/components/page.tsx`: `HelpLink` hat die optionale Eigenschaft `ariaLabel`.
- `web/finanzen/src/components/entry-list.tsx`: Der Hinweis steht in `text-body-medium`. Der Link „Warum?“ bekommt als zugänglichen Namen „Warum? (Buchung <Nr>)“. Der sichtbare Text bleibt im Namen enthalten (label-content-name-mismatch).
- `web/finanzen/src/sub-cash-read.test.tsx`: Der Test prüft das `aria-label` mit der Belegnummer der fremden Umbuchung.
- `web/e2e/flows/finanzen/teilkasse-lesen.spec.ts`: Die L-Belegnummer der Bank-Umbuchung wird gemerkt und der Link über den neuen Namen gesucht. Vor `vos.check` scrollt der Ablauf die Karte ins Bild, damit der Screenshot bei 360 px sie zeigt.
- `docs/hilfe/{de,en}/finanzen-teilkasse.md`, Abschnitt `#umbuchung`:
  - Der Wortlaut ist angepasst.
  - Der Grund steht da: Ein Storno müsste auch auf der anderen Kasse buchen. Dazu kommt ein entlastender Satz.
  - Nächster Schritt: Kassenwart Bescheid sagen, mit Belegnummer (Beispiel L2-2026-0001) und dem, was falsch ist. Bis dahin ist nichts zu tun.
  - Der letzte Absatz spricht jetzt von der Meldung beim Stornieren (404 `not_found_pair`) statt vom Dialoghinweis.
  - Je 45 Zeilen (Grenze 60).
- `modules/finanzen/README.md`: Wortlaut und zugänglicher Name nachgezogen.
Prüfungen:
- `./scripts/check`: grün, `# skipped 0`.
- `./scripts/browsercheck --module finanzen`: grün, 56/56, Bericht `.cache/browsercheck/20261127T090553Z`. Der Screenshot `screenshots/finanzen/teilkasse-lesen/mobile-hell/teilkasse-mit-kassenbuch-ansehen/04-lea-umbuchungen-auf-der-eigenen-kasse.png` zeigt die Karte L0-2026-0001. Der Hinweis bricht dort auf zwei Zeilen um, „Warum?“ steht in der zweiten Zeile, nichts läuft über.
Review-Punkte:
- Wortlaut (Mensch-Prüfpunkt, ux 1): behoben, Fassung des Maintainers vom 2026-11-27.
- ux 2 (Entlastung): behoben.
- ux 3 (nächster Schritt mit Belegnummer): behoben.
- ux 4 / ui 1 (eindeutiger Linkname): behoben.
- ux 5 (letzter Absatz): behoben, auf die 404-Meldung umformuliert.
- ui 2 (body-medium): behoben.
- ui 3 (Screenshot 360 px): behoben.
- ux 6: ohne Befund.
Hinweise für Reviewer: Kein Go-Code geändert. `HelpLink` setzt `aria-label` nur, wenn `ariaLabel` übergeben wird; alle anderen Aufrufe bleiben unverändert.

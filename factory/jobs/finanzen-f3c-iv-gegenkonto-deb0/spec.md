# Finanzen F3c-iv: Gegenkonto einer Umbuchung, Storno nur wenn es gehen kann

## Ziel
Wer nur einzelne Kassen führt (`scoped`: reine Teilkasse oder lesen + Teilkasse), sieht heute bei jeder Umbuchung „Stornieren“. Liegt die Gegenbuchung auf einer fremden Kasse, scheitert das Storno erst nach dem Ausfüllen mit 404. Danach liefert die API das Gegenkonto, soweit die Sitzung es ohnehin sehen darf. Die Oberfläche zeigt „Stornieren“ nur, wenn beide Kassen eigene sind, sonst eine kurze Erklärung.

## Umfang
- **Feldwahl (begründet):** neues Feld `pair_account_id` (string|null) an jeder Buchung, additiv. Es ist gesetzt, wenn die Buchung eine Umbuchungs-Hälfte ist **und** das Konto der anderen Hälfte im Bereich `sc` der Anfrage liegt (`sc.has`), sonst `null`. Die Wirkung je Gruppe:
  - lesen + buchen und lesen + Teilkasse: Route mit `finanzen.lesen`, also `sc = everyAccount`. Die Sitzung sieht jedes Konto ohnehin, das Feld ist immer gesetzt.
  - reine Teilkasse: nur gesetzt, wenn das Gegenkonto eine eigene Kasse ist. Eine fremde Konto-ID gibt der Server nie heraus.
  - Verworfen wurde `pair_own: bool`. Für die Mischform müsste der Server bei jeder Liste zusätzlich `subCashScope` bestimmen (Rollenabfrage beim Kern) und dafür Oberflächen-Logik übernehmen. Die reine Teilkasse erfährt durch `null` genau so viel wie durch `pair_own: false`, nämlich „nicht deine Kasse“. Das ist also nicht sparsamer. `null` heißt im Client immer „nicht eigene“ (fail-closed).
- **Store** (`store/entries.go`): `Entry.PairAccountID *string` mit JSON-Namen `pair_account_id`. `queryEntries` liest es per `LEFT JOIN entries p ON p.transfer_pair_id = e.transfer_pair_id AND p.id <> e.id`. Index über `UNIQUE (transfer_pair_id, kind)`, ein Paar hat genau zwei Hälften. Das Feld steht **nicht** in `chainRecord`/`entryHash`, die Hash-Kette bleibt unverändert.
- **API** (`api/entries.go`): Ein Helfer setzt `PairAccountID` auf `nil`, wenn `!sc.has(*PairAccountID)`. Er gilt für `GET /api/entries`, `GET /api/entries/{id}` und die Antworten von `POST /api/entries` und `POST /api/entries/{id}/reverse`. Routentabelle, Rechte und die 404-Prüfung im Storno bleiben unverändert.
- **Client:**
  - `types.ts`: `pair_account_id: string | null`.
  - `lib/rights.ts`: neuer Helfer `mayReverse(e)`. Ist die Sitzung nicht `scoped`, gilt wie bisher `true`. Bei `scoped` müssen `mayBook(e.account_id)` und bei Umbuchung zusätzlich `pair_account_id !== null && mayBook(pair_account_id)` gelten.
  - `components/entry-list.tsx`: Ist eine Buchung `reversible`, gilt aber `!mayReverse`, steht statt des Knopfs ein kurzer Text mit Hilfe-Link. Das gilt in der Tabelle und in der Karte und nur auf eigenen Kassen. Auf fremden Konten bleibt der Hinweis „nur lesen“ aus F3c-iii.
  - `reverse-dialog.tsx`: `reverse.pairScoped` entfällt samt Schlüssel in de/en. Der Dialog öffnet bei `scoped` nur noch für Paare aus zwei eigenen Kassen. `reverse.pair` bleibt für alle. Die 404-Meldung `not_found_pair` bleibt als letzte Absicherung, z. B. wenn sich die Rollen inzwischen geändert haben.
- **Fake-Server** (`test/fake-server.ts`): liefert `pair_account_id` nach derselben Regel. Mischform und lesen + buchen sehen das Feld immer, die reine Teilkasse nur bei eigenem Gegenkonto.
- **Hilfe:** neuer Abschnitt `## Umbuchung stornieren {#umbuchung}` in `docs/hilfe/{de,en}/finanzen-teilkasse.md`, je Seite höchstens 60 Zeilen. Die Sätze zur Umbuchung in `#buchen` und `#mit-lesen` verweisen dorthin. Der Anker kommt in `docs/hilfe/hilfe_test.go`.
- **Doku/Version:** README des Moduls nennt `pair_account_id` und den Stand F3c-iv. Den Satz zu Teilkassen in `docs/konzept-finanzen.md` nur anpassen, wenn er `transfer_pair_id` als einziges Paarfeld nennt. Manifest `2026.11.26` → `2026.11.27`. Keine Migration.

## Nicht im Umfang
Änderungen an Rechten, Routentabelle oder Storno-Regeln. Das Gegenkonto als Anzeige in der Buchungsliste (z. B. „an B1“). `finanzen.buchen` ohne `finanzen.lesen`. Abgabe an die Hauptkasse. Ein Browserablauf für die reine Teilkasse (Kai).

## Akzeptanzkriterien
1. Go-Test Store: Die Hälften einer Umbuchung K1→K2 tragen gegenseitig das andere Konto als `PairAccountID`. Eine normale Buchung hat `nil`. Die Storno-Hälften einer Umbuchung (neues Paar) und eine nachgebuchte Umbuchung (`late`) tragen ebenfalls das jeweils andere Konto. `VerifyChain` bleibt grün, und der Hash einer Buchung ist vorher und nachher gleich.
2. Go-Test API, tabellengetrieben über drei Gruppen: lesen + buchen, lesen + Teilkasse [K1] und reine Teilkasse [K1, K2]. Gebucht sind die Umbuchungen K1↔K2 und K1↔B1. `GET /api/entries?account_id=K1` und `GET /api/entries/{id}` liefern `pair_account_id`:
   - lesen + buchen und Mischform: immer gesetzt (K2 bzw. B1);
   - reine Teilkasse: K2 gesetzt, bei B1 `null`. Die ID von B1 kommt im Antworttext nirgends vor.
   - Die Storno-Antwort (`201`) der reinen Teilkasse für K1↔K2 trägt das Feld nur mit eigenen Konten. Storno von K1↔B1 ergibt weiter `404`. `TestPartialTable` bleibt unverändert grün.
3. Vitest `mayReverse`, tabellengetrieben: Ohne `scoped` ist es immer `true`. Bei `scoped` [K1, K2] gilt: normale Buchung auf K1 `true`, Umbuchung K1↔K2 `true`, K1↔B1 `false`, Umbuchung mit `pair_account_id: null` `false`, fehlendes `sub_cash` `false`.
4. Vitest Kassenbuch, Mischform und reine Teilkasse, je auf K1: Bei K1↔K2 steht „Stornieren“, und der Dialog zeigt keinen Teilkassen-Hinweis. Bei K1↔B1 gibt es keinen Knopf, dafür den Erklärungstext mit Link auf `/hilfe/finanzen-teilkasse#umbuchung`, in Tabelle und Karte. Mit lesen + buchen steht bei beiden „Stornieren“, keine Erklärung, unverändert.
5. Vitest Absicherung: Der Fake-Server antwortet auf das Storno von K1↔K2 mit `404`, z. B. nach einem Rollenwechsel. Der Dialog zeigt die Meldung `not_found_pair`. Der Schlüssel `reverse.pairScoped` ist aus de und en entfernt; der i18n-Test ist grün.
6. Browserprüfung `finanzen/teilkasse-lesen` erweitert:
   - Anna ordnet zusätzlich `U<slot>` der Abteilungskasse zu und bucht eine Umbuchung B1→`L<slot>`.
   - Lea bucht eine Umbuchung `L<slot>`→`U<slot>`.
   - Auf `L<slot>` hat die Umbuchung zu `U<slot>` „Stornieren“, die von B1 die Erklärung ohne Knopf.
   - Geprüft bei 360 px und Desktop, hell und dunkel: axe ohne Befund, keine Konsolenfehler.
   - Ist das zu aufwendig, nennt `build.md` den Grund, und AK 4 trägt den Fall allein.
7. Hilfe-Tests grün: Anker `umbuchung` in de und en, höchstens 60 Zeilen je Seite.
8. `./scripts/check` grün. Manifest `2026.11.27`, README mit `pair_account_id` und Stand F3c-iv.

## Sicherheit & Datenschutz
- Neu herausgegeben wird nur, was die Sitzung schon lesen darf. Die reine Teilkasse bekommt nie die ID eines Kontos außerhalb ihres Bereichs. Kein zusätzlicher Kern-Aufruf.
- Der Server bleibt die Grenze: Storno prüft weiter beide Hälften (404). Die Oberfläche blendet nur aus.
- Fail-closed: `null` oder fehlendes `sub_cash` heißt „kein Storno anbieten“.
- Keine personenbezogenen Daten: Konto-IDs gehören dem Verein. Nichts in Logs. `docs/datenschutz/finanzen.md` bleibt unverändert.

## Bedienung
Kein Assistent. Wer lesen + buchen hat, sieht keine Änderung. Statt eines toten Knopfs steht bei `scoped` ein einzeiliger Text an der Buchung mit kleinem Hilfe-Link. Auf 360 px steht er in der Karte unter den Angaben. Texte über i18n (de + en).
**Mensch-Prüfpunkt vor Merge, Wortlaut der Erklärung:**
- de: „Gegenbuchung auf einer Kasse, die du nicht führst – stornieren kann das der Kassenwart.“
- en: “The counter entry is on a cash box you don't keep – the treasurer can reverse it.”
- Link: „Warum?“ / “Why?”

## Vorbild
hitobito: Aktionen erscheinen nur, wo die Rolle sie ausführen darf. Die API gibt Verweise nur auf Objekte heraus, die die Rolle sehen darf.

## Später
- Gegenkonto in der Buchungsliste anzeigen („Umbuchung an K2“), wo `pair_account_id` gesetzt ist.
- `finanzen.buchen` ohne `finanzen.lesen`; Abgabe der Teilkasse an die Hauptkasse.

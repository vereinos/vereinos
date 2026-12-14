# Finanzen F8-iv: Abstimmung je Quelle auf der Prüfseite

## Ziel
Kassenprüfer sehen heute nicht, ob alles, was Spenden oder Beiträge für das Jahr gemeldet haben, in der Kasse angekommen und entschieden ist. Sie sehen auch nicht, ob Gebuchtes in der Quelle gar nicht mehr vorkommt. Danach gleicht die Prüfseite je angeschlossener Quelle die Eintrags-IDs des Jahres (`/ids`) mit dem Eingangskorb ab. Sie zeigt das Ergebnis in Gruppen und sagt nie „stimmt“, wenn Daten fehlen.

## Umfang
- **Keine Vertragsänderung:** `vos-ledger-ids.v1`, die Kern-Route `GET /api/v1/module/ledger/{module}/ids?year=&after=&limit=` (`core/internal/ledgerfwd`) und die Feeds von S7/B9 gibt es schon. `fakecore` kennt die Route auch. Die Kasse ruft sie bisher nur nicht auf.
- `modules/finanzen/internal/inbox/ids.go`: `Fetcher.YearIDs(ctx, src CoreSource, year)` holt die IDs seitenweise mit `limit=2000` (`vosconform.MaxLedgerIDsPage`). Es liest bis zur ersten kürzeren Seite, höchstens 50 Seiten. Jede Antwort wird wie in `client.go` geprüft: höchstens 256 KiB, `strict` und `ValidateLedgerIDs`. Zeitlimit je Seite ist `PageTimeout`. Ein `429` wird einmal nach `BusyWait` wiederholt.
- Zustände je Quelle: `complete`, `unavailable` (Fehler oder 5xx), `invalid` (502 oder Antwort passt nicht zum Vertrag), `missing` (404 oder nicht mehr in der Quellenliste), `busy` (429 zweimal), `too_many` (über 50 Seiten), `changed` (die `epoch` wechselt zwischen zwei Seiten, auch nach einem Neustart), `timeout` (Zeit des Abrufs vorbei).
- `inbox.Reconcile(ctx, year)`: Es holt `CoreSources` und fragt dann die angeschlossenen Quellen (`ledger_sources`) **nacheinander** ab. Das Gesamtbudget ist 20 s (`ManualBudget`), danach bekommen alle restlichen Quellen `timeout`. Es läuft immer nur ein Abgleich im Modul: ein Kanal, getrennt von `Fetcher.running`. Ein zweiter Aufruf wartet nicht, sondern bekommt `429 reconciliation_busy` mit `Retry-After: 5`. Logs nennen nur Quelle, Zustand, Anzahlen und Dauer, nie IDs, Beträge oder Texte.
- `modules/finanzen/internal/store/inboxreconcile.go` enthält zwei Teile. `ReconcileRows(ctx, source, year)` liest Zeilen von `ledger_inbox` (`substr(date,1,4)=year`) sowie `cursor` und `epoch` der Quelle in einer Lese-Transaktion. Die Funktion `Reconcile(rows, cursor, epoch, ids, idsEpoch)` ist rein und ordnet je `(id, rev)` zu:
  - **In beiden:** `booked` (BOOKED), `matched` (MATCHED), `ignored_cutoff` (IGNORED/`before_cutoff`), `ignored` (IGNORED mit anderem Grund), `open` (NEW), `superseded` (SUPERSEDED).
  - **Nur in der Kasse:** `gone`, „in der Quelle nicht mehr vorhanden“.
  - **Nur in der Quelle:** `not_fetched`, wenn die `epoch` gleich ist und `seq > cursor`, oder wenn die `epoch` anders ist (Quelle zurückgespielt, die nächste Abholung liest neu). Sonst ist es `missing_in_cash`, „fehlt in der Kasse“.
  - Je Gruppe gibt es `count`. Für die Kasse-Gruppen gibt es außerdem `in_cents`/`out_cents`. `not_fetched` und `missing_in_cash` haben nur die Anzahl.
  - Listen: `gone_items` (`n`, Tag, Art, Richtung, Betrag, Zustand) und `missing_items` (`id`, `rev`) als `AuditList`, höchstens `MaxAuditList` Einträge, mit `truncated`.
- Gesamturteil `verdict`, absteigend:
  - `no_sources`: nichts angeschlossen.
  - `deviations`: irgendwo `gone` oder `missing_in_cash` größer 0.
  - `incomplete`: eine Quelle ist nicht `complete`.
  - `pending`: `open` oder `not_fetched` größer 0.
  - `ok`: nur wenn nichts davon zutrifft.
- `modules/finanzen/internal/api/auditreconcile.go`: `GET /api/years/{year}/audit/reconciliation` mit `allRights: [finanzen.lesen, finanzen.pruefen]`, nicht `partial`. Antwort: `{year, checked_at, verdict, sources:[{module, name, kinds, cutoff_on, state, groups, gone_items, missing_items}]}`. Ein unbekanntes Jahr gibt `404`. Ist der Kern-Client nicht eingerichtet, sind alle Quellen `unavailable`.
- Oberfläche: neue Komponente `web/finanzen/src/pages/audit-reconciliation.tsx`, eingebunden in `YearView` von `audit.tsx` als eigener Abschnitt „Abstimmung mit den Quellen“ (`#abstimmung`). Sie wird getrennt nachgeladen und blockiert die Prüfseite nicht. Dazu kommen Typen und `test/fake-server.ts` sowie die Locales de/en.
- Testkern `core/cmd/vos-testcore/ledger.go`: nur ein Handler `ledgerIDs` und eine Route. `spenden` liefert genau die IDs des Feeds im Jahr. `ehrenamt` liefert zusätzlich eine erfundene ID mit `seq` ≤ head, also „fehlt in der Kasse“. `beitraege` antwortet `503`, jede andere Quelle `404`.
- Doku: Hilfe `docs/hilfe/{de,en}/finanzen-pruefung.md` mit Abschnitt `{#abstimmung}`, höchstens 60 Zeilen; bei Bedarf werden bestehende Sätze gekürzt. Außerdem `docs/finanzen-verfahren.md` Abschnitt 13 und 17 sowie `modules/finanzen/README.md`. `module.json` bekommt **2026.11.64**. Keine Migration, kein neues Recht.

## Nicht im Umfang
Prüfbericht und Prüfvermerk bleiben unverändert und byte-gleich (→ F8-iv-b). Die Abstimmung geht nicht in `facts_sha256` ein. Es gibt keine Speicherung des Ergebnisses, keine Abstimmung über Summen und keine Aktion aus der Abstimmung heraus (buchen, neu abholen). Nicht angeschlossene Quellen werden nicht abgefragt.

## Akzeptanzkriterien
1. Go, tabellengetrieben (`store/inboxreconcile_test.go`): `Reconcile` ordnet jede Gruppe richtig zu. Getestet werden jeder Zustand, `before_cutoff` getrennt von anderen Gründen, `gone`, `not_fetched` (`seq > cursor`), `missing_in_cash` (`seq ≤ cursor`), eine andere `epoch` (dann alles `not_fetched`) und Zeilen eines anderen Jahres oder einer anderen Quelle (fließen nicht ein). Die Summen werden je Richtung nur aus Kasse-Zeilen gebildet.
2. Go (`inbox/ids_test.go`, mit fakecore): Mehrere Seiten werden bis zur kürzeren Seite gelesen. 404, 502, 503 und eine Antwort gegen den Vertrag (fremdes `module`, falsches `year`, unbekanntes Feld) ergeben `missing`, `invalid` bzw. `unavailable`. Zweimal `429` ergibt `busy`. Ein Wechsel der `epoch` ergibt `changed`, mehr als 50 Seiten `too_many`. Die Log-Ausgabe enthält keine ID und keinen Betrag.
3. Go: Bei einem kleinen eingespeisten Budget und einer aufgehaltenen ersten Quelle bekommen alle folgenden Quellen `timeout`. Die Antwort kommt vor dem Budget plus `PageTimeout`.
4. Go, tabellengetrieben: `verdict` ist nie `ok`, sobald eine Quelle nicht `complete` ist oder `open`, `not_fetched`, `gone` bzw. `missing_in_cash` größer 0 ist. Ohne angeschlossene Quelle ist es `no_sources` mit `sources: []`.
5. Go (`api/auditreconcile_test.go`): Ohne Sitzung kommt `401`. Mit nur `finanzen.pruefen`, nur `finanzen.lesen` oder nur `finanzen.teilkasse` kommt `403`. Ein unbekanntes Jahr gibt `404`. Ein zweiter gleichzeitiger Aufruf bekommt `429 reconciliation_busy`. Der Erfolgsfall liefert `200` in der Form aus „Umfang“.
6. Go: `GET /api/years/{y}/audit` (inkl. `facts_sha256`) und die Prüfberichte bleiben byte-gleich zu vorher, die Goldens in `printout/testdata` sind unverändert.
7. Go: Der Testkern liefert `/ids` wie beschrieben. Ein Test prüft jede Antwort mit `vosconform.ValidateLedgerIDs` und mit dem Feed der Quelle (`spenden`: dieselben `(id, rev)` des Jahres).
8. vitest (`audit-reconciliation.test.tsx`), Teil 1: Für jedes `verdict` erscheint der passende Satz. Bei `ok` steht nur dann „Kasse und Quellen passen zusammen“. Je Quelle werden Name, Zustand in Worten, die Gruppen mit Anzahl und Beträgen und der Stichtag gezeigt. `gone_items` verlinken auf `/inbox/{n}`, `missing_items` zeigen ID und Stand.
9. vitest, Teil 2: Während des Ladens wird ein Ladezustand gezeigt. Bei einem Fehler und bei `429` steht ein Satz mit dem Knopf „Erneut abgleichen“. Bei `403` steht der Hinweis „Für die Abstimmung braucht es zusätzlich das Recht Lesen“. `i18n.test` ist grün (de und en).
10. E2E `web/e2e/flows/finanzen/pruefung.spec.ts`: Der Abschnitt `#abstimmung` zeigt `beitraege` als „nicht erreichbar“ und bei `ehrenamt` „fehlt in der Kasse: 1“. Das Urteil ist nicht „passen zusammen“. Geprüft wird bei 360 px und auf dem Desktop, hell und dunkel, ohne Befund von axe, CSP oder Konsole, ohne `route.fetch`.
11. `./scripts/check` ist grün, `hilfe_test.go` ebenso (Anker `#abstimmung`, höchstens 60 Zeilen), `module validate` ebenso.

## Sicherheit & Datenschutz
- Die Route braucht `finanzen.lesen` **und** `finanzen.pruefen`. Alles, was die Kasse zeigt (Tag, Art, Betrag, Zustand), sieht man mit `lesen` schon heute in `GET /api/inbox`. Aus der Quelle kommen nur zufällige IDs mit `rev`, ohne Inhalt. Damit gibt es keine neue Sichtbarkeit. Der Rollenvorschlag `kassenpruefer` hat beide Rechte.
- Es wird nichts gespeichert: keine neue Datenart, keine Löschfrist und keine Einträge in `audit_log`. Die Abrufe zählt der Kern ohne Inhalt.
- Modulgrenze: Die Kasse spricht nur über den Kern (Basic des Modul-Clients). Jede Antwort wird erneut geprüft und keinem Hinweis vertraut.
- Kosten: Die Abfrage läuft nur auf Abruf. Es läuft immer nur ein Abgleich, mit höchstens 50 Seiten je Quelle und 20 s gesamt.

## Bedienung
- Es gibt keinen Assistenten. Der Abschnitt ist wie `FactSection` gebaut: Material-3-Tokens, der Zustand in Zeichen und Wort, Umbruch bei 360 px.
- Die Gruppen sind eine Liste mit Bezeichnung, Anzahl und Betrag. „Erneut abgleichen“ ist ein Textknopf, „Stand: <Uhrzeit>“ steht darunter.
- Wortwahl:
  - Gruppen: „gebucht“, „verknüpft“, „ignoriert (vor dem Stichtag)“, „ignoriert (anderer Grund)“, „noch offen“, „überholt“ (es gibt einen neueren Stand), „in der Quelle nicht mehr vorhanden“, „noch nicht abgeholt“, „fehlt in der Kasse“.
  - Zustände: „nicht erreichbar“, „Antwort unbrauchbar“, „nicht mehr vorhanden“, „ausgelastet“, „zu viele Einträge“, „hat sich während des Abgleichs geändert“, „Zeit abgelaufen“.
  - Nicht verwendet werden „Kern“, „Cursor“, „Fassung“, „Epoch“ und „Feed“; stattdessen heißt es „System“ und „Stand“.
- Hilfe: Abschnitt `#abstimmung` als eigene, getrennte Absätze. Der Link „Hilfe“ steht als Wort, nie als Symbol allein in einer Zeile.

## Vorbild
OpenJVerein und hitobito gleichen Nebenbücher über Belegschlüssel ab, nicht über Summen. Das übernehmen wir: Abgleich über IDs und Revision, so wie es Review A6 im Konzept festgelegt hat.

## Entscheidungen (nachträglich prüfen)
- **Live statt gespeichert.** Die Abstimmung hängt an fremden Modulen. Sie wird nicht in `facts_sha256` aufgenommen, damit ein Prüfentwurf nicht durch eine gestörte Quelle „veraltet“.
- **`lesen` und `pruefen` zusammen**, statt `pruefen` allein. So entsteht keine neue Sichtbarkeit, und es braucht keine Freigabe.
- **`open` und `not_fetched` ergeben `pending`, nicht `ok`.** Das folgt der Lehre aus F8-v: Nie Zustimmung zeigen, wenn noch etwas fehlt.
- `superseded` wird als eigene Gruppe gezeigt, damit alle IDs der Quelle genau einer Gruppe angehören. Die Summe der Gruppen ist gleich der Zahl der IDs plus `gone`.
- **Ein Aufruf zur Zeit**, ein zweiter bekommt `429`. Ein Zwischenspeicher wäre ein weiterer Zustand, den man pflegen müsste.
- Die erfundene Abweichung im Testkern liegt bei `ehrenamt`. Diese Quelle bucht kein E2E-Projekt, also stört sie keinen geteilten Slot.

## Später
- [ ] Finanzen F8-iv-b: Abstimmung im Prüfbericht und beim Prüfvermerk.
  - Beim Anlegen des Entwurfs wird der Stand je Quelle als Prüfwert festgehalten: Zustand, Anzahlen und Summen je Gruppe sowie SHA-256 über die sortierten `(id, rev, Gruppe)`. Dafür braucht es Migration 0026 (`audit_reconciliations`, Frist wie `audits`).
  - Der Prüfbericht bekommt einen Abschnitt je Quelle. Ohne angeschlossene Quelle bleibt er byte-gleich.
  - Nach F8-iv (≤ 12 AK)
- [ ] Finanzen F8-iv-c: Aus der Abstimmung heraus die Quelle neu abholen (`finanzen.buchen`) und die Liste „fehlt in der Kasse“ als CSV herunterladen – nach F8-iv (≤ 8 AK)

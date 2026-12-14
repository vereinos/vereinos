# Finanzen F8-v: Prüfliste des Jahresabschlusses prüft den Eingangskorb

## Ziel
Wer ein Jahr abschließt, sieht heute nicht, ob im Eingangskorb noch Vorschläge oder Konflikte aus diesem Jahr warten. Bucht man sie erst danach, fehlen sie im Endbestand und landen nur noch als Korrektur im Folgejahr. Danach hat die Prüfliste den Punkt „Keine offenen Einträge im Eingangskorb aus dem Jahr“ (Konzept 5.11), mit der Anzahl und einem Link zum Eingangskorb.

## Umfang
- `modules/finanzen/internal/store/closing.go`: neuer Schlüssel `CheckInboxClear = "inbox_clear"`. Er wird in `closingCheck` hinter `no_drafts` und vor `carry_possible` angehängt. Er zählt Zeilen aus `ledger_inbox` mit `substr(date,1,4) = year` und entweder `state = 'NEW'` oder einem offenen Konflikt (`conflict_at IS NOT NULL AND conflict_decided_at IS NULL`, wie in `InboxSummary`). `IDs` sind die internen Nummern (`n`) dieser Einträge, sortiert und ohne Doppelte. `Accounts` bleibt leer. `OK` gilt, wenn die Liste leer ist.
- Was nicht zählt: Einträge vor dem Stichtag (sie sind `IGNORED/before_cutoff`), `BOOKED`, `MATCHED`, `IGNORED` und `SUPERSEDED`. Ebenso Einträge mit einem Tag in einem anderen Jahr.
- Der Punkt ist eine **Sperre**, wie jeder andere Punkt: `failed()` → `409 checklist_failed`. Die IDs gehen in `checklist_sha256` ein. Wird ein Eintrag zwischen dem Laden der Seite und dem Klick neu, kommt also `checklist_changed`.
- `web/finanzen/src/pages/closing.tsx` (`CheckCard`): Fall `inbox_clear`. Ist der Punkt nicht erfüllt, steht dort der Satz mit der Anzahl (`ids.length`, i18n-Plural) und ein `ToLink` „Zum Eingangskorb“ auf `/inbox`. Gilt `allOk`, gibt es keine Ausnahme.
- `web/finanzen/src/locales/{de,en}.json`: `closing.check.inbox_clear.{title,fail_one,fail_other,action}`. Deutsch: „Keine offenen Einträge im Eingangskorb aus dem Jahr“ und „Im Eingangskorb warten noch {{count}} Einträge aus {{year}} auf eine Entscheidung. Buche, verknüpfe oder ignoriere sie.“
- `web/finanzen/src/test/fake-server.ts` und `types.ts` bekommen den neuen Schlüssel.
- Hilfe `docs/hilfe/{de,en}/finanzen-abschluss.md`: ein neuer Spiegelpunkt unter `#pruefliste`. Die Seite bleibt bei höchstens 60 Zeilen. Wird es knapp, wird ein bestehender Satz gekürzt.
- `docs/finanzen-verfahren.md` (Abschnitt zum Abschluss) und `modules/finanzen/README.md`: der Punkt wird ergänzt. `module.json` bekommt die Version **2026.11.61**.
- Keine Migration, kein neues Recht, kein neuer Endpunkt.

## Nicht im Umfang
- Ein eigener Prüfpunkt oder Hinweis für gestörte oder nicht angeschlossene Quellen.
- Unterschiede zwischen „muss“ und „sollte“ in der Prüfliste.
- Sammelaktionen im Eingangskorb.
- Ein Filter „nur Jahr X“ in der Liste des Eingangskorbs.

## Akzeptanzkriterien
1. Go, tabellengetrieben in `store/closing_test.go`: Für das Jahr Y sperren ein `NEW`-Eintrag mit Tag in Y und ein offener Konflikt mit Tag in Y (`OK=false`, IDs genau diese beiden). Kein Fall sperrt bei `NEW` mit Tag in Y+1, `IGNORED/before_cutoff` in Y, `BOOKED`, `MATCHED`, `SUPERSEDED` und einem entschiedenen Konflikt. Ohne Quellen ist der Punkt `OK=true`.
2. Go (`api/closing_test.go`): `POST /api/years/{Y}/close` mit offenem `NEW` aus Y antwortet `409 checklist_failed`, und `inbox_clear` steht in den Schlüsseln. Nach „Ignorieren“ (`POST /api/inbox/{n}/ignore`) und neuem `GET …/closing` gelingt der Abschluss.
3. Go: Ein neuer `NEW`-Eintrag aus Y ändert `checklist_sha256`. Ein Abschluss mit dem alten Hash antwortet `checklist_changed`.
4. vitest (`closing.test.tsx`): Ist der Punkt nicht erfüllt, zeigt die Karte Titel, „nicht erfüllt“, den Satz mit der Anzahl (Einzahl und Mehrzahl) und den Link auf `/inbox`. „Jahr … abschließen“ ist gesperrt, und der Grund steht neben dem Knopf. Ist der Punkt erfüllt, zeigt die Karte nur „erfüllt“. `i18n.test` ist grün, also gibt es alle Schlüssel in de und en.
5. E2E `web/e2e/flows/finanzen-vorjahr/abschluss.spec.ts` („Abschluss bereit“, Y-1): Die Karte `[data-check="inbox_clear"]` steht als erfüllt da, bei 360 px und auf dem Desktop, hell und dunkel, ohne Befund von axe oder CSP. Den roten Zustand prüfen nur AK 1–4. Begründung: Die erfundenen Feeds des Testkerns liefern Einträge im laufenden Jahr und einen vor dem Stichtag, aber keinen offenen aus Y-1. Ein offener Eintrag in Y-1 würde „Abschluss bereit“ für alle Projekte sperren, die sich die Datenbank teilen. Die Sperre `finanzen-inbox` wird nicht gebraucht.
6. `./scripts/check` ist grün. `hilfe_test.go` ist grün (Anker `#pruefliste`, höchstens 60 Zeilen).

## Sicherheit & Datenschutz
- Für `GET /api/years/{y}/closing` braucht man `finanzen.lesen`, für `GET /api/inbox` ebenso. Wer die Prüfliste sieht, darf also auch den Korb lesen. Trotzdem liefert die Prüfliste nur Nummern, keine Texte, Beträge oder Gegenüber.
- `finanzen.teilkasse` allein sieht den Abschluss nicht (die Route ist nicht `partial`). Daran ändert sich nichts.
- Keine neue Datenart, keine neue Löschfrist, keine personenbezogenen Daten in Logs.
- Der Abschlusssatz (`year_closings`) speichert wie bisher nur `checklist_sha256`.

## Bedienung
Kein Assistent. Die Karte ist gebaut wie die anderen Karten: Material-3-Tokens, Zeichen und Wort für den Zustand, Umbruch bei 360 px, alle Texte über i18n. Die Sprache ist einfach: „Eingangskorb“, „Einträge“, „entscheiden“, ohne Fachwörter wie „Feed“ oder „Kern“.

## Vorbild
OpenJVerein und hitobito sperren den Abschluss ebenfalls, solange etwas offen ist. Wir übernehmen das Muster unserer eigenen Prüfliste (`no_drafts`): Zahl, Link und Sperre.

## Entscheidungen (nachträglich prüfen)
- **Sperre statt Hinweis.** Die bestehende Prüfliste kennt nur Sperren, ein „sollte“ gibt es nicht. Konzept 5.11 nennt den Punkt in derselben Reihe wie „keine Entwürfe“, und der sperrt. Ein offener Vorschlag aus dem Jahr fehlt im Endbestand, und dieser Bestand wird danach unveränderbar übernommen. Den Weg heraus gibt es schon: buchen, verknüpfen oder ignorieren mit Grund. Damit blockiert der Punkt nie dauerhaft.
- **„Des Jahres“** richtet sich nach dem `date` des Eintrags in der Quelle (wie `summary?year=`). Der Buchungstag zählt nicht.
- **Gestörte oder nicht angeschlossene Quellen** erzeugen keinen Punkt und keinen Hinweis. Die Prüfliste bewertet, was im Korb liegt. Störungen zeigen schon die Seite des Eingangskorbs und die Hinweiszeile in der Übersicht. Eine Sperre wegen einer gestörten Quelle würde den Abschluss von fremden Modulen abhängig machen (Stabilität).
- Druck und Nachweis des Abschlusses zeigen die Prüfliste nicht. Sie bekommen deshalb auch diesen Punkt nicht.
- Eine Vier-Augen-Freigabe `CLOSE_YEAR`, die beim Update noch offen ist, scheitert danach mit `checklist_changed`, weil der Hash jetzt einen Punkt mehr enthält. Dann muss der Abschluss neu beantragt werden. Wie bei jeder Änderung der Prüfliste wird das nicht eigens migriert. Eine Zeile dazu kommt in die Änderungsnotiz.
- Der Link führt auf `/inbox` ohne Jahresfilter.

## Später
- Ein Hinweis „Quelle X ist seit … gestört“ in der Prüfliste, ohne zu sperren. Das braucht „sollte“-Punkte.
- Ein Jahresfilter in der Liste des Eingangskorbs und ein Link mit `year=`.
- Die Abstimmung über IDs im Prüfbericht (F8, Prüfseite).

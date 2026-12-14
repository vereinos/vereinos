## Runde 1
Status: FERTIG
Commits: 9fd9968e finanzen: closing checklist checks the ledger inbox (F8-v)
(vorher `git merge main --no-edit`: bereits aktuell, main 08cc87a7, finanzen 2026.11.58)

Geändert:
- `modules/finanzen/internal/store/closing.go`: Schlüssel `CheckInboxClear = "inbox_clear"` zwischen `no_drafts` und `carry_possible`; `openInbox` zählt `ledger_inbox` mit `substr(date,1,4) = Jahr` und (`state = 'NEW'` oder offener Konflikt wie `InboxSummary`), IDs = `n`, über `item()` sortiert/ohne Doppelte, `Accounts` leer.
- `modules/finanzen/internal/store/closing_test.go`: Tabellentest `TestClosingInbox` (AK 1), `TestClosingInboxDigest` (AK 3), `TestClosingInboxOldApproval` (Vier-Augen-Freigabe mit altem Prüfwert); bestehender Tabellentest `TestYearChecklist…` (Schlüsselliste) um `inbox_clear` ergänzt.
- `modules/finanzen/internal/api/closing_test.go`: `TestCloseInboxOpen` (AK 2: 409 `checklist_failed` mit `["inbox_clear"]`, nach Ignorieren und neuem GET gelingt der Abschluss).
- `web/finanzen/src/pages/closing.tsx`: `CheckCard` Fall `inbox_clear` (Satz mit Plural über `ids.length`, `ToLink` „Zum Eingangskorb“ auf `/inbox`); beim Fehler `checklist_failed` mit `inbox_clear` ein Zusatzsatz, was zu tun ist.
- `web/finanzen/src/components/states.tsx`: `ChangeError` nimmt optional `children` (Hinweis im selben `role="alert"`).
- `web/finanzen/src/types.ts`, `test/fake-server.ts`: neuer Schlüssel; im Fake liefert `failing.inbox_clear` die IDs statt Konten.
- `web/finanzen/src/locales/{de,en}.json`: `closing.check.inbox_clear.{title,fail_one,fail_other,action,closeFailed}`.
- `web/finanzen/src/closing.test.tsx`: Tabelle aller Punkte um `inbox_clear` (Mehrzahl, Link), eigener Test Einzahl + gesperrter Knopf mit Grund, Test „erfüllt“ ohne Satz/Link, Test Fehlertext, Text-Existenztest mit `fail_one`/`fail_other`/`action`.
- `web/e2e/flows/finanzen-vorjahr/years.ts` (`CHECKS` + `inbox_clear`, damit auch der Aufbau Y-2/Y-1 den Punkt erfüllt sieht), `abschluss.spec.ts` („Abschluss bereit“: Karte erfüllt, ohne Link, eigener `vos.check`).
- `docs/hilfe/{de,en}/finanzen-abschluss.md`: Spiegelpunkt unter `#pruefliste`; dafür den Einzelabsatz „Darunter zeigt **Was der Abschluss tut** …“ in die bestehende Aufzählung der drei Teile (Zeile 9) verschoben – kein Absatz zusammengezogen, Seite 59 Zeilen.
- `docs/finanzen-verfahren.md` (Tabelle Abschnitt 12, Satz zu Kennungen, Zeile im Änderungsverzeichnis 2026.11.59), `docs/datenschutz/finanzen.md` (R4-j), `docs/browserpruefung.md` (acht→neun Punkte, Beschreibung „Abschluss bereit“), `modules/finanzen/README.md` (Kopf, `checks`-Liste, Notiz „Nach dem Update auf 2026.11.59“ unter `POST /api/years/{year}/close`), `module.json` 2026.11.59.

Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, `# skipped 0`).
- `./scripts/browsercheck --module finanzen` auf 9fd9968e – Exit 0, 96/96 grün, 207 Tests, Vorjahr-Durchgang grün (`.cache/browsercheck/20261201T135507Z`).
- Foto der Prüfliste mit dem neuen Punkt (relativ zu WT):
  - mobile-hell: `.cache/browsercheck/20261201T135507Z/vorjahr/screenshots/finanzen-vorjahr/abschluss/mobile-hell/abschluss-bereit/03-prufliste-2025-eingangskorb-erfullt.png`
  - mobile-dunkel: `.cache/browsercheck/20261201T135507Z/vorjahr/screenshots/finanzen-vorjahr/abschluss/mobile-dunkel/abschluss-bereit/03-prufliste-2025-eingangskorb-erfullt.png`

Review-Punkte: – (Runde 1)

Entscheidungen der Spec (festgelegt, zur Nachprüfung):
- Sperre statt Hinweis: `inbox_clear` sperrt wie jeder Punkt (`409 checklist_failed`), keine Ausnahme in `allOk`.
- „Des Jahres“ = `date` des Eintrags in der Quelle, nicht der Buchungstag.
- Gestörte/nicht angeschlossene Quellen erzeugen keinen Punkt und keinen Hinweis (ohne Quelle `OK=true`, getestet).
- Druck und Nachweis bekommen den Punkt nicht.
- Offene `CLOSE_YEAR`-Freigabe scheitert nach dem Update mit `checklist_changed`; keine Migration, nur Notiz im README und im Änderungsverzeichnis.
- Link auf `/inbox` ohne Jahresfilter (Spec: „Der Link führt auf `/inbox` ohne Jahresfilter“, obwohl die Korb-Seite `year=` kennt – Spec-Entscheidung gefolgt).
- Keine Migration, kein neues Recht, kein neuer Endpunkt.
- Version 2026.11.59 statt der in der Spec genannten 2026.11.61 (Vorgabe des Auftrags: dieser Job mergt voraussichtlich vor F8-ii-b, das dann .60 wird).

Hinweise für Reviewer:
- AK 3 wörtlich („neuer `NEW`-Eintrag … Abschluss mit altem Hash antwortet `checklist_changed`“) ist mit der bestehenden Reihenfolge in `checkClose` nicht erreichbar: `failed()` wird vor dem Hash-Vergleich geprüft, ein neuer offener Eintrag ergibt also `checklist_failed` (`inbox_clear`). `TestClosingInboxDigest` prüft deshalb: neuer Eintrag ändert `checklist_sha256`; Abschluss mit dem vorher gesehenen Hash → `checklist_failed`; nach Ignorieren ist der Hash wieder der alte, und ein Abschluss mit dem Hash, den man sah, während der Eintrag wartete → `checklist_changed`; mit dem aktuellen Hash gelingt er. `checklist_changed` durch den neuen Punkt selbst tritt bei Freigaben aus der Zeit vor dem Update auf (`TestClosingInboxOldApproval`: Freigabe mit dem Hash einer Prüfliste ohne `inbox_clear` über `insertApproval` angelegt, Bestätigen → `ErrChecklistChanged`, bleibt PENDING, neu beantragt geht durch).
- F8-ii-b („Ignorieren zurücknehmen“): Zählung ohne Sonderfall nach `state = 'NEW'`; Fall „new again after an ignore“ im Tabellentest setzt eine ignorierte Zeile per SQL zurück auf NEW und erwartet, dass sie zählt.
- Bewusst angepasste bestehende Tests: der Tabellentest der Prüfliste in `store/closing_test.go` (Schlüsselliste um `inbox_clear`, weil die Reihenfolge exakt geprüft wird), in `closing.test.tsx` der Text-Existenztest (Pluralschlüssel statt `fail`) und die Tabelle „a failed %s“ (IDs statt Konten für `inbox_clear`), E2E `CHECKS` (neun Punkte). Golden-Dateien mit Prüfwerten gibt es nicht; feste Hashes werden nirgends verglichen.
- IDs sind Strings und werden wie alle `ids` lexikographisch sortiert (`"10"` vor `"9"`).
- Konflikt zählt auch an einer `BOOKED`-Zeile, solange er offen ist (wie `InboxSummary`).

## Runde 2
Status: FERTIG
Commits:
- 5304327a Merge branch 'main' into factory/finanzen-f8-v-abschluss-pruefliste-4ef7 (main 52660a4c mit F8-ii-b, finanzen 2026.11.60; Konflikte in `module.json`, README-Kopf und Änderungsverzeichnis gelöst, beide Zeilen erhalten, diese Version 2026.11.61, .59 bleibt unbenutzt)
- 59d8d810 finanzen: inbox point links to the year, notes disturbed sources

Geändert:
- `modules/finanzen/internal/store/closing.go`: `YearChecklist` bekommt `inbox` (`new`: Nummern im Zustand `NEW`, `conflicts`: offene Konflikte in jedem Zustand; zusammen genau `ids` von `inbox_clear`) und `disturbed_sources` (Modul-IDs mit `failures > 0` oder `last_error`, nur aus `ledger_sources`). Beide liegen außerhalb von `ClosingCheck`, gehen also nicht in `checklist_sha256` ein und nicht in `failed()`. `openInbox` liefert die Aufteilung mit.
- `store/closing_test.go`: `TestClosingInboxSplit` (Aufteilung = Listen `InboxEntries` mit `state=NEW&year` bzw. `conflict=true&year`; ignorieren → zählt nicht, `ReopenInbox` → zählt wieder), `TestClosingInboxCutoff` (`ChangeCutoff` macht eine Zeile `IGNORED/before_cutoff` → zählt nicht; früherer Stichtag → zählt wieder), `TestClosingDisturbedSource` (gestörte Quelle: genannt, Prüfwert gleich, Punkt erfüllt, eine vorher beantragte `CLOSE_YEAR`-Freigabe lässt sich bestätigen).
- `api/closing_test.go`: `TestCloseInboxOpen` prüft `inbox.new`, und nach einem gescheiterten Abholen (503) `disturbed_sources = ["beitraege"]`, gleicher Prüfwert, Abschluss gelingt.
- `web/finanzen/src/pages/closing.tsx`: Karte `inbox_clear` mit Links „N Vorschläge aus Y ansehen“ → `/inbox?year=Y` und „N Konflikte aus Y ansehen“ → `/inbox?state=all&year=Y&conflict=true` (je nur, wenn es welche gibt), Satz zum Ignorieren mit Grund / Konflikt zuerst, Hilfelink mit Text „Hilfe zum Entscheiden im Eingangskorb“ auf `finanzen-eingangskorb-entscheiden#jahresabschluss`; Hinweis „Quelle … ist gestört – hole vor dem Abschluss erst ab, sonst können Einträge aus Y fehlen.“ mit Link „Zum Eingangskorb“, auch bei erfülltem Punkt, sperrt den Knopf nicht.
- `types.ts`, `test/fake-server.ts`: neue Felder.
- `locales/{de,en}.json`: `actionNew_*`, `actionConflicts_*`, `hint`, `help`, `disturbed_*`; `closeFailed` „mit Grund ignorieren“.
- `closing.test.tsx`: Remedy-Tabelle und Einzahl auf neue Links; Test „Anzahl am Punkt = Zeilen hinter den Links“ (mit `InboxFake`: NEW, NEW+Konflikt, gebucht+Konflikt, ignoriert, entschiedener Konflikt, andere Jahre; je Link die Zeilen = Zahl im Linktext, Vereinigung = gezählte Nummern); Test Hinweis gestörte Quelle (Einzahl/Mehrzahl, Knopf frei); Hilfetest (Anker, Ausweg, „prüft nur, was schon abgeholt ist“, ≤ 60 Zeilen, kein „Kern“); Textschlüssel de/en.
- Hilfe `docs/hilfe/{de,en}/finanzen-abschluss.md` (Punkt `inbox_clear` umformuliert, gleiche Zeilenzahl 59) und `finanzen-eingangskorb-entscheiden.md` (neuer Abschnitt „Vor dem Jahresabschluss“ `{#jahresabschluss}`, 58 Zeilen).
- `docs/finanzen-verfahren.md` Abschnitt 12 Zeile `inbox_clear` (prüft nur Abgeholtes, `disturbed_sources` nicht sperrend, nicht im Prüfwert) und Änderungsverzeichnis 2026.11.61; `modules/finanzen/README.md` (Kopf, `GET …/closing` mit `inbox`/`disturbed_sources`, Notiz „Nach dem Update auf 2026.11.61“ zuerst in Alltagssprache).

Prüfungen:
- `./scripts/check` auf 59d8d810 – grün („✓ all checks passed“, `# skipped 0`).
- `./scripts/browsercheck --module finanzen` auf 59d8d810 – Exit 0, 96/96 grün, 207 Tests, Vorjahr-Durchgang grün (`.cache/browsercheck/20261201T143751Z`).
- Fotos (relativ zu WT), Punkt erfüllt:
  - mobile-hell: `.cache/browsercheck/20261201T143751Z/vorjahr/screenshots/finanzen-vorjahr/abschluss/mobile-hell/abschluss-bereit/03-prufliste-2025-eingangskorb-erfullt.png`
  - mobile-dunkel: `.cache/browsercheck/20261201T143751Z/vorjahr/screenshots/finanzen-vorjahr/abschluss/mobile-dunkel/abschluss-bereit/03-prufliste-2025-eingangskorb-erfullt.png`
- Kein Foto „Quelle gestört“: Im Vorjahr-Ablauf ist keine Quelle angeschlossen (`beitraege` nicht). Anschließen und ein gescheitertes Abholen würden den Zustand der späteren Schritte ändern (Hinweis „Im Eingangskorb wartet etwas“ auf Übersicht/Kassenbuch, Abholen braucht einen Feed), deshalb nur vitest und Go-Tests.

Review-Punkte:
- UX 1 (Link aufs Jahr): behoben. `/inbox?year=Y` zeigt nur `NEW` und damit keine offenen Konflikte an gebuchten Zeilen; deshalb zwei Links (Vorschläge, Konflikte) mit den Zahlen aus `inbox.new`/`inbox.conflicts`. Eine NEW-Zeile mit offenem Konflikt steht in beiden Listen, die Vereinigung ist genau die gezählte Menge (vitest + Go-Test gegen `InboxEntries`).
- UX 2 (Ignorieren mit Grund erlaubt, Konflikt zuerst): behoben an der Karte (de/en), in `closeFailed`, in `#pruefliste` und im neuen Abschnitt `#jahresabschluss`; Zurücknehmen (ein Jahr) erwähnt.
- UX 3 (Anzahl ohne Aufteilung): behoben über die zwei Links mit eigenen Zahlen.
- UX 4 (Hilfelink am Punkt): behoben, Link mit Text, nicht nur Symbol.
- UX 6 / Orchestrator (Notiz „Nach dem Update“): behoben, beginnt mit „Eine Freigabe für einen Jahresabschluss, die beim Update noch wartet, muss neu beantragt werden“, technische Erklärung danach.
- Security 1 (Punkt prüft nur Abgeholtes): behoben in Hilfe de/en, Abschnitt 12, plus Hinweis bei gestörter Quelle (Orchestrator-Entscheidung), nicht sperrend, nicht im Prüfwert (getestet).
- Code 3 (`count` nur für `inbox_clear`): nicht übernommen, optional laut Review; Sonderfall bleibt knapp lesbar.
- Übrige „niedrig“ (Code 1, 2; UI 1–4; UX 5): ohne Handlungsbedarf laut Review.

Hinweise für Reviewer:
- `inbox` und `disturbed_sources` hängen an `YearChecklist`, nicht an `ClosingCheck`; `digest()` serialisiert nur `ClosingCheck`. `TestClosingDisturbedSource` und der API-Test belegen gleichen Prüfwert.
- `disturbed_sources` nennt nur Modul-IDs, ohne Abfrage beim System (die Kartenseite kennt die Anzeigenamen nicht, deshalb die ID).
- Nach dem Merge geprüft: zurückgenommenes Ignorieren zählt wieder (`ReopenInbox`), `IGNORED/before_cutoff` nach geändertem Stichtag zählt nicht (`ChangeCutoff`), beide mit den echten Funktionen.

## Runde 3
Status: FERTIG
Commits: d6bdbfa7 finanzen: name disturbed sources at the closing check by display name
Geändert:
- `web/finanzen/src/lib/inbox.ts` – neue Hilfsfunktion `knownSourceNames(modules, lang, t)`: Anzeigenamen aus den Übersetzungen, als Aufzählung mit `Intl.ListFormat` (wie der Assistent des Eingangskorbs), Rückfall auf die Modul-ID wie bei `sourceName`.
- `web/finanzen/src/locales/de.json`, `en.json` – `inbox.knownSource.{beitraege,spenden}` mit den Namen aus den Modul-Manifesten (Beiträge/Membership fees, Spenden/Donations).
- `web/finanzen/src/pages/closing.tsx` – der Hinweis nutzt die Namen, `<span>` mit `min-w-0 break-words`; `ToLink` hat die Option `wrap` (`max-w-full py-2 text-start whitespace-normal`), nur die beiden Eingangskorb-Links nutzen sie, `Button` selbst bleibt unverändert.
- `docs/hilfe/{de,en}/finanzen-eingangskorb-entscheiden.md` – Halbsatz „Ein Eintrag kann in beiden Listen stehen.“ (58 Zeilen).
- `web/finanzen/src/closing.test.tsx` – Name statt ID (Einzahl), „Quellen Beiträge und Spenden sind gestört“, Rückfall auf die ID (`kantine`), Englisch mit Name und ID gemischt, Abgleich der Namen mit `modules/{beitraege,spenden}/module.json`, Schlüssel in de und en.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`); ./scripts/browsercheck --module finanzen – exit 0.
Review-Punkte:
- UX 1 [mittel] Modul-ID statt Name – behoben. Gewählter Weg: Namen aus den Übersetzungen (bekannte Modulliste), keine zusätzliche Abfrage. Der Server speichert die Namen nicht (`ledger_sources` hat keine Namensspalte, die Namen kommen nur per Abfrage beim Kern), deshalb kein Weg über `disturbed_sources`. Ein Test hält die Übersetzungen mit den Manifesten gleich. `disturbed_sources` und `checklist_sha256` sind unverändert (Go nicht angefasst).
- UX 2 [niedrig] beide Listen – Halbsatz in der Hilfe ergänzt.
- UX 3 [niedrig] – kein Muss, nicht geändert.
- UI 3 [niedrig] `whitespace-nowrap` – behoben über `ToLink wrap` an den beiden Links.
- UI 4 [niedrig] `break-words` – behoben.
- UI 1, 2, 5 und Code 1–3 [niedrig] – laut Review kein Handlungsbedarf.
Hinweise für Reviewer: Eine künftige neue Quelle erscheint bis zu einem Eintrag in `inbox.knownSource` mit ihrer ID (gewollter Rückfall). Der englische Satz lautet z. B. „Sources Membership fees and Donations are disturbed …“.

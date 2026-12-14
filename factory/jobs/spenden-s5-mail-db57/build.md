## Runde 1
Status: FERTIG
Commits: 9a23bef5 spenden: "Meine Spenden" for members without a right (S5-i)
Geändert:
- `modules/spenden/internal/coredir/coredir.go`: Register-Cache merkt sich `sub → member` (nur Speicher, gleiche Fristen, von `ForgetMember`/Ablauf mit geleert); `MemberOfSub(ctx, sub)`; ein `sub` bei mehreren Mitgliedern (auch seitenübergreifend) zählt als keiner; Paketkommentar angepasst. `Members()` gibt `sub` weiterhin nie heraus.
- `modules/spenden/internal/coredir/coredir_test.go`: `TestMemberOfSub` (Treffer, unbekannt, leer, frisch/StaleFor/ErrUnavailable, ForgetMember), `TestMemberOfSubAcrossPages`, `TestDecodeMembers` erweitert.
- `modules/spenden/internal/store/mine.go` (neu): `HasMemberDonor`, `MyDonations`, `MyReceipts`, `MemberCopy` (Schlüssel prüfen, eigene gültige Bestätigung oder `ErrNotFound`, Hash prüfen, `RECEIPT_SELF_VIEWED` in derselben Transaktion, kein `receipt_prints`). Gesperrte Spender zählen nicht.
- `modules/spenden/internal/store/audit.go`: Aktion `RECEIPT_SELF_VIEWED`.
- `modules/spenden/internal/printout/printout.go` + Test + `testdata/member-copy.html`: `FooterKind` `MemberCopy`; Wortlaut nur in `memberCopyNote`; Golden-Test.
- `modules/spenden/internal/api/server.go`, `mine.go` (neu): Recht `""` = nur Sitzung; `GET /api/me` (+`self`), `GET /api/my`, `POST /api/my/receipts/{id}/copy`.
- `modules/spenden/internal/api/mine_test.go` (neu), `api_test.go`, `ui_test.go`: Tabellentest Routen × {ohne Sitzung, Mitglied ohne Spender, Konto ohne Mitglied, Mitglied mit Spender, fremdes Mitglied, `spenden.lesen`, `spenden.lesen`+Mitglied} plus Kern nicht erreichbar; 403 für alle übrigen Routen über `routes()`; Listen, 404 mit identischem Body, Original nach Abschrift, Schlüssel, StaleFor, gelöschtes Mitglied, Logs.
- `modules/spenden/internal/api/records.go`: `audit` und `member_register` beschreiben Abruf bzw. `sub` im Speicher.
- `modules/spenden/module.json`: Version `2026.11.12` (sonst nichts).
- `web/spenden/src/pages/mine.tsx`, `lib/mine.ts`, `mine.test.tsx` (neu): Seite, API-Aufrufe und Typen getrennt von `types.ts`/`lib/api.ts`, damit S3-ii kaum kollidiert.
- `web/spenden/src/app.tsx`, `components/app-nav.tsx`, `lib/nav.ts`, `types.ts` (nur `Me.self`): Routing ohne `read` mit `self`, Menüeintrag „Meine Spenden“ mit `read` und `self`; je wenige Zeilen.
- `web/spenden/src/locales/{de,en}.json`: Texte unter `mine.*`.
- `web/spenden/src/test/fake-server.ts`: `/api/me` und `/api/my*` vor der Rechteprüfung, Feld `mine`.
- `web/e2e/flows/spenden/mine.spec.ts` (neu): Ablauf `spenden/mine`. `web/e2e/flows/spenden/steps.ts`: `confirmRestore` lädt neu, wenn ein anderes Projekt die Wiederherstellung bestätigt hat, während die Seite noch den alten Stand zeigte (Race, beim Einzellauf von `spenden/mine` aufgetreten).
- `core/cmd/vos-testcore/{testcore,oidc,register}.go` + Test: Person `ida` (Cookie `vos_testcore_person=ida`), Mitglied 1001 mit `sub` im Register, ohne Rechte – nötig für AK 11. `docs/browserpruefung.md`: Cookie und Ablauf beschrieben.
- Doku: `modules/spenden/README.md` (Seite, API-Abschnitt „Meine Spenden“, Rechte, Prüfprotokoll), `docs/datenschutz/spenden.md` (Zweck „Auskunft an das Mitglied über eigene Zuwendungen“, `sub` nur im Speicher, `RECEIPT_SELF_VIEWED`, Frist 2 Jahre), Hilfe de/en.
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --module spenden – grün (32/32), `--flow spenden/mine` zweimal einzeln grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichungen von der Spec:**
  - Hilfe-Abschnitt „Meine Spenden“ steht in `docs/hilfe/{de,en}/spenden-bestaetigungen.md#meine-spenden`, nicht in `spenden.md`: `spenden.md` hat schon die erlaubten 60 Zeilen (`docs/hilfe/hilfe_test.go`, `maxLines`). `spenden.md` verlinkt im Einleitungssatz darauf.
  - Schlüssel nicht `ok`: Die Abschrift antwortet **genau wie der Druck**, also `503 key_unavailable` ohne Schlüssel und `409 key_changed` bei anderem Schlüssel (Spec/AK 7 sagen pauschal „409“, aber auch „wie beim Druck“; ich bin dem Druck gefolgt).
  - `GET /api/me` einer Sitzung **ohne** Modulrecht antwortet `503 core_unavailable`, wenn der Kern nichts sagen kann (sonst sähe das Mitglied fälschlich „Kein Zugriff“); mit Modulrecht bleibt es `200` mit `self: false`.
- **sub:** Die Zuordnung `sub → member` liegt nur im Speicher von `coredir`, nie in DB oder Log. Im Prüfprotokoll steht wie bei jeder anderen Aktion das handelnde Konto (`audit.sub` = `sub` der Sitzung des Mitglieds); nur so deckt `/vos/export`/`/vos/erase` des Kontos den Eintrag ab, wie die Spec verlangt. Getestet: Log enthält weder `sub`, Pseudonym, Bestätigungs-ID noch Beträge/Nummern.
- Reihenfolge bei der Abschrift: ohne Mitglied immer 404; mit Mitglied zuerst Schlüssel (für jede ID gleich), dann 404 für fremd/unbekannt/widerrufen – nichts verrät fremde IDs.
- Menü mit allen Rechten und `self` hat jetzt 7 Einträge (unter „Mehr“); Symbol `home` aus dem festen Satz von `<vos-nav>`.
- Einmal trat im ersten Gesamtlauf `net::ERR_INCOMPLETE_CHUNKED_ENCODING` bei der Abschrift auf (Modul-Log: 200 in 1 ms); in den drei folgenden Läufen nicht wieder. Ich halte es für einen Ausreißer der Docker-Umgebung, da Druck und Abschrift dieselbe `writeReceipt` nutzen.
- Mensch-Prüfpunkt (Abschrift/Wortlaut der Fußzeile) offen beim Maintainer; der Wortlaut steht nur in `printout.memberCopyNote` (plus Golden-Datei, Tests und Doku zitieren ihn).

## Runde 2
Status: FERTIG
Commits: 947b663a Merge branch 'main' into factory/spenden-s5-mail-db57 · 8650a445 spenden: clearer "Meine Spenden", gifts in kind with description
Geändert:
- Merge mit main (S3-ii, spenden 2026.11.11): `web/e2e/flows/spenden/steps.ts` mit der `confirmRestore`-Fassung von main (eigener `else if (banner.isVisible())`-Zweig gestrichen); `locales/{de,en}.json` beide Blöcke (`inKind`/`valuationBasis` von main, `mine` von hier); `docs/browserpruefung.md` beide Tabellenzeilen (`spenden/sachspende`, `spenden/mine`); `module.json` bleibt `2026.11.12`. `types.ts` und `fake-server.ts` liefen ohne Konflikt durch (`/api/me`, `/api/my*` stehen weiter vor der Rechteprüfung).
- `modules/spenden/internal/store/mine.go`: `MyDonation.description` = Bezeichnung einer Sachspende (nur mit Datenschlüssel `ok`, sonst `null`; ohne Alter, Zustand, Kaufpreis, Wertermittlung), damit „Meine Spenden“ Sachspenden sinnvoll zeigt; `GET /api/my` geht weiter ohne Schlüssel.
- `modules/spenden/internal/api/mine_test.go`: `TestMyInKind` (Bezeichnung nur fürs eigene Mitglied, die von N nie bei M; Abschrift einer `SINGLE_IN_KIND` mit Fußzeile und `RECEIPT_SELF_VIEWED` wie bei Geld; fremdes Mitglied 404; ohne Schlüssel Liste ohne Bezeichnung); `TestMineOtherRoutes` vergleicht die Routen mit Recht `""` mit genau `GET /api/me`, `GET /api/my`, `POST /api/my/receipts/{id}/copy` (Security 1); `TestMyLists` mit dem neuen Feld.
- `modules/spenden/internal/api/receipts.go`: `writeReceipt` setzt `Content-Length` (Code-Review, Anlass ERR_INCOMPLETE_CHUNKED_ENCODING).
- `modules/spenden/internal/coredir/coredir.go` + Test: Dasselbe Mitglied doppelt mit demselben `sub` auf einer Seite bleibt dieses Mitglied, wie über Seiten hinweg (Code-Review 4).
- `web/spenden/src/pages/mine.tsx`, `lib/mine.ts`: Hinweis plus Satz „Nur du siehst hier deine Angaben. Wenn du eine Abschrift ansiehst, wird das aus Sicherheitsgründen protokolliert.“; Leerzustand mit „Fehlt etwas? Frag bei der Kasse deines Vereins nach.“; Offline-Hinweis über den Bestätigungen; Sachspende als „Sache: <Bezeichnung>“ (ohne Bezeichnung „Sache“); Beträge `ms-auto whitespace-nowrap`; Metazeilen `gap-y-1 break-words min-w-0`.
- `web/spenden/src/locales/{de,en}.json` (`mine.*`): Original „von der Kasse deines Vereins (Kassenwartin oder Kassenwart)“, „Fürs Finanzamt zählt nur das unterschriebene Original“; Zustände „ungültig (zurückgezogen) – frag bei der Kasse nach“ / „ungültig, ersetzt durch Nr. X – bitte die neue verwenden“; „Zuwendungsbestätigung Nr. X“ statt „Bestätigt mit Nr.“; vereinfachter Nachweis mit „bis zu 300 € … Kontoauszug und der Beleg des Vereins“; neue Schlüssel `privacy`, `emptyNext`, `offline`, `inKind`; englisch durchgehend „donation receipt“, „Your donation receipts“.
- `web/spenden/src/mine.test.tsx`: Daten mit Sachspende und widerrufener Bestätigung ohne Ersatz; neue Texte, Abschrift einer Sachbestätigung, Sache ohne Bezeichnung, Offline-Hinweis mit deaktiviertem Knopf, Leerzustand mit nächstem Schritt.
- `web/e2e/flows/spenden/mine.spec.ts`: prüft auch den Datenschutz-Satz. `docs/browserpruefung.md`: Zeile `spenden/mine` an die neuen Texte angepasst.
- Hilfe `docs/hilfe/{de,en}/spenden-bestaetigungen.md#meine-spenden`: für Mitglieder zuerst („So findest du deine Zuwendungsbestätigung für die Steuererklärung“), Kasse als Quelle des Originals, „ungültig“/„ersetzt durch“, Protokoll, Sachspende; der technische Teil als kurzer Absatz „Für die Kasse“ am Ende; en einheitlich „donation receipt“. `modules/spenden/README.md`, `docs/datenschutz/spenden.md`: Feld `description` und Hinweis auf der Seite.
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --module spenden – grün 40/40 (inkl. `spenden/mine` und `spenden/sachspende`, .cache/browsercheck/20261126T135509Z).
Review-Punkte:
- UX 1 (Kasse/Kassenwart in Hinweis, de/en, Hilfe): behoben.
- UX 2 („widerrufen“ verständlich): behoben.
- UX 3 (nur eigene Daten, Abruf protokolliert, auf der Seite): behoben.
- UX 4 (Leerzustand mit nächstem Schritt, neutral): behoben; „Bist du nicht als Spender erfasst“ aus der Hilfe entfernt. Hinweis zur Abschrift bleibt auch im Leerzustand (Review: unkritisch).
- UX 5 („Bestätigt mit Nr.“, vereinfachter Nachweis erklärt): behoben.
- UX 6 (eigener Text bei Fehler): nicht übernommen – `ErrorView` nennt die Ursache schon über die gemeinsamen Fehlertexte (etwa „Der Kern antwortet gerade nicht – bitte gleich noch einmal.“, „Keine Verbindung …“) und bietet Wiederholen; eine Sonderfassung nur für /mine wäre eine zweite Wahrheit. „Kern“ als Wort für Mitglieder wäre eine Folge für alle Module, nicht für diesen Job.
- UX 7 (technischer Absatz Hilfe): behoben. UX 8 (einheitlich „donation receipt“): behoben.
- Security 1 (Menge der Routen mit `""`): behoben. Security 2 (StaleFor): laut Review kein Handlungsbedarf in diesem Job, offen für S5-ii.
- UI 1 (nowrap Betrag), 2 (Offline-Hinweis), 3 (gap-y/break-words): behoben. UI 4 (Knopfbreite Finnisch) und 5 (max-w-3xl): nicht übernommen, laut Review keine Änderung nötig bzw. optional.
- Code 1/2 (Konflikte S3-ii): beim Merge wie beschrieben gelöst. Code 3 (`/api/me` wartet für Verwalter bei hängendem Kern): nicht übernommen, optional und ohne Fehlverhalten. Code 4 (Mehrdeutigkeit uneinheitlich): behoben. Code 5 (Commit-Zuschnitt): zur Kenntnis; Merge und Runde 2 sind getrennte Commits.
- Code-Review „Content-Length“: umgesetzt.
Hinweise für Reviewer:
- Sachspenden in „Meine Spenden“: Die Spec von Runde 1 schloss „Sachspenden-Details“ aus; auf Auftrag zeigt die Liste jetzt nur die **Bezeichnung** (entschlüsselt je Anfrage, nur für den eigenen Spender), sonst nichts aus `in_kind_details`. Ohne Datenschlüssel steht dort nur „Sache“.
- Fußzeile der Abschrift unverändert (`printout.memberCopyNote`, Golden-Datei unberührt).
- Der Merge-Commit enthält nur die Konfliktlösung; alle Runde-2-Änderungen stehen in 8650a445.

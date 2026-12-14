## Runde 1
Status: FERTIG
Commits: eedd2a38 finanzen: link inbox proposals and guide the reversal (F8-iii-b) · b813eb82 e2e: book the second entry by hand from the done page, shoot centered
(vorher `git merge main --no-edit`: schon aktuell auf 52660a4c)

Geändert:
- `modules/finanzen/internal/store/inboxdecide.go`: `entryFits(it)` als eine SQL-Bedingung für `MatchInbox` und `InboxCandidates` (+ `entryLinked`); `MatchInbox` prüft jetzt damit (linked vor fits wie bisher); neu `InboxCandidates` mit Validierung (limit 1–50, Vorgabe 20; q ≤ 60 Zeichen, gültiges UTF-8, `LIKE … ESCAPE '\'`; from/to ISO, Vorgabe −30/+60, Spanne ≤ 366 Tage), Reihenfolge Abstand zum Tag, dann Belegnummer; Zeile nicht `NEW`, offener Konflikt oder offener Storno-Schritt → leere Liste (damit gilt „jeder Kandidat wird angenommen“ ausnahmslos).
- `modules/finanzen/internal/api/inboxdecide.go`, `server.go`: Route `GET /api/inbox/{n}/candidates` (Recht Lesen, `partialDeny`), unbekannte oder doppelte Parameter → 400 `invalid`; nur Route-Pattern im Log.
- `store/inboxcandidates_test.go` (neu): Tabellentest je Fall (Einnahme, Tageslosung, gleicher/anderer line_key, Ausgabe, anderer Betrag, storniert, Storno, Umbuchung, verknüpft, Storno der Quelle: gebuchtes Storno ja / andere Buchung nein, offener Storno-Schritt) prüft beide Richtungen: geliefert ⇔ `MatchInbox` nimmt an; eigener Test Übertragskorrektur; Filtertest (Bereich, from/to, q mit `_`/`%`, Belegnummer, limit/more, ungültige Parameter, 404, entschiedene Zeile).
- `api/inboxdecide_test.go`: Routentabelle um die Route erweitert; Lesen 200, Teilkasse allein 403, Buchen allein 403; API-Test mit Parametern, 400-Fällen, nichts von q/Text im Log.
- `core/cmd/vos-testcore/ledger.go`, `testcore.go`, `ledger_test.go`: `POST /testcore/ledger/advance {"slot","step"}` (nur Testkern), idempotent, Schritt 2 erst nach 1 (409 `step_1_first`), Einträge in Aufrufreihenfolge mit nächster `seq`; G/R/L/S und G rev 2 / Storno von R; `LedgerMatchText`, `LedgerMatchCents`, `LedgerChangedCents`, `LedgerFeed`; Test: idempotent, seq lückenlos, `vosconform.ValidateLedger` je Stand, Beträge eindeutig.
- `web/finanzen/src/components/inbox-link.tsx` (neu): „Schon gebucht?“, Karten, Suchdialog (Vollbild am Handy), `LinkConfirm` (Hinweise als `lead` vor den Daten, Stichtag-Hinweis nur bei `cutoff_fixed` false, Primärknopf `tone="default"`, `hold`, Sperre gegen doppeltes Senden), `CutoffHint` (ersetzt `book.firstBooking` auch im Buchen-Formular), Links ins Kassenbuch.
- `components/inbox-steps.tsx` (neu): geführter Ablauf mit nummerierten Schritt-Karten und Zustand (offen / wartet auf Freigabe mit „Zu den Freigaben“ / erledigt / nicht möglich bei abgeschlossenem Jahr / nach Schritt 1), Storno nur über `ReverseDialog` (vorbelegter Grund), Schritt 2 Buchen-Formular bzw. Karte des Stornos mit „Verknüpfen“, „Später“, Nur-Lesende ohne Knöpfe.
- `components/inbox-entry.tsx`: Einbau, Fehler je Ort (Seite / „Schon gebucht?“ / neben den Schritten), Rat „ändert nichts“ nur noch bei Storno ohne gebuchte frühere Zeile; Doppelbuchungs-Dialog verweist auf den Abschnitt darüber.
- `lib/inbox.ts`: `bookBlock` korrigiert (Buchen erlaubt, wenn `reversed_by_id` gesetzt), `guidedOf`, `linkOffered`, Suchparameter/-prüfung, API `candidates`/`match`, `entry_mismatch`/`entry_linked` in `INBOX_ERROR_CODES` und `RELOAD_CODES`, `LINK_HELP`.
- `components/reverse-dialog.tsx`: nur optionaler `defaultReason`. `components/confirm-dialog.tsx`: `max-h` + `overflow-y-auto`, damit lange Rückfragen am Handy scrollen.
- `locales/de.json`, `en.json`: neue Texte nur in `inbox.*` (`inbox.link.*`, `inbox.steps.*`, `inbox.error.*`, `inbox.duplicate.same`); entfernt `inbox.book.firstBooking`, `inbox.entry.block.reverse/reversal`; `block.lineKey` jetzt Leser-Text.
- Tests: `inbox-link.test.tsx` (neu, AK 2–8), `inbox.test.tsx` (bookBlock beide Fälle, Sperrtabelle, Lese-Knöpfe, Jargon inkl. neuer Hilfe), `inbox-cutoff.test.tsx` (neuer Schlüssel), `test/inbox-fake.ts` (candidates, match, Storno-Zustand aus dem FakeServer).
- Hilfe: `docs/hilfe/{de,en}/finanzen-eingangskorb-verknuepfen.md` (38 Zeilen, Abschnitte verknuepfen/suche/geaendert/storno/freigabe, in `hilfe_test.go`); `…-entscheiden.md`: „spätere Version“ und alte Storno-Ratschläge durch Links ersetzt.
- `web/e2e/flows/finanzen/eingangskorb-verknuepfen.spec.ts` (neu), `eingangskorb.spec.ts` (neuer Schlüssel des Stichtag-Hinweises).
- Doku: `modules/finanzen/module.json` 2026.11.63, README-Kopf/Route/Oberfläche, `docs/finanzen-verfahren.md` (Route, Abschnitt 17, Änderungszeile), `docs/browserpruefung.md` (Testkern-Routen des Eingangskorbs).

Prüfungen: `./scripts/check` – grün auf b813eb82 („✓ all checks passed“, `# skipped 0`). `./scripts/browsercheck --module finanzen` Exit 0 (215 Tests, inkl. Vorjahr), `--module spenden` Exit 0 (52), `--module beitraege` Exit 0 (60) – alle auf dem committeten Stand, nacheinander.

Review-Punkte: – (Runde 1)

Entscheidungen der Spec (übernommen, zur Nachprüfung): 1. eigene Lese-Route statt `GET /api/entries`, Recht Lesen; 2. Betrag kein Suchfeld; 3. Verknüpfen endgültig → Satz in der Bestätigung, `hold`; 4. Storno-Grund vorbelegt, änderbar; 5. abgeschlossenes Jahr → Rat „von Hand korrigieren, mit ‚schon von Hand gebucht‘ ignorieren“; 6. Vier-Augen-Wartezustand nur in vitest (202 und abgelaufene Freigabe); 7. Steuer-Route im Testkern. Keine Migration, kein neues Recht, Kern/SDK unverändert.

Hinweise für Reviewer:
- „Mehr laden“ der Suche erhöht `limit` (20 → 40 → 50), weil die Spec keinen Cursor-Parameter vorsieht; ab 50 Treffern mit `more` sagt der Dialog „Grenze Zeitraum oder Text ein“.
- `q` sucht in Buchungstext und Belegnummer; Groß/klein egal nur für ASCII (SQLite-`LIKE`), in README und Verfahrensdoku vermerkt.
- „Schon gebucht?“ erscheint auch beim Storno der Quelle nicht (dort führt Schritt 2), sonst genau nach Spec; bei offenem Storno-Schritt nicht.
- E2E: Steuer-Aufrufe an den Testkern über `page.request` (Runner, `http://localhost:<port>`), weil `pageFetch` nur gleiche Herkunft kann; Modul-Aufrufe nur über die Seite, kein `route.fetch`. Der Fehler `entry_linked` wird für das Foto per `route.fulfill` einmal erzeugt (mit `vos.expectAnswer(…, 409)`), weil im gemeinsamen Datenbestand sonst nichts dieselbe Buchung gleichzeitig verknüpft. Keine Zeitlimits angehoben (zwei Tests im Serial-Modus mit Standard-Zeitlimit). `checkAt` der neuen Datei scrollt am Handy zur Mitte, damit Knöpfe nicht unter der unteren Leiste liegen; Desktop von oben wie bisher.
- Die Suche/Fehler-Fotos: Schon gebucht? (Hinweis/Knöpfe), Verknüpfen-Bestätigung (Hinweis/Knöpfe), Suchdialog (Hinweis/Knöpfe, ohne Treffer), Fehler entry_linked, Schritt 1 Storno nötig (Hinweis/Knöpfe), Storno-Dialog, nach dem Storno Schritt 2 und Formular, Mit dem Storno verknüpfen (Hinweis/Knöpfe) und dessen Bestätigung.
- `ConfirmDialog` bekam `max-h`/`overflow-y-auto` (gemeinsame Komponente, rein additive Klassen).

## Runde 2
Status: FERTIG
Commits: 59598f98 Merge branch 'main' into factory/finanzen-f8-iii-b-verknuepfen-4441 · be1052ec finanzen: explain link mistakes, waiting reversal and the two reversals · c0c2deab finanzen: let the link button of a card wrap at 360 px

Merge mit main (6c10440e, F8-v): Konflikte in `module.json` (2026.11.63 behalten), `modules/finanzen/README.md` (F8-iii-b vorn, F8-v-Eintrag danach eingefügt) und `docs/finanzen-verfahren.md` (beide Änderungszeilen, .61 vor .63). `de.json`, `en.json`, `lib/inbox.ts`, `types.ts` liefen automatisch. Jahres- und Konflikt-Filter des Korbs (`/inbox?year=…`, `&conflict=true`) unverändert: vitest von F8-v (`filterOf`/`listQuery` in `inbox.test.tsx` usw.) grün, alle 1271 vitest der Kasse grün. F4d-vii war beim Merge noch nicht auf main.

Geändert:
- `locales/de.json`, `en.json`: `inbox.link.final` sagt, was bei einem Irrtum geht (Verknüpfung bleibt, fehlende Buchung von Hand nachtragen, Kassenprüfung sieht es); `inbox.steps.waiting`/`requested` mit `{{notice}}` (Baustein `approvalNotice.sent`/`tell` wie bei allen Freigaben) und wo das Storno wartet; `inbox.steps.linkOpen` erklärt die zwei Stornos (mit Beleg), `linkOpenPlain` ohne Beleg solange er lädt; neu `inbox.steps.noEntry`; toter Schlüssel `inbox.link.link` entfernt; en „state“ → „version“/„progress“.
- `components/inbox-steps.tsx`: Zustand als Chip neben „Schritt n“; Wartetext mit `useApprovalNotice()`, Meldung nach 202 mit `noticeKey(result.notified)`; Grund, wenn die gebuchte Zahlung nicht ladbar ist und „Stornieren“ deshalb aus ist; Schritt-2-Text mit Beleg des Stornos.
- `components/inbox-link.tsx`: Karten-Knopf sichtbar „Mit Beleg … verknüpfen“ (bricht bei 360 px um); Suchdialog verwirft Antworten älterer Suchen bzw. eines früheren Öffnens (laufende Nummer).
- `components/confirm-dialog.tsx`: Knopfzeile klebt am unteren Rand, darüber ein Verlauf in `surface-container-high` – zeigt, dass eine lange Rückfrage weiterscrollt (Foto mobile-hell/verknupfen/01: Text verläuft unter den Knöpfen). Passt der Dialog, sieht er aus wie vorher.
- `core/cmd/vos-testcore/ledger.go`: Kommentar, warum `POST /testcore/ledger/advance` wie `/testcore/status` kein Client-Geheimnis prüft.
- Hilfe de/en (`finanzen-eingangskorb-verknuepfen.md`, je 40 Zeilen): Irrtum und Unterschied zu „Ignorieren“, zwei Stornos, wer von der Freigabe erfährt (Link auf `#bescheid`), Knopfname der Karte; en „new version“.
- Tests: `inbox-link.test.tsx` (Wartetext und Meldung je `approval_notice` true/false, auch nach Neuladen; Zustand-Chip; Grund bei nicht ladbarer Buchung; Schritt-2-Erklärung mit Beleg und sichtbarer Knopfname; veraltete Suchantwort verworfen), `inbox.test.tsx` (Lese-Test ohne Kartenknopf). Der Stichtag-Satz im Dialog war schon in beiden Fällen belegt (`cutoff fixed false/true`).
- E2E `eingangskorb-verknuepfen.spec.ts`: neuer Schritt `firstLinkQuestion` – Quelle „ehrenamt“ (deren Stichtag niemand festlegt, siehe eingangskorb.spec.ts): eine Ausgabe 240,00 € heute von Hand gebucht, über die Suche gefunden, Rückfrage mit Stichtag-Satz fotografiert und abgebrochen, alles unter der Sperre `finanzen-inbox`; `row()` trifft bei Text nur die erste Revision (Regex mit `(?! neu| Storno)`), damit `rowText(G)` nicht „… G neu“ trifft; Schritt 2 prüft den Erklärtext mit Beleg.

Prüfungen: `./scripts/check` – grün auf c0c2deab („✓ all checks passed“, `# skipped 0`). Nacheinander auf c0c2deab:
- `./scripts/browsercheck --module finanzen` Exit 0 – `.cache/browsercheck/20261201T155421Z`, Summe 100/100 grün, 215 Tests bestanden (inkl. Vorjahr).
- `--module spenden` Exit 0 – `.cache/browsercheck/20261201T160034Z`, Summe 48/48 grün, 52 Tests.
- `--module beitraege` Exit 0 – `.cache/browsercheck/20261201T160144Z`, Summe 56/56 grün, 60 Tests.
(Ein Zwischenlauf finanzen auf be1052ec, `.cache/browsercheck/20261201T154416Z`, 100/100, 215 Tests, zeigte den zu breiten Kartenknopf → c0c2deab.) Keine Zeitlimit-Ausfälle, keine Wiederholung nötig.

Neue Fotos (unter `.cache/browsercheck/20261201T155421Z/screenshots/finanzen/eingangskorb-verknuepfen/`, je `mobile-hell/` und `mobile-dunkel/`):
- Verknüpfen-Bestätigung mit Stichtag-Satz: `verknupfen/01-verknupfen-bestatigung-vor-der-ersten-verknupfun.png` (Hinweise, Irrtum-Satz, Stichtag), `verknupfen/02-…` (Knöpfe); die Bestätigung bei schon festem Stichtag weiter als `verknupfen/05`/`06` und `11`/`12`.
- Schritt 2 „Mit dem Storno verknüpfen“ mit Erklärung: `gefuhrtes-storno/06-mit-dem-storno-verknupfen-hinweis-mit-erklarung-.png`, Knöpfe `07`.
- Zustand „wartet auf Freigabe“: im E2E nicht darstellbar – Vier-Augen ist im gemeinsamen Datenbestand aus, und Einschalten würde die Stornos aller parallel laufenden Abläufe (storno.spec, festkasse, abschluss …) in Freigaben umlenken. Belegt in vitest (`with four eyes the reversal waits (202) …`, `waiting with notifications reaching the role true/false …`).

Review-Punkte:
- UX 1 (mittel, Irrtum beim Verknüpfen): behoben – Dialogsatz nach Festlegung, Hilfe mit Unterschied zu „Ignorieren“.
- UX 2 (mittel, Stichtag-Satz im Dialog): behoben – stand schon bei `cutoff_fixed` false im Dialog (vitest beide Fälle); jetzt auch im Foto (ehrenamt).
- UX 3 (mittel, nächster Schritt beim Warten): behoben – Baustein `approvalNotice` je `notified`/`approval_notice`, und wo das Storno wartet („Zu den Freigaben“ im Kassenbuch, Link unten).
- UX 4 (mittel, zwei Stornos): behoben – Erklärtext in Schritt 2 mit Beleg, Hilfe ergänzt.
- UX 5 (niedrig, Beleg im Kartenknopf): behoben – sichtbar „Mit Beleg … verknüpfen“.
- UX 6, 8 (niedrig): keine Änderung verlangt.
- UX 7 / UI 2 (niedrig, Schritt-Zustand): behoben – Chip.
- UX 9 (niedrig, en „state“): behoben.
- UI 1 / Security 3 (niedrig, Scroll-Hinweis im ConfirmDialog): behoben – klebende Knopfzeile mit Verlauf über Tokens.
- UI 3 (niedrig, Messartefakt Desktop): kein Code-Befund.
- Code 1 (Browsercheck-Berichte fehlten): diesmal liegen alle Ordner im Worktree (oben).
- Code 2 (veraltete Suchantworten): behoben, mit vitest. Hinweis: „Suchen“ und „Mehr laden“ sind während einer Anfrage aus; der reale Fall ist Schließen und Wiederöffnen während der Anfrage – genau der ist getestet.
- Code 3 (stummer deaktivierter Knopf): behoben (`inbox.steps.noEntry`).
- Code 4 (route.fulfill für entry_linked): belassen, wie im Review als vertretbar bewertet.
- Code 5 (`rowText(G)` Teilstring): behoben.
- Code 6, 7: keine Änderung verlangt.
- Security 1 (Kommentar am Testkern): behoben. Security 2: siehe „Offen für später“.

Offen für später:
- Verknüpfung lösen (z. B. mit Vier-Augen) – bewusst nicht in dieser Runde.
- Liste „verknüpft statt gebucht“ für die Kassenprüfung, mit Abstand in Tagen (Security 2; z. B. bei F8-ii-c).

Hinweise für Reviewer:
- `ConfirmDialog` ist gemeinsam genutzt: nur die Knopfzeile ist `sticky` mit `-bottom-6 -mb-6 pb-6` (Lage unverändert, solange nichts scrollt); der Verlauf liegt im Leerraum über den Knöpfen. Alle Dialog-Fotos und axe in allen drei Modul-Läufen grün.
- Die E2E-Ausgabe 240,00 € je Projekt auf dem Girokonto liegt 5 Tage nach dem ehrenamt-Eintrag, also außerhalb der ±3 Tage der Doppelbuchungs-Warnung; eingangskorb.spec.ts sieht ehrenamt unverändert (nichts verknüpft, Stichtag frei).

## Merge mit main (2)
Status: FERTIG
Commits: a8d10d35 Merge branch 'main' into factory/finanzen-f8-iii-b-verknuepfen-4441 · 41f7e562 finanzen: reverse the e2e booking of the first link question
Geändert:
- `modules/finanzen/module.json` – Version 2026.11.63 behalten (main: .62).
- `modules/finanzen/README.md` – Stand 2026.11.63 mit F8-iii-b und danach F4d-vii; Routentabelle: Zeile `/inbox` von uns, `/approvals` und `/count` von main (jede Seite hatte nur ihre Zeile geändert, zeilenweise gegen die Merge-Basis geprüft).
- `docs/finanzen-verfahren.md` – Änderungsverzeichnis .62 (F4d-vii) vor .63 (F8-iii-b).
- Ohne Textkonflikt geprüft: Locales de/en gültiges JSON, keine doppelten Schlüssel, 2152 = 2152 Schlüssel deckungsgleich; Routentabellen-, Hilfe- und Jargon-Tests laufen in `./scripts/check` grün mit.
- `web/e2e/flows/finanzen/eingangskorb-verknuepfen.spec.ts` (Review-Code-2 Punkt 1, Zeitbombe): Datieren allein reicht nicht – vom 1. bis 4. Januar klemmt der Testkern (`EhrenamtEntries`, `d.Before(jan1)`) beide Auszahlungen auf den 1. Januar, und jeder Tag dieses Jahres bis heute liegt dann in ±3 Tagen (`DuplicateDays`); ein Tag im Vorjahr geht nicht (kein offenes Vorjahr im Durchgang finanzen), ein Tag in der Zukunft verbietet das Buchen, der Testkern kann die Auszahlungen nicht anders legen (Stichtag-Test in eingangskorb.spec.ts braucht beide im laufenden Jahr). Deshalb wird die Handbuchung jetzt unter der Sperre `finanzen-inbox` gebucht und nach Frage und Abbrechen (in `finally`) per `POST /api/entries/{id}/reverse` storniert (Vier-Augen ist im Durchgang aus, `201` erwartet). Eine stornierte Buchung ist weder Doppelbuchungs-Kandidat noch Verknüpfungs-Kandidat; eingangskorb.spec.ts liest ehrenamt nur unter derselben Sperre und sieht sie daher an keinem Kalendertag. Aussage des Tests unverändert (Suche findet die Handbuchung, Rückfrage mit Stichtag-Satz, Abbruch); Ablauf in Hilfsfunktion `linkQuestion` ausgelagert; Kopf- und Funktionskommentar nennen das Warum. Keine Zeitlimits angehoben, kein `route.fetch`.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`, finanzen vitest 1298 Tests). Erster Lauf scheiterte einmal an `TestFetchStorageNotified` (`modules/finanzen/internal/inbox`, „log holds "4711"“) – Datei vom Merge nicht berührt, 5 Einzelläufe grün, zweiter Gesamtlauf grün; vermutlich zufällige Ziffernfolge im Log (Zeit/Dauer), wackeliger Test.
Browserprüfung (je Exit 0, nacheinander auf dem committeten Stand):
- finanzen: .cache/browsercheck/20261201T161703Z – Summe 100/100 grün, 219 Tests bestanden (Abläufe + Vorjahr).
- spenden: .cache/browsercheck/20261201T162517Z – Summe 48/48 grün, 52 Tests bestanden.
- beitraege: .cache/browsercheck/20261201T162631Z – Summe 56/56 grün, 60 Tests bestanden.
Review-Punkte: review-code-2 Punkt 1 behoben (siehe oben); fachlich sonst nichts geändert.
Hinweise für Reviewer: README-Zeile 3 und die drei Routenzeilen; der neue Storno im E2E-Schritt hinterlässt je Projekt ein Buchung/Storno-Paar über 240,00 € (Text „Abgleich von Hand E <n>“) in der gemeinsamen Datenbank.

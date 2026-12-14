## Runde 1
Status: FERTIG
Commits: e244cf6f finanzen: count the cash and book the takings in the UI (F3c-i)
Geändert:
- `web/finanzen/src/lib/count.ts` (+ `count.test.ts`): reine Funktionen `parsePieces`, `countTotal` (ganze Cent), `countRule` je Modus/Differenz, Kategorie-Angebot/-Vorschlag, `validateCount`, `countBody`, `dayError`; tabellengetestet (15 Stückelungen, Grenze 1.000.000, Nicht-Ziffern, 0 fehlt im Rumpf, Regeln wie F3a).
- `web/finanzen/src/pages/count.tsx`: neue Seite `/count` (Konto-Chips der aktiven Barkassen, Modus, letzter Zähltag, Tag mit `min`/`max`, Stückelung mit `inputMode="numeric"`/`pattern`, Enter → nächste Zeile, sticky Summenleiste über `<vos-nav>`, ab 600 px zweispaltig, aufklappbare Herleitung, Tageslosung/Differenz-Zeile, Fehlbetrag-Hinweis mit Link zu „Buchen“, „Gezählt“-Ansicht mit Druck über `openPrintout`, Liste „Zählungen <Jahr>“ mit Druck).
- `app.tsx`, `lib/nav.ts`: Route `/count`, „Kassenbuch“ bleibt aktiv (`also`).
- `pages/ledger.tsx`: Knopf „Kasse zählen“ bei Barkasse mit `finanzen.buchen`.
- `lib/api.ts`, `api/hooks.ts`, `types.ts`: `countPreview`, `saveCount`, `counts`, `countReport` (Blob); Schlüssel `counts`; Typen `CountPreview`, `Count`, `CountInput`; `ApiError.bookCents` für `count_changed`; `SOURCES` um `COUNT`.
- `lib/errors.ts`, `components/states.tsx`: Codes `not_cash`, `takings_negative`, `count_order`, `count_changed`, `day_counted`; `errorValues` füllt `{{amount}}` (neuer Soll).
- `lib/booking.ts`: `lineArea` nimmt nur `area`/`categoryId` (wiederverwendet für die Zählung).
- `locales/de.json`, `en.json`: Texte `count.*`, `ledger.count`, `ledger.source.COUNT`, `noAccess.count`, Fehlertexte.
- `test/fake-server.ts`: Fake-Routen Vorschau/POST/Liste/Bericht mit den Prüfungen von `SaveCount`, `day_counted` bei Buchen und Storno, `addTill()`.
- `count.test.tsx`: AK 1, 2, 4–10 mit Fake-Server; `i18n.test.tsx`: Anker von `finanzen-zaehlen`.
- `docs/hilfe/{de,en}/finanzen-zaehlen.md` (41 Zeilen, Anker `zaehlen`, `tageslosung`, `differenz`, `bericht`), `hilfe_test.go` (Pflichtanker, Seitenliste), `finanzen-einrichten.md` (Theke = offene Ladenkasse, Link).
- `web/e2e/flows/finanzen/zaehlen.spec.ts`, Zeile in `docs/browserpruefung.md`.
- `modules/finanzen/module.json` und README: 2026.11.14, Seite `/count` beschrieben; `docs/finanzen-verfahren.md`: Zeile im Änderungsverzeichnis.
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --module finanzen – grün, 28/28 (alle Abläufe, 360 px/Desktop, hell/dunkel).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Migration, keine Go-Änderung am Modul außer der Version; `web/ui` und `packaging/` unverändert. Go geändert nur in `docs/hilfe/hilfe_test.go` (von der Spec verlangt).
- Summenleiste: `position: sticky` (nicht `fixed`) als Kind des Formulars (Spalte rechts mit `display: contents` unter 600 px), damit sie im Fluss bleibt und am Ende nichts verdeckt; Felder haben `scroll-margin-bottom` für die Leiste. Die Bildschirmtastatur verdeckt sie nicht, weil sie im Layout-Viewport liegt.
- Solange kein Stückfeld ausgefüllt ist, zeigt die Seite weder Fehlbetrag noch Buchungszeile, „Speichern“ ist gesperrt und verweist auf den Hinweis darüber (sonst stünde beim Öffnen „Fehlbetrag“ da).
- Ungültige Stückfelder zählen in der Summe als 0 und sind sofort markiert; sie sperren nicht als Fehlbetrag, sondern beim Speichern geht der Fokus aufs Feld.
- Kostenstelle der Losungs-/Differenzzeile ist immer `null` (Spec nennt keine).
- Der Tag steht nur im Zustand der Seite, nicht in der Adresse; die Adresse trägt nur die Konto-ID. Ein Kontowechsel leert die Stückelung, ein Tageswechsel nicht.
- Herleitung zeigt Umbuchungen herein und hinaus als zwei Zeilen statt einer Netto-Zeile.
- Parallel F4a (2026.11.15) ergänzt dieselbe Tabelle in `docs/finanzen-verfahren.md` und ggf. `module.json`/README: beim Merge Versionen beider Seiten behalten.

## Runde 2
Status: FERTIG
Commits: f3b6ee24 Merge branch 'main' into factory/finanzen-f3c-oberflaeche-e01b (ohne Konflikte); 65a583f8 finanzen: keep the count while booking, warn before saving (F3c-i)
Geändert:
- `web/finanzen/src/lib/count.ts` (+ `count.test.ts`): `validateCount` lehnt `\p{Cc}`/`\p{Cf}` in der Begründung ab (`count.reasonInvalid`); Zwischenstand je Konto und Tag nur im Arbeitsspeicher (`keptCount`/`keepCount`/`keptDay`/`keepDay`/`forgetCount`); Tests für Zeilenumbruch, Tab, U+200B, U+202E, BEL und 140 Zeichen außerhalb der BMP.
- `web/finanzen/src/pages/count.tsx`: Begründung als einzeiliges `Input` ohne `maxLength` (Länge nur in Zeichen über `validateCount`); Hinweis `count-final` direkt über „Speichern“ (Theke: Sperre der Tage vor dem Zähltag, Korrektur per Storno mit Datum des Zähltags und neuer Zählung); sichtbarer Sperrgrund `count-why` am Knopf; Modus-Erklärung; Stückelung und Tag bleiben beim Wechsel zu „Buchen“ erhalten, nach dem Speichern vergessen; Ansage der Summen entprellt (1 s, eigene `sr-only`-Live-Region statt `aria-live` an der Differenz); Leiste mit `border-outline-variant`; nach 201 erst Anzeige, dann `invalidateQueries` ohne `await`.
- `locales/de.json`, `en.json`: `count.modeHint.*`, `announce`, `reasonInvalid`, `negativeBack`, `final`, `finalTill`, `why`; `start` (leere Kasse → 0), `noTillText` (Weg über das Kassenbuch), `error.code.count_changed` (Beruhigungssatz).
- `components/states.tsx`: Einrückung von `ChangeError`.
- `test/fake-server.ts`: Zählungsliste nach Tag und `created_at` absteigend, `created_at` je Zählung verschieden, kein `reverse()`.
- `count.test.tsx`: Steuerzeichen am Feld, Zählung übersteht den Weg zu „Buchen“ und zurück, Hinweis vor dem Speichern, nach dem Speichern leer, `count-why`.
- `docs/hilfe/{de,en}/finanzen-zaehlen.md`: Einstiegsweg, leere Kasse, Erhalt der Stückelung beim Buchen, Unveränderlichkeit und Sperre der Vortage, Korrektur der Losung, Fachwörter („Einzelaufzeichnung“, „Prüfsumme“) ersetzt, Beruhigungssatz bei geändertem Stand; `finanzen.md`: Weg zu „Kasse zählen“ im Abschnitt Kassenbuch.
- `modules/finanzen/README.md`: Arbeitsspeicher-Zwischenstand, Hinweis vor dem Speichern, Begründung einzeilig.
Prüfungen: ./scripts/check – grün (# fail 0, # skipped 0). ./scripts/browsercheck --module finanzen – alle finanzen-Abläufe grün (6 × 4, auch zaehlen), insgesamt 28/32: rot ist nur `sdk/group` (aus main, K-F1) in allen 4 Projekten: die Fixture `sdk/testdata/group/finanzen.json` hat dieselbe Modul-ID wie das geprüfte Modul `finanzen`, `/group/bericht` landet beim echten Modul (401 auf /api/me, keine Überschrift „Kassenbericht“). `core/`, `sdk/`, `scripts/`, `web/e2e/flows/sdk` sind auf diesem Branch identisch mit main, der Fehler tritt also auch auf main mit `--module finanzen` auf; nicht in diesem Job behoben.
Review-Punkte:
- Code 1 (mittel, Steuerzeichen in `reason`): behoben (Prüfung, einzeiliges Feld, Fehler am Feld, Tests).
- UX 1 (mittel, Endgültigkeit vor „Speichern“): behoben (`count-final`, fachlich nach F3a: nur OPEN_TILL sperrt Tage vor dem Zähltag, der Zähltag bleibt offen).
- UX 2 (mittel, Stückelung beim Wechsel zu „Buchen“): behoben, Zustand im Arbeitsspeicher der App, kein localStorage/sessionStorage; Hinweis `negativeBack` und Hilfe nennen den Rückweg.
- UX 3 (leere Kasse, Sperrgrund sichtbar): behoben. UX 4 (Einstieg): behoben in `noTillText` und Hilfe. UX 5 (Fachwörter): Modus-Erklärung auf der Seite, Hilfe ohne „Einzelaufzeichnung“/„Prüfsumme“; der Modusname „offene Ladenkasse“ bleibt (so heißt er in Einrichten), wird aber erklärt. UX 6 (count_changed): behoben. UX 7: nichts zu tun.
- Code 2 (Summe gegen MAX_CENTS): begründet nicht übernommen – mit höchstens 1.000.000 Stück je Nennwert ist die Summe höchstens 1e6 × 888,88 € = 88.888.000.000 Cent < MAX_CENTS (1e11); die Prüfung wäre toter Code. Kommentar an `MAX_PIECES` ergänzt.
- Code 3 (Einrückung): behoben. Code 4 (Sortierung Fake-Server): behoben. Code 5 (Warten auf invalidate): behoben.
- UI 1 (aria-live): behoben (entprellt). UI 4 (Leiste dunkel): behoben (Rahmen). UI 5 (aria-invalid bei Kategorie/Bereich/Grund): durch den Test „a difference wants reason, category and area at the field“ abgedeckt (Fokus landet auf „Begründung“, `errorOf` liest den Fehler).
Offene niedrige Punkte:
- UI 2: Höhe der Summenleiste mit Bildschirmtastatur – nur am Gerät prüfbar.
- UI 3: feste Spalte 4,5 rem der Nennwerte bei sehr großer Systemschrift – je Zeile ein eigenes Grid, `minmax(…, auto)` würde die Spalten zwischen den Zeilen verschieben; offen.
- Browsercheck `sdk/group` mit `--module finanzen` (main, Kollision der Fixture-ID `finanzen`).
Hinweise für Reviewer:
- Der Zwischenstand ist ein Modul-Singleton in `lib/count.ts` (Map je Konto + ein Tag); Tests setzen ihn in `beforeEach` mit `forgetCount()` zurück. Inhalt bleibt im Tab-Prozess, ein Neuladen leert ihn.
- Enter im Begründungsfeld schickt das Formular ab (prüft dann), statt einen Umbruch einzufügen.

## Merge mit main
Status: FERTIG
Commits: 5753d2ad Merge branch 'main' into factory/finanzen-f3c-oberflaeche-e01b
Konflikte:
- docs/finanzen-verfahren.md – Änderungsverzeichnis: beide Zeilen behalten, F4a (2026.11.15) zuerst, F3c-i auf 2026.11.16.
- docs/hilfe/hilfe_test.go – `want` vereint: `finanzen-zaehlen` (F3c-i) und `spenden-sachspende` (main); `required` war ohne Konflikt schon vereint.
- modules/finanzen/module.json – Version 2026.11.16.
- modules/finanzen/README.md (ohne Konflikt, nachgezogen) – Stand-Zeile nennt Version 2026.11.16 und F4a (Jahresabschluss über die API); Absatz `/count` und F4a-Abschnitte (Jahresabschluss, `opening_carried`) sind drin.
Fehlercodes aus F4a: `year_closed` ist in `web/finanzen/src/lib/errors.ts` bekannt; `/count` zeigt bei geschlossenem Jahr „Das Geschäftsjahr ist abgeschlossen. Darin wird nichts mehr gebucht oder storniert.“ (Test `count.test.tsx`, `year_closed` 409) – verständlich, kein Text ergänzt. Neue Codes `opening_carried` und `checklist_changed` betreffen nicht `/count` (Anfangsbestand-Dialog bzw. Jahresabschluss ohne Oberfläche), keine Änderung in diesem Job.
Prüfungen: ./scripts/check – grün (# skipped 0). browsercheck --module finanzen --flow finanzen/zaehlen und --flow finanzen/buchen – je grün (4/4).
Hinweise für Reviewer: keine inhaltliche Änderung außer den Versions-/Doku-Zeilen; der Anfangsbestand-Dialog kennt `opening_carried` noch nicht (fällt auf den allgemeinen Fehlertext zurück) – Folge für F4b.

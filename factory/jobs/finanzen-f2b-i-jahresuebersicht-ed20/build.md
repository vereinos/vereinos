## Runde 1
Status: FERTIG
Commits: b1aa3b48 finanzen: annual overview page, printouts, CSV and balance (F2b-i)
Geändert:
- `modules/finanzen/internal/webui/webui.go` (+Test): `CSP(core, styles...)` nimmt Style-Hashes wie spenden.
- `modules/finanzen/internal/api/ui.go`, `server.go`, `ui_test.go`: `uiCSP` übergibt `printout.StyleSource`; `TestUICSP` prüft die ganze CSP (Style-Hash, kein `unsafe`, kein fremder Host), `/overview` als App-Route.
- `modules/finanzen/internal/printout/wording_test.go`: `TestUIWording` liest `web/finanzen/src/locales/de.json` und vergleicht `overview.light.{name,state,reason,red,yellow}` und `overview.notes.*` mit `lightNames`, `stateWords`, `reasonNotes` (`%d` ↔ `{{year}}`), `redNotes`, `yellowNote`, `NoTaxAdvice`, `Depreciation`, `vatNote + "."`; kein § 23a in der UI.
- `web/finanzen/src/pages/overview.tsx` (neu): Seite `/overview` mit sechs Abschnitten, Aktionen Bericht/Arbeitsstand (`openPrintout`) und CSV, Leer-/Lade-/Fehlerzustände.
- `web/finanzen/src/lib/{balance,share,files}.ts` (neu): laufender Bestand (Regel wie `balances`), Anteil per BigInt abgerundet wie `sharePercent` in Go, `saveFile` aus beitraege.
- `lib/api.ts`: gemeinsames `send`, `getBlob`, `overview/report/overviewPage/overviewCSV`; `api/hooks.ts`: `useOverview`, `keys.overview` (wird nach Buchen, Storno und Anfangsbestand neu geladen).
- `pages/ledger.tsx`, `components/entry-list.tsx`: Endbestand-Zeile aus der Übersicht, Spalte/Zeile „Bestand danach“ mit Hinweis (Reihenfolge der Belegnummern, kein Tagesbestand; ohne Anfangsbestand ab 0) und HelpLink `#bestand`, per `aria-describedby` verbunden.
- `lib/nav.ts`, `app.tsx`: Menüeintrag Übersicht (`chart`) zwischen Buchen und Einrichten, Route.
- `types.ts`, Locales de/en (`overview.*`, `nav.overview`, `ledger.closing`, `ledger.balance*`, `ledger.col.balance`).
- Tests: `overview.test.tsx` (neu), `ledger.test.tsx`, `lib/balance.test.ts`, `i18n.test.tsx`, `rights.test.tsx` (Menü), `reverse.test.tsx` (Übersicht lädt nach Storno neu), `test/fake-server.ts` (Übersicht aus den Buchungen gerechnet, Druck-/CSV-Routen), `test/print.ts`.
- `docs/hilfe/{de,en}/finanzen-auswertung.md` (neu, 44 Zeilen, `#uebersicht #ampeln #bericht #bestand`), Verweis aus `finanzen.md` (ohne neue Zeile), `hilfe_test.go` (Pflichtanker, Seitenliste, Wortlaut-Prüfung).
- `web/e2e/flows/finanzen/uebersicht.spec.ts` (neu) + `docs/browserpruefung.md`: Ablauf Übersicht, Druckfenster (`blob:`, `opener` null, Stil greift unter Shell-CSP), CSV-Download, Kassenbuch mit Bestand.
- `modules/finanzen/README.md`, `module.json` 2026.11.11.

Prüfungen: `./scripts/check` – grün („skipped 0“, 388 vitest der finanzen-Oberfläche). `./scripts/browsercheck --module finanzen` – grün, 24/24 (alle Abläufe inkl. `finanzen/uebersicht` und `sdk/nav`, 360 px/Desktop, hell/dunkel), Exit 0.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Dateiname der CSV:** Die Spec verlangt `finanzen-<jahr>.csv`; der Server nennt sie in `Content-Disposition` weiterhin `jahresuebersicht-<jahr>.csv`. Die Oberfläche setzt den Namen der Spec; der Server blieb unverändert (keine Backend-Änderung außer CSP erlaubt).
- **vat_not_in_module:** „erster Satz von `vatNote`“ habe ich als `vatNote + "."` umgesetzt („Umsatzsteuer rechnet das Modul nicht. Entfällt die Kleinunternehmerregelung, Steuerberatung hinzuziehen.“) – das ist der Text des Drucks ohne den § 23a-Teil mit Jahresbetrag. Wer wirklich nur den ersten Satz will: eine Zeile in de/en.json und im Go-Test.
- **Gelb-Satz:** steht bei `yellow` ohne `reason`. Beim gelben „Kleinunternehmer, laufendes Jahr“ mit `next_year_no_small_business` steht stattdessen der Grund-Satz, weil dieses Gelb nicht aus der 80-%-Regel kommt und der Gelb-Satz dort irreführen würde. Bei `red` mit `reason` (kommt in `limits` nicht vor) stünden beide.
- **Layout:** Bereiche, Kostenstellen und Konten sind auf allen Breiten Karten mit Beträgen rechts (ab `md` zweispaltig), keine Tabellen; die Ampelkarten haben einen 8-px-Rand links in der Token-Farbe plus Punkt, das Wort steht immer daneben.
- **Kein `web/ui` geändert**, keine Versionen anderer Module, `packaging/` unberührt. Kein neues Paket.
- Die Übersicht im Kassenbuch lädt erst, wenn ein Konto da ist; ihr Fehler zeigt nichts außer der fehlenden Endbestand-Zeile (Test).
- „Weitere laden“ führt die Summe einfach über die zusammengefügte Liste fort; der Test prüft zwei Seiten, alle fünf `kind`s, Storno, Nachtrag mit früherem Tag und dass der letzte Wert dem `closing_cents` der Fake-Übersicht entspricht (die wie `store.balances` rechnet).

## Runde 2
Status: FERTIG
Commits: b407dec6 finanzen: overview explains chain, actions and balance (F2b-i review)
Geändert:
- `web/finanzen/src/pages/overview.tsx`: Alarm „Buchungskette unterbrochen ab Buchung n“ als Titel plus Handlungszeile (`chainBrokenAction`), HelpLink „Was ist die Buchungskette?“ auf `#uebersicht` unter Alarm bzw. Kopfzeile; Knöpfe als `Action` mit je einer Erklärzeile (per `aria-describedby`), am Kassenbericht bei unterbrochener Kette der Hinweis `reportBroken` (Knopf bleibt nutzbar); „Grundlage“ je Ampel benannt (`overview.lights.basisOf.<key>`); Beträge in `Row` mit `whitespace-nowrap` (Rechtsgrundlage darf umbrechen).
- `components/page.tsx`: `HelpLink` mit `iconOnly` (Symbol, 48 px, Beschriftung nur für Screenreader).
- `components/entry-list.tsx`, `pages/ledger.tsx`: Hilfe-Symbol an der Spalte „Bestand danach“ (Tabelle) und an der Zeile jeder Karte; Betrag „Bestand danach“ in Karten `nowrap`.
- `components/{settings-form,template-picker,category-dialog,cost-center-dialog}.tsx`: invalidieren zusätzlich `keys.overview`.
- Locales de/en: `chainIntact` („… alle unverändert (Kette intakt)“), `chainBroken`, neu `chainBrokenAction`, `chainHelp`, `reportHint`, `printHint`, `csvHint`, `reportBroken`, `lights.basisOf.*`; `lights.limitsYear` „Grenzwerte des Jahres“/„Limits of the year“; `lights.basis` entfernt; `ledger.closing` „Endbestand des Jahres über alle Buchungen (Stand …)“; `ledger.balanceNote` kurz und in Alltagssprache (en geglättet).
- `docs/hilfe/{de,en}/finanzen-auswertung.md`: Handlungsanweisung bei unterbrochener Kette, Bedeutung der Grundlage je Ampel, Grund für „Entwurf“ (Prüfvermerk der Kassenprüfung kann die Kasse noch nicht aufnehmen; Bericht erst nach der Kassenprüfung vorlegen – wie `docs/finanzen-verfahren.md` Abschnitt 10, ohne Termin- oder Versionsversprechen), Arbeitsstand „nicht für die Versammlung“, Endbestand gilt fürs ganze Jahr, Bestand danach kann vom gezählten Bargeld abweichen. `hilfe_test.go`: englischer Pflichtsatz angepasst („**not the balance of a single day**“).
- Tests: `overview.test.tsx` (Erklärzeilen je Knopf, Alarm mit Handlungszeile, HelpLink, Warnung am Bericht, Knopf nicht gesperrt, Grundlage je Ampel), `ledger.test.tsx` (Hilfe an Spalte/jeder Karte, neuer Endbestand-Text), `settings.test.tsx` (Übersicht nach Speichern invalidiert), `i18n.test.tsx` (neue Schlüssel de+en).

Prüfungen: `./scripts/check` – grün („all checks passed“, `# skipped 0`, 388 vitest finanzen). `./scripts/browsercheck --module finanzen` – grün, 24/24, Exit 0.

Review-Punkte:
- UX 1 (Kette, mittel): behoben (Handlungszeile, HelpLink `#uebersicht`, Warnung am Kassenbericht-Knopf ohne Sperre, Kopfzeile „alle unverändert (Kette intakt)“, Hilfe).
- UX 2 (Knöpfe, mittel): behoben (je Knopf eine Zeile; Hilfe nennt den Grund für „Entwurf“ gemäß Verfahrensdoku).
- UX 3 (Bestand danach, mittel): (a) und (b) behoben – kurzer Text de/en, Hilfe-Symbol an Spalte bzw. an jeder Karten-Zeile. (c) Kennzeichen bei abweichender Reihenfolge: nicht umgesetzt (vom Review als „später“ markiert).
- UX 4 (Endbestand fürs ganze Jahr): behoben (Text und Hilfe).
- UX 5 (Grundlage): behoben (Bezeichnung je Ampel, Hilfe).
- UX 6 („Grenzwerte aus“): behoben („Grenzwerte des Jahres“). Der Druck (Go) sagt weiter „Grenzwerte aus“ – nicht im Wortlaut-Test, Backend unverändert.
- UX 9 (Englisch): behoben.
- UI 1 (nowrap): behoben. UI 2, UI 3: nur zur Kenntnis.
- Code 1 (Invalidierung): behoben. Code 3: nur zur Kenntnis.
- Offen (niedrig, nicht nur Text): UX 7 (Hinweis „als PDF speichern“ am Handy nach dem Druck – steht in der Hilfe), UX 8 (Satz über alle grauen Ampeln – je Karte erklärt), Code 2 (`lightNotes` bei `red` mit `reason` wie der Druck nur den Grund – Fall kommt in `limits` nicht vor).

Hinweise für Reviewer:
- Freigegebene Ampel-/Hinweissätze (`overview.light.*`, `overview.notes.*`) unverändert, `TestUIWording` grün; alle neuen Erklärungen sind zusätzliche Schlüssel (`overview.lights.basisOf` liegt bewusst unter `lights`, nicht unter `light`).
- Das Hilfe-Symbol steht an jeder Karte des Kassenbuchs (am Handy) – bewusst „direkt an der Zeile“ laut Review; am Desktop nur einmal im Spaltenkopf.

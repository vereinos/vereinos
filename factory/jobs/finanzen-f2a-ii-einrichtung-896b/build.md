## Runde 1
Status: FERTIG
Commits: ba564cc5 finanzen: setup pages for years, accounts, categories (F2a-ii)
Geändert:
- `modules/finanzen/internal/coredir/coredir.go` (+Test): neue Methode `Departments` (nur `id`, `name`), `DepartmentIDs` baut darauf auf.
- `modules/finanzen/internal/api/server.go`, `categories.go`: Route `GET /api/departments` (`finanzen.einrichten`), ohne Kern bzw. bei Fehler `503 core_unavailable`; `Directory` um `Departments` erweitert.
- `modules/finanzen/internal/api/costcenters_test.go`: Tabellentest `TestDepartments` mit `fakecore` (401, 403 für nur lesen und für buchen/abschließen, 200 mit genau `id`/`name`, 503 bei 500 und 403 vom Kern, kein Prüfeintrag, keine Namen im Log).
- `api/records.go`, `docs/datenschutz/finanzen.md`: `department_directory` sagt jetzt, dass die Namen in der Antwort an die Oberfläche gehen (kein neuer Eintrag, keine neue Datenart).
- `webui_test.go`, `ui_test.go`: `/settings`, `/accounts`, `/categories` liefern die Shell.
- `module.json`: 2026.11.9 (keine Migration, kein neues Manifest-Recht – `core.departments.read` war schon da).
- `web/finanzen/src/types.ts`: `RIGHT_SETUP`, Typen der Einrichtung, `isArea`; `lib/rights.ts` (`setup`), `lib/nav.ts` (Eintrag „Einrichten“, Symbol `settings`, aktiv auch auf `/accounts`, `/categories`), `lib/api.ts`, `api/hooks.ts` (`useDepartments`, ohne Retry), `lib/errors.ts` (13 neue Codes, `invalid_year`).
- `lib/setup.ts` (+Test): Muster und `parseOpening` (Girokonto negativ, Barkasse nicht, Obergrenze).
- Bausteine `components/`: `year-card`, `settings-form`, `account-dialog`, `opening-dialog`, `template-picker`, `category-dialog`, `cost-center-dialog`; Hilfen `choice`, `check`, `yes-no`, `read-only`, `lib/return-focus.ts`. Alle nehmen `onDone`, keine hängt an einer Seite.
- `form-dialog.tsx`, `confirm-dialog.tsx`: optionales `hold` – während eines Aufrufs sind alle Knöpfe aus und Escape wartet; Vorgabe aus, das Storno bleibt also unverändert.
- Seiten `pages/settings.tsx`, `accounts.tsx`, `categories.tsx`, Schutz `pages/setup-page.tsx` („Kein Zugriff“ ohne `finanzen.einrichten`, dann lädt nichts); `app.tsx` Routen.
- `pages/ledger.tsx`: leerer Zustand mit Link „Kasse einrichten“ bzw. Satz „Das macht, wer die Kasse einrichten darf“; Hilfe dort `#einrichten`.
- `lib/booking.ts`: `isArea`-Guard statt `as Area`, wirft ohne Bereich; `area-chip.tsx` nutzt ihn auch.
- Locales de/en: `settings.*`, `accounts.*`, `categories.*`, `costCenters.*`, neue Fehlertexte, `ledger.emptyText` ohne „folgt“.
- Tests: `settings.test.tsx`, `accounts.test.tsx`, `categories.test.tsx`, `lib/booking.test.ts`, `lib/setup.test.ts`, Ergänzungen in `rights.test.tsx`, `ledger.test.tsx`, `i18n.test.tsx` (Codes, Hilfe-Anker, „folgt“/„F2a-ii“ in Locales und README); `test/fake-server.ts` kennt die Einrichtungsrouten.
- Hilfe: `docs/hilfe/{de,en}/finanzen.md` ohne „folgt“, kurzer Abschnitt `#einrichten`; neue Seite `finanzen-einrichten.md` mit `#geschaeftsjahr`, `#einstellungen`, `#konten`, `#anfangsbestand`, `#kategorien`, `#kostenstellen`; `hilfe_test.go` (Pflichtanker, Seitenliste, Wortlaut-Test gegen „folgt“/„F2a-ii“).
- `modules/finanzen/README.md`: drei Seiten unter „Oberfläche“, `GET /api/departments` unter „API“, kein „F2a-ii“ mehr.
- E2E: neuer Ablauf `web/e2e/flows/finanzen/einrichtung.spec.ts`; `steps.ts` prüft den offenen Restore-Dialog bei 360 px (Fokus im Dialog, axe, Überlauf), `expectHelp` mit Seitenparameter; `docs/browserpruefung.md` ergänzt.

Prüfungen: `./scripts/check` – grün (`# skipped 0`, „all checks passed“). `./scripts/browsercheck --module finanzen` – Exit 0, 20/20 grün (buchen, einrichtung, storno, wiederherstellung, sdk/nav je 4 Ansichten), nur 9 axe-Hinweise „ungeprüft“.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung Hilfe:** `docs/hilfe/hilfe_test.go` erlaubt höchstens 60 Zeilen je Seite; mit allen sechs Abschnitten hätte `finanzen.md` 80. Deshalb steht dort nur `#einrichten` (mit Link), die übrigen fünf Anker plus `#einstellungen` stehen auf der neuen Seite `/hilfe/finanzen-einrichten` (Konvention „a longer one is split“, wie `spenden-bestaetigungen`). Die Oberfläche verlinkt entsprechend.
- **Abweichung „alle Formulare in Dialogen“:** Die Einstellungen (`settings-form`) und die Vorlagenwahl (`template-picker`) stehen inline auf der Seite (wie in web/spenden); so passen sie ohne Umbau in den Assistenten. Konten, Anfangsbestand, Kategorien, Kostenstellen sind Dialoge.
- Deaktivieren/Wieder aktivieren: Der Knopf steht im Ändern-Dialog; die Rückfrage ersetzt den Formulardialog (kein verschachteltes Modal). Bei Kostenstellen gibt es „aktiv“ als Häkchen nur beim Anlegen, danach nur mit Rückfrage.
- Fokus zurück: `useReturnFocus` merkt sich den auslösenden Knopf selbst (nicht `activeElement`, Safari fokussiert Knöpfe beim Klick nicht); fehlt er danach (erstes Jahr eröffnet), geht der Fokus an die Überschrift „Geschäftsjahre“.
- Abteilungen, die schon eine Kostenstelle haben, sind in der Auswahl aus („hat schon eine Kostenstelle“); eine eigene, die der Kern nicht (mehr) nennt, steht mit ihrer Kennung da.
- Konto anlegen: Bereich ist mit „ideeller Bereich“ vorbelegt (änderbar, auch „kein Vorschlag“); bei Kategorien ist der Bereich Pflichtwahl ohne Vorbelegung.
- Betragsfeld des Anfangsbestands hat `inputmode="decimal"` wie verlangt; auf iOS fehlt dort das Minus – ein negativer Girokonto-Bestand braucht dann die Textausgabe des Systems. Bitte entscheiden, ob für Girokonten `text` besser wäre.
- `web/ui` und `packaging/` unverändert; Assistent und API-Vorbereitung in `steps.ts` unberührt (F2a-iii).
- Der Restore-Dialog wird von dem Projekt geprüft, das zuerst kommt; ein Desktop-Projekt stellt dafür kurz auf 360 × 780 um (Zielgrößen prüft der Runner nur in Touch-Projekten).

## Runde 2
Status: FERTIG
Commits: c8b194b0 finanzen: setup order, minus on iOS, clearer texts (F2a-ii review)
Geändert:
- `lib/setup.ts` (+Test): `amountKeyboard(kind)` – BANK `inputMode="text"`, `autoCapitalize="off"`, `spellCheck=false`; CASH `decimal`. `components/opening-dialog.tsx` nutzt es; Parser unverändert (nimmt „-“ und „−“).
- `lib/money.ts` (+Test): `formatSigned` mit echtem Minus U+2212; `pages/accounts.tsx` zeigt negative Anfangsbestände als „−12,50 € (überzogen)“, die Erfolgsmeldung im Anfangsbestand-Dialog ebenfalls mit U+2212.
- `pages/settings.tsx`: Geschäftsjahr zuerst, dann Karten „2. Konten und Anfangsbestände“, „3. Kategorien und Kostenstellen“ (mit „erledigt“ + Häkchen, sobald es etwas gibt), dann Einstellungen; Untertitel nennt die Reihenfolge; Kopf-Hilfe zeigt auf `/hilfe/finanzen-einrichten`.
- `components/year-card.tsx`: Überschrift „1. Geschäftsjahr“, Rückfrage „… lässt sich nie wieder löschen. Als nächstes kannst du danach das Jahr {{next}} eröffnen.“, Knopf „Jahr {{year}} eröffnen“ / „Open year {{year}}“ (de/en gleich, auch `openNext` en).
- `components/account-dialog.tsx`, `category-dialog.tsx`: Hilfelink „Welcher Bereich?“ (`/hilfe/finanzen#bereich`) unter dem Bereich, Bereichs-Hinweise mit Beispiel; `as Area` durch `isArea` ersetzt.
- `locales/de.json`, `en.json`: `ledger.emptyText` nennt den Weg (erst Jahr, dann Konten unter „Einrichten“), `ledger.setUpOther` = Satz aus `noAccess.setup` („… Frag den Vorstand oder die Kasse.“); `opening_locked` und `openingText`: Anfangsbestand gesperrt, sobald auf dem Konto im Jahr gebucht ist, Unterschied per Korrekturbuchung (Storno hilft nicht, es legt selbst Buchungen an); Rolle ohne „Kennung/Rollenverwaltung/Monatsanker“; Kleinunternehmer-Hinweis nennt die Wirkung (nur Ampel der Jahresübersicht); Kostenstellen „optional“ statt „frei“; Vorlagen-Hinweise ohne feste Anzahlen, mit Beispielen.
- `docs/hilfe/{de,en}/finanzen-einrichten.md`: Anfangsbestand gesperrt + Korrekturbuchung, volle Tastatur beim Girokonto.
- Tests: `accounts`, `settings` (Reihenfolge, „erledigt“ nur mit Inhalt, neuer Rückfrage-Text/Knopf), `ledger`, `rights`; Browserablauf `einrichtung.spec.ts` (inputmode text, „−12,50 € (überzogen)“, Kopf-Hilfe ohne Anker; `expectHelp` erlaubt leeren Abschnitt).
- Spec: Nachtrag zur Abweichung von `inputmode="decimal"` (Entscheidung Orchestrator).
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --module finanzen – grün, 20/20 (Exit 0)
Review-Punkte:
- UI 1 / UX 2 / Code 2 (inputMode iOS): behoben wie entschieden (BANK text, CASH decimal), Spec-Nachtrag.
- UX 1 (Reihenfolge /settings): behoben (Jahr oben, Nummern, „erledigt“, Satz im Kopf).
- UX 3 (ledger.emptyText): behoben; ohne Recht derselbe Satz wie im Kein-Zugriff-Text. Hilfelink bleibt `/hilfe/finanzen#einrichten`, weil der i18n-Test verlangt, dass jeder Abschnitt von finanzen.md verlinkt ist, und dieser Abschnitt auf die Unterseite weiterführt.
- UI 2 (Minus U+2212 + „überzogen“): behoben (Kontenliste und Meldung).
- UX 4 (Rolle/Monatsanker): behoben. UX 5 (Kleinunternehmer-Wirkung): behoben, ohne „weiß ich nicht“-Option (Vorgabe bleibt „Ja“, Hinweis sagt, dass es für die meisten Vereine gilt).
- UX 6 („frei“ → optional): behoben bei Kostenstellen. UX 7 (Bereiche erklären): Hilfelink + Beispiel in den Hinweisen.
- UX 8 (opening_locked Korrekturweg): behoben, fachlich: Korrekturbuchung (kein Storno).
- UX 9 (feste Anzahlen): behoben. UX 10 (Rückfrage/Knopf de/en): behoben.
- UX 11 (Hilfe-Links): Konten/Kategorien zeigten schon auf `/hilfe/finanzen-einrichten#konten`/`#kategorien`; jetzt auch Einrichten-Seite und Bereich in den Dialogen.
- Code 1 (`as Area`): behoben mit `isArea`.
- Offen (bewusst nicht übernommen): UI 3 (whitespace-nowrap/Menü für Aktionsknöpfe in der Konten-Tabelle) – Layoutfrage, kein Text; UI 4 (gemeinsame Listenkarten-Komponente) – laut Orchestrator nicht nötig; UX 8 zweiter Teil (Sperre schon in der Liste zeigen) – braucht `opening_locked` in `GET /api/accounts`, steht in der Spec unter „Später“; „Später/weiß ich nicht“ bei Kleinunternehmer; Felder „Name auf Englisch (frei)“, „Sachkonto (frei)“, „IBAN (frei)“ behalten das Wort „frei“ (UX 6 nannte nur Kostenstellen).
Hinweise für Reviewer: Der Knopf der Jahres-Rückfrage heißt jetzt genauso wie der Knopf auf der Seite („Jahr 2027 eröffnen“); die Tests suchen ihn im Dialog. `formatSigned` wird nur bei Anfangsbeständen genutzt, Kassenbuch/Buchungen bleiben bei `formatCents`.

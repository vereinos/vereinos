# Finanzen F2a-iii: Einrichtungs-Assistent der Vereinskasse

## Ziel
Wer die Vereinskasse hinzufügt, findet heute die Einrichtung nur über das Menü „Einrichten“ und muss selbst wissen, in welcher Reihenfolge Jahr, Konten, Anfangsbestände, Kategorien und Einstellungen kommen. Der Kern zeigt dafür weder Karte noch Stand. Danach führt ein Assistent nach `vos-setup.v1` (wie spenden S4b-iii) Schritt für Schritt durch die Einrichtung. Er baut auf den Bausteinen aus F2a-ii auf. Die Browser-Abläufe richten die Kasse über diesen Assistenten ein und nicht mehr über die API.

## Umfang
- **Manifest** `modules/finanzen/module.json`: `provides.setup {"path":"/setup","right":"finanzen.einrichten"}`, Version **2026.11.10**. `finanzen` bleibt in `packaging/unreleased-modules`.
- **Migration `0005_setup.sql`** (wörtlich wie spenden `0006`): Tabelle `setup` mit `id = 1` (CHECK), `state` (`open|later|dismissed|done`, CHECK) und `updated_at`, ohne Person. Fehlt die Zeile, gilt `open`. Der Code kommt in `internal/store/setup.go`, Handler in `internal/api/setup.go`.
- **Fortschritt aus den Daten (Vorschlag, 4 Schritte, ohne Kernaufruf):**
  1. *Geschäftsjahr*: Es gibt mindestens ein offenes Geschäftsjahr.
  2. *Konten*: Es gibt mindestens ein aktives Konto, und jedes aktive Konto hat im jüngsten offenen Jahr einen Anfangsbestand (0 zählt) oder ist dort schon gesperrt, weil gebucht wurde. *Begründung:* Kassenbestand und Kassenzählung brauchen den Anfangsbestand jedes Kontos. Der typische Fehler ist ein zweites Konto, bei dem er vergessen wurde. Ein gesperrtes Konto kann man nicht mehr nachtragen, deshalb darf es den Schritt nicht für immer offen halten.
  3. *Kategorien*: Es gibt mindestens eine aktive Kategorie (aus einer Vorlage oder selbst angelegt). Kostenstellen sind freiwillig und zählen nicht.
  4. *Einstellungen*: `settings.updated_at` ist gesetzt. *Begründung:* `small_business` hat die Vorgabe 1. Nur ein gespeichertes Formular zeigt, dass die Frage nach der Kleinunternehmerregelung bewusst beantwortet wurde.
- **`GET /vos/setup`** (Aufruf-Token, ohne `subject`, `405` mit `Allow: GET`) liefert `{"contract":"vos-setup.v1","module":"finanzen","state","steps":{"done","total":4}}`, ohne Texte und ohne URL.
- **`GET /api/setup`** (`finanzen.einrichten`) liefert `state`, je Schritt `done` und `year` (das jüngste offene Jahr oder `null`). **`PUT /api/setup {state}`** (`finanzen.einrichten`, Origin-Prüfung wie bei den übrigen schreibenden Routen) nimmt nur `later`, `dismissed` und `done`. Alles andere und jedes unbekannte Feld ergibt `400 invalid`. Der Aufruf ist idempotent. „Fertig“ geht auch, wenn Schritte offen sind.
- **`GET /api/accounts?year=`**: Jedes Konto bekommt `opening_locked` (bool). Es ist `true`, wenn das Konto im Jahr Buchungen hat (dieselbe Regel wie `ErrOpeningLocked`). Ohne `year` ist es immer `false`. In der Liste (Seite und Assistent) steht dann statt „Anfangsbestand“ der Hinweis „gebucht, Anfangsbestand bleibt“. Der Dialog öffnet sich dafür nicht.
- **Oberfläche** `web/finanzen/src/pages/setup.tsx` unter `/setup?step=n` mit `SetupWizard` aus `@vereinos/ui`, eingepackt in `SetupOnly`:
  1. *Geschäftsjahr*: `YearCard`.
  2. *Konten und Anfangsbestände*: Kontenliste des Jahres aus Schritt 1 mit „Konto anlegen“ (`AccountDialog`) und „Anfangsbestand“ (`OpeningDialog`). Die Liste wird dafür aus `pages/accounts.tsx` als Baustein `components/account-list.tsx` herausgelöst und von Seite und Assistent gemeinsam genutzt. Ohne offenes Jahr steht dort ein Hinweis mit Sprung zu Schritt 1.
  3. *Kategorien*: `TemplatePicker` und die Zahl der Kategorien, dazu ein aufklappbarer Teil „Kostenstellen (optional)“ mit Liste und `CostCenterDialog`. Einzelne Kategorien ändert man weiter auf `/categories` (Link).
  4. *Einstellungen*: `SettingsForm`. „Weiter“ speichert.
  5. *Zusammenfassung*: Stand je Schritt, Sprung zum Schritt und „Fertig“.
- **Einstiege:** Knopf „Einrichtungs-Assistent“ auf `/settings` und Link „Kasse einrichten“ im leeren Kassenbuch (`ledger.setUp`) führen zu `/setup`, beides nur mit `finanzen.einrichten`. *Annahme:* Es gibt keinen neuen Menüeintrag, denn die drei Einträge passen bei 360 px gerade in die Leiste. Die Kern-Karte und die Modulübersicht kommen von selbst über `provides.setup`.
- **Kleinkram F2a-ii:** In de wird „(frei)“ zu „(optional)“ bei `nameEn`, `chart` und `iban` (en sagt schon „optional“). `category-dialog.tsx`: Statt des stillen `return` bei `!isArea` erscheint die Meldung am Feld Bereich. Konten-Tabelle ab 840 px: Die Spalte der Aktionsknöpfe bekommt `whitespace-nowrap`, die Knöpfe stehen in einer Zeile.
- **Browser-Abläufe:** Die API-Vorbereitung `ensureSetup` in `web/e2e/flows/finanzen/steps.ts` entfällt. Ein neues `setupByWizard(page)` öffnet unter demselben `withLock` `/setup` und erledigt über die Oberfläche nur die offenen Schritte: Jahr von heute, Vorlage SPORT, K1/B1 mit Anfangsbeständen, Einstellungen, dann „Fertig“. `einrichtung.spec.ts` prüft zusätzlich alle Schritte des Assistenten. Dazu ein Eintrag in `docs/browserpruefung.md`.
- **Doku:** README (Route, API, `opening_locked`, Stand „F2a-iii“). In `docs/hilfe/{de,en}/finanzen-einrichten.md` kommt der Anker `#assistent` dazu, die Datei bleibt bei höchstens 40 Zeilen.
- **Tests:** Go für Store, Migration und Handler, `conformtest.Setup` mit `Raw`. Dazu vitest für Seite, Liste und Rechte sowie ein webui-Test, dass `/setup` die SPA lädt.

## Nicht im Umfang
Stand je Person. „Jetzt nicht“ direkt auf der Kern-Karte. Eine Rollenauswahl für `notify_role`. Das Ändern oder Deaktivieren von Kategorien im Assistenten. „Kostenstelle (frei)“ im Buchungsformular. Eine gemeinsame Listenkarten-Komponente (UI 4). Die Freigabe von `finanzen` in den Katalog.

## Akzeptanzkriterien
1. `vos module validate modules/finanzen/module.json` ist mit `provides.setup` grün, und `./scripts/check` ist grün (Version 2026.11.10).
2. `conformtest.Setup` mit `Raw` besteht: `401` ohne Token und mit gefälschtem Token, `405` für `POST`, gültige Antwort ohne `subject`.
3. Tabellentest Fortschritt: Ohne Daten gilt `open` mit `{0,4}`. Jeder Schritt einzeln erhöht `done`. Ein zweites aktives Konto ohne Anfangsbestand macht Schritt 2 wieder offen, ein deaktiviertes nicht, und ein im Jahr bebuchtes Konto ohne Anfangsbestand zählt als erledigt. Gespeicherte Einstellungen mit `small_business` 1 zählen, die Vorgabe allein nicht. Ein geschlossenes Jahr allein lässt Schritt 1 offen.
4. `PUT /api/setup` mit `later`, `dismissed` oder `done` ändert `state` in `/vos/setup`. `open`, ein unbekannter Wert und ein zusätzliches Feld ergeben `400 invalid`. Ein zweiter gleicher Aufruf liefert dieselbe Antwort. Ohne Sitzung kommt `401`, nur mit `finanzen.lesen`, `buchen` oder `bestaetigen` `403`, und ein `PUT` ohne passenden Origin wird abgelehnt.
5. Die Migration 0005 läuft auf einer Datenbank mit Stand 0004 und Daten (Konten, Buchungen, Entwürfe) ohne Verlust. `setup` lässt nur `id = 1` und die vier Zustände zu.
6. `GET /api/accounts?year=` liefert `opening_locked` richtig für ein Konto mit und eines ohne Buchung im Jahr, ohne `year` immer `false` (Go-Test). In der Kontenliste öffnet ein gesperrtes Konto keinen Dialog und zeigt den Hinweis (vitest).
7. vitest Assistent: Jeder Schritt zeigt „Später“ und „Jetzt nicht“. „Später“ sendet `later`, „Jetzt nicht“ `dismissed` und „Fertig“ `done`, danach geht es mit einer Meldung zu `/`. Während eines Aufrufs sind alle Knöpfe gesperrt, und der Schritt steht in `?step=n`.
8. vitest Schritte: Schritt 2 ohne offenes Jahr zeigt den Hinweis mit Sprung zu Schritt 1. Ein Anfangsbestand, der in Schritt 2 gesetzt wird, erscheint ohne Neuladen in Liste und Zusammenfassung. Schritt 3 legt über die Vorlage Kategorien an, und die Kostenstellen lassen sich aufklappen. Schritt 4 speichert über `PUT /api/settings`, `unknown_role` steht am Feld. Die Zusammenfassung nennt offene Schritte.
9. Knopf auf `/settings`, Link im leeren Kassenbuch und die Seite `/setup` gibt es nur mit `finanzen.einrichten`, sonst „Kein Zugriff“ (Tabelle in `rights.test.tsx`). Ein direkter Aufruf von `/setup` lädt die SPA (webui-Test).
10. Kleinkram: In de enthalten `nameEn`, `chart` und `iban` „(optional)“ statt „(frei)“ (i18n-Test). Ein ungültiger Bereich im Kategoriedialog zeigt eine Meldung am Feld (vitest). Die Aktionsspalte der Konten-Tabelle hat `whitespace-nowrap`. `no-fixed-colors.test.ts` ist grün.
11. `steps.ts` sendet keine schreibenden `fetch`-Aufrufe mehr (`ensureSetup` gibt es nicht mehr, ein grep-Test oder eine Durchsicht im Review prüft das). `./scripts/browsercheck finanzen` ist grün mit allen Abläufen: Einrichtung über den Assistenten bei 360 px und am Desktop, hell und dunkel, ohne CSP-Verstoß, Konsolenfehler und axe-Befund, nach jedem Schrittwechsel liegt der Fokus auf der Überschrift.
12. README und Hilfe (de/en, `#assistent`, höchstens 40 Zeilen) nennen den Assistenten, `/api/setup` und `opening_locked`.

## Sicherheit & Datenschutz
- Lesen und Schreiben des Assistenten-Stands verlangen `finanzen.einrichten`. Das prüft der Server, die Oberfläche blendet nur aus. `/vos/setup` antwortet nur mit gültigem Aufruf-Token.
- `setup` speichert keine Person, deshalb gibt es keinen neuen Eintrag in `/vos/records` und keine Änderung an Export und Löschung. Ein Zustandswechsel braucht keinen Prüfeintrag. Jahr, Konten, Anfangsbestände und Einstellungen schreiben ihre Prüfeinträge wie bisher (`OPENING_SET` usw.).
- `opening_locked` verrät nur, ob gebucht wurde. Das sieht wer `finanzen.lesen` hat im Kassenbuch ohnehin. Eine Abfrage je Liste (EXISTS, kein N+1).
- Modulgrenze: nur `sdk/`. `/vos/setup` ruft den Kern nicht auf (schnell, kein Circuit-Breaker).

## Bedienung
`SetupWizard` mit „Später“ und „Jetzt nicht“ auf jedem Schritt und dem `hint` „Jederzeit fortsetzen unter Vereinskasse → Einrichten oder Verwaltung → Module.“ Texte stehen unter `setup.*` in `web/finanzen/src/locales/{de,en}.json`, in der Sprache von Ehrenamtlichen (kein „SKR“, kein „Store“). Material-3-Tokens, bedienbar mit Tastatur, 360 px und Desktop. Jeder Schritt hat einen Hilfelink auf den passenden Anker in `finanzen-einrichten`.

## Vorbild
spenden S4b-iii und beitraege B4b-ii: Vertrag, Migration, Store, Handler und Seitengerüst übernehmen wir fast wörtlich. Von OpenJVerein übernehmen wir die Reihenfolge Geschäftsjahr, Konten mit Anfangsbestand und erst dann Buchungsarten. Von YunoHost übernehmen wir: Fragen bei der Einrichtung mit Vorgaben, die später auf den Einrichten-Seiten änderbar bleiben.

## Später
- `state` auf `open` zurücksetzen, wenn ein neues Geschäftsjahr Anfangsbestände braucht (Jahreswechsel, F3).
- Rollenauswahl für `notify_role` aus dem Kern. Aktionen der Konten-Tabelle als Menü, falls `nowrap` nicht reicht.
- Freigabe von `finanzen` in den Katalog nach VM-Abnahme.

## Runde 1
Status: FERTIG
Commits: 5136c470 finanzen: setup wizard with progress from the data (F2a-iii)
Geändert:
- `modules/finanzen/module.json`: `provides.setup {"/setup","finanzen.einrichten"}`, Version 2026.11.10 (`packaging/` unverändert, finanzen bleibt unreleased).
- `modules/finanzen/internal/store/migrations/0005_setup.sql`: Tabelle `setup` wörtlich wie spenden 0006.
- `modules/finanzen/internal/store/setup.go`: `Setup` (Stand aus den Daten, eine Abfrage plus eine EXISTS-Abfrage für Schritt 2) und `PutSetupState` (idempotent, kein Prüfeintrag).
- `modules/finanzen/internal/store/accounts.go`: `opening_locked` per `EXISTS` in derselben Listenabfrage (kein N+1), ohne Jahr immer `false`.
- `modules/finanzen/internal/api/setup.go`, `server.go`: `/vos/setup` (nur GET, 405 mit Allow), `GET/PUT /api/setup` mit `finanzen.einrichten`.
- Go-Tests: `store/setup_test.go` (Tabellentest Schritte inkl. zweites Konto, deaktiviert, gebucht, geschlossenes Jahr, Kostenstelle allein, Vorgabe small_business; PUT; CHECKs; Migration 0004→0005 mit Konten, Anfangsbestand, Buchungen, Entwurf und Kette), `api/setup_test.go` (conformtest.Setup mit Raw, Schritte über die API, PUT, Rechte/Origin, opening_locked), Anpassungen in `api_test.go` (Rechtetabelle), `vos_test.go`, `store_test.go`/`entries_test.go` (Version 5, 13 Tabellen), `webui_test.go` (`/setup?step=3` lädt die SPA).
- `web/finanzen/src/pages/setup.tsx`: Assistent mit `SetupWizard`, 5 Schritte, `?step=n`, Hilfe je Schritt, „Später“/„Jetzt nicht“/„Fertig“ → `PUT /api/setup` → `/` mit Meldung.
- `web/finanzen/src/components/account-list.tsx`: aus `pages/accounts.tsx` herausgelöste Liste (Karten/Tabelle), Hinweis „gebucht, Anfangsbestand bleibt“ statt Knopf, Aktionsspalte `whitespace-nowrap` + `flex-nowrap`.
- `components/settings-form.tsx`: optionaler Assistenten-Modus (ohne Überschrift/eigenen Knopf, „Weiter“ sendet per `requestSubmit`, meldet `busy`).
- `pages/categories.tsx`: `CostCenters` exportiert, mit `heading={false}` für den aufklappbaren Teil.
- `pages/ledger.tsx`: „Kasse einrichten“ → `/setup`; Abschlussmeldung des Assistenten (auch im leeren Kassenbuch).
- `pages/settings.tsx`: Knopf „Einrichtungs-Assistent“; `lib/nav.ts`: „Einrichten“ auch auf `/setup` aktiv; `app.tsx`: Route in `SetupOnly`.
- `components/category-dialog.tsx`: ungültiger Bereich → Meldung am Feld statt stillem `return` (`categoryErrors` prüft `isArea`).
- `locales/{de,en}.json`: `setup.*`, `settings.wizard`, `accounts.openingLocked`, `action.back/next`; de „(frei)“ → „(optional)“ bei `nameEn`, `chart`, `iban` und (Zusatzauftrag) `form.costCenter`.
- vitest: neues `setup.test.tsx` (Knöpfe je Schritt, Zustände, Sperre während Aufrufen, Fokus, Schritte 1–5, Zusammenfassung), `accounts.test.tsx` (gesperrtes Konto, nowrap), `rights.test.tsx` (`/setup` und die Einstiege nur mit einrichten), `i18n.test.tsx` („(optional)“, Hilfeanker `#assistent`), `categories.test.tsx` (ungültiger Bereich), Fake-Server mit `/api/setup` und `opening_locked`.
- `web/e2e/flows/finanzen/steps.ts`: `ensureSetup` entfernt, `setupByWizard` (unter `withLock('finanzen-setup')`, nur offene Schritte, Stand per lesendem `GET /api/setup`), `atStep`/`nextStep`; `einrichtung.spec.ts` läuft zusätzlich durch alle 5 Schritte.
- Doku: README (Route, API, `opening_locked`, Stand F2a-iii), `docs/hilfe/{de,en}/finanzen-einrichten.md` mit `#assistent` (31 Zeilen), `docs/browserpruefung.md`.
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --module finanzen – grün, 20/20 (alle Abläufe, 360 px und Desktop, hell/dunkel).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `web/ui` nicht geändert.
- Zusatzauftrag umgesetzt, obwohl die Spec es unter „Nicht im Umfang“ führt: „Kostenstelle (frei)“ im Buchungsformular ist jetzt „(optional)“; ebenso in der Hilfe „beim Buchen ist sie optional“.
- `GET /api/setup` liefert die Schritte unter den Schlüsseln `fiscal_year`, `accounts`, `categories`, `settings` plus `year` auf oberster Ebene.
- Schritt 2 im Assistenten bietet neben „Konto anlegen“ und „Anfangsbestand“ auch „Ändern“ (gemeinsame Liste), damit ein versehentlich angelegtes Konto dort deaktiviert werden kann.
- AK 11 (keine schreibenden `fetch` in `steps.ts`): per Durchsicht – es bleiben nur `GET /api/setup`, `GET /api/accounts`, `GET /api/restore`; kein eigener grep-Test.
- Im Ablauf `einrichtung` ist K1 meist schon gebucht (andere Abläufe); geprüft wird daher der Knopf am projekteigenen Konto `E<slot>` und für K1 Knopf oder Hinweis.
- Die Abschlussmeldung im Ablauf akzeptiert „abgeschlossen“ oder „als fertig gemerkt …“, weil ein paralleles Projekt kurz ein Konto ohne Anfangsbestand haben kann.

## Runde 2
Status: FERTIG
Commits: 3ee41f7f finanzen: wizard resumes at first open step, review fixes (F2a-iii)
Geändert:
- `web/finanzen/src/lib/setup.ts`: `firstOpenStep(steps)` – erster offener Schritt, alles erledigt → 5.
- `web/finanzen/src/pages/setup.tsx`: ohne `?step` Start bei `firstOpenStep` (einmal beim Öffnen festgehalten, damit der Assistent nicht springt, wenn ein Schritt erledigt wird); gesetztes `?step` gilt; Chevron an „Kostenstellen (optional)“ (`aria-hidden`, `group-open:rotate-180`, ohne Animation bei `motion-reduce`); Intro-Abstand kleiner (`gap-3`, Hilfelink `-mb-2`, Zielgröße 48 px bleibt); Link `/categories?from=setup`; Satz in der Zusammenfassung, dass alles unter „Einrichten“ einzeln änderbar bleibt; `YearCard wizard`.
- `components/year-card.tsx`: Prop `wizard` – Überschrift nur für Screenreader (`sr-only`, bleibt Fokus-Ziel und Name der Region), ohne zweiten Hilfelink und Erklärsatz; „Jahr n eröffnen“ nur, solange kein Jahr offen ist.
- `pages/categories.tsx`: mit `?from=setup` oben „Zurück zum Assistenten“ → `/setup?step=3`; Hilfelink der Kostenstellen im Assistenten `-ms-3` (nicht mehr eingerückt).
- `components/account-list.tsx`: „gebucht, Anfangsbestand bleibt“ sichtbar wie bisher (für Screenreader verborgen), dazu `sr-only` „K1 ist 2026 schon gebucht, der Anfangsbestand bleibt.“
- `locales/{de,en}.json`: Intro Schritt 1 („ein Geschäftsjahr ist ein Kalenderjahr“), Schritt 2 (warum der Anfangsbestand nötig ist; Stichtag bleibt der 1. Januar, auch beim Start mitten im Jahr – Rest wird nachgebucht), Schritt 3 (Bereich in einem Satz, Vorlage setzt ihn mit), `setup.summary.later`, `setup.closed.later` („Gespeichert: Du kannst jederzeit unter „Einrichten“ weitermachen.“), `accounts.openingLockedLabel`, `categories.backToWizard`.
- Tests: `setup.test.tsx` (firstOpenStep-Tabelle; `/setup` startet bei 1/4/5; `?step=1` bleibt bei allem erledigt; Start springt nicht beim Erledigen; Chevron; Schritt 1 ohne sichtbare Doppel-Überschrift und ohne „Jahr 2027 eröffnen“; Screenreader-Text am gesperrten Konto; Zusammenfassungssatz; neuer Text „Später“), `categories.test.tsx` (Rückweg nur mit `?from=setup`), `rights.test.tsx` (`/setup` landet im Fake bei Schritt 4).
- `web/e2e/flows/finanzen/einrichtung.spec.ts`: Knopf „Einrichtungs-Assistent“ führt auf `/setup` (Start beim offenen Schritt), danach `?step=1`; `href` jetzt `/categories?from=setup`.
- Doku: README (Start ohne `?step`, `year-card` im Assistenten, `?from=setup`), Hilfe de/en `#assistent` (beginnt beim ersten fehlenden Schritt; weiter 31 Zeilen).
Prüfungen: ./scripts/check – grün (# skipped 0); ./scripts/browsercheck --module finanzen – grün, 20/20 (.cache/browsercheck/20261126T100948Z).
Review-Punkte:
- UI 1 (Chevron an summary): behoben.
- UI 2 (Hilfelink Kostenstellen eingerückt): behoben (`-ms-3` nur ohne Überschrift).
- UI 3 (Leerraum Hilfe ↔ Inhalt): behoben (innerer Abstand 16→12 px, Hilfelink −8 px unten; Ziel bleibt 48 px hoch).
- UI 4 (Bezug „gebucht …“ für Screenreader): behoben per `sr-only`-Text mit Kürzel und Jahr statt `aria-describedby`, weil im Hinweis ja der Knopf fehlt und der Satz so für sich allein verständlich ist.
- UX 1 (Wiedereinstieg): behoben, mit Tests.
- UX 2 (Warum Anfangsbestand / Stichtag): behoben. Fachlich abgeglichen: Verfahrensdoku und README legen den Anfangsbestand fest auf den 1.1. (Geschäftsjahr = Kalenderjahr, Grundlage der Barkassen-Prüfung). Der Text sagt deshalb nicht „beim Start mit VereinOS“, sondern: Stichtag bleibt der 1. Januar, auch beim Start mitten im Jahr; was seitdem geschah, wird nachgebucht.
- UX 3 (Bereich erklären): behoben.
- UX 4 (Rückweg aus Kategorien): behoben mit `?from=setup` → „Zurück zum Assistenten“ (spenden/beitraege haben dafür kein Muster).
- UX 5 (Schritt 1 doppelt): behoben über Prop `wizard` an `YearCard` (kleiner Eingriff, kein Umbau); Zustandszeile mit Symbol bleibt wie in den anderen Schritten.
- UX 6 („Die Einrichtung ist gemerkt.“): behoben.
- UX 7 (Zusammenfassung „einzeln änderbar“): behoben.
- Code 1: keine Änderung nötig (laut Review). Code 2 (grep-Test AK 11): nicht umgesetzt, optional – offen.
Offene niedrige Punkte: Code 2 (optionaler Test gegen schreibende `fetch` in `web/e2e/flows/finanzen/steps.ts`).
Hinweise für Reviewer:
- Der Start ohne `?step` wird beim Öffnen des Assistenten einmal berechnet (`useState`-Initialisierer) und nicht in die Adresse geschrieben; „Weiter“/„Zurück“ setzen `?step` wie bisher.
- `YearCard` im Assistenten: die `h2` ist `sr-only`; der e2e-Ablauf findet die Region weiter über ihren Namen.
- `web/ui` unverändert, keine neue Abhängigkeit.

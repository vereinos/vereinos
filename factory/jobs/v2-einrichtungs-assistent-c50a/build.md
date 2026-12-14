## Runde 1
Status: FERTIG
Commits: c6d87719 modules: setup wizard contract (provides.setup, GET /vos/setup)
Geändert:
- `core/internal/manifest/setup.go` (neu), `manifest.go`: `Provides.Setup {path, right}`, `ValidSetupPath`, `validateSetup` (Muster, `//`, `..`, Recht in `provides.rights`), `dropInvalidSetup` für `ParseInstalled` (meldet `provides.setup` in `ignored`); in `manifest.go` nur 3 Zeilen + Kommentar (Merge mit K5-ii-e klein halten).
- `core/internal/manifest/setup_test.go`: Tabellentests Core/Schema/ParseInstalled, Manifeste Imkerei/Chat/Beiträge unverändert gültig (AK 1).
- `sdk/module.schema.json`: `provides.setup` (Pfad-Muster `^(/[A-Za-z0-9_-]+)*/?$` schließt `//` schon im Schema aus).
- `sdk/contracts/vos-setup.v1.json`, `sdk/vosconform/setup.go` (+Test): Vertrag, `ValidateSetup`, Konstanten `Setup`, `MaxSetupAnswer`, Zustände (AK 2).
- `sdk/vosconform/conformtest/setup.go` (+Test): `Setup(t, call, SetupOptions{ModuleID, Raw, Issuer, Kid, Now})`, Referenz-Handler nur im Test (AK 3).
- `core/internal/modcall/setup.go` (+Test): `SetupPath`, `MaxSetupAnswer`, `SetupTimeout` (8 s), gleichgesetzt mit SDK.
- `core/internal/modsetup/` (neu): Cache je Modul (`Status`, `Refresh`, `RefreshAll`, `Remove`, `Close`), höchstens ein Abruf je Modul (mit „again“, wenn während eines Abrufs ein Refresh kommt), `Disturbed` → kein Aufruf; Desk-Quelle `core.modsetup` (Titel ByLang aus Kern-i18n, URL = Modul-Adresse + path, Step) (AK 4, 5).
- `core/internal/modules/handler.go`, `manage.go` (+`setup_test.go`): `setup {state, url, allowed}` in `GET /api/v1/modules` über `Options.SetupState`/`Rights`; `Options.Succeeded` nach erfolgreichem Install/Update-Job (AK 6).
- `core/cmd/vos-core/modsetup_wiring.go` (+Test), `main.go`, `desk_wiring.go`, `modules_wiring.go`: Verdrahtung; `RefreshAll` beim Start, `Close` vor dem Schließen der Datenbank, `Refresh` nach Job-Erfolg und nach `UpdateManifest`, `Remove` in `Unregister`.
- `core/internal/i18n/locales/de|en.json`: `desk.moduleSetup.title`.
- `web/ui/src/components/setup-wizard.tsx` (+Test): Hülle `SetupWizard` (neue Datei, keine bestehende Komponente geändert) (AK 7).
- `web/app/src/lib/modules.ts`, `pages/admin-modules.tsx`, `components/module-dialogs.tsx` (`SetupNowLink`), Locales `modules.setup.*`; Tests `admin-modules-setup.test.tsx`, `desk.test.tsx` (AK 8).
- Doku: `sdk/pflicht-endpunkte.md` (Abschnitt „Einrichtungs-Assistent (optional)“, Tabellen, Konformität), `docs/schreibtisch.md` (`core.modsetup`), `docs/architektur.md` Abschnitt 4, `docs/hilfe/de|en/module.md` (`#einrichtungs-assistent`).
Prüfungen: ./scripts/check – grün (Go, Fuzz, Manifeste, i18n, shellcheck, Web: app 2405, ui 75 Tests). Browserprüfung `./scripts/browsercheck --core --flow core/schreibtisch` und `--flow core/module-aktionen`: beide Exit 0, 4/4 Projekte grün (nur „axe ungeprüft“-Hinweise). Keine Migration, `packaging/module-images.json` und Modulversionen unverändert.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- „Jetzt einrichten“ steht nicht im Hinzufügen-Dialog selbst (der schließt beim Start des Jobs), sondern als `SetupNowLink` aus `module-dialogs.tsx` in der Erfolgsmeldung des Install-Jobs auf der Modulseite; gezeigt nur mit `setup.url` (also Recht) und Zustand ≠ `done`, auch bei `unknown` (direkt nach der Installation hat der Kern meist noch keine Antwort).
- Der Modul-Knopf „Einrichten“ (Spec) heißt gleich wie der vorhandene Knopf für die fehlende Anmeldung; beide erscheinen praktisch nie zusammen (ohne Anmeldung/Route bleibt der Zustand `unknown`), der UX-Review sollte das trotzdem ansehen.
- Links zum Assistenten öffnen im selben Tab (wie die Schreibtisch-Karte), nicht wie „Öffnen“ in einem neuen Tab.
- `Succeeded` feuert in `recordEnd`, also nur für Jobs, die dieser Kern gestartet hat und deren Ende er beim Abfragen der Jobs sieht; zusätzlich frischt `UpdateManifest` auf, weil ein Update `provides.setup` erst nach dem Übernehmen des Manifests mitbringt.
- Recht-Prüfung in der Modulübersicht über `Options.Rights` (`roles.Service.HasRight`) statt `Authorize`, damit Modulrechte geprüft werden; ein Fehler zählt als „ohne Recht“ (Warnung ohne Inhalte).
- Browserprüfung mit einem Testmodul, das `provides.setup` anbietet, steht laut Spec unter „Später“; die gelaufenen Abläufe prüfen nur, dass Schreibtisch und Modulübersicht unverändert sauber bleiben.
- `sdk/vosconform/conformtest/conformtest_test.go` ist auf `main` schon nicht gofmt-sauber (nicht von mir, `scripts/check` prüft `sdk` nicht mit gofmt).

## Runde 2
Status: FERTIG
Commits: 374ea945 modules: name the setup wizard button apart from sign-in setup
Geändert:
- `web/app/src/locales/de.json`, `en.json`: `modules.setup.start` „Einstellungen vornehmen“/„Configure settings“, `resume` „Einstellungen fortsetzen“/„Continue settings“, `now` „Einstellungen jetzt vornehmen“/„Configure settings now“, neu `offered` (vorsichtiger Satz bei `unknown`).
- `web/app/src/pages/admin-modules.tsx` (`SetupEntry`): „fortsetzen“ nur bei `later`; `open` und `dismissed` zeigen „Einstellungen vornehmen“.
- `web/app/src/components/module-dialogs.tsx` (`SetupNowLink`): bei `unknown` Text `offered` („…hat einen Assistenten… kann ein paar Sekunden dauern“) statt „braucht noch Einstellungen“.
- `web/ui/src/components/setup-wizard.tsx` (+Test): `hint` ist Pflicht-Prop und wird immer gezeigt.
- `core/internal/modsetup/modsetup.go` (+Test `TestNoCallAfterClose`): `closed`-Flag unter `mu`, `start` startet nach `Close` keine Goroutine mehr.
- `docs/hilfe/de|en/module.md`: Satz zu Beiträgen korrigiert; neue Knopfnamen; je Knopf klar, ob Anmeldung („Einrichten“ neben „Anmeldung nicht eingerichtet“, richtet nur die Anmeldung ein) oder Einstellungen; Hinweis auf Sekunden nach dem Hinzufügen; „Alles das sehen nur…“ → Knöpfe und Karte nur Berechtigte, „Eingerichtet“ alle Leser der Modulübersicht.
- `sdk/pflicht-endpunkte.md`, `docs/schreibtisch.md`: Tabellen/Texte an neue Knopfnamen angepasst, `hint` als Pflicht genannt.
- `web/app/src/pages/admin-modules-setup.test.tsx`: neue Texte, `dismissed` → „Einstellungen vornehmen“, Erfolgsmeldung für `open` und `unknown`.
Prüfungen: ./scripts/check – grün. Browserprüfung `./scripts/browsercheck --core --flow core/module-aktionen` und `--flow core/schreibtisch`: beide Exit 0, je 4/4 grün (nur Hinweis „axe ungeprüft“).
Review-Punkte:
- UX 1 (mittel, Hilfe-Satz Beiträge): behoben (de; en war schon klar).
- UX 2 (mittel, zwei „Einrichten“): behoben – Assistenten-Knöpfe heißen jetzt „Einstellungen vornehmen/fortsetzen/jetzt vornehmen“; der Anmeldeknopf bleibt „Einrichten“. Zugängliche Namen damit verschieden (beide zusätzlich `aria-describedby` Modulname). Hilfe nennt je Knopf, was er tut.
- UX 3 (niedrig, `unknown` nach Installation): behoben (eigener Text `offered`, Hilfe erwähnt die Sekunden).
- UX 4 (niedrig, „fortsetzen“ nach „Jetzt nicht“): behoben (`dismissed` → „Einstellungen vornehmen“).
- UX 5 (niedrig, `hint` optional): behoben (Pflicht-Prop, im SDK-Text als Pflicht genannt).
- UX 6 (niedrig, „Alles das sehen nur…“): behoben.
- Code 1 (niedrig, Goroutine nach Close): behoben mit `closed`-Flag + Test.
- Code 2/3/4, UI 3/4 (niedrig): ohne Handlungsbedarf laut Reviews (Folgen B4b/Backlog).
- UI 1 (niedrig, Fokusring Überschrift): nicht übernommen – optional laut Review, programmatischer Fokus auf Überschrift ohne sichtbaren Ring ist bewusst (Screenreader sagt an); kein Text-/Doku-Punkt.
- UI 2 / Code 5 (Knopfname): mit UX 2 erledigt.
Hinweise für Reviewer:
- Der Schreibtisch-Kartentitel bleibt „{Modul} einrichten“ (Kern-i18n), weil dort kein zweiter Knopf konkurriert.
- `SetupWizard` hat noch keinen Nutzer außerhalb der Tests (Imkerei nutzt eine eigene lokale Komponente gleichen Namens), die Pflicht-Prop bricht also nichts.

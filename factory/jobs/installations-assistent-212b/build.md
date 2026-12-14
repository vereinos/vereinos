## Runde 1
Status: FERTIG
Commits: 2396da6e web: install assistant with next steps after adding a module
Geändert:
- `web/app/src/components/module-install-wizard.tsx` (neu): Assistent „Schritt n von m“ (Rechte → Rollen nur bei `openRoleHints` → Zusammenfassung → Passkey), Fokus auf die Schrittüberschrift, „Weiter“ gesperrt mit Begründung ohne Anschriften-Häkchen, `catalog_differs` wie bisher; nach dem Start Fortschritt mit „Schließen“, Fehlschlag mit `JobOutcome` + „Nochmal versuchen“, Erfolg mit dem Abschluss.
- `web/app/src/components/module-install-finish.tsx` (neu): „<Name> ist bereit.“ (Fokus), Rollenzeile (angelegt/„noch hat sie niemand“, erweitert, wird angelegt, Fehler wie bisher mit Link), `NextStepsList` mit Haken (Einstellungen via `SetupNowLink`, Rollen mit Link zu Konten und „Rolle … ansehen“, Öffnen), „Später“/„Jetzt nicht“, `NextStepsDialog` zum erneuten Öffnen von der Karte.
- `web/app/src/lib/module-next-steps.ts` (neu): `localStorage` `vos.modules.next.<id>` `{state, roles, opened}`, `sessionStorage` `vos.modules.install` `{jobId, module, choices}` (choices = nur Rollen-IDs), `nextSteps`/`stepsDone`.
- `web/app/src/pages/admin-modules.tsx`: Assistent auf Seitenebene (statt `InstallDialog` im Katalog), Abschluss statt `JobOutcome` bei erfolgreichem Hinzufügen, Wiederaufnahme nach Neuladen (auch wenn der Job zwischenzeitlich endete), Rollen-Inhaber per `principalsOf`/`roleGroups` nur mit `core.roles.read` (bei jedem Listenladen und Fenster-Fokus), Aufräumen erledigter/entfernter Einträge, neue Karte oben + hervorgehoben, Fokus nach dem Abschluss auf die neue Karte.
- `module-job-bar.tsx`: `JobProgress` (seit m:ss, ab 1 h „seit über n Stunde(n)“ i18n-Plural, Balken ohne Prozent, nach `JOB_SLOW_MS` ruhiger Hinweis + Hilfe-Link), `JobOutcome` mit optionalem `onRetry`/`onDismiss`.
- `module-card.tsx`: Hinweis `nextSteps` an letzter Stelle des Vorrangs, `fresh`-Hervorhebung (`outline-primary`, `motion-safe:starting:`).
- `module-catalog.tsx`: `InstallDialog` entfernt, `onAdd`; `PermissionList`, `GuestRightsSection`, `RoleHintsSection` mit `ids={false}` (Kennungen nur unter „Details“).
- `module-detail.tsx`: Abschnitt „Nächste Schritte“, solange nicht alle erledigt.
- `lib/modules.ts`: `JOB_SLOW_MS`.
- `locales/de.json`, `en.json`: `modules.wizard.*`, `modules.finish.*`, `job.sinceHours_*`, `job.slow*`; `backupAllDialog.text` ohne Datenbanknamen; ungenutzt gewordene `job.sinceHour`, `catalog.dialogIntro` entfernt.
- `docs/hilfe/{de,en}/module.md`: „Modul hinzufügen“ und „Nach dem Hinzufügen“ neu gefasst (je 59 Zeilen).
- Tests: neu `admin-modules-finish.test.tsx` (Fortschritt tabellengetrieben 0:05/4:59/5:00/61 min/125 min mit Fake-Timern, Abschluss mit/ohne Assistent × mit/ohne Rollen, Später/Neuladen/Haken/Aufräumen, Jetzt nicht + Detailseite, ohne `core.roles.read`, entferntes Modul, Neuladen mitten im Hinzufügen inkl. Rollen, Fehler + Nochmal versuchen, neue Karte oben, Locale-Test ohne SQLite/PostgreSQL), `lib/module-next-steps.test.ts`, Helfer `test/wizard.ts`; bestehende `admin-modules-*.test.tsx` an den Assistenten angepasst.
- browsercheck: `module-aktionen` um Handy-Satz, Assistent (Schritt 1, Zusammenfassung, Fortschritt), Abschluss, neue Karte und „Nächste Schritte erneut“ mit Screenshots erweitert; `modul-anschrift`, `modul-rollen`, `modul-einrichten` an den Assistenten angepasst.
Prüfungen: ./scripts/check – grün (inkl. i18ncheck). ./scripts/browsercheck --core auf dem Commit – grün, 160/160, Bericht `.cache/browsercheck/20261207T122538Z`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Rollenwahl nach Neuladen: In `sessionStorage` stehen nur Rollen-IDs; die genauen `RoleHintChoice`s (inkl. `from_name`/`from_rights` bei Erweiterungen) werden nach dem Neuladen aus dem aktuellen Katalog neu gebildet. Ohne Neuladen bleibt der bisherige Weg (`rolesAfter`) mit den exakt gesehenen Choices.
- Der `localStorage`-Eintrag wird schon bei Erfolg mit `state: 'later'` angelegt (sonst gingen die Schritte beim Neuladen mit offenem Abschluss verloren); „Jetzt nicht“ setzt `dismissed`. Escape/Schließen im Abschluss = „Später“.
- Ohne `core.roles.read` zählt der Rollenschritt nicht in „k von m“ (kein Haken, nur Links); ein Eintrag mit nur diesem Schritt wird daher nicht automatisch gelöscht.
- „Hinzugefügt“ (Abschluss statt Meldung) gilt nur für Installs dieser Seite bzw. für Installs eines Moduls, das noch nicht in der Liste stand – „Einrichten“ (Neu-Install) zeigt weiter die alte Meldung.
- Card-Hinweis „Nächste Schritte“ steht im Vorrang hinter „Einstellungen offen“; direkt nach dem Hinzufügen eines Moduls mit Assistent zeigt die Karte daher zuerst den Einstellungs-Hinweis.
- Fortschritts-Balken ist `role="progressbar"` ohne `aria-valuenow` (unbestimmt), Animation nur `motion-safe:animate-pulse`.

## Runde 2
Status: FERTIG
Commits: ff6c9d23 Bind pending install to account, show steps while adding
Geändert:
- `web/app/src/lib/module-next-steps.ts` – `PendingInstall` trägt `account` und `fromRights`; `readPendingInstall(account)` verwirft ungültige Einträge und solche eines anderen (oder keines) Kontos und löscht sie dabei.
- `web/app/src/lib/auth-context.tsx` – `signOut` ruft `clearPendingInstall()` auf (neben `forgetDesktopViews()`).
- `web/app/src/pages/admin-modules.tsx` – Konto-ID per Ref an Lesen/Schreiben des Eintrags; `fromRights` der erweiterten Rollen mit abgelegt und nach dem Neuladen statt der aktuellen `role_rights` gesendet; Karten-Hinweis entfällt, wenn nur „Öffnen“ übrig ist; „Nochmal versuchen“ im Assistenten über `retryOf` (nur solange angeboten).
- `web/app/src/components/module-job-bar.tsx` + `web/app/src/index.css` – unbestimmter Balken: Drittel-Teilstück, wandert mit `motion-safe:animate-indeterminate` (Keyframes in `@theme`), ohne Bewegung steht es links; nie voll. Hinweis „länger als üblich“ verlinkt je Aktion (`#installieren`/`#aktualisieren`), neutraler Linktext; `withText={false}` für den Assistenten.
- `web/app/src/components/module-install-wizard.tsx` – Laufansicht: „<Name> wird hinzugefügt“, Schrittliste Bestätigt/Hinzufügen (aria-current)/Rollen anlegen (nur mit gewählten Rollen)/Fertig, Satz „Danach erscheinen hier die nächsten Schritte.“; Knopfleiste `sticky` unten; Schritt-Überschrift `aria-describedby` auf „Schritt n von m“; Rollenname ohne Kennung (`modules.wizard.otherRole`); `onRetry` optional.
- `web/app/src/components/module-role-hints.tsx` – mit `ids={false}` Ersatztexte statt Kennung für Rechte (`otherRight`) und Rollen ohne Namen (`otherRole`).
- `web/app/src/components/module-card.tsx` – sr-only „neu hinzugefügt“ auf der frischen Karte.
- `web/app/src/locales/{de,en}.json` – `wizard.running` („{{name}} wird hinzugefügt“), `wizard.then`, `wizard.otherRole`, `wizard.progress.*`, `finish.viewRole` („Zur Rolle „{{name}}““), `finish.fresh`, `job.slow` mit Viertelstunde, `job.slowHelp` neutral.
- `docs/hilfe/{de,en}/module.md` – Abschnitt Aktualisieren nennt fünf Minuten/Viertelstunde (Zeilenzahl unverändert 59).
- Tests: `module-next-steps.test.ts` (Konto, fromRights, Verwerfen bei fremdem/fehlendem Konto und ungültiger Form), `admin-modules-finish.test.tsx` (Konto A/B: kein POST role-hints, Eintrag gelöscht; erweiterte Rolle nach Neuladen mit gespeicherten `from_rights`; Laufschritte mit/ohne Rollen; Balken nie voll; Update-Hinweis-Link; sr-only-Text; kein Karten-Hinweis bei nur „Öffnen“), `admin-modules-role-hints.test.tsx` (Ersatztext, „Zur Rolle …“), e2e `module-aktionen.spec.ts` (Laufansicht, Mitfahrbörse mit erledigter Einrichtung → „1 von 2“).
Prüfungen: ./scripts/check – grün (vor und nach dem Commit). ./scripts/browsercheck --core auf ff6c9d23 – 160/160 grün, Bericht `.cache/browsercheck/20261207T124854Z`.
Review-Punkte:
- Security 1 (mittel): behoben (Konto-Bindung, signOut, vitest „Konto A startet, B meldet sich an“).
- Security 2: behoben (`fromRights` abgelegt, `changed` greift nach Neuladen; Test).
- Security 3: nicht übernommen (laut Koordinator liegen lassen).
- UX 1 / UI 1: behoben. UX 2: behoben. UX 3: behoben (auch Rollen ohne Namen). UX 5, 6, 7, 8: behoben.
- UX 4 / Code 2 / UI 4 (afterSetup immer da): nicht übernommen (laut Koordinator liegen lassen; Katalog kennt die Einrichtung nicht).
- Code 1: behoben. Code 3: behoben. Code 4, 5: nicht übernommen (laut Koordinator).
- UI 2, UI 3: behoben.
Hinweise für Reviewer:
- Die sticky Knopfleiste nutzt `-bottom-6 -mx-6 -mb-6` gegen das `p-6` des Dialogs (Screenshot modul-rollen/desktop-hell/01 zeigt die Knöpfe unten bei langem Rollenschritt).
- In den Browsercheck-Screenshots steht das Teilstück des Balkens links fast unsichtbar: Playwright setzt unendliche Animationen auf den Anfang (translate -100 %). Mit „reduzierte Bewegung“ greift `motion-safe` nicht, dann steht ein Drittel sichtbar.
- Ohne Konto-ID (Status nicht bereit) wird kein Eintrag geschrieben und ein vorhandener verworfen – bewusst streng.

## Runde 3
Status: FERTIG
Commits: f33c8034 Keep wizard focus clear of its fixed buttons
Geändert:
- `web/app/src/components/module-install-wizard.tsx` – Callback-Ref `keepFocusClear` an der festen Knopfleiste (`data-wizard-footer`): setzt `scroll-padding-bottom` des `<dialog>` (Scroll-Container) auf die Leistenhöhe, per `ResizeObserver` nachgeführt (Umbruch bei 360 px, Fehlertext), beim Abbau zurückgesetzt. `setStartedRoles` steht jetzt vor dem `await onInstall(…)`.
- `web/app/src/components/module-job-bar.tsx` – bei `motion-reduce` ist die ganze Spur in `bg-primary/38` getönt (`motion-reduce:w-full`), es steht also kein Drittel mehr da.
- `web/app/src/lib/module-next-steps.ts` – `onlyOpenLeft(steps)`: Bleibt nur „Öffnen“ offen, gilt das wie „nichts mehr zu tun“. Schritte, die das Konto nicht beurteilen kann (`null`), zählen nicht als erledigt.
- `web/app/src/pages/admin-modules.tsx` – Der Aufräum-Effekt löscht einen `later`-Eintrag, wenn nur noch „Öffnen“ offen ist. `stepsHintOf` nutzt dieselbe Regel, deshalb kein Karten-Hinweis. `dismissed`-Einträge bleiben für die Modulseite.
- Tests: `module-next-steps.test.ts` (Tabelle `onlyOpenLeft`); `admin-modules-finish.test.tsx` (scroll-padding = Leistenhöhe, motion-reduce-Klassen, Aufräumen bei nur „Öffnen“ als Tabelle mit later/dismissed); e2e `modul-rollen.spec.ts` (Rollenschritt in allen vier Projekten, also auch 360 px: Dialog nach oben gescrollt, dann per Tab zum Hilfe-Link der Rollen, zu „Details“ und zum Hilfe-Link. Jedes fokussierte Element endet oberhalb der Knopfleiste); e2e `module-aktionen.spec.ts` (Mitfahrbörse hat jetzt eine vorgeschlagene Rolle, damit die Karte nach „Später“ noch einen Hinweis zeigt: Schritt 1/3 bis 3/3, „Rollen anlegen“ im Fortschritt, Hinweis „1 von 3“, role-hints genau einmal).
Prüfungen: ./scripts/check – grün. ./scripts/browsercheck --core auf f33c8034 – 160/160 grün, Bericht `.cache/browsercheck/20261207T130631Z`.
Review-Punkte:
- UI 1 (mittel): behoben (scroll-padding in Leistenhöhe am Dialog, vitest und Browserablauf bei 360 px und auf dem Desktop).
- UI 2: behoben. Code 1: behoben. Code 2: behoben.
- UI 3 (aria-describedby an der Lauf-Überschrift): laut Koordinator nicht umgesetzt.
Hinweise für Reviewer:
- Das Padding kommt aus dem Wizard selbst und nicht über eine Dialog-Option. Nur der Wizard kennt seine Leiste, und ihre Höhe ändert sich (Zeilenumbruch, Adress-Hinweis, Fehler). Ein fester Wert hätte das nicht abgedeckt. Gesetzt wird das Padding über das CSSOM (`style.scrollPaddingBottom`), nicht als Inline-Style-Attribut im HTML. Das ist CSP-unkritisch, und browsercheck meldet keinen CSP-Verstoß.
- Mit Code 1 bekommt ein Modul nach „Später“ keinen Karten-Hinweis mehr, wenn es eingerichtet ist und keine Rollen hat. Deshalb hat die e2e-Mitfahrbörse jetzt eine vorgeschlagene Rolle.

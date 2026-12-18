## Runde 1
Status: FERTIG
Commits: 98b16a216 Show the wait for a new module page until its certificate; 183b941c2 Use the approved wording for the module address wait hint
Geändert:
- `core/internal/certs/store.go`: `HostState` (Abfrage eines einzelnen Hosts) und exportiertes `StatePaused`; Test `hoststate_test.go`.
- `core/internal/modules/addresswait.go` (neu): `GET /api/v1/modules/{id}/address` über `h.manage(false, …)`, Antwort nur `{"tls","state"}`; Regeln wie in der Spec (gültiges Zertifikat → ready, auch bei paused; paused ohne Zertifikat → paused; sonst waiting; tls off / ohne Adresse → ready; 404 für nicht registrierte Module). Host wird kleingeschrieben nachgeschlagen. Keine Logzeile je Abfrage, nur bei Datenbankfehler (ohne Host).
- `core/internal/modules/handler.go`: `Options.TLS`, `Options.CertState`, Route.
- `core/internal/modules/manage.go`: `address_wait` oben in der Katalogantwort (`true` genau bei `tls` = `acme`).
- `core/cmd/vos-core/modules_wiring.go`: Verdrahtung mit `c.tlsMode` und `certs.HostState`.
- Tests Go: `addresswait_test.go` (Zustände tabellengetrieben, Rechte 401/403 inkl. `core.system.read`, nur zwei Felder, Methoden, Katalog acme/off/leer), `manage_test.go` (Katalog-JSON), `core/cmd/vos-core/addresswait_wiring_test.go` (echter Handler/Rollen: anonym 401, Modul-OIDC-Token 401, `core.system.read` 403, 404; mit acme über echte `tls_hosts`/`tls_certs` waiting → paused → ready).
- `web/app/src/lib/modules.ts`: `Catalog.addressWait`, `getModuleAddress`, `ADDRESS_POLL_MS` (5 s), `ADDRESS_WAIT_MS` (10 min).
- `web/app/src/lib/module-next-steps.ts`: `nextSteps(…, address)` setzt `blocked` für Einstellungen und Öffnen, solange nicht `ready`.
- `web/app/src/components/module-install-finish.tsx`: Hook `useModuleAddress` (Abfrage nur mit `addressWait`, erste sofort, dann alle 5 s bis ready, Frist 10 min, endet beim Schließen; Netz/5xx/unbekannte Antwort: weiter ohne Änderung; 403/404: ready), Überschrift „<Modul> läuft.“/„ist bereit.“, Live-Region `aria-live="polite"`, Link auf `/verwaltung/verein/domain` bei paused/Zeitende, „Erneut prüfen“; gesperrte Knöpfe als `<button aria-disabled="true">` ohne href mit `aria-describedby` auf sichtbaren Erklärtext.
- `web/app/src/components/module-dialogs.tsx`: `SetupNowLink` mit `wait` (Text „bis zu 5 Minuten“) und gesperrter Variante.
- `web/app/src/components/module-install-wizard.tsx`: Hinweisfeld (`Alert` aus `web/ui`, `secondary-container`) im Schritt „summary“ nur bei `address_wait` und `ingress`, „Warum dauert das?“ als Knopf mit `aria-expanded`, Hilfelink `/hilfe/domain#modulseite`.
- `web/app/src/pages/admin-modules.tsx`: `addressWait` aus dem Katalog an Assistent und Fertig-Dialog.
- Locales de/en: `modules.wizard.addressWait.*`, `modules.finish.address.*`, `modules.finish.running`, `modules.setup.offeredWait`.
- Tests Oberfläche: `components/module-address-wait.test.tsx` (AK 5–9, Fake-Timer), `pages/admin-modules-address-wait.test.tsx` (AK 4 und durchgehender Ablauf auf der Seite), `lib/module-next-steps.test.ts` (AK 10).
- Browsercheck: neuer Ablauf `web/e2e/flows/core/modul-adresse-wartet.spec.ts` (page.route auf catalog/address, waiting → ready; vos.check für Hinweis, Warten, Bereit).
- Doku: `docs/hilfe/de|en/domain.md` Abschnitt `{#modulseite}` (Verweis auf `#pausiert`), `docs/tls.md` (API-Tabelle und Absatz), `docs/supervisor-schnittstelle.md` (Endpunkt-Tabelle).
Prüfungen:
- `./scripts/check` – grün, auch nach dem Wortlaut-Commit (erster Lauf rot nur durch `TestRunACME` „https not served“ nach 20 s unter Last; einzeln 3× grün, zweiter Gesamtlauf grün; der Test berührt diese Änderung nicht, sieht nach Lastflake aus).
- `go test` für `core/internal/modules`, `core/internal/certs`, `core/cmd/vos-core`, `docs/...` – grün.
- `pnpm typecheck`, `pnpm test` (app: 139 Dateien, 3541 Tests) – grün.
- `./scripts/browsercheck --core --flow core/modul-adresse-wartet` – grün in allen 4 Projekten (auch nach dem Wortlaut-Commit) (360 px/Desktop, hell/dunkel; axe ohne Befund, nur „axe ungeprüft“-Hinweise wegen überdeckter Elemente im Dialog).
- `./scripts/browsercheck --core --flow core/module-aktionen` (vorhandener Hinzufügen-Ablauf, ohne `address_wait`) – unverändert grün.
Review-Punkte: – (Runde 1)
Abweichungen / Hinweise für Reviewer:
- **Wortlaut:** Hinweisfeld (`modules.wizard.addressWait.*`: Titel, Text, „Warum dauert das?“, Erklärung, Hilfelink) wörtlich aus `freigegebene-texte.md`, en sinngemäß; der Titel nennt den Modulnamen nicht mehr. Der Satz im Fertig-Dialog war schon wörtlich gleich. Der Hilfeabschnitt `#modulseite` (de/en) übernimmt die freigegebene Erklärung.
- Abgefragt wird nur, wenn der Katalog `address_wait` meldet und der Eintrag nicht `ingress: false` hat; ohne acme gibt es keine Anfrage und der Dialog ist unverändert (AK 8 „sofort ready“ so umgesetzt: Anfangszustand ready, keine Abfrage).
- 404 der Lesestelle (Modul nicht registriert, z. B. ohne Oberfläche) zählt in der Oberfläche wie 403 als ready – es gibt nichts zu warten.
- Bei `paused` fragt der Dialog weiter (bis 10 min), falls jemand den Host inzwischen freigibt; Text und gesperrte Knöpfe bleiben. Erklärtext der gesperrten Knöpfe bei paused/Zeitende: „Die Seite ist noch nicht erreichbar.“ (statt „…bis zu 5 Minuten“, das wäre dort falsch).
- Der Link „Domain und Zertifikate“ braucht `core.system.read`; wer nur `core.modules.manage` hat, landet dort auf „keine Berechtigung“ (wie in der Spec vorgesehen, nicht geändert).
- Der Erfolgs-Hinweis in der Job-Leiste (`JobOutcome` mit `SetupNowLink`) nach einem nicht über den Assistenten gestarteten Hinzufügen ist nicht angefasst (Spec nennt nur den Fertig-Dialog); Modulkarte/Liste ebenfalls nicht (laut Spec „Später“).
- Playwright wertet `aria-disabled` als gesperrt; der E2E-Ablauf klickt deshalb mit `force` und prüft über Request-Beobachtung, dass nichts die Modul-Adresse lädt.

## Runde 2
Status: FERTIG
Commits: 88ddd045e Polish the address wait in the finish after review
Geändert:
- `web/app/src/components/module-install-finish.tsx`: Fokus geht an die Überschrift, sobald „Erneut prüfen“ geklickt wird oder der Domain-Link/Knopf mit dem Zustand verschwindet (Hilfskomponente `Trouble`, Layout-Cleanup). Die Live-Region wird erst nach dem Einhängen gefüllt, `cursor-not-allowed` am gesperrten „Öffnen“. Statt des Links steht ohne `core.system.read` der Satz „Frage deine Administration …“.
- `web/app/src/components/module-dialogs.tsx`: `cursor-not-allowed` am gesperrten „Einstellungen jetzt vornehmen“.
- `web/app/src/pages/admin-modules.tsx`: `domainAllowed` aus den vorhandenen Rechten (`grantsHave(grants, RIGHT_SYSTEM_READ)`), also ohne neue Datenabfrage.
- Locales de/en: `modules.finish.address.slow` ergänzt („Das Modul läuft trotzdem, du kannst später noch einmal nachsehen.“), neu `modules.finish.address.askAdmin`.
- `web/app/src/components/module-address-wait.test.tsx`: Tests für Fokus nach „Erneut prüfen“ und nach dem Wegfall des Domain-Links, für `cursor-not-allowed`, den ergänzten Satz, den Fall ohne Recht und die anfangs leere Live-Region (über `renderToString`).
Prüfungen:
- `./scripts/check` grün (inkl. `pnpm typecheck`/`pnpm test`).
- `./scripts/browsercheck --core --flow core/modul-adresse-wartet` in allen 4 Projekten grün.
Review-Punkte:
- UI 1, UI 2, UI 3, UX 2, UX 3: behoben.
- UI 4 (Farbpaar HelpLink im Hinweiskasten): nicht geändert. Der Befund selbst sagt „Kontrast ist tokenbedingt ausreichend … Kein Handeln nötig“: `text-on-secondary-container` auf `bg-secondary-container` ist das für Text vorgesehene Token-Paar, und axe meldet im Browsercheck keinen Befund.
- UX 1 (Terminal-Befehl in `#pausiert`): laut Koordination nicht geändert, kommt als Backlog-Zeile.
- Die freigegebenen Texte sind unverändert.

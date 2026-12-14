# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (59/59 Go- und Fabrik-Tests, keine Skips)

## Befunde
Keine.

Stichproben, die die Akzeptanzkriterien abdecken:
- `modules/imkerei/module.json`: Version 2026.11.8, `permissions` mit `core.helpers.read`, `provides.rights`/`guest_rights`/`right_names` für `imkerei.helfen`; `packaging/module-images.json` ohne `imkerei`-Eintrag; `TestManifestGuestRight` prüft dies gegen `vosconform.CheckGuestRights`.
- `internal/directory/directory.go`: Snapshot nur frisch, wenn beide Abrufe gelingen; `fetchBoth` behandelt 403/404 des Helfer-Abrufs explizit als „keine Helfer“ (frisch, Mitglieder zählen weiter), während 401 (beide Listen), 5xx, Timeout und kaputtes JSON wie bisher zu `ErrUnavailable` bzw. Fail-Closed führen – genau die vom Orchestrator verlangte Abweichung von der Spec-Formulierung „Kern liefert beide oder keins“. `TestHelperFailures` deckt alle genannten Fehlerpfade einzeln ab (401/500/502/Timeout/kaputtes JSON/leerer `sub` → nicht frisch; 403/404 → frisch ohne Helfer), inklusive des Falls „Ablehnung erst später“ und „5xx hält die letzte Liste bis MaxAge“.
- `Allowed`/`Helpers`/`Name`/`Known` entsprechen der Spec (Helfer sortiert, dedupliziert, fremde Paare ausgeschlossen); `FindFor` ersetzt `Find` mit erzwungenem Neuabruf höchstens alle 30 s.
- `store.Reconcile`: `Directory`-Interface mit `Allowed`/`Known`, Fristen (30 Tage) unverändert, `unlinkMissingAuthors` nutzt `Known`; Tabellentest `TestReconcileHelperPairs` deckt Paar `(A,G)` vs. `(C,G)` und Mitglieder ohne Paar ab.
- `internal/api/server.go`: `apiWith` prüft zentral Methodenrecht, sonst `imkerei.helfen` **und** `helperRoute` (Allowlist `helperPrefixes`/`helperRoutes`), setzt `SharesOnly` im Kontext; Rollenprüfung bleibt im Store. Die Routenliste deckt die in der Spec genannten Pfade ab (inkl. `apiaryScope`-Pflicht für Feed-Types/Produkte); `GET /api/me` zusätzlich erlaubt (begründet, da sonst die Oberfläche für „helfen“-only tot wäre – nachvollziehbare, dokumentierte Abweichung ohne Sicherheitsrisiko).
- `internal/api/members.go`: `GET /api/directory` grenzt eigene Helfer vom Aufrufer und von „weitere Mitglieder“ korrekt ab (kein doppeltes `sub`); `addMember` nutzt `FindFor` und liefert für fremde Gäste und Unbekannte dieselbe `400`-Meldung (kein Hinweis auf fremde Paare); `listMembers` bleibt über `Store.Members`/`ownApiary` auf den Eigentümer beschränkt.
- `vos.go`/`docs/datenschutz/imkerei.md`/`README.md`: `/vos/records`, Datenschutzseite und Moduldoku konsistent um Helferverzeichnis, Fristen „weder Mitglied noch Helfer“ und die Fail-Closed-Regel (403/404 vs. übrige Fehler) ergänzt.
- `web/imkerei`: `lib/rights.ts` (`mayEdit`/`canEditAt`) zentralisiert die Auswertung von `RIGHT_HELP` für `permissions.ts`, `sync.ts`, `offline.ts`; `lib/nav.ts` leitet `/` für „helfen“-only nach `/apiaries` um und zeigt nur „Stände“; `components/apiary-sharing.tsx` mit den zwei Abschnitten, Gast-Kennzeichen und Hinweis-Link; durch `guests.test.tsx`, `rights.test.ts`, `nav.test.ts` abgedeckt.
- `core/cmd/vos-testcore`: `GET /api/v1/module/helpers` mit Anna→Bernd/Tom, Clara→Gina, Antwort gegen `vosconform.ValidateHelpers` validiert; `TestHelperDirectory` prüft Zugriffsschutz, ETag/304 und Inhalt.

Urteil: OK

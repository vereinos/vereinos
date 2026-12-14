# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (gofmt, vet, go test, Modul-Manifeste, web typecheck, vitest 858 Tests, e2e unit); laut build.md auch `./scripts/browsercheck` grün, Berichte unter `.worktrees/imkerei-navigation-6db0/.cache/browsercheck/nav-full/` (nicht erneut gestartet).

## Befunde

1. [niedrig] `web/imkerei/src/components/app-nav.tsx:40` – Das zweite `useEffect` (Listener auf `vos-nav-navigate`) führt `loaded` in den Abhängigkeiten, nutzt die Variable im Rumpf aber nicht. Der Zweck (erneutes Binden, sobald `<vos-nav>` nach dem Laden von `/api/me` im DOM erscheint) ist richtig und nötig, der Code wäre aber klarer mit einem Kommentar dazu oder `me.isSuccess` direkt statt der Zwischenvariable `loaded`.
2. [niedrig] `web/imkerei/src/pages/hive-list.tsx:26` – Abweichung 2 aus build.md (Nachladen der Stände bei unbekanntem Stand) ist nachvollziehbar begründet und mit Test gegen eine Schleife abgesichert (`hive-list.test.tsx`, „does not ask again and again…“); keine Änderung nötig, nur als Hinweis: die Bedingung `older = apiaries.dataUpdatedAt < hives.dataUpdatedAt` vergleicht Zeitstempel aus zwei unabhängigen Anfragen, was bei Uhrzeit-Drift zwischen Tabs theoretisch einmal zusätzlich nachladen könnte – angesichts des Loop-Schutzes unkritisch.
3. [niedrig] `modules/imkerei/README.md` – Dokumentation stimmt mit dem Code überein (Menü-Abschnitt, Tabellenzeile `/hives`, „ohne Seitenleiste“ entfernt), keine Beanstandung.

Die Abweichungen von der Spec in build.md (`includeInactive=true` statt ohne Parameter, Nachladen der Stände, Bewertungs-Badge, Leerzustand-Text, Test-Helfer für Shadow-DOM-Kinder) sind alle begründet, minimal und mit Tests belegt; sie ändern das Backend nicht und halten sich an die Sicherheitsvorgabe (Oberfläche blendet nur aus, Server prüft weiter).

Stichproben zu den Akzeptanzkriterien:
- AC1–AC3 (Reihenfolge/Darstellung, `aria-current`, Klick über Router ohne Reload): durch `nav.test.ts`, `app-nav.test.tsx` und `grundablauf.spec.ts` abgedeckt (u. a. `GET /api/me`/`GET /api/apiaries` je einmal, Fremd-Origin bleibt dem Browser, Ziel ≥ 48×48, h1 ≥ x=80, kein Überlappen des Löschknopfs).
- AC4/AC5 (Rechte-Filter, kein Menü bei Laden/Fehler/401/`SignInBlocked`): `app-nav.test.tsx` deckt alle Fälle tabellengetrieben ab; `App` rendert `SignInBlocked` nur im `me.isError`-Zweig, `AppNav` prüft `me.isSuccess` – beide Zustände schließen sich aus, korrekt verdrahtet.
- AC6 (`/hives` gruppiert, verlinkt, Leerzustand): `hive-list.test.tsx` mit `fake-server`, inkl. Sortierung, Archiv-Filterung, Zugriffsbeschränkung auf lesbare Stände.
- AC7 (Browserprüfung grundablauf): `grundablauf.spec.ts` erweitert wie gefordert, `planung.spec.ts` unverändert laut Diff.
- AC8: `./scripts/check` grün verifiziert; `no-fixed-colors` wird durch bestehende Lint-/Check-Kette erfasst, neue Dateien nutzen ausschließlich Material-3-Klassen (`bg-surface-container-low`, `text-primary` usw.), keine festen Farben gefunden.

Keine hohen oder kritischen Befunde. Code ist einfach gehalten (eine kleine gemeinsame `loadScript`-Funktion statt Duplikat, reine Funktionen `navItems`/`activeItem`, keine neue Abhängigkeit), Stabilität und Modulgrenze (nur `/api/me` und Modul-API) sind gewahrt.

Urteil: OK

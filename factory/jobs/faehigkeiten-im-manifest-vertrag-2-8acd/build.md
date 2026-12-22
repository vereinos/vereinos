## Runde 1

Commits (Branch `factory/faehigkeiten-im-manifest-vertrag-2-8acd`, in Bau-Reihenfolge, Sicherheit zuerst):
- `6c5058da6` ingress: decide workers by capability and close the cache gap
- `02bf5a766` core: grant capabilities per module and take over the offline mode
- `3e3283820` core: keep the published digests out of package capability
- `c368465dc` web: ask for capabilities, show the takeover and the emergency exit
- `4cc12c9b9` modules: ask for offline in the manifest, contract 2 (2026.12.1)
- `082569e7a` docs: describe capabilities, the takeover and the way back to 2026.12.6

### Was gebaut ist

**Sicherheit (Kriterien 1 und 5, erster Commit)**
- Grundlage ist der geparkte Commit `38af24553`. `worker-src 'self'` gilt für alle Module, nie `blob:` oder `data:`. `'wasm-unsafe-eval'` steht nur bei wirksamem `wasm` in Obergrenze und Standard-CSP.
- Den Service Worker entscheidet der Server. Ohne wirksames `offline` bekommt eine Anfrage nach seinem Skript das Abmelde-Skript. `workerModules` entfällt.
- Cache-Lücke: `Vary: Service-Worker` wird an **jede** Modulantwort angehängt, bei jedem Status. Das Service-Worker-Skript eines Moduls mit `offline` bekommt zusätzlich `Cache-Control: no-store`.
- Selbsttests im Testkern: `selftest-offline`, `selftest-wasm`, `selftest-widerruf` und `selftest-ohne-vary` (der Testkern entfernt `Vary`, das ist die Gegenprobe).
- Befund in Chromium: Eine neue Registrierung fragt immer den Server. Die echte Lücke ist der Widerruf. Beim Update-Abruf innerhalb von 24 Stunden mit `updateViaCache: 'all'` nimmt Chromium die Kopie aus dem HTTP-Cache. Ohne `Vary` bleibt der Worker; die Gegenprobe zeigt das, und sie ist im Selbsttest rot wie verlangt.
- Prüfprotokoll: Die Detail-Schlüssel sind geschlossene Mengen, ein Test prüft sie abschließend (`checkCapabilityEntries`).

**Kern (Migration 0057, Fähigkeiten, Zustimmung, Übernahme, Übergangsschutz)**
- Migration `0057_module_capability_grants.sql`:
  - Tabelle `module_capability_grants` mit den Spalten `module_id`, `capability`, `publisher`, `source`, `granted_at`, `granted_by` und `job_id`. `granted_by` ist genau dann NULL, wenn die Zeile aus der Übernahme stammt. Ein Trigger löscht die Zeilen mit dem OIDC-Client.
  - Tabelle `capability_grandfathering` mit genau einer Zeile: `first_seen_at`, `grace_until`, `core_version`, `done_at`, `expired_at` und `modules`.
- Paket `core/internal/capability`:
  - `Requested` (inklusive `legacyOffline`), `Effective` und `Grants`.
  - `ReadGrace` mit `Active` und `Lapsed`.
  - `Takeover` mit `Start` und `Step` sowie `ParsePublished`.
- Ingress: `LoadAt` setzt Offline und Wasm aus `capability.Effective`.
- Übernahme:
  - `vos-core` legt beim Start den Merker an und versucht die Übernahme jede Minute, bis sie gelingt. Danach baut er den Ingress neu.
  - Sie hängt nur am Zustand, nie an einer Kern- oder Migrationsnummer. Der Test `TestTakeoverNotTiedToVersions` durchsucht dazu den Quelltext.
  - Erteilt wird sie nur bei drei Bedingungen zugleich: Herausgeber `vereinos`, ein veröffentlichter Digest und ein vorhandener OIDC-Client.
- Fingerabdruck-Liste:
  - `scripts/published-module-digests` erzeugt `packaging/published-module-digests.json` mit 18 Digests (Tabelle unten).
  - `scripts/check-published-digests` vergleicht Datei und Skript. Es läuft in `./scripts/check` (im flachen Klon übersprungen) und in `scripts/release`.
  - Der Kern bettet die Datei über `packaging/published.go` ein.
- Zustimmung:
  - `capability_consent` bei Install und Update. Die Erlaubnis gilt ab dem Start des Auftrags und geht, wenn er scheitert (wie 0053).
  - Wechselt der Herausgeber, gehen seine alten Erlaubnisse (`publisher_changed`).
  - `PUT` und `DELETE /api/v1/modules/{id}/capabilities/{capability}`, beide mit `core.modules.manage` und frischer Sitzung.
- API:
  - `GET /api/v1/modules` liefert je Modul `publisher`, `from_project_catalog`, `too_new`, `capabilities{requested,granted,effective}` und `offline_hint`, dazu oben `capability_grace` und `grandfathered`.
  - Der Katalog liefert `contract`, `capabilities` und `capabilities_granted`, dazu `previous.contract` und `previous.capabilities`.
- Supervisor:
  - `ModuleStatus.publisher` mit Test.
  - `TestInstallStoresIndexDigest` belegt für amd64 und arm64, dass der gespeicherte Digest der der Sammelliste ist. Gegenprobe: Meldet Docker nur den Plattform-Digest, endet die Installation mit `digest_mismatch`.
- Verzeichnis: neuer Eintrag `records.Core` `module_capability_grants`.

**Oberfläche (de/en, Texte wörtlich aus Spec und Nachtrag B samt Ersetzungen)**
- Zustimmungsdialoge: `offline` und `wasm`, je für ein Projektmodul und für ein Fremdmodul. Beim Fremdmodul geht „Erlauben“ erst mit dem Häkchen. Die Dialoge kommen nacheinander in Install, Einrichten und Update; Escape bricht den Auftrag ohne Start ab.
- Modulansicht, Abschnitt „Was das Modul zusätzlich darf“: Ausschalten (mit Rückfrage) und Erlauben (mit dem Dialog nach Herkunft).
- Hinweise:
  - Übergangsschutz, laufend und abgelaufen, im Kopf der Modulliste und in der Modulansicht.
  - „nicht aus dem Projektkatalog“.
  - Zu neuer Vertrag, auf Karte und Detailseite, mit Link zur Hilfe „kern-update“.
- Dialog „Modul aktualisieren“ beim Wechsel von Vertrag 1 auf 2: die Sätze „Nach diesem Update ist ein Zurück auf VereinOS 2026.12.6 …“ und „Das Zurücksetzen eines Moduls ist ein Notausgang …“.
- Ergebnis des Kern-Updates: „Offline-Betrieb von … bleibt erhalten.“ (nur die übernommenen Module) und „Aktualisiere die Module erst, wenn …“.
- Rückweg-Texte neu: `modules.rollback.completedIntro` und `modules.rollback.dialog.loss` in de und en. Ein Schlüssel-Test steht in `module-capabilities.test.tsx`.
- Neue Hilfeseite `module-faehigkeiten` in de und en. Die Hilfe „Zurück auf die vorige Version“ nennt das Zurücksetzen einen Notausgang.

**Module:** beitraege, finanzen, imkerei und spenden haben jetzt `"contract": 2`, `"capabilities": ["offline"]` und Version 2026.12.1. Ihre Modul-CHANGELOGs sind ergänzt.

**Doku:**
- Neu: `docs/modul-faehigkeiten.md`.
- Nachgezogen:
  - `docs/ingress.md` (jede Aussage mit Testname, dazu das Chromium-Ergebnis), `sdk/ingress.md`, `docs/module-anbieten.md`.
  - `docs/architektur.md` Abschnitt 4, `docs/browserpruefung.md`.
  - `docs/installation.md`: neuer Abschnitt „Zurück auf 2026.12.6 nach dem Modul-Update“ mit Reihenfolge, Notausgang, 7 Tagen und Überspringen.
  - `docs/supervisor.md` (Index-Digest), `docs/supervisor-schnittstelle.md` (`publisher`).
  - `docs/datenschutz/verzeichnis.md`.
  - `docs/abnahme-debian-vm.md`, neuer Schritt 12 mit 4, 7, 12, 8, 13b und 14b.
  - `CHANGELOG.md`.
- Nicht angefasst: `docs/versionen.md` (eigener PR) und `packaging/catalog-floor`.

### Fingerabdruck-Liste (18 Digests, `packaging/published-module-digests.json`)

| Modul | Version | Commit | Digest |
| --- | --- | --- | --- |
| beitraege | 2026.11.17 | `9a1742091` | `sha256:bc3caf5789e398b4c838f64c08a8b09c4076846ee50da8ec4802b1146ddce9fe` |
| beitraege | 2026.11.24 | `fe7649f8c` | `sha256:bc12a0bddd119dc898554fdb7094ef1b9d19cc819c022e3f56912426d023ac1d` |
| beitraege | 2026.11.25 | `6d441ec3f` | `sha256:8ca52caa808e8b89cc4283dad518668eb82bb0489c2825ea5f83736a1b25550e` |
| beitraege | 2026.11.25 | `52f48066d` | `sha256:a9659ebf99416b4b8e63c4d5469c7e1ad25f9b09d5578b99d478b3e69c993d87` |
| beitraege | 2026.12.0 | `4c8075dbf` | `sha256:d7d5ba348441fcd87923f2c358acc8a03608da3fc92d9fa3cb4157dc82125865` |
| finanzen | 2026.11.78 | `fe7649f8c` | `sha256:066f7ff6864fc8da8fc1ac9c80b72ed6cd0fb8146034261d75a732a0691fd9a6` |
| finanzen | 2026.11.79 | `6d441ec3f` | `sha256:686ae6af381eac2b6a4959c815fb377728319aeeba5635e3e321a0fa0b8b5f40` |
| finanzen | 2026.11.79 | `52f48066d` | `sha256:470030dfd739c42b1918b159f3d40ae27c854d5210c906baa1ab7460ce9bc1b9` |
| finanzen | 2026.12.0 | `4c8075dbf` | `sha256:53b0ef9961785edcc0832069a9dfd5b02697e8e0d39b1a65e82a1bb2d5c8ef46` |
| imkerei | 2026.11.20 | `9a1742091` | `sha256:2d98cf6f00ce36d51a3a47f36fc34d48ed2dfaa5153df3e84732b449d79daa52` |
| imkerei | 2026.11.21 | `fe7649f8c` | `sha256:cd9daeddd8797eb0abe625e43c257491bd78b45abdd0886f9d5d13058c0fbd7b` |
| imkerei | 2026.11.22 | `6d441ec3f` | `sha256:95ea0288ea906eda8101e49cd8125dd26b255adc6a6596b5f16a81538c49163d` |
| imkerei | 2026.11.22 | `52f48066d` | `sha256:b3291f972e2fd2ca2916ff4bd7fceb25622b4eb919bfbd4b6d3d641121729293` |
| imkerei | 2026.12.0 | `4c8075dbf` | `sha256:6a02e6330dec197f4feedffcf0cc4956fdf111fa7a573693dcc3ebcf2d0bf83c` |
| spenden | 2026.11.20 | `fe7649f8c` | `sha256:7d83fc9a78c98f25f2b2e950b87fad6fe73318f3c10f70a1fabaffa350a7cc68` |
| spenden | 2026.11.21 | `6d441ec3f` | `sha256:6448d329660087e625bc23ec3834a660f226aa6f5f91e65acb7bad8d80fa59fb` |
| spenden | 2026.11.21 | `52f48066d` | `sha256:8c9e392c97fc3e904ef485bfa38aaa0a124bba989522300a5da625f7298f28f6` |
| spenden | 2026.12.0 | `4c8075dbf` | `sha256:c24697b334d89ce37d2f774216a30c43c7ba7ec5f95b4bdefcd526c022d68405` |

Befund aus dem Git-Verlauf: Für dieselben Versionen haben die Pins von 2026.12.4 (`6d441ec3f`) andere Digests als die von 2026.12.5 (`52f48066d`, Wechsel nach ghcr.io). Deshalb sind es 18 Digests und nicht 14.

### Abweichungen von der Spec (mit Grund)

1. **`Vary: Service-Worker` steht auf jeder Modulantwort**, nicht nur bei Modulen ohne wirksames `offline`. Zusätzlich bekommt das SW-Skript eines Moduls mit `offline` `Cache-Control: no-store`.
   - Grund: Die Lücke entsteht beim Widerruf. Antworten aus der Zeit, in der `offline` noch wirksam war, lägen sonst ohne `Vary` im Cache.
   - Beleg: „Selbsttest: Cache-Angriff beim Widerruf“, dazu die Gegenprobe.
2. **Spalte `expired_at` in `capability_grandfathering`.** Sie stellt sicher, dass `module.capability_grace_expired` genau einmal geschrieben wird, auch über Neustarts hinweg.
3. **Ohne `supervisor_socket` ist die Übernahme sofort erledigt**, ohne Erlaubnis. Ohne Supervisor läuft kein Katalogmodul, es gibt also nichts zu übernehmen.
4. **Erlaubnisse gelten schon während des Auftrags** und gehen, wenn er scheitert. So hält es 0053; die Spec sagt „erst nach gelungenem Job (wie 0053)“. Der Ingress-Neubau beim Registrieren braucht die Erlaubnis schon im laufenden Auftrag, sonst bekäme ein frisch installiertes Modul beim ersten Laden das Abmelde-Skript.
5. **`from_project_catalog` erkennt Handinstallationen nur bei den vier IDs.** Der Supervisor-Katalog liefert keinen Digest. Ein anderes, von Hand installiertes Modul mit Herausgeber `vereinos` bekommt deshalb den ruhigen Projekt-Dialog. Das ist ein offener Punkt (unten).
6. **Die Datenbankstände 2026.12.5 und 2026.12.6 sind identisch**, beide enden bei Migration 0056. `TestTakeoverAfterMigration` deckt beide mit demselben Stand ab.
7. **Die Hilfe zu Fähigkeiten ist eine eigene Seite** (`/hilfe/module-faehigkeiten`) und kein Abschnitt in `module.md`. `docs/hilfe` begrenzt eine Seite auf 60 Zeilen, `module.md` hätte 68.
8. **Die Pins der vier Module wurden aus `packaging/module-images.json` entfernt.** Spec Punkt 10 verlangt das ausdrücklich, wie bei früheren Anhebungen (`a6a96d542`). `TestModuleImages` verlangt außerdem, dass Pin-Version und `module.json` gleich sind. Neue Images und Pins kamen nicht dazu.
9. **`packaging/contract_test.go` akzeptiert jetzt `"contract": 1` oder `2`**; vorher nur 1.
10. **Das Paket `capability` importiert `packaging` nicht.** Sonst bräuchten Testkern- und Browsercheck-Image `packaging/`. Den Vorschlag „Kern bettet die Datei ein“ erfüllt jetzt `vos-core` über `packaging.PublishedModuleDigests`. Das Browsercheck-Image kopiert die beiden Dateien.
11. **CHANGELOG-Überschrift** „Unveröffentlicht (Umsteige-Release, Nummer beim Erscheinen)“ statt 2026.12.7, nach Variante C des Maintainers.

### Testergebnisse

- `./scripts/check`: grün (Lauf nach allen Änderungen, `check5.log`: „✓ all checks passed“). Er umfasst gofmt, vet, alle Go-Tests, Manifeste, Fingerabdruck-Liste, Typecheck und vitest der Oberfläche.
- Neue Go-Tests:
  - `TestPublishedDigests`, `TestTakeoverAfterMigration` (2026.12.5/12.6 → HEAD plus zwei Test-Migrationen), `TestMigrationEmptyAndTrigger`, `TestGracePeriod` (12 a–d), `TestGraceAnsweredInTime` (12 e), `TestTakeoverNotTiedToVersions`.
  - `TestLoadCapabilities` (11 Fälle).
  - `TestCapabilityConsentOnJobs`, `TestCapabilityUpdatePublisher` (Kriterium 9), `TestCapabilityEndpoints`, `TestListCapabilities`.
  - `TestModuleStatusPublisher`, `TestInstallStoresIndexDigest` (amd64 und arm64), `TestCatalogCapabilities`, `TestCapabilityGrantsRecord`.
  - Aus dem ersten Commit: `TestVaryServiceWorker` (200, 206, 304, 404, 502, vorhandenes `Vary` bleibt), `TestWasmCeiling`, `TestCeilingCSPWasm`, `TestServiceWorkers`, `TestWorkerScriptCSP`.
- vitest: `module-capabilities.test.tsx` (13 Tests: Dialoge, Häkchen, Reihenfolge, Übergangsschutz, Helfer, Rückweg-Schlüssel de/en, Hinweis „zu neu“). Der Rückweg-Test ist an den neuen Text angepasst.
- Browsercheck, neuer Ablauf: `./scripts/browsercheck --core --flow core/modul-faehigkeiten` ist grün, 20 von 20 in allen vier Projekten (360 px und Desktop, hell und dunkel). Bericht in `.cache/browsercheck/20261221T143655Z/`.

### Dialoge im Browser ansehen (für den Maintainer vor dem Merge)

Aufruf im Worktree:

```sh
./scripts/browsercheck --core --flow core/modul-faehigkeiten
```

Die Screenshots liegen unter `.cache/browsercheck/<zeit>/screenshots/core/modul-faehigkeiten/<projekt>/`. Alle Daten sind erfunden; „Kegelbahn“ von `acme` ist das Fremdmodul.
- `aktualisieren-auf-vertrag-2-…/01-modul-aktualisieren-mit-vertrag-2.png`: Dialog „Modul aktualisieren“ mit Vertrag-2-Warnung und Notausgang.
- `…/02-zustimmung-offline-projektmodul.png`: Offline, Projektmodul.
- `fremdmodul-will-webassembly-…/01-…-ohne-hakchen.png` und `02-…-mit-hakchen.png`: WebAssembly, Fremdmodul.
- `modulansicht-…/01-fahigkeiten-in-der-modulansicht.png`, `02-offline-betrieb-ausschalten.png`, `03-von-hand-installiert.png`, `04-zustimmung-offline-fremd-dialog.png` und `05-zustimmung-webassembly-projektmodul.png`.
- `ubergangsschutz-…/01` bis `04`: laufend und abgelaufen, je in Modulliste und Modulansicht.
- `zur-vorversion-zuruck-notausgang/01-vorige-version-mit-notausgang.png` und `02-dialog-zur-vorversion-zuruck.png`: der Rückweg-Dialog.

Interaktiv: Kern und Oberfläche wie in CLAUDE.md starten (`pnpm dev`); ohne Supervisor gibt es dort keine Module. Der Browsercheck spielt den Kern deshalb mit `page.route` nach.

### Auf der VM auszuführen (hier nicht gelaufen, wie beauftragt)

Die genauen Schritte stehen in `docs/abnahme-debian-vm.md`, Schritt 12. Kurzfassung:
- **12.1 (Kriterium 4):** Kern 2026.12.6 und ein signierter Katalog mit einem Modul in Vertrag 2. Nur dieser Eintrag fehlt, mit „braucht eine neuere Version“.
- **12.2 (Kriterium 7, Ablauf „Update ohne Unterbrechung“):**
  - Zwei Durchgänge: 2026.12.6 und 2026.12.5, jeweils mit den vier Katalogmodulen und offline erfassten Imkerei-Einträgen, auf das Umsteige-Release.
  - Erwartet: derselbe Service Worker, die Einträge gehen hinaus, `module.capability_grandfathered`, keine Frage.
  - Dritter Server: eine von Hand installierte Imkerei mit fremdem Digest verliert den Offline-Betrieb und zeigt den Hinweis.
- **12.3 (Kriterium 12 auf dem Server):** `vos-supervisor` vor dem Update anhalten: Der Übergangsschutz greift. Danach starten: Die Übernahme folgt binnen etwa einer Minute.
- **12.4 (Kriterium 8, Rückweg):**
  - (a) Nach Anleitung: erst die vier Module „Zur Vorversion zurück“, dann den Kern auf 2026.12.6.
  - (b) Gegen die Anleitung: nur den Kern zurück. Was die Oberfläche von 2026.12.6 zeigt, wird beobachtet und in `docs/installation.md` nachgetragen.
- **12.5 = Pflichtpunkt 13b:**
  - Auf amd64 (lokale Debian-VM) und auf dem arm64-Testserver die vier Module aus dem Paket installieren.
  - Vergleichen: `state.json`-Digest, `image.json` und `GET /v1/modules` (inklusive `publisher`), dazu `docker buildx imagetools inspect` für beide Plattformen.
  - Die Ausgaben beider Architekturen nebeneinanderlegen und die Tabelle oben anhängen.
  - Vor jedem Herunterladen (VM-Image, Paket) fragt der Maintainer-Ablauf selbst; hier wurde nichts heruntergeladen.
- **12.6 = Pflichtpunkt 14b (Abnahme des Schnittstellen-Release):** 2026.12.6 und 2026.12.5 jeweils **direkt** auf das Schnittstellen-Release. Erwartet wie in 12.2.

### Offene Punkte

- **Handinstallierte Projektmodule außerhalb der vier IDs:** Für sie zeigt der Zustimmungsdialog den Projekttext („aus dem Katalog von VereinOS … signiert“), weil der Supervisor-Katalog keinen Digest liefert, gegen den man prüfen könnte.
  - Vorschlag: Der Supervisor meldet je Modul, ob das Image aus dem gepinnten Katalog stammt.
  - Bis dahin gilt der Text nur, wenn der Herausgeber `vereinos` ist.
- **Kriterium 2 im Browser, Teil „Warteschlange der Imkerei bleibt nach Ausschalten“:**
  - Die Abmeldung belegt „Selbsttest: Cache-Angriff beim Widerruf“. Dass die IndexedDB-Warteschlange unberührt bleibt, belegt nur der Code des Abmelde-Skripts, das nur Cache Storage leert.
  - Ein eigener Imkerei-Browserablauf mit Ausschalten fehlt, weil der Modul-Browsercheck ohne Supervisor keine Erlaubnisse schaltet. Das ist ein Kandidat für die VM (12.2).
- **Install-Assistent:** Der Weg „Hinzufügen“ mit Fähigkeiten ist nicht als eigener Browserablauf abgedeckt; derselbe Hook ist im Update-Ablauf geprüft. Ein Ablauf über den Assistenten wäre eine Ergänzung.
- **Release-Checkliste:** Spec 14 (b) und (c) verlangen Einträge dort. Die Checkliste liegt nicht in `docs/`, die Punkte stehen in `docs/abnahme-debian-vm.md` und `docs/modul-faehigkeiten.md` („Überspringen“). Der Eintrag in die Checkliste selbst gehört zum Release.
- Die Texte für `docs/versionen.md` kommen als eigener PR (nicht in diesem Job).

Prüfungen: ./scripts/check – grün; Browsercheck am Stand `082569e7a`, alle Exit 0:
- `--core`: `.cache/browsercheck/20261221T151122Z`
- `--module imkerei`: `20261221T145102Z`
- `--module beitraege`: `20261221T145748Z`
- `--module finanzen`: `20261221T145935Z`
- `--module spenden`: `20261221T150942Z`
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Zuerst die Sicherheitscommits `6c5058da6` und `02bf5a766` prüfen.
- In `docs/ingress.md` ist jede Aussage mit einem Testnamen versehen.
- Abweichungen 1, 4 und 8 bewusst ansehen.

Status: FERTIG

## Runde 2
Status: FERTIG
Commits:
- `607767e7d` capability: keep the grace period over once a clock goes back
- `f3f432563` modules: grant the capabilities of an update only once it succeeded
- `0a386147c` docs, web: plain help on module permissions, link to the way back
- `309a8da82` scripts, capability: check the published digests against the history

Geändert:
- `core/internal/capability/grants.go`: `Grace.Active` gilt nur noch bei `Expired.IsZero() && !now.Before(FirstSeen) && now.Before(Until)`; `Lapsed` ist jetzt „nicht erledigt und nicht aktiv“, damit Sperre und Hinweis auch bei einer Uhr vor dem ersten Start greifen.
- `core/internal/capability/grandfather.go`: `module.capability_grace_expired` entsteht nur, wenn die Frist wirklich abgelaufen ist (nicht schon bei einer Uhr vor dem ersten Start).
- `core/internal/capability/capability_test.go`: neuer Tabellentest `TestGraceActive` (Uhr vor dem ersten Start, zurückgestellt nach Ablauf, erledigt, ohne Merker).
- `core/internal/capability/grandfather_test.go`: `TestGracePeriod` stellt die Uhr nach dem Ablauf zurück (kein Schutz, kein zweites `grace_expired`); `TestPublishedDigests` prüft zusätzlich die 18 Digests der Spec fest; neuer `TestPublishedDigestsMatchHistory`; `TestTakeoverNotTiedToVersions` deckt `modules/capabilities.go`, `vos-core/capability_wiring.go` und die Übernahme-Zeilen von `vos-core/main.go` ab.
- `core/internal/store/migrations/0057_module_capability_grants.sql`: zwei Spalten in `module_update_consents` (`capability_consent`, `publisher`); Kommentar zu `job_id` gilt nur noch für die Installation. 0057 ist nicht gemergt, deshalb geändert statt neuer Migration.
- `core/internal/modules/updates.go`, `capabilities.go`: Bei einem Update wartet die Zustimmung mit dem Update in `module_update_consents`. Erst `applyUpdate` (Auftrag gelungen) entfernt Erlaubnisse eines anderen Herausgebers (vor `UpdateManifest`, der neue Code läuft dann schon) und erteilt die neuen, danach Ingress-Neubau. Scheitert das Update, ändert sich nichts. Die Installation bleibt bei Abweichung 4 (Erlaubnis ab Start des Auftrags).
- `core/internal/modules/capabilities_test.go`: `TestCapabilityConsentOnJobs` mit „update waits“ (keine Zeile, kein Eintrag während des Auftrags) und „update fails“ (nichts erteilt, nichts entzogen); `TestCapabilityUpdatePublisher` mit vier Fällen: gleicher Herausgeber, anderer Herausgeber scheitert (alte Erlaubnis bleibt, kein `revoked`), anderer Herausgeber gelingt ohne und mit Zustimmung.
- `docs/modul-faehigkeiten.md`: Zeitpunkt der Erlaubnis bei Installation und Update getrennt beschrieben, mit Testnamen.
- `docs/hilfe/{de,en}/module-faehigkeiten.md`: kurze Absätze und kurze Sätze; „Nach dem Kern-Update“ in Normalfall, Prüfung klappt nicht, Von Hand installiert, Zu neue Version gegliedert; „Fähigkeit“ durch „Erlaubnis“ / „was das Modul möchte“ ersetzt; Begriffe wie in der Oberfläche (Modulansicht, Häkchen, Projektkatalog); en „after you confirm“ und „does not ask you anything“. Je 32 Zeilen (Grenze 60).
- `web/app/src/components/module-update-dialog.tsx`: Im Kasten zu Vertrag 2 ein Link „Hilfe: Zurück auf die vorige Version“ (`/hilfe/module#vorige-version`), ohne neuen Text (vorhandener Schlüssel `modules.rollback.help`).
- `web/app/src/components/module-rollback.tsx`: zweiter Absatz im roten Kasten eingerückt (`pl-7`, auf den Text unter dem Warnsymbol).
- `web/app/src/pages/admin-modules-rollback.test.tsx`, `web/e2e/flows/core/modul-faehigkeiten.spec.ts`: Tests für Einzug und Link.
- `scripts/published-module-digests`: Git-Verlauf über Zwischendateien statt Pipe (mit `set -e` bricht ein fehlschlagendes `git` ab), ein Commit, der die Datei löscht, wird ausdrücklich übersprungen, Commit fest auf 12 Zeichen gekürzt (statt `--short=9`); der Untergrenzen-Commit wird voll aufgelöst.
- `packaging/published-module-digests.json`: neu erzeugt; nur die Commit-Kürzel sind jetzt 12 Zeichen lang, die 18 Digests und Versionen sind unverändert.
- `scripts/check`: führt `TestPublishedDigestsMatchHistory` mit dem `git` des Rechners aus, wenn Go aus dem Image kommt (das Go-Image hat kein `git`; mit lokalem Go läuft der Test in `go test ./...`).

Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, darunter „test published module digests against the history“ und `check-published-digests`).
- `./scripts/browsercheck --core --flow core/modul-faehigkeiten` – grün, 20 von 20, alle vier Projekte. Neue Screenshots: `.cache/browsercheck/20261221T155511Z` im Worktree.
- Gegenprobe zu `TestPublishedDigestsMatchHistory`: Ein verändertes Commit-Kürzel in der Datei lässt den Test scheitern.

Review-Punkte:
- Sicherheit 1 (`Grace.Active` bei Uhrsprung): behoben (`607767e7d`).
- Sicherheit 2 (Erlaubnis eines Updates erst nach Erfolg): behoben (`f3f432563`).
- Sicherheit 3 (`from_project_catalog` nur für die vier IDs): bewusst nicht umgesetzt, wie beauftragt. Bleibt offener Punkt. Folgezeile für `factory/backlog.md`, Abschnitt „A – Kandidaten für das übernächste Release“ (oder früher, falls der Maintainer es für das Umsteige-Release will):
  `- [ ] Herkunft „aus dem Projektkatalog“ für alle Module (Fund Sicherheits- und UX-Review, Job faehigkeiten-im-manifest-vertrag-2-8acd): Der Supervisor kennt beim Installieren die Herkunft (`installOptions.fromCatalog`), speichert sie aber nicht. Ein von Hand installiertes Modul (`install --manifest`, Herausgeber "" = vereinos) außerhalb von beitraege, finanzen, imkerei und spenden bekommt deshalb den ruhigen Projekt-Dialog („stammt aus dem Katalog von VereinOS und ist vom Projekt signiert“). Umsetzen: `from_catalog` in `state.json` und `ModuleStatus` aufnehmen, `from_project_catalog` in `core/internal/modules/capabilities.go` für alle IDs daraus bilden, ohne Beleg den Fremd-Dialog zeigen; Test mit Handinstallation eines fünften Moduls. Braucht Root auf dem Server, deshalb niedrig.`
- Code 1 (`TestPublishedDigests` leer ohne Pins): behoben, Liste gegen den Git-Verlauf (`TestPublishedDigestsMatchHistory`) und feste Prüfung der 18 Digests der Spec.
- Code 2 (Skript verschluckt Git-Fehler, `--short=9`): behoben.
- Code 3 (`TestTakeoverNotTiedToVersions` zu eng): behoben.
- Code 4 (`grantCapabilities` entfernt fremde Erlaubnisse zu früh): behoben mit Sicherheit 2.
- Code 5 (ungültige eingebettete Liste nur im Log): kein Handlungsbedarf laut Review; unverändert.
- Code 6 (Warteschlange der Imkerei nach Ausschalten nur im Code belegt): bleibt VM-Schritt 12.2, unverändert.
- UI 1 und UX 4 (Hinweisblase über dem Hilfelink im Fremd-Dialog, blasser gesperrter Knopf): nicht geändert. Beide Reviews werten es als niedrig; die Blase erscheint nur bei Fokus, der Grund steht als feste Zeile im Dialog, axe ist grün. Nicht Teil des Auftrags dieser Runde.
- UI 2, UI 3: Hinweise ohne Handlungsbedarf.
- UX 1, UX 2 (Wortlaut Offline-Fremd-Titel und Offline-Texte): Wortlaut des Maintainers, nicht geändert. Frage an den Maintainer bleibt: Titel „Achtung: {{module}} will Seiten selbst bauen, um offline zu arbeiten“?
- UX 3 (Doppelung Titel/Text im WebAssembly-Fremd-Dialog): nicht geändert, Titel und Text stehen wörtlich in der Spec („`wasm` Fremd“). Vorschlag an den Maintainer: im Text den Satz „{{module}} will Programmteile ausführen, die VereinOS nicht prüfen kann (…)“ streichen und das Beispiel an den ersten Satz hängen.
- UX 5 (Kasten „Modul aktualisieren“ ohne Weg zurück): behoben mit Link auf die Hilfe „Zurück auf die vorige Version“, ohne Änderung des Wortlauts. Farbe des Kastens (blau mit Warndreieck) unverändert.
- UX 6 (Einzug im roten Kasten des Rückweg-Dialogs): behoben.
- UX 7 (Begriffe in der Hilfe): behoben (Modulansicht, Häkchen, Projektkatalog). „Haken“ war in der Hilfe als „Nachteil“ gemeint, steht jetzt als „Risiko“.
- UX 8 (Hilfe „Nach dem Kern-Update“ und „Erlauben“ zu dicht, Fachwort „Fähigkeit“): behoben. Die Hilfe sagt „Erlaubnis“ und „was das Modul zusätzlich darf“; die Überschrift der Seite war schon so. Wortlaute der Spec in der Oberfläche unverändert.
- UX 9 (englische Hilfe): behoben.
- UX 10 („von Hand installiert“ ohne nächsten Schritt): Der Hinweistext steht wörtlich in der Spec, deshalb nicht geändert. Die Hilfe sagt jetzt „Erlaube ihn nur, wenn du weißt, wer das Modul installiert hat.“ Vorschlag für die Oberfläche: „Offline-Betrieb ausgeschaltet, weil das Modul nicht aus dem Projektkatalog stammt. Erlaube ihn nur, wenn du dem Herausgeber vertraust.“ / “Offline mode is switched off because the module is not from the project catalogue. Only allow it if you trust the publisher.”
- UX 11 (Zustände ohne Recht und ohne frische Sitzung): bleibt für die VM-Abnahme.

Hinweise für Reviewer:
- Sicherheit: `applyUpdate` in `core/internal/modules/updates.go` ruft `dropForeignGrants` vor `UpdateManifest` auf und `grantUpdateCapabilities` danach. Zwischen beiden läuft das neue Manifest kurz ohne neue Erlaubnis; das ist die sichere Richtung. Zeilen in `module_capability_grants` haben bei einem Update kein `job_id` mehr während des Auftrags.
- `module_update_consents.publisher` ist "" bei einem Rückweg (Zurücksetzen) und bei Zeilen älterer Kerne. Dann wird nichts entzogen und nichts erteilt.
- Abweichung 4 aus Runde 1 gilt jetzt nur noch für die Installation (dort begründet: Der Ingress-Neubau beim Registrieren braucht die Erlaubnis).
- `Lapsed` ist breiter als vorher: Auch eine Uhr vor `first_seen_at` zeigt die Sperre und den Hinweis „ausgeschaltet“, ohne `grace_expired` zu schreiben.

Status: FERTIG

## Runde 3
Status: FERTIG
Commits:
- c83a39aec modules: keep a capability off that was switched off during an update
- 785fd2fef ci: load the history for the published digests and require it
- fc0b1e42b web, docs: indent the emergency exit, shorter wasm warning, hand hint

Geändert:
- `core/internal/modules/capabilities.go`: **Ausschalten** in der Modulansicht streicht die Fähigkeit auch aus `module_update_consents.capability_consent` eines laufenden Updates (`dropUpdateCapability`), und zwar unter `h.updates`, dem Lock, unter dem `settleLocked`/`applyUpdate` erteilen; ein gleichzeitig gelingendes Update kann den Widerruf so nicht überholen.
- `core/internal/modules/capabilities_test.go`: `TestCapabilityRevokedDuringUpdate` (Erlaubnis `offline` besteht, Update mit `offline`+`wasm`, während des Auftrags `DELETE …/capabilities/offline`, nach Erfolg nur `wasm`, kein zweites `capability_granted` für `offline`). Gegenprobe: ohne den Aufruf scheitert der Test.
- `docs/modul-faehigkeiten.md`: Satz dazu; „gehen hinaus“ → „werden gesendet“; Hinweis „von Hand“ mit Halbsatz.
- `.github/workflows/check.yml`: Schritt `history` lädt nach dem Checkout `git fetch -q --filter=blob:none --unshallow origin`; Schritt `ci` mit `VOS_REQUIRE_GIT_HISTORY: "1"`.
- `core/internal/capability/grandfather_test.go`: `TestPublishedDigestsMatchHistory` scheitert bei fehlendem git oder flachem Klon, wenn `VOS_REQUIRE_GIT_HISTORY=1`; sonst wie bisher Skip mit Meldung. `TestNoHistory` prüft beides.
- `scripts/check`: dasselbe für `check-published-digests` (Exit 1 statt „übersprungen“ bei `VOS_REQUIRE_GIT_HISTORY=1`). `scripts/go-run` reicht die Variable nicht in den Go-Container; dort (kein git) skippt der Test weiter, der Pflichtlauf ist der mit dem git des Runners (`scripts/check`, Block „git of this system“).
- `packaging/workflow_test.go`: `TestCheckWorkflowHistory` (Fetch vorhanden, vor `scripts/ci`, Variable gesetzt).
- `web/app/src/components/module-update-dialog.tsx`: zweiter Absatz im blauen Kasten mit `pl-7`, Hilfelink ebenfalls eingerückt und mit `-mt-2` näher am Absatz (Touch-Ziel 48 px bleibt).
- `web/e2e/flows/core/modul-faehigkeiten.spec.ts`: misst, dass der zweite Absatz bündig mit dem Text neben dem Symbol beginnt (±2 px).
- `web/app/src/locales/{de,en}.json`, `spec.md` (Job): Entscheidungen des Maintainers. WebAssembly-Fremddialog ohne den wiederholten Titelsatz: de „… sondern von {{publisher}}. Die Programmteile sind in WebAssembly geschrieben, zum Beispiel für PDF-Dateien oder Karten. Ein schädliches Modul …“, en “… but from {{publisher}}. The program parts are written in WebAssembly, for example for PDF files or maps. A harmful module …”. Hinweis „von Hand“: „… nicht aus dem Projektkatalog stammt. Erlaube ihn nur, wenn du dem Herausgeber vertraust.“ / “… project catalogue. Only allow it if you trust the publisher.” Spec an beiden Stellen nachgezogen und vermerkt.
- `web/app/src/components/module-capabilities.test.tsx`: Wortlaut-Test für beide Texte (Modulname im WebAssembly-Text nur noch einmal).
- `docs/hilfe/{de,en}/module-faehigkeiten.md`: „werden gesendet“ / “are sent”; die vier Module als Links mit den Namen der Oberfläche (Membership fees, Club treasury, Beekeeping, Donations – das ist die Schreibweise der Manifeste, Satzanfang groß); „von Hand“ an den neuen Hinweis angeglichen.
- `docs/abnahme-debian-vm.md`: erwarteter Hinweis „von Hand“ mit Halbsatz.

Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, mit „test published module digests against the history“ und „published module digests“).
- `./scripts/browsercheck --core --flow core/modul-faehigkeiten` – grün, 20 von 20, alle vier Projekte. Screenshots: `.cache/browsercheck/20261221T162117Z` im Worktree.
- Verlauf in der CI, lokal gemessen (frischer Klon im Scratchpad über `file://` aus dem Hauptrepo, wie die CI: `--depth 1` auf den Job-Commit plus Tag der Untergrenze, dann `git fetch -q --filter=blob:none --unshallow origin`): Dauer 0,45 s, `.git` von 30 MiB auf 34 MiB (+4 MiB; 2680 Commits, nur Commits und Bäume). Danach `--is-shallow-repository` = false, `git log 9a1742091..HEAD -- packaging/module-images.json` 10 Commits, `scripts/published-module-digests` erzeugt dieselbe Datei wie eingecheckt (0,14 s), `TestPublishedDigestsMatchHistory` mit `VOS_REQUIRE_GIT_HISTORY=1` PASS (0,12 s). Gegenprobe im flachen Klon: mit der Variable FAIL („no full git history … needs the full history“), ohne SKIP. Auf GitHub kommt die Netzzeit dazu; die Menge ist klein (wenige MiB). Der lokale Klon holt zusätzlich alle Fabrik-Zweige, auf GitHub sind es weniger.

Review-Punkte:
- Sicherheit 1 (Widerruf während eines Updates wird aufgehoben): behoben (Variante „Widerruf streicht aus der Zustimmung“, unter `h.updates`).
- Code 1 (Abgleich mit dem Verlauf läuft in der CI nie): behoben, Wunsch des Maintainers (Verlauf ohne Dateiinhalte, Pflicht per `VOS_REQUIRE_GIT_HISTORY=1`).
- Code 2 (kurzes Fenster zwischen `dropForeignGrants` und Erteilung): zur Kenntnis, unverändert (sichere Richtung).
- UX 1 (Einzug und Abstand im blauen Kasten): behoben.
- UX 2 („gehen hinaus“ / “go out”): in der Hilfe und in `docs/modul-faehigkeiten.md` behoben. Der gleiche Ausdruck steht noch in der Rückfrage „Offline-Betrieb ausschalten“ der Oberfläche (`modules.capabilities.offline.offText`, de und en) – das ist Spec-Wortlaut, deshalb nicht geändert. Vorschlag an den Maintainer: dort ebenfalls „Sie werden gesendet, sobald …“ / “They are sent as soon as …”.
- UX 3 (Modulnamen in der englischen Hilfe): behoben (Links mit den Namen der Oberfläche).
- UX 4 (WebAssembly-Fremddialog): umgesetzt nach Entscheidung des Maintainers.
- UX 5 („von Hand installiert“): umgesetzt nach Entscheidung des Maintainers, Hilfe angeglichen.
- UX 6 (Offline-Fremd-Titel, Hinweisblase, Zustände ohne Recht): Titel bleibt (Entscheidung des Maintainers), Vorschläge unten; übrige Punkte unverändert wie in Runde 2.

Vorschlag Titel Offline-Fremddialog (heute „Achtung: {{module}} will Seiten selbst bauen“ / “Warning: {{module}} wants to build pages itself”), zur Auswahl für den Maintainer:
1. „Achtung: {{module}} will offline arbeiten, ohne dass VereinOS es prüfen kann“ / “Warning: {{module}} wants to work offline without VereinOS being able to check it”
2. „Achtung: Offline-Betrieb für {{module}} – VereinOS kann ihn nicht prüfen“ / “Warning: offline mode for {{module}} – VereinOS cannot check it”
3. „Achtung: {{module}} will für den Offline-Betrieb Seiten selbst bauen“ / “Warning: {{module}} wants to build pages itself for offline mode” (kleinste Änderung)

Hinweise für Reviewer:
- `deleteCapability` hält `h.updates` während Widerruf und Streichen. `settleLocked` fragt unter diesem Lock den Supervisor; ein Ausschalten kann also so lange warten wie ein Abgleich (Zeitlimits des Supervisor-Clients gelten).
- Ein Ausschalten ohne laufendes Update ändert nichts an `module_update_consents`. Ein späteres **Erlauben** in der Modulansicht während des Updates stellt die Zustimmung des Updates nicht wieder her; das ist nicht nötig, weil das Erlauben die Erlaubnis sofort schreibt.
- CI: Die Variable gilt für den ganzen Schritt `scripts/ci`; mit lokalem Go würde `go test ./...` im flachen Klon ebenfalls scheitern. In der CI läuft Go aber aus dem Image (`VOS_PINNED_TOOLS`), das die Variable nicht sieht.

## Runde 4
Status: FERTIG (nur Texte)
Commits: ca9f56829 web: name offline mode in the foreign module warning, say "are sent"

Geändert:
- `web/app/src/locales/{de,en}.json`: `modules.capabilities.offline.foreignTitle` nach Variante 1 aus Runde 3 (vom Maintainer „A“ genannt); `offText` „werden gesendet“ / “are sent”.
- `web/app/src/components/module-capabilities.test.tsx`: englischer Titel nachgezogen.
- `spec.md` (Job): Titel als Ersatz für Nachtrag B ergänzt, Rückfrage angepasst, beide mit Entscheidung vermerkt.
- Unverändert: Der Browsercheck-Ablauf liest die Texte aus den Locales, Hilfe und `docs/modul-faehigkeiten.md` sagen schon seit Runde 3 „werden gesendet“, der alte Titel stand dort nicht.

Prüfungen:
- `./scripts/check` – grün
- `./scripts/browsercheck --core --flow core/modul-faehigkeiten` – grün, alle vier Projekte, 20 Tests. Screenshots: `.cache/browsercheck/20261222T093336Z` im Worktree.

Review-Punkte: UX 2 (Rest in `offText`) und UX 6 (Offline-Fremd-Titel) aus Runde 3: behoben nach Entscheidung des Maintainers.
Hinweise für Reviewer: nur Texte, kein Verhalten geändert.

## Runde 5
Status: FERTIG
Commits: ef5ed8637 modules: store where a module comes from, warn for any ID by hand

Auftrag: Entscheidung des Maintainers „Weg B“ (Herkunft beim Supervisor speichern).

Befund vorher, mit Test gezeigt: Ein von Hand installiertes Modul `kegelbahn` (Herausgeber `vereinos`, fremder Digest) bekam auf ca9f56829 `"from_project_catalog":true`, also den ruhigen Projekt-Dialog. Der Test scheiterte dort; der Fall steht jetzt in `TestListOrigin` („by hand, another ID“).

Geändert:
- `core/internal/supervisor/origin.go` (neu), `state.go`, `supervisor.go`, `update.go`, `status.go`: `origin` in `state.json` und `ModuleStatus`. `catalog` nur mit Pin und Pull über den Digest; `manual` bei `--manifest`; `unverified` bei `--no-pull` oder auf der Kommandozeile mit eigenem `--catalog`/`--signers`/`--publisher-signers`. Jedes gelungene Update schreibt die Herkunft neu.
- `core/internal/modules/origin.go` (neu), `client.go`, `capabilities.go`, `handler.go`: `origin` (`project`, `publisher`, `manual`, `unknown`) ersetzt `from_project_catalog` in `GET /api/v1/modules`, für alle Kennungen. Der Digest zählt nur ohne gespeicherte Herkunft. Der Hinweis `not_from_catalog` entfällt bei `project`.
- Oberfläche: Dialoge `offline` und `wasm` nach Herkunft mit den bestätigten Texten; Modulansicht (Hinweis, Zeile „Herausgeber“); der Filter „Herkunft“ zählt ein von Hand installiertes Modul nicht mehr zu VereinOS.
- Doku: `supervisor.md` (Abschnitt Herkunft), `supervisor-schnittstelle.md`, `modul-faehigkeiten.md`, `backup.md`, `abnahme-debian-vm.md`, Hilfe de/en, CHANGELOG, `spec.md` (Job). `supervisor.md` empfahl für das Paket `install --manifest /usr/share/…`; das gälte jetzt als von Hand, deshalb steht dort `--catalog-id`.
- `grandfather.go` und die Fingerabdruck-Liste sind unverändert.

Prüfungen:
- `./scripts/check` – grün, auf dem committeten Stand ef5ed8637.
- `./scripts/browsercheck --core --flow core/modul-faehigkeiten` – grün, 4 von 4 Projekten, 24 Tests, mit neuem Ablauf „Herkunft: von Hand mit fremder Kennung und unbekannt“. Screenshots: `.cache/browsercheck/20261222T102331Z` im Worktree. Der erste Lauf war mobil rot: Fehler im neuen Test (Hinweis für Telefone kommt je Sitzung nur einmal), im Test behoben.

Rückwege:
- Modul „Zur Vorversion zurück“ und gescheitertes Update: `previous/state.json` bringt die Herkunft der alten Version mit (`TestUpdateAndRollbackOrigin`, `TestFailedUpdateOrigin`).
- Älterer Supervisor nach einem Kern-Rückweg: `TestOlderSupervisorDropsOrigin` bildet ihn nach. Zusätzlich einmalig am echten Quellstand v2026.12.6 geprüft (Test in einer Kopie im Scratchpad, nicht eingecheckt): Er liest die Datei, und nach seinem Update fehlt das Feld, also „unbekannt“-Regel.
- Älterer Kern mit neuem Supervisor: Der Client von 2026.12.6 übergeht unbekannte Felder (im Quelltext nachgesehen, nicht ausgeführt).
- Wiederherstellung: `backup restore` schreibt `state.json` nicht (im Quelltext nachgesehen, kein eigener Test).

Review-Punkte: keine offenen aus Runde 4.

Eigene Entscheidungen, bitte bestätigen (Texte nicht vom Maintainer vorgegeben):
- Hinweis bei ausgeschaltetem Offline-Betrieb. Von Hand: „… weil das Modul von Hand am Server installiert wurde. Erlaube ihn nur, wenn du weißt, woher das Modul kommt.“ Unbekannt: „… weil VereinOS nicht prüfen kann, woher das Modul stammt. Erlaube ihn nur, wenn du weißt, woher das Modul kommt.“ Der bisherige Text bleibt für andere Herausgeber.
- Zeile unter dem gesperrten Knopf: „Setze erst das Häkchen, wenn du weißt, woher das Modul kommt.“
- Zeile „Herausgeber“: „Unbekannt (von Hand am Server installiert)“ bzw. „VereinOS (Herkunft dieser Version nicht geprüft)“. Letzteres steht nach dem Kern-Update bei jedem schon installierten Modul außerhalb der Liste, etwa dem Chat, bis zu dessen nächstem Update.

Hinweise für Reviewer:
- Offene Lücke, nicht behoben: Eine Erlaubnis hängt an Modul und Herausgeber, nicht an der Herkunft. Wird ein Modul mit bestehender Erlaubnis auf der Kommandozeile entfernt (`vos-supervisor remove`) und mit derselben Kennung von Hand neu installiert, bleibt die Zeile in `module_capability_grants`, solange der OIDC-Client im Kern steht. Die Fähigkeit gilt dann ohne neue Warnung. Aus dem Code abgeleitet, nicht nachgestellt; braucht Zugriff auf den Server.
- `serve` mit eigenem `--catalog` zählt als `catalog`: Die Schalter gehören zur Unit des Betreibers.
- Beim Installieren und Aktualisieren richtet sich der Dialog nach dem Katalogeintrag. Läuft `serve` mit `--no-pull` (Entwicklung), sagt er trotzdem „aus dem Katalog“; danach steht das Modul auf `unknown`.

## Runde 6
Status: FERTIG
Commits: e5c28dc38 modules: revoke a permission when the module's origin changes

Geändert:
- Migration 0057, `core/internal/capability/{grants,grandfather}.go`: Spalte `origin`; übernommene Erlaubnisse zählen als `project`, die Bindung der Übernahme an die Fingerabdruck-Liste ist unverändert.
- `core/internal/modules/{origin,capabilities,handler,manage}.go`: `ReconcileOrigins` (Entzug mit Prüfprotokoll `origin_changed` und neu gebautem Ingress), `PUT` mit `origin` (`409 origin_differs`).
- `core/cmd/vos-core/{capability_wiring,main}.go`: Abgleich vor dem Lauschen und jede Minute.
- `core/internal/records`, `docs/datenschutz/verzeichnis.md`: neue Angabe im Verzeichnis.
- `web/app`: Herkunft mitsenden, Texte, Absätze, Herausgeber-Zeile, Filter „VereinOS“; `web/e2e`: Ablauf angepasst.
- Doku und Hilfe de/en: `modul-faehigkeiten`, `supervisor`, `backup`, `ingress`, `module-anbieten`, `CHANGELOG`; dazu `spec.md` im Job.

Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core --flow core/modul-faehigkeiten – grün (Bericht `.cache/browsercheck/20261222T105240Z`)

Zeitfenster bis zum Entzug (aus den Fristen im Code berechnet, nicht am laufenden Server gemessen):
- Kernstart: keins, wenn der Supervisor antwortet (Vergleich vor der ersten Anfrage).
- Auftrag über die Oberfläche samt Rückbau: am Ende des Auftrags, sobald der Kern es liest.
- Wechsel auf der Kommandozeile bei laufendem Kern: höchstens etwa 75 s (60 s Takt, 10 s Zwischenspeicher des Supervisors, 3 s Anfrage), früher beim Öffnen der Modulseite.
- Supervisor antwortet nicht: kein Entzug, bis er wieder antwortet.
- Ein im Browser schon angemeldeter Service Worker geht erst mit dem nächsten Update-Abruf, der den Kern erreicht.

Review-Punkte:
- Security 1 und 2 (= Code 1): behoben. Nachstell-Fälle als Tests: `TestRemoveThenByHandOrigin`, `TestReconcileOrigins`, `TestCapabilityGoesWithRollbackToByHand` (echter Ingress), `TestCapabilityGoesWithinTheInterval`.
- Security 3: `TestRestoreKeepsOrigin` (SQLite und PostgreSQL, vier Herkünfte).
- Code 2: `TestUpdateOwnCatalogOrigin` (`--catalog` und `--signers`).
- Code 3: laut Review kein Handlungsbedarf, nichts geändert.
- UX 1: behoben; `wasm` hat keinen solchen Bezug, unverändert.
- UX niedrig: Absätze und „Katalog von VereinOS“ behoben. Der Zusatz „das nächste Update klärt die Herkunft“ am Hinweis `originUnknown` ist NICHT übernommen: Der Maintainer hat die beiden Hinweistexte danach wortgleich bestätigt. Die Aussage steht jetzt in der Zeile „Herausgeber“.

Texte, neu oder geändert (DE / EN):
- Dialog `offline`, „unbekannt“, zweiter Satz (bestätigt): „Das Modul will Seiten selbst zusammenbauen, die VereinOS nicht mehr prüfen kann.“ / “The module wants to build pages that VereinOS can no longer check.”
- Zeile „Herausgeber“, `unknown` (vorgegeben): „Nicht bekannt (wird beim nächsten Update aus dem Katalog geprüft)“ / “Not known (will be checked with the next update from the catalog)”
- Hinweis bei anderem Herausgeber: „Offline-Betrieb ausgeschaltet, weil das Modul nicht aus dem Katalog von VereinOS stammt. Erlaube ihn nur, wenn du dem Herausgeber vertraust.“ / “Offline mode switched off because the module does not come from the VereinOS catalogue. Only allow it if you trust the publisher.”
- Fehler `origin_differs` (neu, nicht bestätigt): „Die Herkunft des Moduls hat sich inzwischen geändert. Der Text oben ist jetzt aktuell. Lies ihn noch einmal und entscheide dann.“ / “Where the module comes from has changed in the meantime. The text above is up to date now. Read it again and then decide.”
- Fehler `publisher_differs` (neu, nicht bestätigt): „Der Herausgeber des Moduls hat sich inzwischen geändert. Der Text oben ist jetzt aktuell. Lies ihn noch einmal und entscheide dann.“ / “The publisher of the module has changed in the meantime. The text above is up to date now. Read it again and then decide.”
- Warntexte „fremd“, „von Hand“, „unbekannt“ (`offline`, `wasm`): in drei Absätze geteilt, sonst wortgleich.
- Verzeichnis: Datenart und Frist der Erlaubnisse um die Herkunft ergänzt; Hilfe: Absatz zum Entzug (de/en).

VereinOS als Herausgeber bei unbekannter Herkunft:
- Behoben: Zeile „Herausgeber“; Filter „VereinOS“ der Modulliste (solche Module stehen nur noch unter „Alle“, Tests in `admin-modules-origin.test.tsx`).
- Bleibt, nicht für Menschen in der Oberfläche: Feld `publisher: "vereinos"` in `GET /api/v1/modules`, in der Antwort des Supervisors, in `module_capability_grants` und in den Details des Prüfprotokolls. Es ist die Bindung an den Schlüssel, `origin` steht daneben (nicht im Prüfprotokoll). `vos-supervisor install --catalog-id … --no-pull` schreibt „publisher VereinOS“: Das meint den Katalogeintrag.

Hinweise für Reviewer:
- Erlaubnisse, die schon mit Warnung gegeben wurden (`manual`, `unknown`, `publisher`), werden nie zu `project` hochgestuft und bleiben bei einem Rückbau.
- Randfall: Kommt nach einer Installation von Hand binnen etwa einer Minute wieder eine aus dem Katalog, kann die Erlaubnis trotzdem entzogen werden; die Verwaltung erlaubt sie neu.
- Übergangsschutz (höchstens 24 h, Übernahme noch offen): Die vier Kennungen behalten `offline` nach Namen, unverändert.
- Kein Lauf mit echtem Docker und Supervisor; geprüft mit Attrappe, echter Datenbank und echtem Ingress.
- `docs/ingress.md`: Service Worker aus der Zeit vor dem Update nur beschrieben. Die 24 Stunden sind abgeleitet, nicht gemessen.

## Runde 7
Status: FERTIG
Commits: fd9801e33 modules: compare origins on slow servers, fix the hint's reason

Geändert:
- `core/internal/modules/{client,origin,handler}.go`, `core/cmd/vos-core/{capability_wiring,main}.go`: minütlicher Abgleich mit 15 s statt 3 s (`ModulesSlow`), Anfrage ohne die Sperre `h.updates`; Kommentar zum Kernstart.
- `core/internal/modules/capabilities.go`: `not_from_catalog` nur, wenn die Verwaltung nicht selbst ausgeschaltet hat (letzter Entzug im Prüfprotokoll).
- Tests dazu; `docs/{ingress,modul-faehigkeiten,module-anbieten,supervisor-schnittstelle}.md`, `CHANGELOG.md`, Hilfe de/en.

Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core --flow core/modul-faehigkeiten – grün (24 Tests, `.cache/browsercheck/20261222T110752Z`)

Review-Punkte:
- Code 1: behoben. `TestCapabilityGoesWithinTheInterval` mit Supervisor-Attrappe, die 3,3 s braucht: Entzug findet statt. Gegenprobe mit der alten Frist: rot. Die 15 s liegen über der Höchstdauer einer Sammlung im Supervisor (12 s, aus dem Code). Eine während der Anfrage geänderte Erlaubnis bleibt bis zum nächsten Abgleich (`TestReconcileOriginsSlowKeepsNewGrant`). Log: wie bisher eine Warnung je Ausfall, ohne personenbezogene Daten.
- Code 2: Kommentar berichtigt (3 s, mit auftragsgebundener Erlaubnis 6 s; Frist beim Start unverändert). `TestCapabilityGoesBeforeTheFirstRequest` startet den echten Kern; ohne den Aufruf in `run`: rot.
- Code 3: behoben, ohne neuen Text: Der Hinweis entfällt, es steht nur „aus“ (`TestHintNotAfterSwitchedOff`).
- Security 1 und UX 2: behoben, Wortlaute unten. UX 1: nicht im Auftrag.

Wortlaute, alt → neu:
- `docs/ingress.md`, Überschrift: „Grenze beim Update: ein alter Worker kann bis zu 24 Stunden weiterlaufen.“ → „Grenze beim Update: ein alter Worker kann nach dem Update noch rund einen Tag weiterlaufen.“
- ebenda: „… solange der Browser diese alte Kopie nimmt, höchstens 24 Stunden.“ → „… solange der Browser diese alte Kopie nimmt. Nach spätestens 24 Stunden holt der Browser das Skript beim nächsten Öffnen des Moduls wieder beim Kern; diese erste Seite kann noch der alte Worker beantworten.“
- ebenda: „Die 24 Stunden sind aus dem Browser-Standard abgeleitet, nicht gemessen: Danach umgeht der Update-Abruf …“ → „Die 24 Stunden und der Ablauf beim nächsten Öffnen sind aus dem Browser-Standard abgeleitet, nicht gemessen: Nach dieser Frist umgeht der Update-Abruf …“
- `docs/modul-faehigkeiten.md`, `CHANGELOG.md` (zwei Stellen): „kann (das) bis zu 24 Stunden dauern“ → „kann (das) noch rund einen Tag dauern, bis zum nächsten Öffnen des Moduls danach“
- `docs/module-anbieten.md`: „unter Umständen erst nach bis zu 24 Stunden“ → „unter Umständen erst nach rund einem Tag, beim nächsten Öffnen des Moduls danach“
- `docs/modul-faehigkeiten.md`, Zeitfenster des Entzugs: „höchstens etwa 75 Sekunden … höchstens 3 Sekunden für die Anfrage“ → „höchstens etwa 85 Sekunden … höchstens 15 Sekunden für die Anfrage“
- Hilfe de: „… aus dem Katalog von VereinOS weiß VereinOS es.“ → „… aus dem Katalog von VereinOS ist die Herkunft bekannt.“
- Hilfe en: “After the next update of the module from the VereinOS catalogue VereinOS knows.” → “After the next update of the module from the VereinOS catalogue, the origin is known.”

Hinweise für Reviewer:
- Dasselbe 3-s-Limit gilt für die einmalige Übernahme (`newTakeover` ruft `client.Modules`). Auf einem Server, der dauerhaft länger braucht, gelänge sie nicht, und der Offline-Betrieb der vier Module ginge nach 24 Stunden aus. Aus dem Code abgeleitet, nicht nachgestellt, nicht geändert (nicht im Auftrag). `ModulesSlow` dort zu nutzen wäre eine Zeile.
- Beim Kernstart auf einem solchen Server bleibt der erste Abgleich ohne Ergebnis; der nächste kommt nach einer Minute mit 15 s.
- Ist der Eintrag im Prüfprotokoll nach dessen Aufbewahrungsfrist gelöscht, nennt der Hinweis wieder die Herkunft (in der Doku vermerkt).

## Runde 8
Status: FERTIG
Commits: de0275b1e modules: take over offline on slow servers, never show an old tick

Geändert:
- `core/cmd/vos-core/capability_wiring.go`: Übernahme fragt mit `ModulesSlow` (15 s statt 3 s); läuft wie bisher im Hintergrund.
- `core/cmd/vos-core/{capability_wiring,modules_wiring}_test.go`: `TestTakeoverOnASlowServer`, `TestStartDoesNotWaitForASlowSupervisor`; Start des echten Kerns in den Helfer `startCore` gezogen.
- `web/app/src/components/module-capabilities.tsx` (+ Test): Häkchen wird beim Rendern zurückgesetzt statt in `useEffect`.
- `web/app/src/locales/en.json`: „catalogue“ in `modules.publisher.unchecked`.
- `docs/abnahme-debian-vm.md`: neuer Schritt 13 (Pflicht, 13a bis 13d); `docs/installation.md`, „Abnahme“: Verweis; `docs/modul-faehigkeiten.md`: Wartezeit der Übernahme.

Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core --flow core/modul-faehigkeiten – grün (24 Tests, `.cache/browsercheck/20261222T124802Z`)

Auftragspunkte:
- 1: behoben. Supervisor-Attrappe mit 3,3 s: Übernahme gelingt, und der Kern antwortet vorher. Mit vorhandener Erlaubnis und einer Attrappe mit 10 s antwortet der Kern nach rund 3 s, wie bisher. Gegenproben rot: alte Frist; Übernahme nicht im Hintergrund; Abgleich beim Start mit langer Frist.
- 2: behoben. Der Test hält jeden Commit von React vor den Effekten fest; mit dem alten `useEffect` rot. Kein eigener `key`: Der Fokus bleibt so auf dem Knopf.
- 3: behoben. Es war der einzige neue englische Oberflächentext dieses Zweigs mit „catalog“. Ältere Texte in `en.json` (rund 30, etwa „Not in the catalog“) schreiben weiter „catalog“ und sind nicht geändert.
- 4: umgesetzt. Eine eigene Release-Checkliste gibt es nicht; `docs/installation.md`, „Abnahme“, nennt die VM-Anleitung als Checkliste, dort steht der Verweis.

Hinweise für Reviewer:
- Schritt 13 ist aus Code und Doku abgeleitet und NICHT auf einem echten Server durchgespielt.
- Er nutzt nur die Imkerei: Die drei anderen brauchen `data_key` und lassen sich nicht von Hand installieren. Die Installation von Hand entfernt die Anmeldung des Moduls; das steht in der Anleitung.
- Er braucht ein Paket mit veröffentlichten Images. `packaging/module-images.json` pinnt in diesem Zweig nur `chat`; die Pins der vier Module kommen mit dem Release-Bau.
- Schritt 12 nannte „Verwaltung → Prüfprotokoll“. Diese Seite gibt es nicht; er verweist jetzt auf die Abfrage aus Schritt 13.

## Runde 9
Status: FERTIG
Commits: 4e3f34bc9 docs: takeover timeout, skip the next step, full install command

Geändert (nur Texte, kein Code):
- `docs/supervisor-schnittstelle.md`, „Kern.“: Auch die einmalige Übernahme wartet höchstens 15 Sekunden.
- `docs/abnahme-debian-vm.md`, Schritt 13: Den ausgegebenen „next step“ (`oidc-client set`, `ingress set`) nicht ausführen.
- `docs/abnahme-debian-vm.md`, Schritt 12.2: `DOCKER_HOST`, `HOME` und `DOCKER_CONFIG` beim Aufruf von `vos-supervisor install` ergänzt, wie in Schritt 13.

Prüfungen: ./scripts/check – grün
Review-Punkte: die drei beauftragten Ergänzungen – behoben
Hinweise für Reviewer: Der Satz zum „next step“ gilt nur für Schritt 13. In Schritt 12.2 wird das Modul mit fremder Kennung ausdrücklich angemeldet; dort bleibt es dabei. Die Befehle sind nicht auf einem echten Server durchgespielt.

## Entscheidung zur Veröffentlichung (Maintainer, 2026-12-22)

Die Prüfung vor dem Push hatte Texte, eine Commit-Nachricht und den Browser-Selbsttest als Nachbau der Service-Worker-Grenze gemeldet. Entscheidung: **ohne Kürzen veröffentlichen.** In v2026.12.5 darf jedes Modul ohnehin einen Service Worker anmelden, v2026.12.6 sperrt die neue Anmeldung für fremde Module, einen Entzug der Erlaubnis gibt es dort noch nicht; der Nachbau belegt den Schutz.

Bewusst in Kauf genommene Einschränkung: Ein Modul, das schon unter v2026.12.5 läuft, kann seinen Service Worker auf diesem Weg über das Update des Kerns retten. Das betrifft nur die Seiten dieses Moduls, und die Grenze steht in `docs/ingress.md`. Dass der Worker nach rund einem Tag endet, ist aus dem Browser-Standard **abgeleitet und nicht gemessen**.

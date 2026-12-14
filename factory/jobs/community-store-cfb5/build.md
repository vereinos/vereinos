## Runde 1
Status: FERTIG
Commits: 82c1e7a4 Subscribe to module publishers in the browser
Geändert:
- `core/internal/supervisor/publisher_store.go` (neu): `GET/POST /v1/publishers`, `DELETE /v1/publishers/{p}`, `POST /v1/catalogs/{p}` (multipart `catalog` + `signature`, ≤ 1 MiB + 8 KiB → 413); Schlüssel als `<dir>/publishers/<p>.json` (0700/0600, atomar), höchstens 20, `publisher_exists` auch bei Eintrag in `/etc`, `server_managed`; ein übrig gebliebener `catalogs/<p>/` wird beim Hinzufügen gelöscht.
- `core/internal/supervisor/signedcatalog.go`: zweiter Vertrauensanker (`signerFiles.stored`), Import als `importSignedCatalog` für CLI und Socket gemeinsam (Fehlerarten `errNotNewer`, `errIssuedAhead`); CLI-Verhalten unverändert.
- `core/internal/supervisor/serve.go`: Routen, Änderungen nur mit `mayChange` wie bei Aufträgen.
- `core/internal/store/migrations/0054_module_publishers.sql`: Tabelle `module_publishers` mit CHECK auf die Ergebnis-Codes.
- `core/internal/modules/publishers.go`, `publishers_client.go`, `catalogfetch.go` (neu): Kern-API, Supervisor-Client, Abruf (30 s, ≤ 3 Weiterleitungen nur https, Loopback/Link-Local/Multicast/unspecified nach DNS abgelehnt, kein Proxy, keine Cookies, UA `VereinOS-Katalog/1`), Zeitplan, Mitteilungen.
- `core/internal/modules/handler.go`, `jobs.go`: Optionen und Routen; `callType` für multipart.
- `core/internal/records/records.go`, `core/internal/ropa/ropa.go`: Eintrag `module_catalog_fetch` („Abruf von Modulkatalogen …“) nur solange ein Abo besteht.
- `core/cmd/vos-core/*`: Verdrahtung (Notifier, Konten mit `core.modules.manage`, täglicher Abruf als Goroutine).
- `core/internal/i18n/locales/{de,en}.json`: Texte der Mitteilungen.
- `web/app/src/lib/publishers.ts`, `components/module-publishers.tsx`, `pages/admin-modules.tsx`, `lib/modules.ts`, `locales/{de,en}.json`: Reiter „Anbieter“ (nur mit `core.modules.manage`), Liste, Assistent, „Abo beenden“.
- Tests: `publisher_store_test.go`, `publisher_e2e_test.go` (Kern gegen echten `serve` + TLS-Katalogserver, bis zur Installation), `modules/publishers_test.go`, `ropa_test.go`, `lib/publishers.test.ts`, `pages/admin-modules-publishers.test.tsx`, `admin-modules-tabs.test.tsx` (vier Reiter), e2e-Ablauf `web/e2e/flows/core/modul-anbieter.spec.ts`.
- Doku: `architektur.md` (Einleitung, Abschnitt 8), `supervisor-schnittstelle.md` (Kataloge Dritter: „Herausgeber im Browser eintragen“, Kern-API, Abruf, „Restrisiken Dritter“ mit „Bewusst aufgegeben“ und „Es fehlt“ (a)/(b); alter Satz „kann keinen Herausgeber hinzufügen“ ersetzt), `supervisor.md` (Zustandsordner), `installation.md`, `hilfe/{de,en}/module-anbieter.md` (#abonnieren, #abo-beenden, #vertrauen neu), `datenschutz/verzeichnis.md`, `datenschutz/pruefprotokoll.md`, `browserpruefung.md` (neuer Ablauf).
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core --flow core/modul-anbieter` – grün, 4/4 (360 px/Desktop, hell/dunkel; Hinweis „axe ungeprüft 7“, kein Befund).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Entscheidungen über die Spec hinaus: Der Kern nimmt einen Schlüssel mit Kommentar (wie aus einer `.pub`-Datei) und schneidet ihn ab; der Supervisor bleibt streng bei genau `ssh-ed25519 <base64>`. Adressen mit `?` oder `#` lehnt der Kern ab, weil die Signatur unter `<url>.sig` liegt. DELETE kommt wie POST nie aus einem Web-Terminal.
- Erster Abruf wartet höchstens 20 s (WriteTimeout des Kerns 30 s), sonst `first_fetch: "pending"`; der Abruf läuft weiter.
- Zeitplan: erste Prüfung nach Zufallsversatz < 1 h, dann stündlich; abgerufen wird, wessen letzter Abruf ≥ 24 h her ist. So bleibt der Tagesrhythmus über Neustarts erhalten. Antwortet der Supervisor beim Import nicht, speichert der Kern kein Ergebnis.
- Scheitert nach dem Supervisor das Schreiben der Zeile, nimmt der Kern den Herausgeber beim Supervisor wieder heraus.
- Installierte Module je Anbieter stammen aus den `Installed`-Einträgen des Katalogs (`/v1/modules` hat kein Feld `publisher`); nach dem Abo-Ende hat ein Modul keinen Katalog-Eintrag mehr, die Liste im Dialog „Abo beenden“ entsteht daher vor dem Beenden.
- `imports_test.go`: `publisher_e2e_test.go` darf als einziger Test `modules`, `access`, `audit` und `storetest` importieren (Allowlist `testOnly`), damit der Ende-zu-Ende-Test (Akzeptanz 8) im Supervisor-Paket laufen kann.
- Records haben keinen Titel, der Verzeichniseintrag erscheint unter der ID `module_catalog_fetch`; der Zweck beginnt deshalb mit „Abruf von Modulkatalogen“.
- Keine neue Abhängigkeit (`golang.org/x/crypto/ssh` nutzt `sshsig` schon). Supervisor-Update/Rollback-Code nicht angefasst (Parallel-Job rueckbau-im-browser-10ed).

## Runde 2
Status: FERTIG
Commits: d937d50b Fix publisher review findings: orphans, refetch, drafts, tabs
Geändert:
- `core/internal/modules/publishers.go`: `removePublisher` greift ohne Zeile auf `sup.Publishers` zurück (browser → Prüfprotokoll mit Fingerabdruck des Supervisors, Host leer, `DELETE`, Mitteilung; server → `409 server_managed`; unbekannt → `404`); neuer Handler `fetchPublisher` („Jetzt abrufen“).
- `core/internal/modules/handler.go`: Route `POST /api/v1/modules/publishers/{p}/fetch` (Recht `core.modules.manage`, ohne frische Bestätigung, weil nur eine schon abonnierte Adresse gelesen wird).
- `core/internal/modules/catalogfetch.go`: `refusedIP` lehnt zusätzlich RFC 1918, ULA, CGNAT `100.64.0.0/10` und NAT64 `64:ff9b::/96` ab.
- `core/internal/modules/publishers_test.go`: `TestRemoveOrphanedPublisher` (Schlüssel ohne Zeile → 204, Reihenfolge, Audit, Mitteilung, danach POST 201), `TestFetchPublisherNow`, `TestRefusedIP`; DELETE eines Server-Anbieters jetzt `409 server_managed`.
- `core/internal/supervisor/publisher_store.go`: `removeCatalogDir` löscht `catalogs/<p>/` unter `lock(sdir)` (beim Hinzufügen und Entfernen).
- `core/internal/supervisor/imports_test.go`: Ausnahme gilt nur für die Datei `publisher_e2e_test.go` im Paketordner.
- `core/internal/i18n/locales/{de,en}.json`: Pfad „Verwaltung → Module → …“ in der Mitteilung.
- `web/app/src/components/tabs.tsx`: kein Umbruch im Wort mehr; Reiter teilen sich die Breite, solange sie passen, sonst scrollt die Reiterleiste seitlich (M3 scrollable tabs); der gewählte Reiter wird sichtbar gehalten (auch wenn Zähler nachladen, per `ResizeObserver`), nur seitlich, die Seite springt nicht.
- `web/app/src/components/module-publishers.tsx`: „Angaben korrigieren“ nach gescheitertem ersten Abruf (Angaben bleiben, erneutes Hinzufügen beendet das eben angelegte Abo und legt es neu an, beides unter einer Passkey-Bestätigung); „Jetzt abrufen“ und Korrekturhinweis in der Liste bei gescheitertem oder fehlendem Abruf; „Später“ speichert Schritt, Kurzname, Adresse, Schlüssel (und ggf. das zu ersetzende Abo) in `localStorage`, die Liste zeigt dann „Fortsetzen“, „Jetzt nicht“ löscht; Handy-Hinweis `modules.phone.publishers`; Ladefehler `supervisor_off` ohne „Erneut versuchen“, `supervisor_unavailable` mit eigenem Text; Fingerabdruck-Gruppen brechen nie innerhalb einer Gruppe; „Entfernen“ mit `aria-label` „<Modul> entfernen“; „Zurück“ links, übrige Knöpfe rechts.
- `web/app/src/lib/publishers.ts`: `fetchPublisherNow`, Entwurf laden/speichern/löschen.
- `web/app/src/pages/admin-modules.tsx`: `phone` an `ModulePublishers`.
- `web/app/src/locales/{de,en}.json`: neue Texte; Kurznamen-Regel überall „3 bis 32 Zeichen … beginnt mit einem Buchstaben, nicht mit „vereinos““; Texte zum ersten Abruf nennen den Weg zur Korrektur.
- Tests: `admin-modules-publishers.test.tsx` (Später über Neuladen + Fortsetzen + Jetzt nicht, Korrigieren mit Ersetzen, Jetzt abrufen, supervisor_off, Handy, aria-label), e2e `modul-anbieter.spec.ts` (gescheiterter Abruf, Korrigieren, Später/Fortsetzen, Liste mit Jetzt abrufen).
- Doku: `supervisor-schnittstelle.md` (private Netze, Fallback beim Beenden, Sperre, Hinweis zu `server_managed` mit liegengebliebener Browser-Datei, Endpunkt `…/fetch`), `hilfe/{de,en}/module-anbieter.md` (Später/Fortsetzen, Handy, Angaben korrigieren, Jetzt abrufen, Kurznamen-Regel, Katalog nur öffentlich).
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core --flow core/modul-anbieter` – grün 4/4 (.cache/browsercheck/20261207T154322Z); `--flow core/module-aktionen` (andere Reiterleisten) – grün 4/4 (.cache/browsercheck/20261207T154401Z). Bei 360 px keine Worttrennung in den Reitern, der gewählte Reiter ist sichtbar.
Review-Punkte:
- code 1 [mittel] verwaister Browser-Anbieter: behoben (+ Test).
- code 2 [niedrig] unbrauchbare `/etc/vereinos/allowed_signers` beim Hinzufügen: nicht übernommen (nicht im Auftrag dieser Runde; Folgezeile möglich).
- code 3 [niedrig] Sperre beim Löschen von `catalogs/<p>/`: behoben.
- code 4 [niedrig] `server_managed` mit liegengebliebener Browser-Datei: als Hinweis in `docs/supervisor-schnittstelle.md` (wie im Review für Stufe 1 vorgeschlagen).
- code 5 [niedrig] Ausnahme in `imports_test.go` über den Basisnamen: behoben.
- security 1 [niedrig] private Netze, CGNAT, NAT64: behoben + Doku.
- security 2 [niedrig] = code 1: behoben.
- ui 1 [mittel] Reiter bei 360 px: behoben über scrollbare Reiter statt `hyphens-auto` (Silbentrennung hängt von den Wörterbüchern des Browsers ab, headless Chromium unter Linux hat oft keine). `Tabs` wird nur auf der Modulseite genutzt; `module-aktionen` geprüft.
- ui 2 [niedrig] Fingerabdruck-Gruppen: behoben.
- ui 3 [niedrig] `aria-label` für „Entfernen“: behoben.
- ui 4 [niedrig] Knopfreihe „Bestätigen“: behoben („Zurück“ mit `me-auto` links in derselben Reihe).
- ux 1 [mittel] Sackgasse bei falscher Adresse: behoben („Angaben korrigieren“ im Assistenten, „Jetzt abrufen“ in der Liste, Text und Hilfe nennen den Weg).
- ux 2 [mittel] „Später“ dauerhaft: behoben (`localStorage`, „Fortsetzen“, „Jetzt nicht“ löscht).
- ux 3 [mittel] Handy: behoben (+ vitest).
- ux 4 [niedrig] `supervisor_off` beim Laden: behoben.
- ux 5 [niedrig] Pfad in den Mitteilungen: behoben (Link `/verwaltung/module?tab=publishers` war schon gesetzt).
- ux 6 [niedrig] Kurznamen-Texte: behoben.
- ux 7 [niedrig] „Entfernen“ schließt den Dialog / Modul fehlt: nicht übernommen (Verhalten unverändert; Folgezeile möglich).
- ux 8 [niedrig] „Datei wählen“ für `.pub`: nicht übernommen (neue Funktion, nicht Teil dieser Runde).
Hinweise für Reviewer:
- „Angaben korrigieren“ beendet das eben angelegte Abo (DELETE, `not_found` wird toleriert) und legt es neu an: das ergibt im Prüfprotokoll und in den Mitteilungen „beendet“ + „hinzugefügt“. Absicht, damit jede Änderung eines Vertrauensankers sichtbar bleibt.
- `POST …/{p}/fetch` verlangt keine frische Bestätigung und geht auch im Web-Terminal; Abrufe laufen weiter über `fetchMu` einzeln. „Jetzt abrufen“ erscheint nur bei fehlendem oder gescheitertem letzten Abruf.
- Der Entwurf in `localStorage` enthält nur öffentliche Angaben des Anbieters (Kurzname, Adresse, öffentlicher Schlüssel), nichts Geheimes.
- Private Adressen werden jetzt auch abgelehnt: ein Katalog im Vereinsnetz lässt sich nicht mehr abonnieren (in Hilfe und Schnittstellen-Doku genannt).
- `removeCatalogDir`: eine liegengebliebene Sperrdatei lässt das Löschen des Katalogordners scheitern (500, Schlüssel ist dann schon weg); die Fehlermeldung von `lock` nennt die Datei.

## Runde 3
Status: FERTIG
Commits: 5b817313 Bind publisher drafts to the account and coalesce fetches
Geändert:
- core/internal/modules/publishers.go, handler.go – `fetchFirst` legt Abrufe je Kurzname+Adresse zusammen (`fetchCalls` unter `callsMu`): läuft oder wartet schon einer, wartet ein weiterer Aufruf auf dessen Ergebnis bzw. antwortet `pending`, statt eine neue Goroutine anzustellen.
- core/internal/modules/publishers_test.go – `TestFetchPublisherNow`: drei POSTs, während `fetchMu` gehalten wird → je `pending`, genau ein wartender Abruf, danach genau ein Katalogabruf.
- web/app/src/lib/publishers.ts – Entwurf mit Konto-ID gespeichert, fremdes/fehlendes Konto → verworfen und gelöscht; `replaces` ist jetzt `{ publisher, fingerprint }`.
- web/app/src/lib/auth-context.tsx – `signOut` ruft `clearPublisherDraft()`.
- web/app/src/components/module-publishers.tsx – Konto aus `useAuth`; vor dem Beenden beim Ersetzen wird die Liste gelesen: gleicher Kurzname mit anderem Fingerabdruck → nichts beendet, nichts angelegt, Hinweis `wizard.replacedChanged`, `replaces` verworfen; fehlt das Abo, wird nur angelegt. Fingerabdruck für „Angaben korrigieren“ aus der Antwort des Hinzufügens. „Jetzt nicht“/„Später“ als eigene `flex`-Gruppe; `role="status"` für `fetchNote` immer gerendert (`empty:hidden`).
- web/app/src/locales/de.json, en.json – Text `modules.publishers.wizard.replacedChanged`.
- web/app/src/pages/admin-modules-publishers.test.tsx – Korrekturtest liefert das Abo in der Liste; neue Tests: geändertes Abo bleibt (kein DELETE/POST, Hinweis), Entwurf eines anderen Kontos wird verworfen, „Später“ speichert `account`.
- web/app/src/components/desktop-only.test.tsx – Abmelden löscht auch den Entwurf.
- docs/supervisor-schnittstelle.md, docs/hilfe/{de,en}/module-anbieter.md – Zusammenlegen der Abrufe und „geändertes Abo bleibt stehen“ beschrieben.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core --flow core/modul-anbieter – grün (4/4).
Review-Punkte:
- security-2 #1 (Entwurf nicht kontogebunden, nicht beim Abmelden gelöscht) – behoben.
- security-2 #2 (keine Drosselung von …/fetch) – behoben durch Zusammenlegen.
- code-2 #3 (`replaces` ohne Fingerabdruck) – behoben.
- code-2 #4 (Entwurf nicht nach Konto getrennt) – behoben (wie security #1).
- ui-2 #1 (Knopfgruppe „Jetzt nicht“/„Später“) – behoben.
- ui-2 #2 (Live-Region erst mit Text eingefügt) – behoben.
- code-2 #1/#2 (`removeCatalogDir`-Wettlauf, Test mit Sperre) – laut Auftrag dieser Runde nicht angefasst.
Hinweise für Reviewer: Die Fingerabdruck-Prüfung beim Ersetzen läuft im Browser (GET der Liste direkt vor dem DELETE, innerhalb derselben `withReauth`); ein Wettlauf im Sekundenbereich bleibt theoretisch möglich, der Server bestätigt weiter per Passkey, Prüfprotokoll und Mitteilung. Abrufe aus dem Tageslauf (`fetchDue`) laufen bewusst nicht über das Zusammenlegen.

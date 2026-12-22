# Was ein Modul darf

Ein Modul läuft in VereinOS hinter dem [Ingress](ingress.md) des Kerns. Was seine Oberfläche im Browser darf, begrenzt die [Obergrenze](ingress.md#csp-der-modul-seiten): Skripte nur vom Modul und vom Kern, Anfragen nur an Modul, Kern und die angemeldeten Browser-Ziele, Web Worker nur von der eigenen Adresse. Zwei Dinge gehen darüber hinaus. Ein Modul bekommt sie nur, wenn es sie im Manifest anfordert **und** die Verwaltung sie erlaubt: die **Fähigkeiten** (`capabilities`, ab [Modul-Vertrag](architektur.md#4-modul-vertrag) 2).

## Fähigkeiten

| Fähigkeit | Was sie erlaubt | Warum sie eine Zustimmung braucht |
| --- | --- | --- |
| `offline` | einen Service Worker: Das Modul arbeitet auch ohne Internet, etwa die Imkerei am Bienenstand. | Ein Service Worker baut Seiten des Moduls selbst zusammen. Diese Seiten tragen weder die CSP des Moduls noch die Obergrenze; ein schädliches Modul könnte damit Daten an Dritte schicken. |
| `wasm` | `'wasm-unsafe-eval'` in `script-src`: WebAssembly, etwa für PDF-Betrachter oder Karten. | Der Browser führt Programmteile aus, die VereinOS beim Laden nicht prüfen kann. |

Im Manifest:

```json
{
  "contract": 2,
  "id": "imkerei",
  "capabilities": ["offline"]
}
```

`capabilities` ist eine Liste ohne Doppelte mit den Werten `offline` und `wasm`; ohne `"contract": 2` lehnen `manifest.Parse` und `vos module validate` sie ab. Kerne bis 2026.12.6 kennen Vertrag 2 nicht und überspringen ein solches Modul einzeln mit „braucht eine neuere Version“.

Ein Modul mit eigener CSP muss `'wasm-unsafe-eval'` auch selbst erlauben: Der Browser erzwingt beide Richtlinien.

## Angefordert, erlaubt, wirksam

- **Angefordert** ist, was im gespeicherten Manifest unter `capabilities` steht. Einzige Ausnahme: Für ein Manifest mit Vertrag 1 der Module `beitraege`, `finanzen`, `imkerei` und `spenden` gilt `offline` als angefordert (`legacyOffline` in `core/internal/capability`). Das ist der letzte Rest der früheren festen Namensliste; erlaubt ist damit noch nichts.
- **Erlaubt** ist, was in `module_capability_grants` (Migration 0057) für Modul, Fähigkeit und Herausgeber steht. Eine Erlaubnis gilt nur für den Herausgeber, für den sie erteilt wurde; wechselt der Herausgeber eines Moduls (Update aus einem anderen Katalog), wird die Verwaltung neu gefragt, und die alte Erlaubnis geht, sobald das Update gelungen ist. Sie hält auch fest, für welche [Herkunft](#herkunft) sie erteilt wurde (`origin`); galt sie für ein Modul aus dem Katalog von VereinOS, geht sie, wenn das Modul nicht mehr von dort stammt ([Wechsel der Herkunft](#wechsel-der-herkunft)).
- **Wirksam** ist, was angefordert **und** erlaubt ist. Nur danach richtet sich der Ingress: Ohne wirksames `offline` bekommt jede Anfrage nach dem Skript eines Service Workers das Abmelde-Skript des Kerns, ohne wirksames `wasm` fehlt `'wasm-unsafe-eval'` ([Service Worker](ingress.md#service-worker)). Ein Modul erfährt von seinen Erlaubnissen nichts außer über das Verhalten des Browsers; es gibt keinen Endpunkt dafür.

## Zustimmen, erlauben, ausschalten

Alles hier braucht das Recht `core.modules.manage` und eine frische Bestätigung mit Passkey; über die Kommandozeile oder einen Umzug gibt es keine Erlaubnis.

- **Installieren und aktualisieren:** Die Verwaltung fragt je Fähigkeit, die angefordert und für denselben Herausgeber noch nicht erlaubt ist. Module des Projekts bekommen einen ruhigen Dialog, alle anderen eine deutliche Warnung mit Häkchen ([Herkunft](#herkunft)). **Nicht erlauben** installiert trotzdem, nur ohne die Fähigkeit. Die Antwort geht als `capability_consent: ["offline", …]` mit dem Auftrag an den Kern (`POST /api/v1/modules/{id}/install` bzw. `…/update`); was nicht angefordert ist, lehnt er ab (`400 invalid_request`). Bei der **Installation** gilt die Erlaubnis ab dem Start des Auftrags und geht, wenn er scheitert (wie die Zustimmung zur Anschrift, Migration 0053); das Modul startet so gleich mit dem, was erlaubt wurde. Beim **Update** wartet die Zustimmung mit dem Update in `module_update_consents` und wird erst nach dem Erfolg zur Erlaubnis. Erst dann gehen auch die Erlaubnisse eines anderen Herausgebers. Scheitert das Update, ändert sich nichts: Das bisherige Modul behält genau seine bisherigen Erlaubnisse (Tests `TestCapabilityConsentOnJobs`, `TestCapabilityUpdatePublisher`).
- **Modulansicht:** Der Abschnitt „Was das Modul zusätzlich darf“ zeigt jede angeforderte Fähigkeit mit **Ausschalten** (mit Rückfrage) oder **Erlauben** (mit dem Dialog nach Herkunft). Dahinter stehen `PUT /api/v1/modules/{id}/capabilities/{capability}` mit `{"publisher": "<herausgeber>", "origin": "<herkunft>"}`, beides so, wie die Seite es zeigt (`204`; `409 not_requested`, `409 publisher_differs`, `409 origin_differs`, wenn die Herkunft nach der Antwort des Supervisors inzwischen eine andere ist: die Seite lädt neu, zeigt den passenden Text und verlangt das Häkchen neu, `409 not_installed`, wenn der Supervisor es nicht betreibt, `404 not_installed` für ein unbekanntes Modul) und `DELETE …` (`204`). Danach baut der Kern den Ingress sofort neu. Läuft gerade ein Update, das die Fähigkeit erlaubt, streicht **Ausschalten** sie auch aus dessen Zustimmung: Das gelungene Update erteilt sie nicht wieder (Test `TestCapabilityRevokedDuringUpdate`).
- **Ausschalten von `offline`:** Der Service Worker des Moduls meldet sich beim nächsten Update-Abruf des Browsers ab und leert die Caches (Cache Storage) der Modul-Subdomain. Hat der Browser das Skript noch aus einem älteren Kern im Cache, kann das noch rund einen Tag dauern, bis zum nächsten Öffnen des Moduls danach ([Grenze beim Update](ingress.md#service-worker)). Eingaben, die das Modul in IndexedDB hält (Warteschlange der Imkerei), bleiben; sie werden gesendet, sobald das Modul auf dem Gerät wieder mit Internet geöffnet wird.
- **Katalog:** `GET /api/v1/modules/catalog` nennt je Eintrag `contract`, `capabilities` (der Katalogversion) und `capabilities_granted` (schon erlaubt für den Herausgeber des Eintrags), unter `previous` `contract` und `capabilities` der installierten Version. `GET /api/v1/modules` nennt je Modul `publisher`, `origin` (`project`, `publisher`, `manual`, `unknown`), `too_new`, `capabilities: {requested, granted, effective}` und `offline_hint` (`grace`, `lapsed`, `not_from_catalog` oder `""`), oben `capability_grace` und `grandfathered`.

### Herkunft

Welchen Dialog die Verwaltung sieht, richtet sich nach der Herkunft der installierten Version, für **jede** Modulkennung gleich. Der Supervisor speichert sie ([Supervisor, Herkunft](supervisor.md#herkunft)); der Kern macht daraus `origin` in `GET /api/v1/modules` (`shownOrigin`, Test `TestListOrigin`):

| `origin` | Wann | Dialog |
| --- | --- | --- |
| `project` | Herausgeber `vereinos`, und der Supervisor hat `catalog` gespeichert **oder** nichts gespeichert, und der Digest steht in der [Fingerabdruck-Liste](#übernahme) | ruhig, ohne Häkchen: „Das Modul selbst stammt aus dem Katalog von VereinOS …“ |
| `publisher` | anderer Herausgeber | Warnung mit dessen Namen, Häkchen „Ich vertraue …“ |
| `manual` | Herausgeber `vereinos`, gespeichert ist `manual` | Warnung „… wurde von Hand am Server installiert. VereinOS kann deshalb nicht prüfen, wer es gebaut hat.“, Häkchen „Ich weiß, woher … kommt …“ |
| `unknown` | Herausgeber `vereinos`, alles andere: `unverified`, oder nichts gespeichert und der Digest nicht in der Liste | Warnung „VereinOS kann nicht prüfen, woher diese Version von … stammt.“, dasselbe Häkchen |

- Bei `manual` und `unknown` nennt die Oberfläche keinen Herausgeber: „vereinos“ hat dann niemand geprüft. Die Zeile „Herausgeber“ der technischen Angaben sagt „Unbekannt (von Hand am Server installiert)“ bzw. „Nicht bekannt (wird beim nächsten Update aus dem Katalog geprüft)“, und der Filter „VereinOS“ der Modulliste zeigt solche Module nicht (nur „Alle“).
- Eine gespeicherte Herkunft gilt immer vor dem Digest: Ein von Hand installiertes Modul bekommt die Warnung auch mit einem Image des Projekts.
- Module, die vor der Speicherung der Herkunft installiert wurden, stehen bis zu ihrem nächsten Update aus dem Katalog auf `unknown`, außer den vieren mit bekanntem Digest.
- Beim Installieren und Aktualisieren aus dem Katalog zählt die Herkunft des Katalogeintrags, nicht die der bisherigen Version.
- Die [Übernahme](#übernahme) nutzt die gespeicherte Herkunft nicht; sie hängt nur an Kennung, Herausgeber und Digest. Ihre Erlaubnis zählt als eine für `project`.

### Wechsel der Herkunft

Eine Erlaubnis für `project` hat die Verwaltung im ruhigen Dialog gegeben (oder der Kern bei der Übernahme). Sie soll nicht für ein Modul gelten, das jemand später unter derselben Kennung von Hand installiert. Meldet der Supervisor für ein solches Modul `manual` oder `unverified`, entzieht der Kern die Erlaubnis, schreibt `module.capability_revoked` mit `reason` `origin_changed` (Akteur `system/modules`) und baut den Ingress neu (`ReconcileOrigins`, Test `TestReconcileOrigins`). Die Verwaltung kann die Fähigkeit danach mit der Warnung neu erlauben.

- **Wann:** beim Start des Kerns, bevor er Anfragen annimmt, danach jede Minute (mit bis zu 15 Sekunden Wartezeit, damit es auch auf einem langsamen Server gelingt, Test `TestCapabilityGoesWithinTheInterval`), am Ende jedes Auftrags dieses Kerns (auch **Zur Vorversion zurück** auf eine von Hand installierte Version, Test `TestCapabilityGoesWithRollbackToByHand`) und beim Öffnen der Modulseite.
- **Zeitfenster:** Wird ein Modul bei laufendem Kern auf dem Server ersetzt, gilt die alte Erlaubnis noch höchstens etwa 85 Sekunden: bis zu einer Minute bis zum nächsten Abgleich, dazu bis zu 10 Sekunden, die der Supervisor seine letzte Antwort vorhält, und höchstens 15 Sekunden für die Anfrage. Ein Service Worker, den ein Browser schon registriert hat, meldet sich wie beim Ausschalten mit dem nächsten Update-Abruf dieses Browsers ab, mit derselben [Grenze](ingress.md#service-worker).
- **Entzieht nichts:** eine fehlende Herkunft (Altbestand, älterer Supervisor), ein Supervisor, der nicht rechtzeitig antwortet (beim Start wartet der Kern höchstens 3 Sekunden je Anfrage; der nächste Versuch kommt nach einer Minute, das Log nennt den Ausfall einmal), ein Modul, das er nicht nennt, und ein laufender Installationsauftrag, zu dem die Erlaubnis gehört.
- **Bleibt:** eine Erlaubnis, die schon mit Warnung gegeben wurde (`manual`, `unknown`, `publisher`), auch wenn das Modul später aus dem Katalog kommt und wieder zurückgeht.

Prüfprotokoll, mit abschließenden Detail-Schlüsseln (keine Namen, keine Inhalte):

| Aktion | Details |
| --- | --- |
| `module.capability_granted` | `capability`, `publisher`, `via` (`install`, `update`, `module_view`), bei Installation und Update `job` |
| `module.capability_revoked` | `capability`, `publisher`, `reason` (`switched_off`, `job_failed`, `publisher_changed`, `origin_changed`) |
| `module.capability_grandfathered` | `capability`, `publisher`, `core_version` |
| `module.capability_grace_started` | `core_version`, `grace_until` |
| `module.capability_grace_expired` | `grace_until` |

## Übernahme

Bestehende Vereine sollen beim Update auf das Umsteige-Release nichts merken: Beiträge, Vereinskasse, Imkerei und Spenden behalten ihren Offline-Betrieb samt Service Worker und offline erfasster Eingaben, ohne Rückfrage. Dafür erteilt der Kern die Erlaubnis `offline` einmal selbst (`source = grandfathered`, `granted_by` leer), aber nur für ein installiertes Modul, das

1. eine der vier Kennungen hat,
2. beim Supervisor den Herausgeber `vereinos` hat (`publisher` in `GET /v1/modules`) **und**
3. ein Image mit einem Digest aus `packaging/published-module-digests.json` hat.

Punkt 3 unterscheidet ein Modul aus dem Katalog des Projekts von einem, das jemand von Hand mit derselben Kennung installiert hat: Auch das trägt beim Supervisor den Herausgeber `vereinos`. Der Supervisor speichert den Digest der Sammelliste (Index) aus `RepoDigests`, also genau den Wert aus `module-images.json` ([Supervisor, Install](supervisor.md)). Ein Digest eines vom Projekt gebauten Images verleiht nichts, was das Modul nicht ohnehin dürfte; die Liste dient allein der Unterscheidung.

**Fingerabdruck-Liste.** `packaging/published-module-digests.json` enthält jeden Digest, der seit dem Tag der Untergrenze (`packaging/catalog-floor`, zurzeit `v2026.11.14`, Commit `9a1742091` eingeschlossen) in `packaging/module-images.json` für eines der vier Module stand, je mit Version und Commit des ersten Auftretens. `scripts/published-module-digests` erzeugt sie aus dem Git-Verlauf; `scripts/check-published-digests` vergleicht Datei und Ausgabe (in `./scripts/check` und vor jedem Release in `scripts/release`; braucht den vollen Git-Verlauf, in einem flachen Klon überspringt `./scripts/check` den Schritt). Der Kern bettet die Datei ein (`go:embed` in `packaging/published.go`). Bei einem neuen Pin der vier Module wächst die Liste. Stand beim Bau: 18 Digests. Die Pins der Releases 2026.12.4 und 2026.12.5 haben für dieselben Versionen verschiedene Digests (Neubau beim Wechsel nach ghcr.io); beide stehen in der Liste.

**Ablauf.** Beim ersten Start eines Kerns mit der Übernahme legt er den Merker `capability_grandfathering` an (eine Zeile: `first_seen_at`, `grace_until` = +24 Stunden, Kernversion) und schreibt `module.capability_grace_started`; ein Neustart ändert die Frist nicht. Dann fragt er den Supervisor, sofort und danach jede Minute, bis es gelingt, im Hintergrund und mit bis zu 15 Sekunden Wartezeit je Versuch: Das gelingt auch auf einem langsamen Server, und der Start des Kerns wartet nicht darauf (Tests `TestTakeoverOnASlowServer`, `TestStartDoesNotWaitForASlowSupervisor`). Gelingt es, erteilt er die Erlaubnisse, schreibt je Modul `module.capability_grandfathered`, setzt `done_at` mit der Liste der übernommenen Module und baut den Ingress neu. Ohne `supervisor_socket` ist die Übernahme sofort erledigt, ohne Erlaubnis. Das Ergebnis des Kern-Updates nennt die übernommenen Module („Offline-Betrieb von … bleibt erhalten.“).

**Überspringen.** Die Übernahme hängt nur am Zustand (Merker fehlt, Modul aus dem Katalog von VereinOS), nie an einer Kern- oder Migrationsnummer (Test `TestTakeoverNotTiedToVersions`). Ein Verein auf 2026.12.5 oder 2026.12.6 darf das Umsteige-Release überspringen und direkt auf das Schnittstellen-Release gehen; dort läuft sie genauso (Test `TestTakeoverAfterMigration` mit zwei späteren Test-Migrationen). Deshalb bleiben Übernahme, `legacyOffline`, die Fingerabdruck-Liste und Migration 0057 im Kern, bis das Release **nach** dem Schnittstellen-Release erscheint, und frühestens dann, wenn `packaging/catalog-floor` über 2026.12.0 liegt. Vorher prüft die Release-Checkliste, dass das Überspringen des Umsteige-Release nicht mehr gilt.

## Übergangsschutz

Antwortet der Supervisor beim ersten Start nicht, wüsste der Kern nicht, woher die vier Module stammen. Damit dabei nichts abbricht, behalten die vier Kennungen bis `grace_until` ihren Offline-Betrieb ohne Erlaubnis, wie unter 2026.12.6 (Service Worker, kein Abmelde-Skript); ein fünftes Modul nicht. Die Verwaltung zeigt oben in der Modulliste und in der Modulansicht „VereinOS prüft gerade, woher … stammen. Der Offline-Betrieb läuft bis … unverändert weiter.“

Nach Ablauf ohne Übernahme gilt die sichere Voreinstellung: Die vier verhalten sich wie jedes Modul ohne wirksames `offline`. Der Kern schreibt `module.capability_grace_expired` genau einmal, `GET /api/v1/modules` meldet `capability_grace.expired`, und die Verwaltung sagt je Modul, dass der Offline-Betrieb aus ist und wie man ihn erlaubt. Die Übernahme wird weiter versucht; gelingt sie, fällt die Sperre, und der Hinweis verschwindet. Gelingt sie innerhalb der Frist, entsteht kein `grace_expired`. Eines der vier, das die Übernahme ausgelassen hat oder dessen Erlaubnis mit dem [Wechsel der Herkunft](#wechsel-der-herkunft) ging und das nicht als Modul des Projekts gilt, zeigt in der Modulansicht, warum der Offline-Betrieb aus ist (`offline_hint` `not_from_catalog`): „… weil das Modul von Hand am Server installiert wurde“ (`manual`), „… weil VereinOS nicht prüfen kann, woher das Modul stammt“ (`unknown`) oder „… weil das Modul nicht aus dem Katalog von VereinOS stammt“ (`publisher`). Hat die Verwaltung den Offline-Betrieb selbst ausgeschaltet, steht dort nur „aus“, ohne diesen Hinweis; das liest der Kern aus dem Prüfprotokoll, also nur, solange der Eintrag dort steht (Test `TestHintNotAfterSwitchedOff`). **Erlauben** öffnet dann die Warnung zur [Herkunft](#herkunft).

## Rückweg auf 2026.12.6

Ein Kern 2026.12.6 kennt Vertrag 2 nicht. Wer die vier Module auf 2026.12.1 gebracht hat und den Kern zurückbauen will, setzt zuerst die Module zurück, dann den Kern ([Installation](installation.md), „Zurück auf 2026.12.6 nach dem Modul-Update“). Der Dialog „Modul aktualisieren“ sagt das bei jedem Update von Vertrag 1 auf Vertrag 2; das Zurücksetzen eines Moduls ist ein Notausgang, bei dem alle Einträge seit dem Modul-Update verloren gehen.

## Was ein Modul nicht darf, und der Umweg

| Grenze | Umweg |
| --- | --- |
| Höchstens 10 MiB Body je Anfrage ([sdk/ingress.md](../sdk/ingress.md)) | Große Dateien in Stücken von höchstens 4 MiB übertragen, wie der Chat. |
| Keine eigene Menügruppe: Gruppen legt der Kern fest (`core/internal/menugroup`, bisher nur „Finanzen“) | Seiten unter einer bestehenden Gruppe anmelden (`provides.group`) oder als eigene App im Modul-Raster bleiben; eine neue Gruppe ist eine Änderung am Kern. |
| Keine eigenen Zähler der oberen Leiste: Schlüssel legt der Kern fest, zurzeit nur `chat` ([Zähler](../sdk/counters.md)) | Benachrichtigungen über den Kern schicken; ein neuer Schlüssel ist eine Änderung am Kern. |
| Keine eigenen Funktionsvorlagen: Vorlagen wie `vorstand` oder `kassenwart` gehören dem Kern ([Rollen](rollen.md#funktionsvorlagen)) | Rollen unter `provides.role_hints` vorschlagen; heißt ein Vorschlag wie eine Vorlage, ergänzt der Kern sie um die Rechte des Moduls ([Vorgeschlagene Rollen](../sdk/pflicht-endpunkte.md)). |
| Keine Skripte von fremden Adressen, keine `blob:`- oder `data:`-Worker, kein `'unsafe-eval'` | Alles mit dem Modul ausliefern; Worker als Datei von der eigenen Adresse. |
| Service Worker und WebAssembly nur als Fähigkeit | `capabilities` anfordern; die Oberfläche muss auch ohne laufen, weil die Verwaltung „Nicht erlauben“ wählen kann. |

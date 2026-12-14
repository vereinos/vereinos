# Chat Teil 3b-ii: Ungelesen-Summe in der oberen Leiste

## Ziel
Ungelesene Chat-Nachrichten sieht man heute erst, wenn man den Chat öffnet. Der Knopf `chat` der oberen Leiste (`topbar.v1`) ist zwar schon vorgesehen, aber nichts liefert ihm Werte. Künftig meldet der Chat dem Kern je Konto die Summe der ungelesenen Nachrichten. Stummgeschaltete Gespräche zählen dabei nicht mit. Der Kern speichert die Summe und zeigt sie in der Leiste auf allen Seiten von Kern und Modulen an. Er ruft dafür nie das Modul auf.

## Umfang
**Kern: neuer Vertrag `counter.v1`, nach dem Vorbild von `core/internal/tiles`**
- **Manifest** (`core/internal/manifest`): Die Berechtigung `core.counters.write` kommt in `CorePermissions`. Dazu kommt `provides.counters` als Liste von Schlüsseln, erlaubt ist nur `"chat"`. `validateCounters` prüft: Die Liste ist nicht leer, kein Schlüssel kommt doppelt vor, und die Berechtigung ist gesetzt.
- **Ein Modul je Schlüssel:** `oidc.SetClientTx` lehnt in derselben Transaktion ein Manifest ab, wenn ein *anderer* registrierter Client denselben Schlüssel in `provides.counters` hat. Dafür gibt es den neuen Fehler `oidc.ErrCounterTaken`. Die Prüfung greift so bei `oidc-client set` (dort Exit-Code `exitConfig` mit einem verständlichen Text) und bei der Installation über den Supervisor.
- **Migration `0027_counters.sql`:** Tabelle `module_counters` mit diesen Spalten:
  - `account_id`: verweist auf `accounts`, `ON DELETE CASCADE`.
  - `module_id`: verweist auf `oidc_clients(id)`, `ON DELETE CASCADE`. Entfernt die Administration den Client, verschwinden die Zahlen also sofort. Ein erneutes `set` ist ein Upsert und löscht nichts.
  - `counter` mit `CHECK IN ('chat')`.
  - `unread` mit `CHECK BETWEEN 1 AND 1000000`.
  - `updated_at` und `expires_at`, beide RFC 3339 in UTC.
  - Primärschlüssel `(account_id, module_id, counter)`, Index auf `expires_at`, `STRICT`.
  - Gespeichert wird nur eine Zahl größer 0. Eine 0 löscht die Zeile (Datensparsamkeit).
- **Paket `core/internal/counters`** mit `ModuleHandler` für `POST /api/v1/module/counters`:
  - Anmeldung über Basic-Auth mit dem OIDC-Client wie bei den Kacheln. Danach gilt `pace.Module` als Untergrenze von 50 ms.
  - Ohne die Berechtigung: `403`. Nur `application/json` (sonst `415`), Body höchstens 64 KiB (sonst `413`), unbekannte Felder ergeben `400 invalid_body`.
  - Body: `{"counter":"chat","counts":[{"subject":"<43 Zeichen base64url>","unread":0..1000000}]}` mit 1 bis 500 Einträgen.
  - Feldfehler gibt es nur als `400 invalid` mit `fields`:
    - `counter`: `required` oder `unknown` (nicht in `provides.counters`),
    - `counts`: `required` oder `invalid`,
    - `counts.<n>.subject`: `required`, `invalid` oder `duplicate`,
    - `counts.<n>.unread`: `required` oder `invalid`.
    Bei jedem Fehler speichert der Kern nichts.
  - Auswertung: Der Kern rechnet je Aufruf **einmal** über alle aktiven Konten `Subject(module, account)` aus und baut daraus eine Zuordnung. Treffer sind nur Konten, die das Modul sehen dürfen (Regel `visible` wie bei den Kacheln).
  - Alles läuft in **einer** Transaktion mit genau einer Anweisung je Eintrag. Bei einem Treffer ist das ein Upsert (Ablauf nach 7 Tagen) bzw. bei `0` ein Delete. Bei einem Fehltreffer läuft dieselbe Anweisung mit der Konto-ID `""`.
  - Die Antwort ist immer `202 {}`.
  - `Purge` löscht abgelaufene Zeilen und kommt als Job `"counters"` in `purgeJobs`.
- **Zähler für die Leiste:** `Service.Counter()` erfüllt `topbar.Counter` mit dem Schlüssel `chat`. Er nimmt den ersten registrierten Client (Reihenfolge wie bei `registeredManifests`), der `core.counters.write` hat und `chat` in `provides.counters` führt und dessen Oberfläche der Ingress ausliefert (`c.mods.urls`). Darf das Konto dieses Modul sehen, liefert er `{unread: Zeile oder 0, url: Modul-Adresse}`.
- **Kein Zähler:** Gibt es kein passendes Modul, keine Adresse oder keine Sicht, liefert der Zähler den neuen Fehler `topbar.ErrHidden`. `topbar.count` lässt den Schlüssel dann weg, **ohne** Log. Andere Fehler protokolliert es weiter.
- **Verdrahtung** in `core/cmd/vos-core/counters_wiring.go`:
  - `bar.Register(...)`.
  - `server.WithAPI(counters.ModulePath, …)`.
  - Eintrag in `backRoutes` und `newBackHandler`.
  - Purge-Job.
- **SDK und Doku:**
  - Neu: `sdk/counters.md` (Aufbau wie `sdk/tiles.md`) und `sdk/contracts/counter.v1.json`.
  - `sdk/module.schema.json` bekommt die Berechtigung, `provides.counters` (Werte nur `chat`, `uniqueItems`, `minItems` 1) und ein if/then für die Berechtigung.
  - Eine Zeile in der Tabelle von `sdk/kern-erreichen.md`.
  - `sdk/topbar.md`: `chat` kommt aus `counter.v1`, und der Knopf erscheint, sobald ein Chat-Modul sichtbar ist.
  - Neu: `docs/datenschutz/zaehler.md`.

**Chat (`modules/chat`, Version `2026.10.4`)**
- **Manifest:** Berechtigung `core.counters.write` und `provides.counters: ["chat"]`.
- **Store:** `UnreadTotals(ctx, subjects) (map[string]int, error)`.
  - Die Summe folgt der Ungelesen-Regel der Liste (nicht gelöscht, nicht von einem selbst), zählt aber nur Mitgliedschaften mit `muted = 0`.
  - Sie ist auf 1 000 000 begrenzt.
  - Abgefragt wird in Blöcken zu je höchstens 500 Kennungen.
- **Neues Paket `internal/counter`** (Reporter, nil-sicher, ohne Anmeldung aus):
  - `Touch(subjects...)` merkt Kennungen im Arbeitsspeicher vor. Bei mehr als 10 000 vorgemerkten Kennungen gibt es stattdessen einen vollen Durchlauf.
  - Alle 5 s werden nur die vorgemerkten Kennungen berechnet. Gesendet wird nur, was sich gegenüber dem zuletzt bestätigten Wert geändert hat, in Aufrufen zu höchstens 500 Einträgen, nacheinander, mit 5 s Zeitlimit je Aufruf.
  - **Voller Durchlauf** (alle Kennungen aus `accounts`, auch Nullen): beim Start, alle 24 h und nach jedem Lauf der Löschfrist, der etwas gelöscht hat. Er erneuert die Frist im Kern.
  - Netzfehler, `5xx` und `429`: Die Kennungen bleiben vorgemerkt. `Retry-After` gilt bis höchstens 1 min.
  - `400`: verwerfen und höchstens einmal je Stunde ins Log.
  - `401`/`403`: 1 h Pause, einmal ins Log.
  - `Close` verwirft alles.
- **Aufrufer von `Touch`:**
  - Neue Nachricht: alle Mitglieder außer der Autorin.
  - Gelöschte Nachricht: alle Mitglieder.
  - Gelesen markiert und Stummschalten: man selbst.
  - Hinzufügen oder Entfernen eines Mitglieds: die betroffene Person. Wird dabei das Gespräch gelöscht, alle bisherigen Mitglieder.
  - Erase in `vos`: die gelöschte Person.
- **Weitere Dateien:**
  - `internal/fakecore` zeichnet `POST /api/v1/module/counters` auf und kann Statuscodes vorgeben.
  - `/vos/records` nennt den Kern als Empfänger der Summe.
  - Doku: `modules/chat/README.md` (Abschnitt „Zähler in der Leiste“, Hinweis „nach dem Update auf 2026.10.4 neu installieren und die Berechtigung bestätigen“), `docs/datenschutz/chat.md` und der Stand in `docs/konzept-chat.md`.
- `web/topbar` und `web/chat` bleiben unverändert: `topbar.v1` kennt `chat` schon samt Texten.

## Nicht im Umfang
- Live-Aktualisierung der Leiste: Sie lädt weiter beim Laden der Seite und beim Sichtbarwerden des Tabs, höchstens einmal je Minute.
- Weitere Schlüssel (etwa `inbox` aus Modulen).
- Ein Aufruf des Kerns ans Modul und jede Änderung in `modules/imkerei/`.

## Akzeptanzkriterien
1. Manifest:
   - `provides.counters: ["chat"]` ohne die Berechtigung ist ein Fehler; ebenso `["inbox"]`, `[]` und `["chat","chat"]`.
   - `vos module validate modules/chat/module.json` ist grün.
   - Das JSON-Schema und Go lehnen dieselben Testfälle ab (Tabellentest).
2. Ist `chat` schon an Modul A vergeben, scheitert `SetClientTx` für Modul B mit `ErrCounterTaken`. Ein erneutes `set` von A klappt und lässt die Zeilen von A bestehen. `oidc-client set` meldet für B den Exit-Code `exitConfig` (Tests).
3. `POST /api/v1/module/counters` (Tests):
   - `401` ohne bzw. mit falschen Zugangsdaten, `403` ohne Berechtigung, `415`, `413` über 64 KiB.
   - `400` bei 0 bzw. 501 Einträgen, bei doppeltem `subject`, bei `unread` von −1 bzw. 1 000 001 und bei `counter` gleich `inbox`.
   - Jeweils ist danach nichts gespeichert.
4. Ein Aufruf mit 500 Einträgen, darunter eigene, fremde (Kennung eines anderen Moduls), unbekannte und gesperrte Konten, antwortet `202 {}` byteweise gleich. Gespeichert werden nur die eigenen aktiven Konten. Dauert die Arbeit weniger als 50 ms, antwortet der Kern frühestens nach 50 ms (Test mit `pace.WithClock`).
5. `unread: 0` löscht die Zeile. Ein Wert größer 0 setzt `expires_at` auf jetzt plus 7 Tage. Nach Ablauf liest der Zähler 0, und `Purge` löscht die Zeile. Löschen von Konto bzw. Client entfernt die Zeilen sofort durch Cascade (Tests). Der Purge-Test in `handler_test.go` kennt den neuen Job.
6. `GET /api/v1/topbar` (Tests):
   - Ohne Chat-Modul fehlt `counters.chat`, und das Log bleibt leer.
   - Mit sichtbarem Chat und ohne Zeile gibt es `{"unread":0,"url":"<Modul-Adresse>"}`, mit Zeile die Zahl.
   - Für ein Konto ohne Sicht oder ohne Ingress-Adresse fehlt der Schlüssel.
7. Logs von Kern und Chat enthalten nie `subject`, Konto-ID oder Zahlen je Konto. Tests prüfen den Log-Puffer.
8. `UnreadTotals` (Tests):
   - Zwei Gespräche mit 2 bzw. 3 ungelesenen Nachrichten ergeben 5.
   - Nach dem Stummschalten des zweiten ergibt sich 2.
   - Eigene und gelöschte Nachrichten zählen nicht.
   - Eine Kennung ohne Mitgliedschaft ergibt 0.
9. Reporter (Go-Test mit Uhr und Fake-Kern):
   - Zehn Nachrichten innerhalb von 5 s an B ergeben genau einen Aufruf mit der Endsumme für B. Ohne Änderung gibt es keinen weiteren Aufruf.
   - Gelesen markieren führt im nächsten Takt zu `unread: 0`.
   - 1 200 Kennungen im vollen Durchlauf ergeben 3 Aufrufe (500, 500, 200).
   - Nach `503` wird im nächsten Takt wiederholt. Nach `403` gibt es eine Stunde lang keinen Aufruf und genau einen Log-Eintrag.
   - `POST …/messages` blockiert nie.
10. `./scripts/check` ist grün.
11. Von Hand: Kern lokal mit Chat und zwei Konten (README „Lokal ausprobieren“). Schreibt A an B, zeigt die Leiste von B im Kern nach höchstens 5 s und einem Tab-Wechsel das Abzeichen 1. Nach dem Lesen im Chat zeigt sie 0.

## Sicherheit & Datenschutz
- **Was der Kern erfährt:** je Konto eine Zahl (Summe ungelesener Nachrichten ohne stummgeschaltete Gespräche). Keine Gesprächs-IDs, keine Namen, keine Inhalte und nicht, wer mit wem schreibt.
- **Speicherung im Kern:** Konto-ID, Modul-ID, Schlüssel, Zahl (nur größer 0) und Zeiten.
  - Frist: 7 Tage nach der letzten Meldung, danach tägliche Bereinigung.
  - Sofort gelöscht mit dem Konto, mit dem Client oder bei Meldung 0.
  - Das `sub` wird nicht gespeichert.
  - Kein Prüfprotokoll, keine Logs mit Personenbezug.
  - Auskunft über `GET /api/v1/topbar`.
- **Rechte:** Ein Modul schreibt nur unter seiner eigenen ID, nur für angemeldete Schlüssel und nur für Konten, die es sehen dürfen. Die Sicht prüft der Kern beim Lesen erneut. Durch die feste Antwort `202` und die Mindestzeit erfährt das Modul nichts über fremde Konten.
- **Modulgrenzen:** Der Chat spricht nur über den Rückweg (`VOS_CORE_URL`) mit Basic-Auth. Das Secret bleibt serverseitig. Der Kern ruft den Chat nie auf, das Modul erfährt also nicht, wann jemand eine Seite öffnet.
- **Beim Chat:** Die zuletzt bestätigten Werte und die vorgemerkten Kennungen liegen nur im Arbeitsspeicher.

## Vorbild
Eigenes Muster der Kacheln (`core/internal/tiles`): Das Modul meldet, der Kern speichert mit Frist, und das Lesen bleibt lokal. Als Vorbild dient auch Matrix/Element: Stummgeschaltete Räume zählen nicht zur Gesamtzahl.

## Später
- Live-Aktualisierung von `<vos-topbar>` innerhalb des Chats, etwa über eine Methode `refresh()` oder einen lokal gesetzten Wert (additiv in `topbar.v1`).
- Weitere Schlüssel und Zähler für Konten aus Modulen ohne Oberfläche.
- Der Hinweis „Mitteilungen auf diesem Gerät einschalten“ in der Chat-Oberfläche.

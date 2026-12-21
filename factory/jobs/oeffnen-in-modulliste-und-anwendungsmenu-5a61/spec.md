# „Öffnen“ in Modulliste und Anwendungsmenü erst nach dem Zertifikat

## Ziel
Seit 2026.12.6 sperrt der Fertig-Dialog „Öffnen“, solange das Zertifikat der neuen Modul-Adresse fehlt (`tls` = `acme`). Die Modulkarte, die Detailseite und die Kachel im Anwendungsmenü führen aber sofort zur Adresse. Dort zeigt der Browser bis zu 5 Minuten `ERR_SSL_PROTOCOL_ERROR` (Fund der Abnahme, 2026-12-21). Danach sagen alle Stellen dasselbe und geben den Weg von selbst frei, sobald die Adresse bereit ist.

## Umfang
1. **Modulliste und Detailseite** (`web/app/src/components/module-card.tsx`, `ModuleButtons`; genutzt von Karte und `module-detail.tsx`):
   - Abgefragt wird nur bei *frischen* Modulen. Frisch heißt: Der Katalog meldet `address_wait`, das Modul hat `url`, und `installedAt` liegt höchstens `ADDRESS_FRESH_MS` = 15 min zurück (5 min Abgleich plus Bestellung plus Reserve; ein `installedAt` in der Zukunft gilt wegen Uhrabweichung als frisch). `installedAt` ist der erste Einbau, denn ein Update behält den Wert (`supervisor.go`). Ältere Module und Module ohne `url` gelten ohne Abfrage als bereit. Die Liste löst daher normalerweise keine Abfrage aus.
   - Für frische Module gilt `useModuleAddress(id, wait)`. Der Hook wird aus `module-install-finish.tsx` nach `web/app/src/lib/use-module-address.ts` verschoben, sein Verhalten bleibt gleich: Abfrage alle 5 s, Ende bei `ready` oder nach 10 min, 403/404 gelten als `ready`. Der Hook bekommt eine optionale Frist `until` (Ende des Frisch-Fensters). Läuft sie ohne `ready` ab, gilt die Adresse als frei. Hinweise zu Dauerproblemen gibt die Domain-Seite.
   - `waiting`: „Öffnen“ (`data-open`) und „Einstellungen“ (`data-setup`, gleiche Adresse) werden zu `<button aria-disabled="true">` ohne `href`, bleiben fokussierbar, ein Klick tut nichts. `aria-describedby` zeigt auf einen sichtbaren Satz unter den Knöpfen: vorhandener Schlüssel `modules.finish.address.locked` („Die Seite wird noch eingerichtet, das dauert bis zu 5 Minuten.“). Wir nehmen bewusst diesen gebilligten Wortlaut statt „Adresse“, damit Dialog und Karte gleich sprechen. Dazu `HelpLink` auf `helpHref('domain', 'modulseite')`.
   - `paused` (innerhalb des Fensters): gesperrt wie im Dialog, Text „konnte nicht eingerichtet werden“ (vorhandener Schlüssel) mit Link auf `/verwaltung/verein/domain`.
   - Bei `ready` werden die Knöpfe wieder Links wie heute. Den Wechsel meldet eine Region mit `aria-live="polite"` (vorhandener Text „Die Seite von <Modul> ist jetzt erreichbar.“). Der Fokus springt nicht.
   - Ohne `core.modules.manage` lädt die Seite keinen Katalog (`canManage`), kennt also kein `address_wait`: keine Abfrage, keine Sperre, kein Hinweis. Entscheidung: Eine Sperre, die nie frei würde, gibt es nicht. Wer kein Verwaltungsrecht hat, sieht im Notfall die Browser-Fehlerseite wie bisher. Die Hilfe (`#modulseite`) erklärt das.
2. **Anwendungsmenü** (`web/topbar`, Kacheln in `appsPanel`): Mitglieder haben das Recht `core.modules.manage` nicht, darum entscheidet der Kern.
   - `GET /api/v1/topbar` bekommt je Moduleintrag und je „Für mich“-Eintrag ein optionales `"waiting": true`, wenn die Adresse dieses Moduls nach derselben Regel wie `…/{id}/address` nicht `ready` ist (`waiting` oder `paused`).
   - Neue Option `topbar.Options.AddressWaiting func(ctx) (map[string]bool, error)`, verdrahtet in `core/cmd/vos-core` über dieselbe Logik wie die Lesestelle. Diese Regel wird in `core/internal/modules` als Funktion herausgelöst und nicht kopiert. Ein Lesezugriff auf `tls_hosts` je Anfrage, nur bei `tls` = `acme`. Ein Fehler zählt als „nicht wartend“ (fail-open, ohne Protokollzeile je Anfrage).
   - Die Topbar zeigt eine wartende Kachel als Element mit `aria-disabled="true"` ohne `href`. Es bleibt per Pfeiltasten und Tab erreichbar, das Kachelsymbol ist abgeschwächt (Token, keine feste Farbe) und der Name hat den Zusatz „Wird eingerichtet“. Unter dem Raster steht einmal der Satz „Die Seite wird noch eingerichtet, das dauert bis zu 5 Minuten.“ mit Link „Mehr dazu in der Hilfe“ auf `coreLink('/hilfe/domain#modulseite')`. Die Kachel verweist per `aria-describedby` darauf.
   - Aktualisierung: Beim Öffnen des Menüs lädt die Topbar neu, wenn ein Eintrag wartet. Solange das Menü offen ist und etwas wartet, lädt sie alle 5 s neu, höchstens 10 min.
   - Menügruppen (eine Kachel für mehrere Module) bleiben unverändert, siehe „Später“.
3. **i18n:** neue Schlüssel in `web/topbar/src/locales/de.json` und `en.json` (`appWaiting`, `appWaitingNote`, `appWaitingHelp`). In `web/app` werden die vorhandenen `modules.finish.address.*` wiederverwendet, neue Schlüssel nur bei Bedarf und dann in de und en.
4. **Doku:** `sdk/topbar.md` (Feld `waiting`), ein Satz in `docs/hilfe/de|en/domain.md#modulseite` („auch Modulliste und Anwendungsmenü warten“).

## Nicht im Umfang
- Sofort-Abgleich des Zertifikats-Managers nach `ingress set` (eigener Backlog-Punkt).
- Neue Rechte, eine eigene Lesestelle für Mitglieder, Änderungen am Fertig-Dialog außer dem Verschieben des Hooks.
- Spätere Adressänderungen eines alten Moduls (`installedAt` bleibt alt): Dafür gilt die Domain-Seite.

## Akzeptanzkriterien
1. Kern-Test (`core/internal/topbar`, tabellengetrieben): `waiting` steht genau bei Modulen, die `AddressWaiting` meldet, an Modul- und „Für mich“-Einträgen. Fehlt der Eintrag oder liefert die Funktion einen Fehler, fehlt `waiting`. Ein Mitglied ohne Verwaltungsrecht bekommt das Feld ebenfalls. Weitere Angaben (Host, Grund, Zeit) kommen nicht dazu.
2. Kern-Test (`core/internal/modules`): Die herausgelöste Regel liefert für `off`, Modul ohne Adresse, `pending`, fehlenden Host, gültiges Zertifikat und `paused` dieselben Zustände wie die bestehenden Tests von `…/address`. Die bestehenden Tests bleiben grün.
3. Vitest `module-card`: Ein frisches Modul mit `waiting` hat `[data-open]` und `[data-setup]` mit `aria-disabled="true"`, ohne `href`, mit `aria-describedby` auf den Erklärtext und einen Hilfe-Link auf `#modulseite`. Ein Klick öffnet nichts (`window.open` und Ankerklick werden geprüft).
4. Vitest: `waiting` geht über in `ready` (Fake-Timer, 5 s). Die Knöpfe werden Links, die Live-Region meldet die Freigabe, danach gibt es keine Abfrage mehr. Beim Unmount bleibt kein Timer übrig.
5. Vitest: Bei einem Modul mit `installedAt` älter als 15 min, ohne `url`, ohne `address_wait` (`tls` = `off`) oder ohne Verwaltungsrecht wird `getModuleAddress` nicht aufgerufen, und die Knöpfe sind frei. Eine Liste mit 5 alten Modulen löst 0 Abfragen aus.
6. Vitest: 403 auf die Abfrage gibt frei. Endet das Frisch-Fenster ohne `ready`, gibt das ebenfalls frei. `paused` sperrt mit Link auf `/verwaltung/verein/domain`.
7. Vitest `web/topbar`: Eine Kachel mit `waiting` hat kein `href`, `aria-disabled="true"` und `aria-describedby` auf den Satz mit Hilfe-Link. Sie ist mit Pfeiltasten erreichbar. Nach einem Neuladen ohne `waiting` wird sie ein Link. Wartet nichts, gibt es keinen Abruf alle 5 s. Die Tests `no-fixed-colors` und `i18n` sind grün.
8. e2e `web/e2e/flows/core/modul-adresse-wartet.spec.ts` wird erweitert: Nach „Später“ im Fertig-Dialog ist „Öffnen“ auf der Karte gesperrt. Nach dem Umschalten von `page.route` auf `ready` wird es frei. Das Anwendungsmenü zeigt die wartende Kachel (Route auf `/api/v1/topbar` mit `waiting`).
9. Browsercheck `core/modul-adresse-wartet` und `core/module-aktionen` sind grün: 360 px und Desktop, hell und dunkel, CSP, Konsole, axe ohne Befund.
10. `./scripts/check` ist grün, alle neuen Texte gibt es in de und en.

## Sicherheit & Datenschutz
- Keine personenbezogenen Daten, keine Speicherung, keine Protokollzeile je Abfrage.
- `…/address` bleibt hinter `core.modules.manage`. Das Topbar-Feld verrät nur ein Ja/Nein je Modul, das das Konto ohnehin sieht. Host, Grund und Zeiten bleiben hinter `core.system.read` auf der Domain-Seite.
- Modulgrenzen: Die Topbar in Modulseiten liest nur das eigene Kern-Feld und keinen Zertifikatsstatus. Module bekommen keine neue Schnittstelle.
- Last: Die Liste fragt nur in den ersten 15 min nach dem Einbau ab. Die Topbar macht einen Lesezugriff je Abruf und lädt nur bei offenem Menü mit wartendem Eintrag alle 5 s neu.

## Bedienung
- Kein Assistent. Gesperrte Knöpfe und Kacheln sind per Tastatur erreichbar und werden mit Grund vorgelesen, nicht nur grau dargestellt. Die Freigabe kommt über `aria-live="polite"`.
- Alle Texte über i18n (de und en), Material-3-Tokens aus `web/ui` bzw. die Token-Variablen der Topbar, keine Serverbefehle.

## Vorbild
Home Assistant zeigt eine Integration „wird eingerichtet“ und erst dann bedienbar. Wir übernehmen denselben ehrlichen Zwischenzustand an jeder Stelle, nicht nur im Dialog.

## Später
- Menügruppen-Kacheln, wenn eine Seite der Gruppe auf eine wartende Adresse zeigt.
- Wartezustand auch nach einer Adressänderung bei alten Modulen.

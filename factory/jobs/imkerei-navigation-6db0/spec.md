# Imkerei: App-Navigation mit `<vos-nav>`

## Ziel
In der Imkerei-Oberfläche kommt man heute nur über Brotkrumen und einzelne Links zwischen Ständen, Völkern und Futtersorten hin und her. Am Handy ist das umständlich, und der Maintainer hat es für die finale Version ausgeschlossen. Danach hat jede Seite das gemeinsame Modul-Menü des Kerns (`sdk/nav.md`): unten als Navigation Bar, ab 600 px links als Rail. Es zeigt die Einträge nach Rechten und markiert den aktiven Bereich. Die Brotkrumen bleiben für die Tiefe (Stand › Volk › Durchsicht).

## Umfang
- **Lader:** `web/imkerei/src/lib/topbar.ts` bekommt `loadNav(coreURL, doc)` neben `loadTopbar`: Es lädt `<core>/sdk/nav.v1.js` einmal (eigene Markierung `data-vos-nav`, `defer`) und nutzt dieselbe Prüfung `coreOrigin`. Ohne brauchbare Adresse lädt es nichts.
- **Einträge:** `web/imkerei/src/lib/nav.ts` mit der reinen Funktion `navItems(rights)` → `[{to, labelKey, icon, right}]` und `activeItem(pathname)`. Reihenfolge und Zuordnung:
  | Eintrag | Ziel | `icon` | Recht | aktiv bei |
  | --- | --- | --- | --- | --- |
  | Stände | `/apiaries` | `map` | `imkerei.staende.lesen` | `/`, `/apiaries`, `/apiaries/*` |
  | Völker | `/hives` | `list` | `imkerei.staende.lesen` | `/hives`, `/hives/*`, `/inspections/*` |
  | Futtersorten | `/feed-types` | `inventory` | `imkerei.staende.lesen` | `/feed-types` |
  Das Feld `right` je Eintrag ist der Ort, an dem 2d Behandlungen und Bestandsbuch mit `imkerei.nachweise.drucken` anhängt. Unbekannte Wege (404-Seite) haben keinen aktiven Eintrag.
- **Neue kleine Seite `/hives` („Völker“), nur lesen:** Sie zeigt alle nicht archivierten Völker aller lesbaren Stände. Daten: `GET /api/hives` ohne `apiaryId`, Schlüssel `['hives','all']`. Gruppiert wird nach Stand, die Namen kommen aus dem schon geladenen `useApiaries()`; Gruppen und Völker sind nach Name sortiert. Jede Zeile zeigt Name (Link auf `/hives/:id`), Status und Bewertung mit den vorhandenen Badges. Ohne Völker steht „Noch keine Völker – lege sie an einem Stand an“ mit Link auf `/apiaries`. Die Seite hat keine Knöpfe zum Anlegen oder Bearbeiten, das bleibt am Stand. Begründung: Eine Liste über alle Stände fehlt bisher, das Backend liefert sie schon, und ohne sie hätte das Menü nur zwei Einträge.
- **Komponente** `web/imkerei/src/components/app-nav.tsx`: rendert `<vos-nav label={t('app.name')} lang={i18n.language}>` mit einem `<a href icon aria-current>` je erlaubtem Eintrag (Text über i18n). `aria-current="page"` folgt `useLocation()`. Der Listener auf `vos-nav-navigate` (über `ref` und `addEventListener`) ruft `preventDefault()` und `navigate(pathname + search)` des React Routers auf. JSX-Typen für `vos-nav` stehen wie bei `vos-topbar`. Das Menü erscheint erst, wenn `/api/me` geladen ist (die Rechte sind dann bekannt), und nicht bei Laden, Fehler oder `SignInBlocked`. Ohne Einträge zeichnet das Element nichts.
- **Layout:** `Layout` bindet `AppNav` unter der `TopBar` ein. In `index.css` kommt die Regel `body { padding: 0 0 var(--vos-nav-inset-bottom, 0) var(--vos-nav-inset-left, 0); }` dazu; `viewport-fit=cover` ist schon gesetzt. Der Sprunglink „Zum Inhalt springen“ bleibt das erste Fokusziel. Die Brotkrumen und der Link „Futtersorten“ im Kopf von `/apiaries` bleiben unverändert.
- **i18n** (de, en): `nav.hives` („Völker“/„Hives“), `hive.allTitle`, `hive.allEmpty`; vorhandene Schlüssel `nav.apiaries` und `nav.feedTypes` werden wiederverwendet.
- **Tests:** vitest für `navItems` und `activeItem` (tabellengetrieben), für `loadNav` (einmal, keine unsicheren Adressen), für `AppNav` (Einträge nach Rechten, aktiver Eintrag nach Routenwechsel, Ereignis führt über den Router ohne Neuladen) und für die Seite `/hives` mit `fake-server`.
- **Browserprüfung:** `web/e2e/flows/imkerei/grundablauf.spec.ts` wird erweitert; `planung.spec.ts` bleibt unverändert und grün.
- **Doku:** `modules/imkerei/README.md`, Abschnitt „Oberfläche“: Menü, Tabellenzeile `/hives`, „ohne Seitenleiste“ entfällt.

## Nicht im Umfang
- Eintrag „Heute“ über alle Stände: Die Seite gibt es noch nicht, sie ist Backlog 2b-iii-b. Behandlungen und Bestandsbuch: kommen mit 2d.
- Anlegen oder Bearbeiten auf `/hives`, archivierte Völker dort, Filter, Suche.
- Änderungen am Backend, am Kern oder am SDK-Element; keine Kern-Migration.
- Menü ohne Netz: Das Skript kommt vom Kern, der Service Worker cacht es nicht (wie die Leiste). Offline bleiben die Brotkrumen.

## Akzeptanzkriterien
1. Nach der Anmeldung zeigt jede App-Seite das Menü mit genau „Stände“, „Völker“, „Futtersorten“ in dieser Reihenfolge, unter 600 px unten und ab 600 px links. Am Desktop beginnt die `h1` bei x ≥ 80, am Handy verdeckt die Bar den letzten Inhalt nicht: Der Löschknopf der Durchsicht ist ohne Überlappung klickbar.
2. Den aktiven Eintrag zeigt `aria-current="page"`: auf `/apiaries/:id` „Stände“, auf `/hives/:id`, `/hives/:id/boxes` und `/inspections/:id` „Völker“, auf `/feed-types` „Futtersorten“; auf der 404-Seite keiner (vitest).
3. Ein Klick auf einen Eintrag wechselt die Seite über den React Router, ohne die Seite neu zu laden: Der Query-Cache bleibt erhalten und es gibt kein zweites `GET /api/me` (vitest). Strg- oder Mittelklick öffnet einen neuen Tab.
4. Ohne `imkerei.staende.lesen` in `rights` setzt `AppNav` keine Kinder, und das Element reserviert keinen Platz. `imkerei.nachweise.drucken` ändert heute nichts (vitest, Tabelle).
5. Ist `/api/me` noch nicht geladen, fehlerhaft oder `401`, gibt es kein `<vos-nav>`. `loadNav` lädt das Skript höchstens einmal und mit `coreUrl` `javascript:…` oder relativ gar nicht (vitest).
6. `/hives` listet die nicht archivierten Völker gruppiert nach Stand, verlinkt jedes Volk und zeigt ohne Völker den leeren Zustand mit Link zu den Ständen (vitest mit `fake-server`).
7. Browserprüfung `imkerei/grundablauf`, auf Handy und Desktop: Nach `signIn` ist das Menü sichtbar und „Stände“ aktiv, und es gibt keinen Eintrag Bestandsbuch (die Testperson hat `imkerei.nachweise.drucken` nicht). Nach dem Löschen der Durchsicht führt das Menü zu „Völker“, dort steht das angelegte Volk und „Völker“ ist aktiv. Danach führt es zu „Futtersorten“ (Überschrift sichtbar, Eintrag aktiv) und zurück zu „Stände“ mit dem angelegten Stand. Jedes Menüziel ist mindestens 48 × 48 px (`boundingBox`). `vos.check` meldet an jedem neuen Schritt keine Befunde.
8. `planung.spec.ts`, alle vorhandenen vitest-Tests und `./scripts/check` bleiben grün; `no-fixed-colors` gilt auch für die neuen Dateien.

## Sicherheit & Datenschutz
- Das Menü ist keine Sicherheitsgrenze. Die Oberfläche blendet nur aus, der Server des Moduls prüft weiter jede Anfrage. `/hives` nutzt nur den vorhandenen Lese-Endpunkt und sieht nur Stände, die die Person lesen darf.
- Keine neuen personenbezogenen Daten und keine Speicherung im Browser. Das Element sendet nichts an den Kern und braucht keinen Eintrag in `/vos/records`.
- Skript nur von der geprüften Kern-Origin (`coreOrigin`), die Standard-CSP des Ingress reicht. Modulgrenze: nur `/api/me` und Modul-API, kein Kern-Paket.

## Bedienung
- Kein Assistent, deshalb kein „Später“ oder „Jetzt nicht“. Alle Texte über i18n (de, en), Farben nur über Material-3-Tokens.
- Tab-Reihenfolge: Sprunglink, Leiste, Menü, Inhalt. Nach einem Wechsel über das Menü setzt die Seite wie heute ihren Titel (`useTitle`).

## Vorbild
- Material 3 Navigation Bar/Rail über das gemeinsame Element (`sdk/nav.md`). Von Home Assistant übernehmen wir die Seitenleiste, deren Einträge den Rechten folgen; von Stockkarte die Hauptbereiche Stände, Völker und Futter.

## Später
- „Heute“ (fällige Durchsichten über alle Stände, 2b-iii-b) als Menüeintrag `calendar`.
- „Behandlungen“ und „Bestandsbuch“ mit `imkerei.nachweise.drucken` (2d); mit mehr als 5 Einträgen greift „Mehr“.
- Neue Seiten aus 2c (Sammel-Durchsicht, Stand-Modus) in `activeItem` einordnen.
- Den Link „Futtersorten“ im Kopf von `/apiaries` entfernen, wenn sich das Menü bewährt hat.

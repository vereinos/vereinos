## Runde 1
Status: FERTIG (ERFOLGREICH)
Commits: e9879fd imkerei: app navigation with <vos-nav> and a list of all hives
Geändert:
- `web/imkerei/src/lib/topbar.ts` – `loadNav(coreURL, doc)` neben `loadTopbar`. Beide nutzen jetzt die gemeinsame Hilfsfunktion `loadScript` (gleiche Prüfung `coreOrigin`, Markierung `data-vos-nav`, `defer`, höchstens einmal).
- `web/imkerei/src/lib/nav.ts` (neu) – reine Funktionen `navItems(rights)` → `[{to, labelKey, icon, right}]` und `activeItem(pathname)` → `to` oder `null`, nach der Tabelle der Spec.
- `web/imkerei/src/components/app-nav.tsx` (neu) – `<vos-nav label lang>` mit `<a href icon aria-current>` je erlaubtem Eintrag, nur bei `me.isSuccess`. Lädt `nav.v1.js` von `coreUrl`. Der Listener auf `vos-nav-navigate` (über `ref` und `addEventListener`) ruft `preventDefault()` und `navigate(pathname + search)` auf; eine fremde Origin bleibt dem Browser. Die JSX-Typen für `vos-nav` stehen wie bei `vos-topbar`.
- `web/imkerei/src/components/layout.tsx` – `AppNav` unter der `TopBar`. Die Mindesthöhe ist jetzt `100dvh − --vos-nav-inset-bottom`, damit die kurzen Seiten am Handy nicht wegen des Body-Abstands immer scrollen.
- `web/imkerei/src/index.css` – die Body-Regel aus `sdk/nav.md`.
- `web/imkerei/src/pages/hive-list.tsx` (neu), `app.tsx` (Route `/hives`), `lib/api.ts` (`allHives`), `api/hooks.ts` (`useAllHives`, Schlüssel `['hives','all']`) – die Seite „Völker“ (siehe Abweichung 1 und 2).
- `web/imkerei/src/locales/{de,en}.json` – `nav.hives`, `hive.allTitle`, `hive.allEmpty`.
- `web/imkerei/src/test/fake-server.ts` – `GET /api/hives` ohne `apiaryId` liefert die Völker aller erreichbaren Stände, wie `listHives` in Go.
- `web/imkerei/src/test/helpers.tsx` – `button`, `queryButton` und `controls` übergehen die Kinder von `<vos-nav>`. Sie sind im echten Browser unsichtbar, weil das Element eigene Links im Shadow DOM zeichnet. Ohne diese Anpassung fanden bestehende Tests den Menülink „Stände“ statt der Brotkrume, und die `controls`-Listen stimmten nicht mehr.
- Tests: `lib/nav.test.ts` (Tabellen für `navItems` und `activeItem`), `lib/topbar.test.ts` (`loadNav`: einmal, `defer`, nichts bei `javascript:`, relativen und protokollrelativen Adressen), `app-nav.test.tsx` (18 Fälle: Einträge und Reihenfolge, Englisch, Rechte-Tabelle inkl. `imkerei.nachweise.drucken`, aktiver Eintrag je Weg inkl. 404, Wechsel nach Routenwechsel, Ereignis über den Router mit `defaultPrevented`, Titel gesetzt, genau ein `GET /api/me` und ein `GET /api/apiaries`, fremde Origin nicht abgefangen, Skript einmal bzw. bei unbrauchbarer Adresse nicht, kein Menü beim Laden, bei 500, bei 401 und bei `SignInBlocked`, Reihenfolge Sprunglink › Leiste › Menü › main), `hive-list.test.tsx` (9 Fälle mit `fake-server`).
- `web/e2e/flows/imkerei/steps.ts` (`menu`, `menuEntry`), `grundablauf.spec.ts`: Menü nach `signIn` mit genau drei Einträgen, „Stände“ aktiv, kein Bestandsbuch, jedes Ziel ≥ 48 × 48. Am Handy liegt die Bar unten, am Desktop die Rail bei x=0 und die h1 bei x ≥ 80. Der Löschknopf der Durchsicht überlappt das Menü nicht. Nach dem Löschen führt das Menü zu „Völker“ (das Volk steht in `main`, Eintrag aktiv), dann zu „Futtersorten“ und zurück zu „Stände“ (der Stand steht in `main`). Eine Marke auf `window` zeigt, dass die Seite nicht neu geladen wurde. `vos.check` läuft an jedem neuen Schritt. `planung.spec.ts` ist unverändert.
- `modules/imkerei/README.md` – Abschnitt „Oberfläche“: „ohne Seitenleiste“ entfällt, Absatz **Menü**, neue Tabellenzeile `/hives`.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, go test, Manifeste, web typecheck und vitest mit 352 Tests in der Imkerei, e2e unit).
- `./scripts/browsercheck --flow imkerei/grundablauf` – Exit 0, alle 4 Projekte grün, 0 Befunde (`.cache/browsercheck/nav-g1`).
- `./scripts/browsercheck` (komplett, nach dem letzten Code-Stand) – Exit 0. report.md:
  ```
  # Browserprüfung imkerei: grün (Exit 0)
  | imkerei/grundablauf | desktop-dunkel, desktop-hell, mobile-dunkel, mobile-hell | grün | 0 |
  | imkerei/planung     | (alle 4)                                                 | grün | 0 |
  | sdk/nav             | (alle 4)                                                 | grün | 0 |
  Selbsttest: erkannt axe, console, csp, overflow.
  CSP des Moduls: default-src 'self'; script-src 'self' http://localhost:8399; connect-src 'self' http://localhost:8399; frame-ancestors 'none'
  Hinweise, kein Fehler: axe ungeprüft 8, Ziele < 48 px (mobil) 9
  Ordner: .cache/browsercheck/nav-full · Dauer: 54 s
  ```
  (Tabelle zusammengefasst.) Die Hinweise sind alle schon vorher bekannt: der Sprunglink, die Brotkrume „Stände“ mit 45 px, die Kartenlinks der Stände und Völker, Checkboxen, axe ungeprüft auf Volk und Durchsicht sowie auf der Prüfseite `sdk/nav`. Keiner betrifft `<vos-nav>` in der Imkerei oder die Seite `/hives`.
- Die Screenshots `13-volker-uber-das-menu.png` (mobil und Desktop) wurden angesehen: Am Handy liegt die Bar unten, am Desktop die Rail links, „Völker“ ist aktiv.

Abweichungen von der Spec / Entscheidungen:
1. **`GET /api/hives?includeInactive=true` statt ohne Parameter.** Ohne `includeInactive` liefert der Server nur `ACTIVE` (`listHives` in `hives.go`). Die Spec will aber alle nicht archivierten Völker, also auch tote, verkaufte und unbekannte. Die Seite filtert deshalb `ARCHIVED` selbst heraus, wie die Seite des Stands. `apiaryId` fehlt wie gefordert. Backend unverändert.
2. **Nachladen der Stände bei unbekanntem Stand.** Der erste Lauf der Browserprüfung zeigte am Handy die Gruppe „Stand“ (Rückfall) statt des Namens. Die Liste der Stände im Cache (`staleTime` 10 s) war älter als ein Stand, den ein paralleler Lauf gerade angelegt hatte. Nennt ein Volk einen Stand, den die Liste nicht kennt, und ist die Liste älter als die Völker, holt die Seite die Stände einmal neu. Eine Schleife ist ausgeschlossen, Test vorhanden. Bleibt der Stand unbekannt, steht er als „Stand“ (`nav.apiary`) da.
3. **Bewertung als Badge.** Ein Badge für die Bewertung gab es noch nicht. Die Zeile zeigt `HiveStatusBadge` und, wenn eine Bewertung vorliegt, einen `Badge variant="outline"` mit dem vorhandenen Text `score.overallValue` („Bewertung 7,5 von 10“).
4. **Leerer Zustand:** Text `hive.allEmpty` („Noch keine Völker – lege sie an einem Stand an.“) mit dem Link „Zu den Ständen“ (`nav.toApiaries`, schon vorhanden).
5. **Test-Helfer** übergehen die Kinder von `<vos-nav>`, siehe oben. In jsdom ist das Element nicht definiert, die Kinder wären sonst sichtbare Links.

Umgebung: Wie im Job sdk-modul-menue-65b6 fehlt `docker buildx`. Für die Läufe lag ein Shim `docker` (`DOCKER_BUILDKIT=0`, ruft `/usr/bin/docker`) im Scratchpad vorn im `PATH`. System und Repository blieben unverändert. `vos-test-core` und `vos-test-imkerei` wurden nicht angefasst, kein Prune.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `icon` steht über `{...{ icon }}` am `<a>`, weil Reacts Typ für `<a>` das Attribut nicht kennt. Eine globale Typ-Erweiterung von `AnchorHTMLAttributes` wäre breiter.
- Der Schlüssel `['hives','all']` liegt unter `['hives']`, also machen alle Änderungen an Völkern ihn mit ungültig. `'all'` kollidiert nicht mit `['hives', id]`, weil IDs UUIDs sind.
- `activeItem('/inspections')` (ohne ID) ist `null`, weil es diesen Weg nicht gibt. `/feed-types/x` ist ebenfalls `null`.

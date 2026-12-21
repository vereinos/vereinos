## Runde 1
Status: FERTIG
Umfang: eingeschränkt nach Entscheidung des Maintainer-Vertreters (2026-12-21). Umgesetzt sind nur die Modulliste und die Detailseite (Umfang 1, AK 3–6, AK 8 ohne Menü-Teil, AK 9, AK 10). Das Anwendungsmenü (Umfang 2, die Topbar-Teile von Umfang 3 und 4, AK 1, 2 und 7, Menü-Teil von AK 8) ist nicht umgesetzt, siehe „Später“.
Commits: 2066e1418 Block "Open" on the card until a new module's page is ready
Geändert:
- `web/app/src/lib/use-module-address.ts` (neu): `useModuleAddress` aus `module-install-finish.tsx` verschoben. Neu sind die optionale Frist `until` (danach gilt die Adresse als `ready`), `ADDRESS_FRESH_MS` = 15 min und `freshUntil(m, addressWait, now)` (Regel „frisch“: `address_wait`, `url`, `installedAt` ≤ 15 min alt, Zukunft zählt als frisch, ungültiges Datum nicht). Der Zustand wird jetzt aus `wait` abgeleitet (`answer ?? 'waiting'`), statt beim Mounten festgelegt zu werden. Grund: Auf der Modulseite kommt `address_wait` erst mit dem Katalog, also nach den Karten. Bei gleichbleibendem `wait` verhält sich der Hook wie vorher (Abfrage alle 5 s, Ende bei `ready` oder nach 10 min, 403/404 = `ready`).
- `web/app/src/components/module-install-finish.tsx`: Hook und `AddressView` entfernt, Import aus `lib`. Sonst keine Änderung.
- `web/app/src/components/module-card.tsx`: `ModuleButtons` bekommt `addressWait`. Wenn das Modul frisch ist und die Adresse nicht `ready`, werden `[data-open]` und `[data-setup]` (nur bei gleichem Origin wie `url`) zu `<button aria-disabled="true">` ohne `href`, mit `aria-describedby` = Titel + Satz. Darunter steht der sichtbare Satz `[data-address-locked]`: bei `waiting` `modules.finish.address.locked` mit `HelpLink` auf `/hilfe/domain#modulseite` (Text `modules.wizard.addressWait.help`), bei `paused` `modules.finish.address.paused` mit Link `modules.finish.address.domain` auf `/verwaltung/verein/domain`. Dazu kommt eine Region mit `aria-live="polite"` (`modules.finish.address.ready`), die sich nur beim Wechsel von gesperrt zu frei füllt. Der Fokus wird nicht verschoben. `ModuleCard` reicht `addressWait` weiter.
- `web/app/src/components/module-detail.tsx`: reicht `addressWait` an `ModuleButtons` weiter.
- `web/app/src/pages/admin-modules.tsx`: `addressWaitOf(id)` = `addressWait && entryOf(id)?.ingress !== false` (dieselbe Regel wie beim Fertig-Dialog, jetzt an einer Stelle) für den Dialog, die Karte und die Detailseite. Ohne `core.modules.manage` wird kein Katalog geladen, also bleibt `addressWait` false: keine Abfrage, keine Sperre.
- `web/app/src/components/module-card-address.test.tsx` (neu, Fake-Timer): AK 3 (gesperrt, `aria-describedby`, Hilfe-Link, Klick prüft `window.open` und Anker), AK 4 (`waiting` → `ready` nach 5 s, Links, Live-Region, danach keine Abfrage mehr, kein Timer nach dem Unmount), AK 5 (älter als 15 min, ohne `url`, ohne `address_wait`: 0 Abfragen, Knöpfe frei; 5 alte Module: 0 Abfragen), AK 6 (403 gibt frei, Fensterende gibt frei, `paused` sperrt mit Domain-Link). Außerdem: Einstellungen auf anderem Origin bleiben frei, `installedAt` in der Zukunft gilt als frisch, englischer Text, Tabelle für `freshUntil`.
- `web/app/src/pages/admin-modules-address.test.tsx` (neu): ganze Seite mit Kern-Stubs. Karte und Detailseite sperren, sobald der Katalog `address_wait` meldet. Ohne `core.modules.manage` gibt es keinen Katalog, keine Abfrage und keine Sperre. Ein altes Modul löst keine Abfrage aus.
- `web/e2e/flows/core/modul-adresse-wartet.spec.ts`: Der Kern wird jetzt über die Helfer `playCore` und `addWhileWaiting` gespielt. `installed_at` ist der Zeitpunkt des Hinzufügens, sonst wäre das Modul nicht frisch. Der bisherige Ablauf bleibt unverändert. Neuer zweiter Test: Nach „Später“ ist „Öffnen“ auf der Karte gesperrt (Satz, `aria-describedby`, Hilfe-Link, erzwungener Klick ohne Anfrage), Schritt „Karte: Seite wartet“. Nach dem Umschalten der Route auf `ready` wird es ein Link und die Live-Region meldet die Freigabe, Schritt „Karte: Seite bereit“.
- `docs/hilfe/de/domain.md`, `docs/hilfe/en/domain.md` (#modulseite): Absatz, dass auch „Öffnen“ auf der Karte und der Modulseite wartet. Er gilt 15 min lang und nur für Konten mit Verwaltungsrecht, die anderen laden später neu. Das Anwendungsmenü wird bewusst nicht genannt, weil es noch nicht wartet.
- `docs/browserpruefung.md`: Zeile für `core/modul-adresse-wartet`, die bisher fehlte.
Prüfungen:
- ./scripts/check – grün (Go, vet, gofmt, fab scan, Manifeste, i18n, web typecheck, vitest app 3570/3570, e2e unit 103/103). Im Worktree war `pnpm install --frozen-lockfile` nötig.
- Browserprüfung `./scripts/browsercheck --core --flow core/modul-adresse-wartet`: grün, 4/4 (360 px und Desktop, hell und dunkel; CSP, Konsole, axe ohne Befund, nur die üblichen Hinweise „axe ungeprüft“ zu color-contrast).
- `./scripts/browsercheck --core --flow core/module-aktionen`: grün, 4/4.
Review-Punkte: – (Runde 1)
Abweichungen von der Spec und Entscheidungen:
- Umfang eingeschränkt, siehe oben und „Später“. AK 1, 2 und 7 sowie der Menü-Teil von AK 8 fehlen deshalb.
- Die Textschlüssel sind wortgleich übernommen, neue Schlüssel gibt es nicht. Für die Beschriftung des Hilfe-Links wird der vorhandene Schlüssel `modules.wizard.addressWait.help` („Mehr dazu in der Hilfe“) verwendet.
- „Einstellungen“ wird nur gesperrt, wenn `setup.url` denselben Origin wie `url` hat (die Spec sagt „gleiche Adresse“). Andernfalls bleibt der Knopf frei.
- Hat der Hook nach 10 min aufgegeben (`stuck`) und das 15-min-Fenster läuft noch, gibt die Karte die Knöpfe frei, ohne die Live-Region zu füllen. Die Karte hat kein „Erneut prüfen“ wie der Dialog. Für Dauerprobleme ist laut Spec die Domain-Seite zuständig.
- Endet das Frisch-Fenster ohne `ready`, gilt die Adresse als frei. Die Live-Region meldet dann „Die Seite von … ist jetzt erreichbar.“, weil der Hook das Fensterende als `ready` meldet. Das passt zur Spec („gilt als frei“), ist aber strenggenommen nicht belegt. Ein UX-Review kann entscheiden, ob dort lieber nichts angesagt werden soll.
- Der Domain-Link bei `paused` erscheint auch ohne `core.system.read`, so wie die Spec es vorgibt. Der Dialog nennt in diesem Fall stattdessen die Administration. Die Karte kennt die Rechte nicht. Wer `core.modules.manage` hat, aber nicht `core.system.read`, landet dann auf „Keine Berechtigung“. Das ist selten, deshalb hier nicht angeglichen.
Hinweise für Reviewer:
- `freshUntil` liest `Date.now()` beim Rendern. Damit verschwindet die Sperre auch ohne Timer, sobald neu gerendert wird und das Fenster vorbei ist. Den Wechsel selbst löst der `until`-Timer im Hook aus (Verzögerung begrenzt auf 2^31−1 ms).
- Die Live-Region (leer, `empty:hidden`) steht auf jeder Karte, damit sie schon vor dem Wechsel im Baum ist.
- Bis der Katalog geladen ist, sind die Knöpfe einen Augenblick lang frei, danach gesperrt. Das ist bewusst so, denn ohne `address_wait` gibt es keine Sperre.

## Später
Für das Anwendungsmenü bleibt zu tun (aus Spec „Umfang 2–4“, AK 1, 2, 7, Menü-Teil von AK 8):
- Kern: die Regel von `GET /api/v1/modules/{id}/address` in `core/internal/modules` als Funktion herauslösen (nicht kopieren). Kern-Test tabellengetrieben für `off`, Modul ohne Adresse, `pending`, fehlenden Host, gültiges Zertifikat und `paused` (AK 2).
- Kern: neue Option `topbar.Options.AddressWaiting func(ctx) (map[string]bool, error)` in `core/internal/topbar`, verdrahtet in `core/cmd/vos-core`. Ein Lesezugriff auf `tls_hosts` je Anfrage, nur bei `tls` = `acme`. Ein Fehler zählt als nicht wartend, ohne Protokollzeile je Anfrage.
- `GET /api/v1/topbar`: optionales `"waiting": true` je Moduleintrag und je „Für mich“-Eintrag, auch für Mitglieder ohne Verwaltungsrecht, ohne Host, Grund oder Zeit. Kern-Test in `core/internal/topbar` (AK 1).
- `web/topbar` (`appsPanel`): wartende Kachel als Element mit `aria-disabled="true"` ohne `href`, per Pfeiltasten und Tab erreichbar, Symbol abgeschwächt (Token), Namenszusatz „Wird eingerichtet“. Unter dem Raster einmal der Satz mit Link „Mehr dazu in der Hilfe“ auf `coreLink('/hilfe/domain#modulseite')`, die Kachel verweist per `aria-describedby` darauf. Beim Öffnen des Menüs neu laden, wenn etwas wartet. Solange es offen ist und etwas wartet, alle 5 s, höchstens 10 min. Vitest mit `no-fixed-colors` und `i18n` (AK 7).
- i18n: `appWaiting`, `appWaitingNote`, `appWaitingHelp` in `web/topbar/src/locales/de.json` und `en.json`.
- Doku: Feld `waiting` in `sdk/topbar.md`. In `docs/hilfe/de|en/domain.md#modulseite` ergänzen, dass auch das Anwendungsmenü wartet.
- e2e: `web/e2e/flows/core/modul-adresse-wartet.spec.ts` um die Route auf `/api/v1/topbar` mit `waiting` und die wartende Kachel erweitern (AK 8).
- Weiter aus der Spec: Menügruppen-Kacheln, deren Seite auf eine wartende Adresse zeigt. Wartezustand nach einer Adressänderung bei alten Modulen.

## Runde 2
Status: FERTIG
Umfang: weiter nur Modulliste und Detailseite, kein Anwendungsmenü (Entscheidung des Maintainer-Vertreters).
Commits: d6e6c5b5b Free a blocked card only on ready or at the end of its window
Geändert:
- `web/app/src/lib/use-module-address.ts`: Das Fensterende (`until`) setzt nicht mehr `state = 'ready'`, sondern liefert getrennt `expired`. Der Zustand bleibt die letzte Antwort, die Abfrage endet. Der Fertig-Dialog (ohne `until`) verhält sich unverändert.
- `web/app/src/components/module-card.tsx` (`ModuleButtons`):
  - gesperrt, solange frisch und nicht `ready` und nicht `expired`. Die Sperre hält also auch nach `stuck` (10 min) bis zum Fensterende.
  - Freigabe nur bei echtem `ready` (Server oder 403/404) mit „… jetzt erreichbar“.
  - Fensterende ohne `ready`: neutraler Satz (neuer Schlüssel `modules.finish.address.released`) und darunter der Hilfe-Link. War der letzte Zustand `paused`, steht dort stattdessen der Domain-Link bzw. `askAdmin`. Bei `paused` gibt es nie „erreichbar“.
  - 5 min nach dem Hinzufügen wechselt der Satz von `locked` („bis zu 5 Minuten“) auf den vorhandenen Schlüssel `lockedStuck` („Die Seite ist noch nicht erreichbar.“), Merkmal `data-address-locked="slow"`.
  - Neues Prop `domainAllowed`: ohne `core.system.read` erscheint bei `paused` der Text `askAdmin` statt des Links, wie in `module-install-finish.tsx`.
  - Live-Region: Die Ansage „erreichbar“ leert sich nach 10 s (`ADDRESS_ANNOUNCE_MS`). Werden mehrere Karten zugleich frei, sagt nur eine an (modulweite Variable `announcing`, über `isConnected` gegen Reste abgesichert).
- `web/app/src/components/module-detail.tsx`, `web/app/src/pages/admin-modules.tsx`: `domainAllowed = grantsHave(grants, RIGHT_SYSTEM_READ)` einmal berechnet, an Dialog, Karte und Detailseite.
- `web/app/src/locales/de.json`, `en.json`: neuer Schlüssel `modules.finish.address.released`.
- `web/app/src/components/module-card-address.test.tsx`: neue Tests für folgende Fälle: Fensterende ohne `ready` (neutraler Satz, kein „erreichbar“, Hilfe-Link, keine Abfrage, kein Timer), Sperre nach 10 min bis Fensterende, Satzwechsel nach 5 min, `askAdmin` ohne `core.system.read`, `paused` mit Fensterende (kein „erreichbar“, Domain-Link), zwei Karten gleichzeitig `ready` (genau eine Ansage, nach 10 s leer, kein Timer). Gegenprobe: Ohne die Sperre gegen doppelte Ansagen schlägt dieser Test fehl.
- `docs/hilfe/de|en/domain.md` (#modulseite): ein Satz zum Fensterende („gibt trotzdem frei … warte kurz oder schau unter Domain und Zertifikate“).
Neue Texte (Vorschlag zur Billigung):
- de `modules.finish.address.released`: „Öffnen ist jetzt wieder möglich. Falls die Seite nicht lädt, warte kurz oder schau in der Hilfe nach.“ (Wortlaut aus der Vorgabe)
- en: „You can use “Open” again now. If the page does not load, wait a moment or look in the help.“
- Hilfe-Absatz (de/en) wie oben.
Prüfungen:
- ./scripts/check – grün. Danach wurde nur noch der englische Text von `released` geschärft, `i18ncheck` ist erneut grün.
- `./scripts/browsercheck --core --flow core/modul-adresse-wartet` – grün, 4/4, 8 Tests. Nur die üblichen Hinweise „axe ungeprüft“ zu color-contrast.
- `./scripts/browsercheck --core --flow core/module-aktionen` – grün (exit 0).
Review-Punkte:
- UX 1 (mittel, Ansage bei Fensterende/`paused`): behoben, siehe oben. Bei `paused` bleibt nach Ablauf der Domain-Link bzw. `askAdmin` sichtbar.
- UX 2 (mittel, stilles Freigeben nach `stuck`): behoben, die Sperre hält bis zum Fensterende.
- UX 3 (mittel, Anwendungsmenü): nicht umgesetzt, Umfang laut Entscheidung. Er bleibt im Abschnitt „Später“ von Runde 1 als Folgejob stehen.
- UX 4 / UI 1 / Code 3 (Domain-Link ohne `core.system.read`): behoben über `domainAllowed`.
- UX 5 (kurzes Flackern, bis der Katalog geladen ist): nicht übernommen. Eine Vorab-Sperre ohne `address_wait` würde auch Module mit `tls` = `off` kurz sperren. Laut Spec gibt es ohne `address_wait` keine Sperre. Das Zeitfenster ist sehr kurz.
- UX 6 (Zusage „bis zu 5 Minuten“): behoben, nach 5 min steht der Satz `lockedStuck`.
- UX 7: ohne Änderungswunsch.
- Code 1 (Ansage bei Fensterende): behoben (= UX 1).
- Code 2 (Satz bleibt stehen): behoben, die Ansage „erreichbar“ leert sich nach 10 s. Der neutrale Satz nach Fensterende bleibt bewusst stehen, weil er mit dem Hilfe- bzw. Domain-Link zusammengehört.
- Code 4 (`answer` bei neuem `id`): zur Kenntnis genommen, keine Änderung, wie im Review.
- UI 2 (Kontrast), UI 4 (48 px HelpLink): keine Änderung nötig. Der Browsercheck (360 px, hell/dunkel, axe) ist grün.
- UI 3 (mehrere Ansagen): behoben, es gibt nur eine Ansage.
Hinweise für Reviewer:
- Die doppelte Ansage verhindert eine modulweite Variable `announcing` (Element der ansagenden Region). Sie ist nötig, weil zwei Karten im selben Commit frei werden können. Dann sieht keine von beiden die Region der anderen schon im DOM.
- Die neutrale Freigabe wird nicht gegen Doppelung gesperrt. Dafür müssten zwei Module im selben Augenblick hinzugefügt worden sein, und jede Karte braucht ihren Satz mit Link.
- `confirmed` heißt: Das Fenster läuft noch und der Zustand ist `ready`. Wird `freshUntil` beim Neu-Rendern nach Fensterende `null`, bevor der `until`-Timer feuert, gilt das deshalb ebenfalls als Ablauf, nicht als `ready`.

# Beiträge B9-ii: Rollenvorschläge, Menügruppe Finanzen

## Ziel
Heute muss die Verwaltung die Rollen Kassenprüfer und Vorstand für Beiträge von Hand pflegen. Außerdem ist `beitraege` vom Kassenbuch und von den Spenden getrennt, mit eigener Kachel und eigenem Menü. Nach B9-ii schlägt `beitraege` beide Rollen selbst vor. Das Modul hängt in der Menügruppe „Finanzen“: eine Kachel, ein gemeinsames Menü. Ausgeliefert wird B9-ii im selben Release wie B9-i, damit die Verwaltung der Änderung an `provides` nur einmal zustimmt.

## Umfang
- **`modules/beitraege/module.json`**, Version **2026.11.23**:
  - `role_hints` ergänzt um `{ "role": "kassenpruefer", "name": {"de": "Kassenprüfer", "en": "Auditor"}, "rights": ["beitraege.lesen"] }` und `{ "role": "vorstand", "name": {"de": "Vorstand", "en": "Board"}, "rights": ["beitraege.lesen"] }`. `kassenwart` und `beitraege-lesen` bleiben unverändert.
  - `provides.group`: `{ "id": "finanzen", "pages": [{ "path": "/", "label": {"de": "Beiträge", "en": "Fees"}, "icon": "people", "order": 10 }] }`. Das ist eine Gruppenseite, siehe Entscheidung 1.
- **Oberfläche `web/beitraege`:** `components/app-nav.tsx` setzt `group="finanzen"` (Konstante `MENU_GROUP` wie in `web/finanzen`) und ergänzt `group?: string` im JSX-Typ. `NAV_ITEMS` und `BELOW` bleiben gleich. Das eigene Kind „Sollliste“ an `/` hat dieselbe Adresse wie die Gruppenseite: Es fällt weg und gibt `aria-current` an „Beiträge“ weiter, auch für `/item`, `/charge-run` und `/report`. Das Menü erscheint wie heute überall, wo die App das Menü zeigt. Ohne Adresse des Kerns gibt es wie heute weder Leiste noch Menü.
- **Tests:** `web/beitraege/src/group.test.tsx` nach dem Vorbild `web/finanzen/src/group.test.tsx`. Go-Test `TestManifestRoleHints` neben `TestManifestLedger`.
- **Browserprüfung:** neuer Ablauf `web/e2e/flows/beitraege/gruppe.spec.ts`. In `steps.ts` findet `menu()` das Menü über `vos-nav` statt über den Namen `app.name`, denn mit Gruppe heißt es „Finanzen“. `openMenuEntry` kennt für `nav.charges` die Beschriftung der Gruppenseite. Damit laufen die vorhandenen 19 Aufrufe weiter.
- **Doku:** `docs/hilfe/{de,en}/beitraege.md` bekommt den neuen Abschnitt „Rollen und Menü Finanzen“ `{#rollen}`. Er beschreibt die vier Rollenvorschläge und was `beitraege.lesen` zeigt. In `README.md` kommen Stand B9-ii, Rollenvorschläge und Menügruppe dazu. Mindest-Kernversion: erstes Release mit K-F1 und K-F3. Hinweis: eine Zustimmung zusammen mit B9-i. In `docs/datenschutz/beitraege.md` werden die Empfänger um Kassenprüfer und Vorstand ergänzt, soweit die Verwaltung die Vorschläge übernimmt.
- Keine Migration, kein neues Recht, keine Änderung an Kern, `sdk/`, `finanzen` oder `spenden`.

## Nicht im Umfang
- Weitere Gruppenseiten (Einzug, Abrechnung), falls Entscheidung 1 bei der Empfehlung bleibt.
- Ein eigenes Prüfrecht mit nur aggregierten Daten.
- Das Paket „Finanzen“ (K-F2) und die Kleinkram-Punkte aus B9-i.

## Akzeptanzkriterien
1. `vos module validate modules/beitraege/module.json` ist grün, die Version ist 2026.11.23. `TestManifestRoleHints`: `kassenpruefer` und `vorstand` haben genau `["beitraege.lesen"]`. Ihre Namen (de/en) stimmen mit denselben Rollen in `modules/finanzen/module.json` überein (der Test liest die Datei). `kassenwart` und `beitraege-lesen` sind unverändert.
2. Vitest liest `module.json`: `provides.group.id` ist `MENU_GROUP` (`finanzen`). Es gibt genau eine Seite: `path` `/`, `order` 10, `icon` `people`. Die Beschriftung kommt aus den Locales (`nav.group` de „Beiträge“, en „Fees“).
3. Vitest für jede Route aus `app.tsx` (`/`, `/item`, `/rates`, `/reductions`, `/payers`, `/mandates`, `/mandate`, `/collections`, `/collections/new`, `/collection`, `/audit`, `/report`, `/charge-run`, `/einrichten`): `vos-nav` trägt `group="finanzen"`, die eigenen Kinder sind unverändert, auch mit und ohne `beitraege.einrichten`.
4. Vitest mit dem echten `<vos-nav>` (`@vereinos/topbar/nav`) und dem Ereignis `vos-topbar-groups` (Kassenbuch der Kasse, Beiträge): Das Menü heißt „Finanzen“. Gezeichnet werden zuerst Kassenbuch und Beiträge, danach die eigenen Kinder ohne „Sollliste“. Auf `/` und `/report` ist „Beiträge“ aktiv, auf `/collections` „Einzug“, und es gibt genau ein `aria-current`.
5. `./scripts/browsercheck --module beitraege --flow beitraege/gruppe` ist grün, mit 360 px und Desktop, hell und dunkel, axe und CSP. Das Menü heißt „Finanzen“ und zeigt die Gruppenseiten der Testvorlagen vor „Beiträge“. Das Raster hat die Kachel „Finanzen“ (markiert) und keine Kachel „Beiträge“. In der Konsole steht kein Hinweis `menu group`. Ein Klick auf „Gruppentest“ lädt die Seite des anderen Hosts.
6. Alle vorhandenen Abläufe unter `web/e2e/flows/beitraege/` sind mit Gruppe grün (`./scripts/browsercheck --module beitraege`).
7. Ein Test prüft die Hilfe (de/en): Der Abschnitt `{#rollen}` existiert und nennt Kassenprüfer und Vorstand. Ebenso nennt die README die Menügruppe „Finanzen“ und die Mindest-Kernversion.
8. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Was `beitraege.lesen` zeigt** (geprüft in `internal/api/server.go`, README Abschnitt Endpunkte): Namen und Mitgliedsnummern, Sollposten, Zahlungen, offene Posten und Historie je Mitglied, Zahler, Mandate mit Kontoinhaber, Referenz und verdeckter IBAN (`DE89 •••• 1234`), Vorabankündigungen, Einzugsläufe mit Posten und Rückgabe-Grundcode (etwa AM04, mangelnde Deckung), Kassenprüfung (`sub`, Mandatsreferenz) und Abrechnung je Abteilung. Nicht dabei sind die volle IBAN, Druckseiten und Schreibrechte.
- **Für Kassenprüfer angemessen:** Die Kassenprüfung umfasst die Belege der Beitragsforderungen. Dazu gehören Stichproben Soll/Ist je Mitglied, Rücklastschriften und Mandatsänderungen, und genau dafür gibt es `/audit`. Ein Rollenvorschlag ist nur ein Vorschlag: Die Verwaltung übernimmt ihn bewusst, der Kern weist niemanden zu. Beim Vorstand ist der Kreis größer. Er ist aber der Verantwortliche nach DSGVO und entscheidet über Mahnung und Ausschluss. Deshalb gibt es keine eigene Entscheidung zum Recht. Der Kreis wird in Hilfe und Datenschutz-Doku benannt.
- Die Menügruppe ist keine Sicherheitsgrenze: Jede Route prüft weiter auf dem Server. Über `groups` erfahren andere Module der Gruppe nur Name und Adresse der Seite „Beiträge“. Es gibt keine neuen Daten, Logs oder Fristen.

## Bedienung
Es gibt keinen neuen Assistenten. Alle Texte kommen über i18n (`nav.group` de/en, Hilfe de/en). Am Handy zeigt die Bar höchstens fünf Ziele, der Rest kommt unter „Mehr“ (sdk/nav.md).

## Gemeinsam mit spenden
- Die Gruppen-ID ist `finanzen`, der Name kommt vom Kern. Jedes Finanzmodul meldet genau **eine** Gruppenseite an: seine Startseite `/` mit `order` 10, beschriftet mit dem kurzen Modulnamen (Beiträge/Fees, Spenden/Donations) und einem Symbol ungleich `list`, das die Kasse nutzt. Weitere Seiten stehen als eigene Kinder im Menü. Die Reihenfolge der Module legt der Kern fest: zuerst die Kasse, dann nach Namen.
- Die Rollen-IDs und Namen sind genau die von `finanzen`: `kassenpruefer` „Kassenprüfer“/„Auditor“ (nur Leserechte), `vorstand` „Vorstand“/„Board“. Ein Test vergleicht sie mit `modules/finanzen/module.json`.
- Jede Seite hat `<vos-nav group="finanzen">`. `steps.ts` findet das Menü über das Element, nicht über den Namen.

## Festlegungen (nach Empfehlung)
- Die Beschriftung „Beiträge“/„Fees“ statt „Sollliste“, weil sie neben „Kassenbuch“ und „Spenden“ das Modul benennt. Das englische „Membership fees“ wäre für die Bar bei 360 px zu lang.
- Das Symbol `people` (Mitgliedsbeiträge) unterscheidet sich von „Kassenbuch“ (`list`). Bei Zahler unter „Mehr“ stört die Wiederholung nicht.
- `BELOW` bleibt: `/report` gehört weiter zu „Beiträge“. Die Abrechnung ist von der Sollliste und der Kassenprüfung verlinkt.

## Entscheidungen für den Maintainer
1. **Gruppenseiten von beitraege:** (a) drei Seiten (Beiträge, Einzug, Abrechnung) wie in der Backlog-Zeile, (b) eine Seite „Beiträge“, (c) zwei Seiten (Beiträge, Einzug). Das Menü zeigt höchstens fünf Ziele und ordnet die Module für alle gleich: Kasse, Beiträge, Spenden. Bei (a) zeigt die Bar auf **jeder** Seite der Gruppe Kassenbuch, Beiträge, Einzug, Abrechnung und „Mehr“. Auf den Spenden-Seiten liegen dann Spenden und alle eigenen Seiten unter „Mehr“, und EA7 verschärft das. Mit (b) bleiben Kasse, Beiträge und Spenden immer sichtbar, dazu das erste eigene Kind (bei Beiträgen „Einzug“). Empfehlung **(b)**. Der Bau kann mit (b) beginnen. Ein Wechsel zu (a) bedeutet: Manifest, AK 2/4, `/report` als eigenes Kind „Abrechnung“ und eine Zeile Hilfe. Er muss vor dem Release fallen, denn danach braucht jede Änderung an `provides.group` eine neue Zustimmung.

## Vorbild
`finanzen` F9 (`web/finanzen/src/group.test.tsx`, `web/e2e/flows/finanzen/gruppe.spec.ts`) und die Checkliste in `sdk/nav.md` „Pflicht für Module einer Gruppe“. Rollenvorschläge wie bei Home-Assistant-Add-ons und YunoHost: Das Modul schlägt vor, die Verwaltung bestätigt.

## Später
- Ein Prüfrecht nur mit Summen (Abrechnung, Läufe ohne Posten), falls Vereine Kassenprüfern keine Namen zeigen wollen.
- Bei (a): weitere Gruppenseiten, sobald der Kern Gruppenseiten je Modul bündeln kann.

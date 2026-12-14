# Spenden S7-ii: Rollenvorschlag kassenpruefer, Menügruppe Finanzen

## Ziel
Kassenprüferinnen und Kassenprüfer bekommen in der Vereinskasse schon einen Rollenvorschlag, in Spenden aber nicht. Sie müssen sich die Rechte für Spenden also von Hand zusammensuchen. Außerdem steht Spenden im Raster bisher allein, obwohl es fachlich zu den Finanzen gehört. Nach diesem Job schlägt Spenden die Rolle `kassenpruefer` vor und erscheint mit seiner Startseite in der Menügruppe „Finanzen“ (K-F1). Wer in der Kasse ist, kommt also mit einem Klick zu den Spenden und zurück. Ausgeliefert wird das im selben Release wie S7-i, damit es beim Update nur eine Zustimmung gibt.

## Umfang
- `modules/spenden/module.json`: Version `2026.11.19`.
  - `role_hints` bekommt zusätzlich `{ "role": "kassenpruefer", "name": { "de": "Kassenprüfer", "en": "Auditor" }, "rights": ["spenden.lesen"] }`. Name und ID stimmen genau mit `finanzen` überein. Die bisherigen Vorschläge (`kassenwart`, `vorstand`, `spenden-lesen`) bleiben unverändert.
  - `provides.group`: `{ "id": "finanzen", "pages": [{ "path": "/", "label": { "de": "Spenden", "en": "Donations" }, "icon": "drop", "order": 10 }] }`.
- `web/spenden/src/components/app-nav.tsx`: `<vos-nav … group={MENU_GROUP}>` mit `export const MENU_GROUP = 'finanzen'`, JSX-Typ um `group` ergänzt (wie in `web/finanzen`). Das eigene Kind `/` („Zuwendungen“) bleibt im Menü. Es hat dieselbe Adresse wie die Gruppenseite, fällt deshalb weg und gibt `aria-current` an sie weiter. Alle übrigen Kinder bleiben und werden wie bisher nach Rechten gefiltert.
- Annahme: `AppNav` ist die einzige Stelle mit `<vos-nav>` (über `Layout`, nur mit `spenden.lesen`). Seiten ohne Menü (ohne Recht: `/mine`, „Kein Zugriff“) bleiben ohne Menü. Die Leiste warnt dort nicht, weil das Konto Spenden dann nicht sieht und Spenden keine Gruppenseiten hat.
- Vitest `web/spenden/src/group.test.tsx` nach dem Muster von `web/finanzen/src/group.test.tsx`: Das Manifest nennt genau eine Gruppenseite `/`. Ihr `label` gleicht `app.name` in de und en, ihr Symbol `drop` steht in `NavIcon`. Jede Seite mit Menü trägt `group="finanzen"`.
- Browserablauf `web/e2e/flows/spenden/gruppe.spec.ts` nach dem Muster von `web/e2e/flows/finanzen/gruppe.spec.ts`, mit den Fixtures aus `sdk/testdata/group`.
- Doku: `modules/spenden/README.md` (Tabelle „Rechte“ um Kassenprüfer ergänzen, neuer Abschnitt „Menügruppe und Kernversion“ mit Satz für den Release-Hinweis), `docs/hilfe/de/spenden.md` und `docs/hilfe/en/spenden.md` (je ein kurzer Absatz „Menü Finanzen“ und „Kassenprüfung“).
- Keine Migration, keine neuen Rechte oder Berechtigungen, keine Änderungen am Server-Code, an Kern, `sdk/` oder `finanzen`.

## Nicht im Umfang
Eigenes Recht nur für Summen; weitere Gruppenseiten (Spender, Bestätigungen); ein Menü auf Seiten ohne `spenden.lesen`; die Checkliste in `sdk/nav.md` abhaken (gehört zum Kern); `vorstand` ändern.

## Akzeptanzkriterien
1. `vos module validate modules/spenden/module.json` ist grün. Version `2026.11.19`; `role_hints` enthält `kassenpruefer` mit genau `["spenden.lesen"]` und demselben Namen wie in `modules/finanzen/module.json` (ein Go- oder Vitest-Test vergleicht beide Manifeste).
2. `provides.group` hat `id` `finanzen` und genau eine Seite `/` mit Beschriftung „Spenden“/„Donations“, Symbol `drop` und `order` 10. Ein Vitest prüft, dass die Beschriftung `app.name` (de/en) entspricht.
3. Vitest: Auf `/`, `/donors`, `/donor`, `/receipts`, `/run`, `/numbers`, `/import`, `/settings`, `/setup` und `/mine` (mit `spenden.lesen`) trägt `<vos-nav>` `group="finanzen"`. Ohne `spenden.lesen` gibt es weiterhin kein Menü.
4. Vitest wie in `finanzen`: Nach dem Ereignis `vos-topbar-groups` ersetzt die Gruppenseite „Spenden“ das eigene Kind `/` und ist auf `/` aktiv. Auf `/donors` ist „Spender“ aktiv, und es gibt genau ein `aria-current`.
5. Browserablauf `spenden/gruppe` (360 px und Desktop) mit einem Konto mit allen Spenden-Rechten: Das Menü heißt „Finanzen“ und zeigt zuerst die Seiten der Fixtures (Anker zuerst), dann „Spenden“ und dann die eigenen Einträge, mit „Mehr“ ab dem sechsten Ziel. Im Raster gibt es nur die Kachel „Finanzen“ und keine Kachel „Spenden“. In der Konsole steht keine Warnung `menu group`. `vos.check` (axe, CSP) ist grün.
6. Die bestehenden Abläufe unter `web/e2e/flows/spenden/` bleiben grün und werden nur dort angepasst, wo sie Menüeinträge nach Position zählen.
7. `./scripts/check` ist grün (gofmt, vet, Go-Tests, Manifeste, i18ncheck, Typen, Vitest).
8. README und Hilfe (de/en) nennen die Rolle Kassenprüfer mit `spenden.lesen` und was sie sieht. Sie nennen außerdem die Menügruppe und als Mindest-Kernversion das erste Release mit K-F1. Der Satz für den Release-Hinweis sagt, dass S7-i und S7-ii mit einer Zustimmung („provides“, neue vorgeschlagene Rolle) zusammen kommen.

## Sicherheit & Datenschutz
- Mit `spenden.lesen` sieht der Kassenprüfer Spender (Externe mit Namen, Anschrift nur Postleitzahl und Ort; Mitglieder ohne `spenden.verwalten` nur als „Mitglied“), Zuwendungen, Bestätigungen ohne Inhalt und die Nummernliste. Volle Anschriften, Vorschauen und Doppel der Bestätigungen braucht `spenden.bestaetigen`, das er nicht bekommt. Schreiben kann er nichts.
- Der Vorschlag gewährt nichts von selbst: Die Administration wählt ihn im Update-Dialog. Gibt es die Rolle `kassenpruefer` schon aus `finanzen`, steht sie dort als „ergänzen“ und ist nicht vorausgewählt.
- Die Gruppenseite ist nur ein Link. Der Kern prüft keine Rechte einzelner Seiten, deshalb wird nur `/` angemeldet, die jeder mit Zugang öffnen kann. Der Server des Moduls prüft weiterhin jede Route.
- Keine neuen personenbezogenen Daten, Löschfristen oder Einträge unter `/vos/records`. `docs/datenschutz/spenden.md` nennt in der Spalte „Zugriff“ die Rolle Kassenprüfer nur dort, wo Rollen genannt sind.

## Bedienung
Kein Assistent. Die Texte kommen aus `app.name`, die eigenen Menütexte bleiben unverändert. Im Gruppenmenü heißt der Einstieg „Spenden“ und nicht „Zuwendungen“, weil der Modulname zwischen Kassenbuch und Beiträgen eindeutiger ist.

## Gemeinsam mit beitraege
Gilt gleich für `spenden` (dieser Job) und `beitraege` (Job beitraege-b9-ii-gruppe-d7ff):
- Die Gruppe heißt in beiden Modulen `finanzen`, und beide setzen `MENU_GROUP = 'finanzen'` in `app-nav.tsx`.
- Rolle `kassenpruefer` mit dem Namen „Kassenprüfer“/„Auditor“ wie in `finanzen`. Rechte: nur `<modul>.lesen`, kein Schreib-, Bestätigungs- oder Einrichtungsrecht.
- Die erste Gruppenseite ist die Startseite `/` mit `order` 10 und trägt den Modulnamen (`app.name` = `name` im Manifest). Weitere Seiten haben `order` 20 und 30, höchstens 3 je Modul. Sie werden nur angemeldet, wenn jede Person mit `<modul>.lesen` sie öffnen kann. Die Beschriftungen sind kurze Substantive ohne Modul-Präfix.
- Symbole sind in der Gruppe eindeutig: `finanzen` „Kassenbuch“ `list` (steht fest), `spenden` `drop`. Empfehlung an `beitraege`: „Beiträge“ `people`, weitere Seiten aus `calendar`/`chart`/`description`, aber nicht `list` oder `drop`.
- Das eigene Kind `/` bleibt im Menü und weicht der Gruppenseite. Ein Vitest hält Manifest und `app.name` gleich.
- Hinweis: Mit Kasse (1), Beiträgen (3) und Spenden (1) belegen die Gruppenseiten alle 5 Ziele, und die eigenen Seiten wandern unter „Mehr“. Deshalb hier nur eine Seite. Auch `beitraege` sollte möglichst wenige Seiten anmelden.

## Festlegungen (nach Empfehlung)
- Nur eine Gruppenseite. Spender und Bestätigungen bleiben eigene Einträge, sonst wird das gemeinsame Menü zu voll.
- Symbol `drop`, weil es in der Gruppe noch frei ist und eine Spende als „Tropfen“ lesbar ist. `list` hat schon die Kasse.
- Beschriftung „Spenden“ (Modulname) statt „Zuwendungen“.
- `spenden-lesen` bleibt als neutraler Vorschlag neben `kassenpruefer` bestehen.

## Entscheidungen für den Maintainer
- **Recht des Kassenprüfers in Spenden:** Empfehlung `spenden.lesen`. Das ist mehr als Summen: Der Kassenprüfer sieht Namen externer Spender sowie Postleitzahl und Ort. Für die Prüfung braucht er das, denn er gleicht Zuwendungen, Bestätigungen und Nummernliste mit der Kasse ab, und dort sieht er dieselben Personen über den Feed ohnehin. Ein eigenes Recht nur für Summen gibt es nicht, und es würde Migration und Server-Arbeit bedeuten. Volle Anschriften bleiben ausgeschlossen. **Der Bau kann mit dieser Empfehlung beginnen.**

## Vorbild
`finanzen` F9 (`provides.group`, `group.test.tsx`, `flows/finanzen/gruppe.spec.ts`), Rollenvorschläge nach YunoHost/Home Assistant (die App schlägt vor, die Administration bestätigt).

## Später
Ein Recht „nur Summen“ für Spenden, falls Vereine das wünschen. Die Checkliste in `sdk/nav.md` nach B9-ii und S7-ii abhaken (Kern-Job).

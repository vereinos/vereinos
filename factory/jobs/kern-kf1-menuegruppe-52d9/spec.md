# Kern K-F1: Menügruppe „Finanzen“ (provides.group, groups in der Leiste, nav.v1 mit group)

## Ziel
Finanzen, Beiträge, Spenden und Ehrenamt sind eigene Module mit eigenen Subdomains. Heute stehen sie im Raster einzeln, und das Modul-Menü nimmt nur Links derselben Origin an. Danach melden Module Seiten unter einer vom Kern festgelegten Menügruppe an. Das Raster zeigt dafür eine Kachel „Finanzen“, und `<vos-nav group="finanzen">` zeigt die Seiten aller sichtbaren Module der Gruppe (docs/konzept-finanzen.md 3.2).

## Umfang
- **Schema/Manifest:** `provides.group` in `sdk/module.schema.json` (wörtlich unten) und `Provides.Group *GroupProvides` in `core/internal/manifest` mit derselben Prüfung in Go: Pfade je Modul eindeutig, kein `//`, kein `..`-Segment. `ParseInstalled` lässt ein ungültiges `provides.group` ganz weg und meldet `"provides.group"`, wie bei `provides.setup`. Ohne `provides.group` ändert sich nichts. Keine neue Berechtigung, keine neue Zustimmung.
- **Feste Gruppenliste:** neues Kern-Paket `core/internal/menugroup` (nicht `groups`, das sind Mitgliedergruppen). Es enthält genau `{id: "finanzen", anchor: "finanzen", name: {de: "Finanzen", en: "Finances"}}`. Kennt der Kern eine Gruppe nicht, ignoriert er sie mit `slog.Warn` (Modul-ID, Gruppen-ID, keine Personendaten).
- **Datenweg:** `ingress.Module` und `topbar.Module` bekommen die Gruppe aus dem gespeicherten Manifest (`routes.go`, `main.go` topbarModules, `modules_reload.go`). **Keine Kern-Migration**: Das Manifest liegt schon gespeichert vor, 0054 wird nicht belegt.
- **`GET /api/v1/topbar`**, additiv: `groups: [{"id", "name": {de,en}, "url", "pages": [{"module", "label": {de,en}, "icon"?, "url"}]}]`. Eine Gruppe erscheint nur, wenn der Ingress ihr Anker-Modul (`finanzen`) ausliefert und das Konto mindestens ein Modul der Gruppe sieht. Für die Sichtbarkeit gilt derselbe Filter wie bei `modules` (`access.ModuleVisible`, Gäste eingeschlossen), nicht einzelne Rechte. Reihenfolge: zuerst der Anker, dann die übrigen Module nach Namen; innerhalb eines Moduls nach `order`, bei Gleichstand nach Manifest-Reihenfolge. `url` der Seite ist Origin des Modul-Hosts + `path`. `url` der Gruppe ist die erste Seite. `modules` bleibt unverändert, so zeigen ältere Leisten die Module weiter einzeln. Das Schema steht in `sdk/contracts/topbar.v1.json`.
- **Leiste (`web/topbar`):** `parseTopbar` liest `groups` streng (nur bekannte Icons, `safeUrl`, sonst fällt der Eintrag weg). Das Raster zeigt die Gruppe als Kachel (Name nach Sprache, Anfangsbuchstabe) an der Stelle ihres Namens in der Sortierung. Module, die in einer Gruppe vorkommen, zeigt es nicht mehr einzeln. Ist `current` ein Modul der Gruppe, ist die Gruppenkachel markiert. Nach jedem erfolgreichen Laden löst die Leiste `vos-topbar-groups` aus (`bubbles`, `composed`, nicht abbrechbar, `detail: { groups }`, auch leer). Dieselben Daten liegen in der lesbaren Eigenschaft `groups` am Element, damit ein später geladenes Menü sie findet.
- **Menü (`nav.v1`):** Neues Attribut `group`. Das Menü hört am `document` auf `vos-topbar-groups` und liest beim Verbinden `document.querySelector('vos-topbar')?.groups`. Es selbst ruft nichts ab. Die Seiten der Gruppe stellt es vor die eigenen Kinder. Ein eigenes Kind mit gleicher absoluter Adresse wie eine Gruppenseite fällt weg und gibt sein `aria-current` an diese Seite weiter. Für Gruppenseiten sind fremde Hosts erlaubt, aber nur `https:` (`http:` nur, wenn die Seite selbst `http:` ist, etwa beim Testkern). Bei einem Klick auf einen fremden Host kommt kein `vos-nav-navigate`, der Browser folgt dem Link. Ohne `group`, ohne Ereignis oder bei unbekannter Gruppe verhält sich das Menü wie bisher.
- **Testkern/Fixture:** `sdk/testdata/group/` enthält zwei Manifeste, `finanzen` (Anker, 2 Seiten) und `gruppentest` (1 Seite), beide ohne `provides.rights`. `vos-testcore` hängt sie an den Selbsttest-Upstream an. Dazu kommt eine Prüfseite `/group/` mit `<vos-topbar current="finanzen">` und `<vos-nav group="finanzen">` mit zwei eigenen Kindern, eines davon doppelt zu einer Gruppenseite.
- **Browserprüfung:** Ablauf `web/e2e/flows/sdk/group.spec.ts` in allen vier Projekten.
- **Doku:** `sdk/topbar.md` (Feld `groups`, Ereignis, Raster, Datenschutz-Absatz), `sdk/nav.md` (Attribut `group`, fremde Hosts), i18n-Texte der Leiste/des Menüs (de + en), falls neue nötig sind.

### Schnittstelle für F9/S7
Neu unter `provides.properties` in `sdk/module.schema.json`. Sonst wird am Schema nichts geändert, damit es sich nicht mit K-F3 (`provides.ledger`) überschneidet:
```json
"group": {
  "type": "object", "additionalProperties": false, "required": ["id", "pages"],
  "properties": {
    "id": { "type": "string", "pattern": "^[a-z][a-z0-9-]{1,31}$" },
    "pages": { "type": "array", "minItems": 1, "maxItems": 6, "items": {
      "type": "object", "additionalProperties": false, "required": ["path", "label", "order"],
      "properties": {
        "path": { "type": "string", "maxLength": 200, "pattern": "^/[A-Za-z0-9/_.~-]*$" },
        "label": { "type": "object", "additionalProperties": false, "required": ["de", "en"], "properties": {
          "de": { "type": "string", "minLength": 1, "maxLength": 40 }, "en": { "type": "string", "minLength": 1, "maxLength": 40 } } },
        "icon": { "enum": ["home","list","map","calendar","chart","people","chat","search","add","settings","inventory","drop","description","info","more"] },
        "order": { "type": "integer", "minimum": 0, "maximum": 999 } } } } }
}
```
Beispiel (F9): `"group": {"id": "finanzen", "pages": [{"path": "/", "label": {"de": "Kassenbuch", "en": "Cash book"}, "icon": "list", "order": 10}]}`.

## Nicht im Umfang
Die Manifeste von `finanzen`, `beitraege`, `spenden` und `ehrenamt` (F9, B9, S7, EA7). Pakete, Katalog `format: 2` und Paket-Installation (K-F2a–c). Ebenfalls nicht hier: `vos-ledger.v1` (K-F3), weitere Gruppen, eigene Symbole für Gruppen, Prüfung von Seitenrechten durch den Kern, Änderungen am Schreibtisch.

## Akzeptanzkriterien
1. `vos module validate` nimmt das Beispiel oben an. Es lehnt ab: 7 Seiten, `path` ohne führendes `/`, `//x`, `/a/../b`, doppelten `path`, unbekanntes Icon, fehlendes `label.en`, unbekanntes Feld in einer Seite (Tabellentest in `manifest`).
2. `ParseInstalled` mit ungültigem `provides.group` liefert das Manifest ohne Gruppe und `ignored` enthält `"provides.group"`. Alle bestehenden Manifeste unter `modules/*` bleiben gültig (`./scripts/check`).
3. Topbar-Test: Das Konto sieht `finanzen` und `beitraege` (beide in der Gruppe). Dann enthält `groups` eine Gruppe mit Namen de/en, Seiten in der festgelegten Reihenfolge, Seiten-URLs = Modul-Origin + `path` und `url` = erste Seite. `modules` ist unverändert.
4. Topbar-Test: Ein Konto, das nur `beitraege` sieht, bekommt die Gruppe nur mit den Seiten von `beitraege`, und `url` zeigt dorthin. Sieht das Konto kein Modul der Gruppe, fehlt die Gruppe.
5. Topbar-Test: Ohne ausgeliefertes `finanzen` fehlt `groups` bzw. ist leer, auch wenn `beitraege` die Gruppe meldet. Eine unbekannte Gruppen-ID erscheint nie und erzeugt eine Warnung im Log.
6. Gast-Test: Ein Gast mit Gast-Recht nur in einem Gruppenmodul bekommt die Gruppe nur mit dessen Seiten, wie bei `modules`.
7. `parseTopbar` (vitest) übernimmt gültige Gruppen. Seiten mit `javascript:`-URL oder unbekanntem Icon lässt es weg, eine Gruppe ohne gültige Seite ebenfalls. Fehlt `groups`, ergibt das `[]`.
8. Leiste (vitest): Das Raster zeigt die Kachel „Finanzen“/„Finances“ und keine Einzelkacheln ihrer Module. Mit `current="beitraege"` ist die Gruppenkachel `aria-current="page"`. Nach dem Laden wird `vos-topbar-groups` genau einmal mit `detail.groups` ausgelöst, und `element.groups` enthält dieselben Daten.
9. Menü (vitest): `<vos-nav group="finanzen">` zeigt die Gruppenseiten vor den eigenen Kindern. Das doppelte Kind fällt weg, sein `aria-current` wandert zur Gruppenseite. Das gilt auch, wenn das Ereignis vor dem Upgrade des Elements kam (Eigenschaft `groups`). Ohne `group` werden fremde Hosts weiter verworfen.
10. Menü (vitest): Ein Gruppenlink auf `http:` bei einer `https:`-Seite fällt weg. Ein Klick auf einen Gruppenlink eines anderen Hosts löst kein `vos-nav-navigate` aus.
11. `./scripts/browsercheck --flow sdk/group` ist grün in 360 px/Desktop, hell/dunkel: Kachel „Finanzen“ im Raster, Einzelkachel fehlt, Menü mit Gruppenseiten (Bar bzw. Rail, „Mehr“ bei mehr als 5), axe ohne Befund, keine CSP-Verletzung. `sdk/nav` bleibt grün.
12. `./scripts/check` ist grün. `sdk/topbar.md`, `sdk/nav.md` und `contracts/topbar.v1.json` beschreiben `groups`, das Ereignis und das Attribut `group`.

## Sicherheit & Datenschutz
- Es gibt keine neuen personenbezogenen Daten, nichts wird gespeichert, keine Migration, keine Löschfrist, kein Eintrag im Verarbeitungsverzeichnis.
- Gefiltert wird nur nach Modul-Sichtbarkeit. Ein Modul erfährt dadurch nichts über die Rechte des Kontos, nur Seitennamen und Adressen sichtbarer Module, die es heute über `modules` ohnehin sieht. Neu ist nur, dass die Gruppe zeigt, dass `finanzen` installiert ist; in `sdk/topbar.md` nennen.
- Das Menü bleibt keine Sicherheitsgrenze. Jede Seite prüft ihre Rechte im Modul selbst. Fremde Links kommen nur aus Daten des Kerns, die die Leiste geprüft hat (`safeUrl`), und werden mit `createElement`/`textContent` gebaut. Module sprechen nicht miteinander; CORS bleibt unverändert.

## Bedienung
Es gibt keinen Assistenten. Den Gruppennamen liefert der Kern auf de/en. Neue feste Texte der Leiste/des Menüs, falls nötig, über `web/topbar/src/locales` (de + en). Farben nur über `--md-sys-color-*`.

## Vorbild
Home Assistant: Add-ons erscheinen über `panel_*` im Manifest in der Seitenleiste, der Supervisor entscheidet über die Darstellung. Wir übernehmen: Das Modul meldet nur Seiten an, Gruppen und Anzeige legt der Kern fest.

## Später
Gruppen-Symbol statt Anfangsbuchstabe. Weitere Gruppen. Anzeige der Gruppe in *Verwaltung → Module*. „Finanzen einrichten“ (K-F2c).

## Nachtrag Runde 2 (UX-Review)
- **Raster:** Eine Gruppe erscheint nur als Kachel, wenn ihre Seiten für das Konto aus mindestens zwei Modulen kommen. Sonst behält das einzige Modul seine eigene Kachel. Die Antwort von `GET /api/v1/topbar` bleibt wie in AK 4 (die Gruppe steht mit den Seiten dieses Moduls drin), das Menü bekommt sie also weiter. AK 8 gilt für Gruppen mit mindestens zwei Modulen.
- **Menü:** Markiert kein Kind `aria-current`, markiert das Menü die Gruppenseite der aktuellen Adresse selbst (gleiche Origin, längster segmentweiser Pfadpräfix). Mit Gruppe heißt das `<nav>` wie die Gruppe. Ab 600 px steht der Name über der Rail, unter 600 px nicht.
- **Pflicht:** Wer `provides.group` meldet, baut `<vos-nav group>` ein (sdk/nav.md, Checkliste F9/B9/S7/EA7). Fehlt es, gibt die Leiste einmal ein `console.warn` aus (nur IDs).

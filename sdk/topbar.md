# Obere Leiste für Module (`topbar.v1`)

Kern und Module zeigen oben dieselbe Leiste: links das Modul-Raster („Apps“) und der Name der App, rechts Glocke, Chat und Postfach (sobald es dafür Zähler gibt) und der Profil-Knopf. Die Leiste ist ein Web Component, `<vos-topbar>`, und kommt als Skript vom Kern. Ein Modul kopiert nichts und braucht keinen Token.

## Einbinden

```html
<script src="https://verein.example/sdk/topbar.v1.js" defer></script>

<vos-topbar core="https://verein.example" current="imkerei" app-name="Imkerei"></vos-topbar>
```

- `https://verein.example` ist die Adresse des Kerns (`public_url`). Das Modul kennt sie ohnehin, sie ist der Aussteller (`iss`) der Anmeldung über OIDC.
- `current` ist die ID des Moduls aus dem Manifest. Die Kachel des Moduls ist im Raster markiert, und der Name der App neben dem Raster kommt aus dem Manifest, in der Sprache der Seite.
- Die Leiste setzt sich mit `position: sticky` oben an die Seite (64 px hoch). Der Inhalt des Moduls folgt darunter; ein Modul mit eigener fester Kopfzeile sollte diese weglassen. Nutzt das Modul das [Modul-Menü](nav.md), rückt die Leiste um `--vos-nav-inset-left` nach links und bleibt so über der Rail volle Breite. Den Ausgleich setzt die Leiste mit `!important` im eigenen Shadow DOM, er hält also auch gegen Resets wie Tailwinds Preflight; das Modul muss nichts tun und setzt den Rand von `vos-topbar` nicht selbst. Ebenso hält die Leiste `display`, `position`, `top`, `z-index` und ihre Höhe mit `!important` gegen Seiten-Resets; `hidden` am Element blendet sie trotzdem aus. Im Druck (`@media print`) ist die Leiste ausgeblendet; eine Druckansicht des Moduls muss sie nicht selbst verstecken.

Weitere Attribute, alle freiwillig:

| Attribut | Wirkung |
| --- | --- |
| `lang` | Sprache der Leiste (`de`, `en`). Ohne Attribut gilt `<html lang>`, sonst Deutsch. Ändert sich `<html lang>`, folgt die Leiste. |
| `area` | Nur für den Kern: `area="verwaltung"` setzt er in seinem Verwaltungsbereich (`/verwaltung/…`). Die Kachel „Verwaltung“ ist dann markiert und der App-Name heißt „Verwaltung“. Neben `current` wirkt das Attribut nicht; Module setzen es nicht. |
| `app-name` | Empfohlen. Name der App, solange die Leiste keine Daten hat (beim Laden, ohne Sitzung, bei einem Fehler). Ohne das Attribut bleibt der Titel dann leer; die technische ID aus `current` zeigt die Leiste nie. |

`v1` in der Adresse ist die Version des Vertrags. Eine inkompatible Änderung kommt als `topbar.v2.js` daneben; `topbar.v1.js` bleibt.

## Was die Leiste tut

- Beim Laden und wenn der Tab wieder sichtbar wird (höchstens einmal je Minute) holt sie `GET <kern>/api/v1/topbar` mit `fetch(…, {credentials: "include"})`. Modul-Host und Kern gehören zur selben Site, deshalb schickt der Browser das Sitzungs-Cookie des Kerns mit. Das Modul sieht dieses Cookie nie: Es ist ein Host-Cookie des Kerns und gilt nur für dessen Host.
- **Raster („Apps“):** zuerst „Verein“ (der Kern), direkt danach „Verwaltung“ (der Verwaltungsbereich des Kerns, nur für Konten mit einem Verwaltungsrecht), dann die Module, die das Konto sehen darf, nach Namen sortiert, jeweils mit dem Anfangsbuchstaben als Symbol. Eine **Menügruppe** aus `groups` (etwa „Finanzen“) erscheint als eine Kachel mit ihrem Namen in der Sprache der Leiste, an der Stelle ihres Namens in der Sortierung; sie führt zur ersten Seite der Gruppe. Module, die in der Gruppe Seiten haben, zeigt das Raster nicht mehr einzeln. Ist `current` eines dieser Module, ist die Gruppenkachel markiert. Eine Gruppe, deren Seiten für das Konto nur aus einem Modul kommen (etwa nur `beitraege`), zeigt das Raster nicht als Gruppe: Das Modul behält seine eigene Kachel, das [Modul-Menü](nav.md#menügruppe) bekommt die Gruppe trotzdem. Die Kachel „Finanzen“ bündelt also immer mehrere Finanzmodule. Wer `provides.group` meldet, muss `<vos-nav group>` einbauen ([Pflicht](nav.md#pflicht-für-module-einer-gruppe)); fehlt es auf der Seite des Moduls aus `current`, schreibt die Leiste nach dem Laden einmal einen Hinweis in die Entwicklerkonsole (`console.warn`, nur Modul- und Gruppen-ID). Unter den Apps steht, wenn `selfService` Einträge hat, die Überschrift **„Für mich“** mit den Seiten für alle Mitglieder als Kacheln, gebaut wie die Modulkacheln (Anfangsbuchstabe, Name in der Sprache der Leiste, Reihenfolge des Kerns); ist `current` das Modul einer dieser Seiten und hat es oben keine eigene Kachel, ist ihre Kachel markiert. Ohne Einträge gibt es keine Überschrift. Unter 600 px Breite öffnet es als Fläche von unten, sonst als Panel unter dem Knopf. Bedienung mit Tastatur: Enter oder Leertaste öffnet, Pfeiltasten wandern, Escape schließt.
- **Glocke, Chat, Postfach** erscheinen nur, wenn der Kern dafür einen Zähler liefert, mit Abzeichen (ab 100 „99+“). Ohne Zähler gibt es keinen Knopf. Der Knopf „Chat“ erscheint, sobald ein Chat-Modul installiert ist, das der Kern ausliefert und das Konto sehen darf ([Zähler melden](counters.md)).
- **Profil:** Die Leiste löst das abbrechbare Ereignis `vos-topbar-profile` aus. Bricht niemand es ab (`preventDefault()`), zeigt sie ein kleines Menü: Anzeigename, „Konto und Sicherheit“ und „Zum Schreibtisch“, beide im Kern. Der Kern selbst bricht es ab und öffnet sein Einstellungsmenü; er setzt dafür das Attribut `profile-settings`, und der Knopf heißt dann „Profil und Einstellungen“. Bei einem Gast (`account.guest`) enthält das Menü stattdessen „Mein Gastzugang“ (`<core>/gast/zugang`) und „Abmelden“ (`<core>/gast/abmelden`); abgemeldet wird erst mit einem Klick auf jener Seite des Kerns, nie über den Link allein.
- **Gäste:** Bei `account.guest` zeigt das Raster nur `modules`, ohne die Kacheln „Verein“ und „Verwaltung“ und ohne „Für mich“, und die Leiste zeigt keine Zähler.
- **Sprache des Kontos:** Hat die Person im Kern eine Sprache gewählt und weicht sie von der Sprache der Leiste ab (Attribut `lang`, sonst `<html lang>`), löst die Leiste nach dem Laden einmal das Ereignis `vos-topbar-language` aus (`bubbles`, `composed`, nicht abbrechbar, `detail: { language: "en" }`). Die Leiste selbst folgt weiter `lang` bzw. `<html lang>`. Ein Modul hört auf das Ereignis (am `document`), prüft den Code gegen die eigenen angebotenen Sprachen, lädt die Texte, stellt um und setzt `<html lang>` (bzw. `lang` der Leiste). Bietet es die Sprache nicht an, bleibt es bei seiner Sprache. Speichern muss es die Sprache nicht: Sie kommt bei jedem Laden der Leiste wieder.

  ```js
  document.addEventListener("vos-topbar-language", (e) => {
    const lng = e.detail.language;
    if (!["de", "en"].includes(lng)) return;
    i18n.changeLanguage(lng).then(() => { document.documentElement.lang = lng; });
  });
  ```
- **Menügruppen für das Modul-Menü:** Nach jedem erfolgreichen Laden löst die Leiste das Ereignis `vos-topbar-groups` aus (`bubbles`, `composed`, nicht abbrechbar, `detail: { groups }`, auch wenn die Liste leer ist). Dieselben Daten liegen in der lesbaren Eigenschaft `groups` am Element (vor dem ersten Laden und ohne Sitzung `[]`), damit ein später geladenes [Modul-Menü](nav.md) sie findet. `<vos-nav group="…">` liest beides selbst; ein Modul muss nichts tun.
- **Ohne Sitzung** (Antwort `401`) zeigt die Leiste nur den Namen der App und den Link „Anmelden“ zum Kern.
- **Bei einem Netz- oder Serverfehler** zeigt sie den Namen der App, den Hinweis „Verbindung gestört“ mit dem Knopf „Neu laden“ (lädt die Leiste erneut) und einen Profil-Knopf mit den beiden Links in den Kern. „Anmelden“ erscheint dann nicht, denn die Sitzung besteht vermutlich noch. Scheitert nur ein späteres Auffrischen, bleibt die bisherige Anzeige.
- Während des Ladens hält die Leiste den Platz für Raster und Profil frei, damit nichts springt. Sie wirft nie und hält die Seite nicht auf.
- Alle Symbol-Knöpfe haben einen Tooltip (`title`) mit ihrem Namen. Auf schmalen Bildschirmen ist die Fläche des Rasters modal: Tab bleibt in den Kacheln.
- Farben kommen aus den Material-3-Variablen `--md-sys-color-*`, wenn die Seite sie setzt; sonst nimmt die Leiste die Standardfarben von VereinOS (hell und dunkel nach `prefers-color-scheme`). Die Leiste hat ein eigenes Shadow DOM, ihr CSS stört das Modul nicht und umgekehrt.

## Content Security Policy

Setzt das Modul **keine** eigene CSP, erlaubt der Ingress Skript und Abruf vom Kern bereits ([docs/ingress.md](../docs/ingress.md#antwort-an-den-browser)):

```
default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example; frame-ancestors 'none'
```

Setzt das Modul eine **eigene** CSP, bleibt sie stehen (neben der Obergrenze des Kerns, [CSP der Modul-Seiten](../docs/ingress.md#csp-der-modul-seiten)). Dann muss sie die Kern-Origin selbst in `script-src` und `connect-src` erlauben. Die Leiste braucht kein `'unsafe-inline'`: Ihre Stile kommen als Constructable Stylesheet ins Shadow DOM.

## Die Schnittstelle `GET /api/v1/topbar`

Schema: [contracts/topbar.v1.json](contracts/topbar.v1.json).

```json
{
  "account": { "displayName": "Erika Mustermann", "language": "en" },
  "coreUrl": "https://verein.example",
  "modules": [
    { "id": "imkerei", "name": { "de": "Imkerei", "en": "Beekeeping" }, "url": "https://imkerei-k7m2qx9a.verein.example/" }
  ],
  "groups": [
    {
      "id": "finanzen",
      "name": { "de": "Finanzen", "en": "Finances" },
      "url": "https://finanzen-x3k9p2qa.verein.example/",
      "pages": [
        { "module": "finanzen", "label": { "de": "Kassenbuch", "en": "Cash book" }, "icon": "list", "url": "https://finanzen-x3k9p2qa.verein.example/" },
        { "module": "beitraege", "label": { "de": "Beiträge", "en": "Fees" }, "icon": "people", "url": "https://beitraege-m4t7w2zc.verein.example/" }
      ]
    }
  ],
  "selfService": [
    { "module": "spenden", "name": { "de": "Meine Spenden", "en": "My donations" }, "url": "https://spenden-q8r2m5vx.verein.example/mine" }
  ],
  "admin": { "url": "https://verein.example/verwaltung" },
  "counters": {}
}
```

- `account.language` (additiv, ältere Leisten ignorieren das Feld): die Sprache, die die Person im Kern gewählt hat, ein Code aus der Liste in `web/ui/src/lib/languages.ts` (`de`, `en`, …, `zh-Hans`). Hat sie keine gewählt, fehlt das Feld.
- `account.guest` (additiv, ältere Leisten ignorieren das Feld): `true` nur bei einem Gastkonto ([Konzept](../docs/konzept-gastkonten.md)); sonst fehlt das Feld. Ein Gast bekommt dazu nur die Module, in denen er ein wirksames Gast-Recht hat, keine Zähler und nie `admin`. Ob eine angemeldete Person ein Gast ist, erfährt ein Modul verbindlich aus dem Claim `vos_guest` ([Anmeldung](../docs/module-anmeldung.md#gäste-vos_guest)), nicht aus der Leiste.
- Ohne gültige Sitzung des Kerns `401`. Ein bestimmtes Recht ist nicht nötig. Die Antwort trägt `Cache-Control: no-store`.
- `modules`: die Module, deren Oberfläche der Kern seit dem Start ausliefert (Ingress-Eintrag und Adresse). Sichtbar ist ein Modul, wenn das Konto mindestens ein Recht aus `provides.rights` des Manifests hat (`admin` hat alle); ein Modul ohne `provides.rights` sehen alle angemeldeten Konten außer Gästen. Ein Gast sieht nur Module mit einem wirksamen Gast-Recht (bestätigte `provides.guest_rights` und ein Gastgeber mit einem anderen Recht des Moduls).
- `groups` (additiv, ältere Leisten ignorieren das Feld und zeigen die Module weiter einzeln): die Menügruppen des Kerns. Ein Modul meldet Seiten unter `provides.group` im Manifest an (Gruppen-ID, je Seite `path` unterhalb seiner Adresse, `label` in `de` und `en`, optional `icon` aus den Symbolen des [Modul-Menüs](nav.md#symbole), `order`; höchstens 6 Seiten, Pfade je Modul eindeutig, ohne `//` und ohne `..`-Segment; `vos module validate` prüft das). Welche Gruppen es gibt, legt der Kern fest; bisher nur `finanzen` („Finanzen“/„Finances“) mit dem Anker-Modul `finanzen`. Eine unbekannte Gruppen-ID ignoriert der Kern mit einer Warnung im Log; ein installiertes Manifest mit ungültigem `provides.group` bleibt gültig, der Kern lässt nur die Gruppe weg (Warnung mit `provides.group`). Eine Gruppe steht in der Antwort nur, wenn der Kern ihr Anker-Modul ausliefert und das Konto mindestens ein Modul der Gruppe sieht; sonst fehlt sie, und ohne Gruppe ist `groups` leer. Sichtbar sind die Seiten der Module aus `modules`, die zur Gruppe gehören, nach derselben Regel wie `modules` (auch für Gäste); Rechte einzelner Seiten prüft der Kern nicht. Reihenfolge: zuerst das Anker-Modul, dann die übrigen Module nach Namen, innerhalb eines Moduls nach `order`, bei Gleichstand wie im Manifest. `url` einer Seite ist die Origin des Modul-Hosts plus `path`, `url` der Gruppe die erste Seite. `modules` bleibt unverändert.
- `selfService` (additiv, ältere Leisten ignorieren das Feld): die Seiten für alle Mitglieder, die Module unter `provides.self_service` anmelden (höchstens eine je Modul, [Pflicht-Endpunkte](pflicht-endpunkte.md#selbstbedienung-optional)). Je Eintrag `module`, `name` (`de`, `en`) und `url` = Origin des Modul-Hosts plus `path`, sortiert nach dem Namen des Moduls. Nur Module, deren Oberfläche der Kern ausliefert. Die Liste ist leer für Gäste und für Konten ohne Mitglied, auch wenn das Konto das Modul in `modules` sieht; ein Konto mit Mitglied bekommt sie ohne jedes Recht und unabhängig vom Status des Mitglieds (`access.SelfServiceVisible`). Kann der Kern das Mitglied nicht prüfen, bleibt die Liste leer, der Rest der Antwort kommt trotzdem. Ein Eintrag ist nur ein Link: Er gewährt kein Recht, die Seite prüft das Mitglied selbst. `modules` und `groups` bleiben unverändert. Die Leiste verwirft einen Eintrag ohne absolute `http(s)`-URL oder ohne Namen in `de` oder `en`.
- `admin` (seit dem Verwaltungsbereich, additiv): `{"url": "<public_url>/verwaltung"}`, nur wenn das Konto mindestens ein Verwaltungsrecht des Kerns hat (eines der Kern-Rechte `core.members.*`, `core.accounts.*`, `core.roles.*`, `core.club.write`, `core.system.read`, `core.inbox.manage` …, `access.AdminRights`; `admin` hat alle) oder `core.members.read` nur für einzelne Abteilungen (`access.ScopedAdminRights`, eine Abteilungsleitung). Modul-Rechte zählen nicht. Sonst fehlt das Feld. Welche Rechte das Konto hat, steht nicht in der Antwort. Die Leiste zeigt dafür die Kachel „Verwaltung“; eine URL, die nicht absolut `http(s)` ist, verwirft sie wie bei Modulen. Ältere Leisten ignorieren das Feld.
- `counters`: Schlüssel `notifications`, `inbox`, `chat`, je `{"unread": <Anzahl>, "url": "<Ziel>"}`. Ein Schlüssel fehlt, wenn es keinen Zähler gibt, er fehlschlägt oder länger als 300 ms braucht. Unbekannte Schlüssel ignoriert die Leiste.
  `notifications` liefert der Kern selbst: die ungelesenen [Benachrichtigungen](../docs/benachrichtigungen.md) des Kontos, `url` ist `<public_url>/benachrichtigungen`. `inbox` liefert der Kern ebenso: die ungeöffneten Dokumente im [Postfach](../docs/postfach.md) des Mitglieds, `url` ist `<public_url>/postfach`. `chat` kommt aus [`counter.v1`](counters.md): Das Chat-Modul meldet dem Kern je Konto die Summe der ungelesenen Nachrichten (ohne stummgeschaltete Gespräche), der Kern speichert sie und liefert `{"unread": <Summe oder 0>, "url": "<Adresse des Moduls>"}`, sobald ein Modul mit `provides.counters: ["chat"]` registriert ist, der Ingress es ausliefert und das Konto es sehen darf; sonst fehlt der Schlüssel. Module senden Benachrichtigungen über [`POST /api/v1/module/notifications`](notifications.md), nicht über die Leiste.
- **CORS** gilt nur für diesen Endpunkt und nur für die Origins der ausgelieferten Modul-Hosts (Schema, Host und Port, exakter Vergleich): `Access-Control-Allow-Origin: <Modul-Origin>`, `Access-Control-Allow-Credentials: true`, `Vary: Origin`. Eine Vorabanfrage (`OPTIONS`) ist nur für `GET` ohne zusätzliche Header erlaubt, also auch ohne `Authorization`. Der Kern gibt den `Origin`-Header genau so zurück, wie der Browser ihn geschickt hat, und nur, wenn er Zeichen für Zeichen einer Modul-Origin entspricht (so, wie Browser sie senden: klein geschrieben, ohne Standard-Port, ohne Punkt am Ende). Alle anderen Origins und Schreibweisen, `null` eingeschlossen, bekommen keine CORS-Header; alle anderen Kern-APIs nie.
- Keine Anfrage aus einem Modul verlängert die Kern-Sitzung: weder der Abruf der Leiste noch einfache Anfragen wie `fetch` im Modus `no-cors`, ein `<img>` oder ein Sprung zu `/oidc/authorize`. Der Kern erkennt sie am Header `Sec-Fetch-Site` (`same-site`, `cross-site`); in älteren Browsern ohne diesen Header an einem fremden `Origin`. Schickt ein solcher alter Browser weder `Sec-Fetch-Site` noch `Origin` (etwa bei einem `<img>` oder einem einfachen `GET` im Modus `no-cors`), kann der Kern die Anfrage nicht zuordnen und zählt sie weiter als Aktivität; aktuelle Browser senden `Sec-Fetch-Site` immer. Als Aktivität zählen nur Aufrufe der Kern-Oberfläche selbst (`same-origin`), Aufrufe, die die Person selbst auslöst (`none`, etwa über Adresszeile oder Lesezeichen), und die CLI. Die Sitzung bleibt dabei gültig, solange sie nicht abgelaufen ist: Die Leiste wird weiter angezeigt.

## Datenschutz und Sicherheit

Jedes Modul, also auch ein kompromittiertes, kann über die Leiste für das angemeldete Konto lesen: den Anzeigenamen (den es über OIDC ohnehin bekommt), die gewählte Sprache, Namen und Adressen der Module, die das Konto sehen darf, die Zähler und, über das Feld `admin`, ob das Konto die Verwaltung sehen darf, also überhaupt ein Verwaltungsrecht hat, und über `account.guest`, ob es ein Gast ist (das erfährt es auch über `vos_guest`). Welche Rechte das sind, erfährt es nicht. Keine E-Mail-Adresse, keine Konto-ID, keine Rechte. Das ist bewusst so in Kauf genommen. Über `groups` sieht es zusätzlich Namen und Adressen der Gruppenseiten der Module, die das Konto ohnehin in `modules` sieht, und an der Gruppe selbst, dass das Anker-Modul (`finanzen`) installiert ist und ausgeliefert wird, auch wenn das Konto es nicht sieht. Über `selfService` erfährt jedes Mitglied mit Konto (und damit jedes Modul, das es öffnet), welche ausgelieferten Module eine Seite für alle Mitglieder anmelden, mit Name und Adresse dieser Seite, auch wenn das Konto das Modul sonst nicht sieht; dass das Konto ein Mitglied hat, folgt aus einem nicht leeren `selfService`. Mehr nicht: kein Recht, kein Mitgliedsstatus, keine Mitgliedsnummer. Die Module selbst erfahren über den Kern nicht, wer den Link sieht. Die eigenen Rechte liest nur die Oberfläche des Kerns (`GET /api/v1/me/rights`, ohne CORS-Header, für Module also nicht lesbar). Schreiben kann ein Modul über diesen Weg nichts: Der Endpunkt liest nur, und die schreibenden APIs des Kerns prüfen weiter die Origin.

Der Kern speichert dafür nichts Neues und protokolliert keine Abrufe; die Zahl hinter `chat` liegt als Meldung des Moduls im Kern ([Verarbeitungsverzeichnis](../docs/datenschutz/zaehler.md)).

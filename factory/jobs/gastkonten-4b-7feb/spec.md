# Gäste 4b: Gäste im Modul (wirksame Gast-Rechte, OIDC, Leiste, Weiterleitung)

## Ziel
Ein Gast, den Erika eingeladen hat, landet heute auf der Warteseite `/gast/start`, und jedes Modul lehnt ihn mit `guest_not_allowed` ab, auch wenn das Modul (ab 4a) `guest_rights` hat und die Administration sie bestätigt hat. Danach berechnet der Kern die wirksamen Gast-Rechte, stellt Gästen dafür OIDC-Codes mit `vos_guest: true` aus, zeigt ihnen in der Leiste nur diese Module und das Menü „Mein Gastzugang“/„Abmelden“ und leitet sie von der Warteseite direkt ins Modul. Konzept: `docs/konzept-gastkonten.md` Abschnitte 5, 7, 12, E3.

## Umfang
- **`core/internal/access`:** Typ `Module{ID string; Rights, GuestRights []string}`. `ModuleVisible(ctx, v, accountID, m Module)` ersetzt die heutige Signatur. Neu `GuestRights(ctx, v, accountID, m Module) ([]string, error)`: wirksame Gast-Rechte, sortiert, nie `nil`. Ein Recht `r` wirkt nur, wenn alle Bedingungen gelten (E3):
  (a) Das Konto ist ein aktiver Gast.
  (b) `r` steht in `m.GuestRights` (bestätigt = gespeichertes Client-Manifest, wie 4a), in `m.Rights` und beginnt mit `m.ID + "."`. Als Abwehr in der Tiefe wird ein Recht mit `core.` oder fremdem Präfix immer verworfen.
  (c) Ein aktiver Gastgeber nach `ModuleViewer.GuestHosts` hält vereinsweit (`HasRight`) ein Recht aus `m.Rights \ m.GuestRights`.
  Bei Gästen gilt: `ModuleVisible` ⇔ `GuestRights` nicht leer. Für Nicht-Gäste bleibt alles wie heute; `GuestRights` liefert dort `[]`.
- **`ModuleViewer` bekommt `GuestHosts(ctx, guestID) ([]string, error)`** (`roles.Service`): Konto-IDs der Gastgeber über `helper_relations`, mit Gast `kind='guest'` und `disabled_at IS NULL` sowie Gastgeber-Konto `kind='regular'` und `disabled_at IS NULL`; dieselbe Regel wie `helperdir.pairs`. Fehler gibt es nur als Fehler, nie als leere Liste mit „ok“.
- **Aufrufer:** `topbar` und `oidc` übergeben `GuestRights` aus dem gespeicherten Manifest (`ingress.Module` bekommt `GuestRights` aus `oidc.ClientManifests`, `topbar.Module` ebenso). `tiles`, `calendar`, `counters` und `notify` übergeben bewusst keine `GuestRights`, denn Gäste haben keinen Schreibtisch, keinen Kalender und keine Glocke. Für Gäste bleiben sie damit `false`; das steht als Kommentar an der jeweiligen Stelle.
- **OIDC** (`core/internal/oidc`):
  - `authorize`: Ein Gast mit `ModuleVisible` bekommt einen Code für sein Gast-Konto. `auth_time` ist der Anmeldezeitpunkt der Geräte-Sitzung, auch bei `prompt=none`. Ohne wirksames Recht oder bei einem Fehler bleibt es bei der Fehlerseite `guest_not_allowed` (403, keine Weiterleitung).
  - `userClaims` (Token und UserInfo) prüft bei Gästen erneut: `vos_rights` = `GuestRights`, `vos_guest: true`. Ist die Liste leer, verhält es sich wie ein gesperrtes Konto (`invalid_grant` bzw. 401).
  - Mitglieder bekommen kein `vos_guest`; das Feld ist `omitempty`.
  - `claims_supported` nennt `vos_guest`, ebenso in `vos-testcore`.
- **SDK:**
  - `sdk/vosauth`: Feld `Guest bool` (`vos_guest`) in den Claims; `vosauthtest` kann Gäste ausstellen.
  - `docs/module-anmeldung.md` und `sdk/kern-erreichen.md` beschreiben den Claim. Regel: Ein Modul gibt einem Gast nur über Objektfreigaben Zugriff und prüft dabei `vos_guest`.
  - `docs/datenschutz/anmeldung.md` nennt `vos_guest` als übermitteltes Datum.
- **Leiste:**
  - `topbar.v1` bekommt additiv `account.guest` (boolean, nur `true` bei Gästen; sonst fehlt das Feld), dazu Schema, `sdk/topbar.md` und Tests.
  - `web/topbar` blendet bei `guest` die Kacheln „Verein“ und „Verwaltung“ und die Zähler aus; das Raster zeigt nur `modules`.
  - Das Profilmenü enthält bei Gästen statt „Konto und Sicherheit“/„Zum Schreibtisch“ die Einträge „Mein Gastzugang“ (`<core>/gast/zugang`) und „Abmelden“ (`<core>/gast/abmelden`).
  - Neue Texte in allen Locales von `web/topbar` (de, en übersetzt; übrige Sprachen nach dem bisherigen Verfahren des Pakets).
- **Kern-Oberfläche** (`web/app`):
  - Neue Seite `/gast/abmelden` im `GuestLayout` mit Knopf „Abmelden“ (`SignOutButton`). Abmelden läuft nur über einen Klick auf derselben Herkunft, nie per `GET`.
  - Warteseite `guest-start.tsx` lädt `GET /api/v1/topbar`. Bei einem Modul leitet sie mit `location.replace` dorthin weiter. Bei mehreren leitet sie zum zuletzt gewählten weiter, wenn es noch in der Liste steht, sonst zeigt sie eine Liste „Deine Apps“ zur Wahl. Bei keinem Modul oder einem Fehler bleibt die heutige Warteseite.
  - **Annahme „zuletzt genutzt“:** Die Wahl steht nur in `localStorage` je Konto-ID (wie `saveChoice`); der Kern speichert dafür nichts.
  - Ziel-URLs werden nur aus der Topbar-Antwort übernommen und nur als `http(s)` (wie `safeUrl`).
  - `/gast/zugang` zeigt „Deine Apps“ mit denselben Links. Damit hat der Gast im Kern seine Modulliste ohne Kern-Leiste.

## Nicht im Umfang
- Imkerei-Umstellung und Durchsetzung von `imkerei.helfen` (Job 5), Nachbau von `/api/v1/module/helpers` in `vos-testcore` (Job 5).
- Pflege und Inaktivität (Job 6).
- Rechte mit Geltungsbereich (VS T4).
- Serverseitiges „zuletzt genutzt“.
- Gäste in Kalender, Schreibtisch, Benachrichtigungen, Chat und MCP.

## Akzeptanzkriterien
1. `access` (tabellengetrieben, Fake-Viewer): Gast mit Gastgeber, der ein Nicht-Gast-Recht hat → `GuestRights = guest_rights`, sichtbar.
   - Kein `GuestHosts`-Ergebnis, Gastgeber nur mit Gast-Recht, leere `guest_rights` oder Gast-Recht nicht in `Rights` → `[]`, unsichtbar.
   - Fremdes Präfix oder `core.*` in `GuestRights` → verworfen.
   - Ein Fehler aus `Guest`, `GuestHosts` oder `HasRight` → Fehler und `false`.
   - Ein Mitglied verhält sich unverändert, die bestehenden Tests bleiben grün.
2. `roles.GuestHosts` (echte DB): ein gesperrtes Gastgeber-Konto, ein gesperrter Gast, ein Mitglied als Helfer (kein Gast) oder eine fehlende Beziehung führen zu keinem Gastgeber. Ein Gast mit zwei Gastgebern liefert beide.
3. `tiles`, `calendar`, `counters`, `notify`: Ein Gast sieht ein Modul mit bestätigten `guest_rights` und berechtigtem Gastgeber trotzdem nicht (je Stelle ein Test).
4. OIDC `authorize`:
   - Ein Gast mit wirksamem Recht bekommt einen Code, auch bei `prompt=none`.
   - Ein Gast ohne wirksames Recht, in einem Modul ohne `guest_rights` oder bei einem Fehler im Rechte-Dienst bekommt `403 guest_not_allowed` ohne `Location`.
   - Gelten `guest_rights` nur im Katalog (Update ohne Zustimmung, nicht im gespeicherten Manifest), gibt es ebenfalls `403`.
5. OIDC Token/UserInfo: Die Claims eines Gasts sind `vos_rights` = genau die wirksamen Gast-Rechte und `vos_guest: true`. Entzieht man dem Gastgeber zwischen Code und Token das Modulrecht, folgt `invalid_grant`; danach liefert UserInfo 401. Bei Mitgliedern fehlt `vos_guest`. Die Discovery nennt `vos_guest`.
6. Kein Kern-Recht für Gäste: Test, dass ein Gast mit wirksamen Gast-Rechten bei `HasRight` für jedes `access.CoreRights()` und bei `AdminRights` `false` erhält und dass `/api/v1/topbar` kein `admin` liefert.
7. `topbar`:
   - Ein Gast bekommt `account.guest: true`, nur Module mit wirksamem Gast-Recht und keine Zähler.
   - Die Antwort besteht die Prüfung gegen `topbar.v1`.
   - Bei Mitgliedern fehlt `guest`.
8. `web/topbar` (vitest): Mit `guest` fehlen die Kacheln „Verein“ und „Verwaltung“, und das Profilmenü enthält genau „Mein Gastzugang“ und „Abmelden“ mit Links in den Kern. Ohne `guest` bleibt alles unverändert. Für die neuen Schlüssel gibt es eine Locale-Prüfung.
9. `web/app` (vitest):
   - Warteseite mit einem Modul → `location.replace(url)`.
   - Mehrere Module mit gespeicherter Wahl → dorthin. Ohne gespeicherte Wahl → Liste; ein Klick speichert die Wahl.
   - Kein Modul oder Fehler → bisherige Warteseite.
   - URLs mit `javascript:` werden nicht befolgt.
   - `/gast/abmelden` meldet erst nach dem Klick ab.
   - Die Gast-Freigabeliste im Mock enthält zusätzlich nur `GET /api/v1/topbar`.
10. Browserprüfung `core/gaeste-modul`: Admin bestätigt ein Testmodul mit `guest_rights`, Gast meldet sich an → landet im Modul, Leiste ohne „Verein“, Menü „Mein Gastzugang“ führt zurück; 360 px/Desktop, hell/dunkel, axe ohne neue Befunde.
11. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- **Fail-closed:** Jeder Fehler in `Guest`, `GuestHosts` oder `HasRight` führt dazu, dass der Gast das Modul nicht sieht und keinen Code oder Token erhält. Ein ungültiges gespeichertes `guest_rights` zählt als leer (4a).
- **Gäste erhalten nie Kern-Rechte, Rollen oder `admin`:**
  - `GuestRights` liefert nur Rechte mit dem Präfix des Moduls.
  - Die Gast-Sperre in `loadSession` bleibt; `GuestIdentifier` gilt weiter nur für die Freigabeliste.
  - Die Rechte werden bei jedem Abruf berechnet und nie gespeichert.
- **Gastgeber `admin`:** Er hält implizit jedes Modulrecht und ist damit in jedem Modul mit `guest_rights` Gastgeber (wie 4a); das steht in `docs/datenschutz/gaeste.md`.
- **Module setzen Gast-Rechte selbst durch:** Zugriff nur über Objektfreigaben eines Mitglieds (Doku SDK).
- **Neues Datum an Module:** `vos_guest` (Art des Kontos), steht in `docs/datenschutz/anmeldung.md` und `records`. „Zuletzt genutzt“ bleibt nur im Browser des Gasts.
- **Logs:** nur Modul, Ergebnis und Fehlerart, nie Konto-IDs oder Namen.

## Bedienung
- Kein neuer Assistent. Die Warteseite zeigt „Deine Apps“ als Liste von Links (48 px Ziele) und leitet sonst ohne Zwischenschritt weiter.
- `/gast/abmelden` hat Überschrift, Satz und Knopf „Abmelden“ sowie den Link „Zurück zu Mein Gastzugang“.
- Material-3-Tokens, alle Texte über i18n (de, en), 360 px zuerst.

## Vorbild
- YunoHost (Gruppe „visitors“ je App): Sichtbar ist nur, was die Administration für die App freigegeben hat. Die Leiste zeigt genau diese Apps.
- Home Assistant: Für „non-admin users“ werden Seiten ausgeblendet, statt nur deaktiviert zu sein.

## Später
- Serverseitig „zuletzt genutzt“, falls Gäste mehrere Geräte nutzen.
- Passkey-Erinnerung auch in „Mein Gastzugang“: Bei sofortiger Weiterleitung sieht der Gast die Karte auf der Warteseite nicht mehr.
- Imkerei (Job 5), Pflege (Job 6).

# Seitenleiste einklappen (nur Symbole)

## Ziel
Wer VereinOS ab 600 px Breite nutzt, sieht links die Seitenleiste (M3-Navigationsleiste, 96 px breit, Symbol mit Beschriftung darunter). Auf Tablets und kleinen Laptops kostet sie Platz. Danach lässt sich die Beschriftung ausblenden: Die Leiste zeigt nur noch Symbole und wird schmaler. Die Wahl gilt pro Gerät, ist mit einem Knopf in der Leiste schnell umgestellt und steht auch in den persönlichen Einstellungen (Profilmenü).

## Umfang
Befund: Die persönlichen Einstellungen (`web/app/src/components/settings-menu.tsx`) sind ein Menü oben rechts und haben keine eigene linke Liste. Mit „linke Seitenliste“ ist die Navigationsleiste `web/app/src/components/navigation.tsx` gemeint. Diese eine Komponente zeigt sowohl den Mitgliederbereich (`MEMBER_DESTINATIONS`) als auch die Verwaltung (`ADMIN_DESTINATIONS`). Dadurch gilt die Änderung ohne Mehraufwand für beide Bereiche. Eine zweite Umsetzung gibt es nicht.

- `web/app/src/lib/settings.ts`: `Settings` bekommt das Feld `rail: 'labels' | 'icons'` (Standard `'labels'`, also ausgeklappt). `loadSettings` prüft den Wert, unbekannte oder fehlende Werte ergeben `'labels'`. Gespeichert wird im vorhandenen Schlüssel `vereinos.settings`, kein neuer Schlüssel.
- `web/app/src/components/navigation.tsx`, nur ab `medium` (≥ 600 px):
  - Knopf am unteren Ende der Leiste (`mt-auto`), Symbole `PanelLeftClose`/`PanelLeftOpen` aus lucide-react.
  - Natives `<button>` mit `aria-expanded` (true = Beschriftung sichtbar) und `aria-controls` auf die `<ul>`.
  - Gleichbleibender zugänglicher Name über `aria-label` (`nav.rail.toggle`). Dazu ein `title` mit der Handlung (`nav.rail.collapse` / `nav.rail.expand`).
  - Fokus bleibt nach dem Umschalten auf dem Knopf.
  - Unter 600 px gibt es den Knopf nicht (`max-medium:hidden`), die untere Leiste bleibt unverändert.
- Eingeklappt:
  - Leiste 80 px breit (`medium:w-20`, M3-Leiste ohne Beschriftung), sonst wie bisher `medium:w-24`.
  - `<main>` passt den linken Abstand an (`medium:pl-26` statt `medium:pl-30`). Die Klassen wählt `app-shell.tsx` nach `settings.rail`.
  - Die Beschriftung bleibt als `sr-only` im DOM, damit der zugängliche Name des Links gleich bleibt. Bestehende Tests und E2E-Abläufe, die Links über `getByRole('link', { name })` finden, laufen dadurch weiter.
  - Jeder Link bekommt `title` mit der Beschriftung, damit sie beim Überfahren mit der Maus erscheint. Ein eigenes Tooltip-Bauteil wird nicht gebaut.
  - Der Übergang der Breite läuft nur mit `motion-safe:`.
- `settings-menu.tsx`: neue Gruppe „Seitenleiste“ (Fieldset mit zwei Radiobuttons „Mit Beschriftung“ / „Nur Symbole“, Aufbau wie beim Farbschema). Unter 600 px ausgeblendet, weil sie dort nichts bewirkt.
- i18n in `web/app/src/locales/de.json` und `en.json`: `nav.rail.toggle` („Beschriftung der Seitenleiste“ / „Side navigation labels“), `nav.rail.collapse` („Beschriftung ausblenden“ / „Hide labels“), `nav.rail.expand` („Beschriftung einblenden“ / „Show labels“), `settings.rail.label` („Seitenleiste“ / „Side navigation“), `settings.rail.labels` („Mit Beschriftung“ / „With labels“), `settings.rail.icons` („Nur Symbole“ / „Icons only“).
- Tests:
  - `lib/settings.test.ts`: Standardwert, Speichern und Laden, ungültige Werte.
  - `components/navigation.test.tsx`: Komponententest für Knopf, Zustand, Namen und Gleichlauf mit dem Profilmenü.
  - `vocabulary.test.ts`: Die de-Texte heißen „Seitenleiste“, nicht „Sidebar“, „Rail“ oder „Navigationsschiene“.
  - Neuer E2E-Ablauf `web/e2e/flows/core/seitenleiste.spec.ts`.

## Nicht im Umfang
- Die Leiste des Web-Bauteils in `web/topbar` (`vos-nav` auf Modulseiten): eigene Umsetzung mit eigener Breite (`NAV_RAIL_WIDTH`).
- Ein gemeinsames Tooltip-Bauteil: kommt aus Job `knoepfe-kurzhilfe-78a9`.
- Kern- und Modulcode, Speicherung am Zugang auf dem Server, Migration.
- Ausklappbare Beschreibungen (`ExpandableText`, Job `beschreibungen-einklappen-e9ff`, läuft parallel in anderen Dateien).

## Akzeptanzkriterien
1. Frischer Browser bei 1280 px: Die Leiste zeigt Symbole mit Beschriftung, der Knopf hat `aria-expanded="true"`.
2. Ein Klick auf den Knopf, ebenso Enter oder Leertaste mit Fokus darauf: Die Beschriftungen sind nicht mehr sichtbar, die Leiste ist 80 px breit, `aria-expanded="false"`, der Fokus bleibt auf dem Knopf.
3. Eingeklappt hat jeder Link weiter seinen zugänglichen Namen (z. B. `getByRole('link', { name: 'Kalender' })` findet ihn) und ein `title` mit der Beschriftung. `aria-current` bleibt wie bisher.
4. Nach dem Neuladen der Seite bleibt der Zustand erhalten (`vereinos.settings` enthält `"rail":"icons"`). Das gilt auch nach Abmelden und erneutem Anmelden.
5. Im Profilmenü schaltet „Nur Symbole“ bzw. „Mit Beschriftung“ dieselbe Einstellung. Knopf und Radiobuttons zeigen immer denselben Zustand (Komponententest).
6. Die Verwaltung (`/verwaltung`) verhält sich gleich, weil es dieselbe Komponente ist (Komponententest mit `RIGHTS_ADMIN`).
7. Bei 360 px: kein Knopf, keine Gruppe „Seitenleiste“ im Profilmenü, die untere Leiste ist unverändert, auch wenn `rail: 'icons'` gespeichert ist. Bestehende Tests in `navigation.test.tsx` bleiben grün.
8. Ungültiger gespeicherter Wert (z. B. `"rail":"x"`) ergibt `'labels'` (Test in `settings.test.ts`).
9. E2E `seitenleiste.spec.ts` läuft in allen vier Projekten (mobil/desktop × hell/dunkel) ohne Befund von `vos.check`: Auf dem Desktop einklappen, `vos.check`, neu laden, prüfen, über das Profilmenü wieder ausklappen, `vos.check`. Mobil prüft der Ablauf nur, dass der Knopf fehlt.
10. Keine festen Farben (`no-fixed-colors.test.ts`). de und en haben dieselben Schlüssel (`i18n.test.tsx`). `./scripts/check` und `./scripts/browsercheck --core` sind grün.

## Sicherheit & Datenschutz
- Gespeichert wird nur eine Darstellungs-Einstellung im `localStorage` des Geräts, im selben Objekt wie Farbschema und Sprache. Das ist kein personenbezogenes Datum, es geht nicht an den Server und erscheint nicht in Logs.
- Zweck: Darstellung der Navigation auf diesem Gerät.
- Löschen: Der Wert bleibt beim Abmelden bewusst erhalten, wie Farbschema und Sprache. Er verschwindet, wenn die Websitedaten im Browser gelöscht werden. Ist `localStorage` gesperrt, gilt die Wahl nur für den aktuellen Besuch (vorhandenes Verhalten von `saveSettings`).
- Keine Rechte betroffen: Die Leiste zeigt weiter nur die erlaubten Ziele (`allowedDestinations`), keine Modulgrenze wird berührt.

## Bedienung
Es gibt keinen Assistenten, nur einen Knopf und eine Einstellung. Alle Texte laufen über i18n (de + en). Farben kommen aus Material-3-Tokens (`text-on-surface-variant`, Hover `bg-on-surface/8`, Fokusring wie bei `navItemClass`). Die Klickfläche ist mindestens 48 × 48 px.

## Vorbild
Material 3 „Navigation rail“ (eingeklappt nur Symbole, 80 dp). Home Assistant: Die Seitenleiste lässt sich per Knopf auf Symbole verkleinern, der Zustand gilt pro Browser. Übernommen werden Knopf in der Leiste, Speicherung pro Gerät und die Beschriftung als Hinweis beim Überfahren.

## Später
- Den `title` durch das gemeinsame Tooltip-Bauteil aus `knoepfe-kurzhilfe-78a9` ersetzen, sobald es gemergt ist. So erscheint die Kurzhilfe auch bei Tastaturfokus und Berührung.
- Gleiches Verhalten für `vos-nav` in `web/topbar` (Modulseiten), wenn möglich mit derselben Einstellung.

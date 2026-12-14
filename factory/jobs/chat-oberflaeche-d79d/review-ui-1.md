# UI-Review Runde 1

Geprüft: `web/chat` (neues Paket `@vereinos/chat`) sowie die Server-Hülle `modules/chat/internal/webui` (Cache-/Content-Type-Regeln für die Oberfläche). `web/ui` selbst ist im Diff unverändert.

## Befunde
1. [niedrig] `web/chat/src/components/menu.tsx` – Das Menü (⋮) verwendet `role="menu"`/`role="menuitem"`, unterstützt aber nur „Escape“ und „Tab“ zum Schließen, keine Pfeiltasten-Navigation zwischen Einträgen (WAI-ARIA-Menu-Pattern). Mit heute genau einem Eintrag (Abmelden) unkritisch, sollte aber nachgezogen werden, sobald ein zweiter Eintrag (z. B. aus Teil 2b) dazukommt → Pfeiltasten-Navigation ergänzen oder bei weiterhin nur einem Eintrag auf ein einfaches `aria-haspopup="true"`-Muster ohne Menu-Rolle wechseln.
2. [niedrig] `web/chat/public/manifest.webmanifest` / `icon.svg` – feste Farbe `#1e6b52` im Icon, kein `theme_color` im Manifest (anders als `web/app/public/manifest.webmanifest` mit `theme_color`/`background_color`). Entspricht dem Muster von `web/app` (App-Icons sind zulässig außerhalb der Token-Pflicht für UI-Text/-Flächen) und ist daher kein eigenständiger Mangel dieser Runde, aber `theme_color`/`background_color` fehlen verglichen mit `web/app` → zur Konsistenz ergänzen, falls gewünscht.

## Material 3 / Tokens
Durchweg Tokens aus `@vereinos/ui` (Farben, Typo-Klassen wie `text-title-large`, Radien wie `rounded-extra-large`, Zustandsschichten `bg-on-surface/8`). Kein Inline-`style`, kein `dangerouslySetInnerHTML`/`innerHTML`, kein fester Hex-/RGB-/Palettenwert im Quellcode (eigener Test `no-fixed-colors.test.ts`, stichprobenhaft nachvollzogen). Komponenten (`Button` aus `@vereinos/ui`) wiederverwendet statt neu gebaut; Muster (Fokus-Ring, `min-h-12`-Touch-Ziele) sind identisch zu `web/app`.

## Responsiv
Liste/Verlauf-Umschaltung über `EXPANDED = (min-width: 840px)` (M3 „expanded“), Listenspalte `w-90` (360 px), darunter genau eine Spalte mit Zurück-Knopf – durch `layout.test.tsx` bei 375/1024 px abgedeckt. `min-h-0`/`min-w-0`/`truncate`/`break-words` an den relevanten Stellen verhindern horizontales Scrollen bei langen Namen oder Nachrichten. Alle Bedienelemente (Icon-Buttons, Listeneinträge, Textfeld, Suchfeld, Menüeintrag) sind ≥ 48 px hoch (`size-12`/`min-h-12`/`min-h-16`).

## Hell/Dunkel
`applyTheme(DEFAULT_SEED, prefers-color-scheme)` wie in `web/app`, Token-Quelle identisch – erbt deren geprüften AA-Kontrast. Keine zusätzlichen, undokumentierten Farbwerte, die das Kontrastverhältnis unterlaufen könnten.

## Barrierefreiheit
Labels für Textfeld und Suchfeld vorhanden, Fokus wandert nach Öffnen eines Verlaufs ins Textfeld, sichtbarer Fokusring über `focus-visible:outline-*`-Tokens, Verlaufsliste `role="log"` (implizite Live-Region), Fehler als `role="alert"`, Status- bzw. Ladehinweise als `role="status"`. Eigene vs. fremde Nachrichten und ungelesene Gespräche sind nicht nur farblich unterschieden (Position/Fett/Zahl-Badge mit `aria-label`). Links nur `http(s)` mit `rel="noopener noreferrer"`, Text ausschließlich als Textknoten (kein XSS über `<b>`/`javascript:`). Einziger Befund: Menü-Navigation per Pfeiltasten fehlt (siehe oben, niedrig).

## PWA
Kein Service Worker (laut Spec bewusst, da keine Offline-Pufferung von Nachrichten gewollt ist), kein externer Font/CDN (Prüfung per `grep` auf `googleapis`/`cdn`/`unpkg`/`jsdelivr` ohne Treffer). Manifest und Icon lokal, `viewport`-Meta ohne Zoom-Sperre.

## Sprachen
`de.json`/`en.json` schlüsselgleich (eigener Test), lange deutsche Texte (z. B. Zähler-/Fehlertexte) laufen über `break-words`/`whitespace-pre-wrap`/`truncate` an den kritischen Stellen; Personennamen (potenziell beliebige Schrift) werden in Titeln mit `truncate`, in Nachrichten mit `break-words` behandelt. Finnisch/Chinesisch/Griechisch/Bulgarisch sind nicht Teil der Oberfläche (nur de/en laut Spec) und daher nicht gesondert zu prüfen; die vorhandenen Umbruch-/Kürzungsregeln sind aber generisch genug, um auch andere Schriften nicht brechen zu lassen.

Urteil: OK

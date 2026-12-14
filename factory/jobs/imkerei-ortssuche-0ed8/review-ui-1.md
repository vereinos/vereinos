# UI-Review Runde 1

## Befunde
Keine.

## Begründung
- **Material 3:** `place-search.tsx` nutzt ausschließlich vorhandene Komponenten (`Button`, `Input`, `Label`) und Tailwind-Token-Klassen aus `web/ui` (`text-body-*`, `text-on-surface*`, `text-error`, `rounded-medium`, `focus-visible:outline-ring`, `bg-surface-container-low` usw.); keine festen Farbwerte oder Inline-Styles im Diff. Die Härtung der Übersichtskarte (`apiary-list.tsx`) ändert nur Logik (History-State), keine Oberfläche.
- **Responsiv:** Screenshots bei 360 px (mobile-hell/mobile-dunkel, `karte/03-ortssuche-mit-treffern.png`) zeigen Suchfeld und Knopf „Suchen“ nebeneinander dank `flex-wrap`, keine horizontale Rolle; Trefferknöpfe `min-h-12` (48 px) erfüllen die Zielgröße. Desktop (`karte/desktop-hell/03-…`) nutzt die Breite sinnvoll, Trefferliste bleibt kompakt neben dem übrigen Formular.
- **Hell/Dunkel:** Beide Themes in den Screenshots geprüft (Suchfeld, Trefferliste, Namensnennung, gesetzter Marker); Text- und Rahmenfarben folgen den Tokens, ausreichender Kontrast in beiden Modi.
- **Barrierefreiheit:** `role="search"` mit `aria-labelledby`, sichtbares `Label` fürs Eingabefeld, `aria-live="polite"` Statuszeile (`aria-describedby`), Trefferliste als `<ul>`/`<button>` mit `aria-label`, Fokus wandert nach Auswahl zurück auf den Kartencontainer (`handle?.map.getContainer().focus()`), kein verschachteltes `<form>` (bewusst mit `type="button"` + `onKeyDown` statt echtem Submit gelöst, in `build.md` begründet). Fehler-/Leer-Zustände sind Text, nicht nur Farbe (zusätzlich `text-error`).
- **PWA/Netz:** Keine externen Schriften/CDNs; Ortsindex liegt im Modul (`go:embed`), Anfrage geht an `'self'`; ohne Karte (offline/`map:null`) erscheint keine Suche (Komponente hängt an `handle`).
- **i18n:** Alle neuen Texte in `de.json`/`en.json` inkl. Pluralformen (`count_one/other`); Deutsch ist der längste Text im Formular und bricht laut Screenshot nicht um (nur normaler Zeilenumbruch bei langen Trefferzeilen wie „Chemnitz – Mecklenburg-Vorpommern, DE“, was gewollt und lesbar ist).

Keine hoch/mittel/niedrig eingestuften Befunde.

Urteil: OK

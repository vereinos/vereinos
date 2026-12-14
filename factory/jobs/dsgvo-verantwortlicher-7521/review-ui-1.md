# UI-Review Runde 1

## Befunde
Keine.

## Anmerkungen (ohne Einfluss auf das Urteil)
- Die Übersetzungsschlüssel `records.controller.toClub` dienen in `admin-records.tsx` (Hinweis-Box) und in `controller-dialog.tsx` (Dialog-Intro) als vollständiger Linktext eines ganzen Satzes ("Den Namen des Vereins änderst du in den Vereinseinstellungen."). Funktional und barrierefrei korrekt (eindeutiger, sprechender Linktext, kein "hier klicken"), nur stilistisch ungewöhnlich lang als Link – keine Änderung nötig.
- Browserprüfung `./scripts/browsercheck --core` ist während dieser Runde durchgelaufen (Ordner `.cache/browsercheck/20261104T144642Z`, Exit 0, 28/28 grün). Der Ablauf `core/verarbeitungsverzeichnis` ist in allen vier Projekten (desktop/mobile × hell/dunkel) grün, ohne Befunde und ohne neue Hinweise. Die beiden vorhandenen Hinweise (Linkziel "Zum Inhalt springen" und Hilfe-Link < 48 px, mobil) sind nicht Teil dieser Änderung (Skip-Link bzw. Hilfe-Link existierten bereits vorher) und daher kein Befund dieser Runde.

## Geprüft
- Diff `git -C WT diff main...HEAD` (28 Dateien), Schwerpunkt `web/app/src/pages/admin-records.tsx`, `web/app/src/components/controller-dialog.tsx`, `web/app/src/components/text-field.tsx` (`TextAreaField`), `web/app/src/locales/{de,en}.json`.
- **Material 3 / Tokens:** Neue Komponenten (`ControllerDialog`, `TextAreaField`) nutzen ausschließlich Tokens/Utilities aus `web/ui` bzw. bestehende Tailwind-Design-Klassen (z. B. `rounded-extra-small`, `text-on-surface`, `bg-tertiary-container`, `outline-primary`); keine festen Farbwerte oder Inline-Styles gefunden. Der Dialog wird über die vorhandene, wiederverwendete `Dialog`-Komponente (natives `<dialog>`, M3-Tokens) umgesetzt, kein Neubau – wie im Build-Protokoll vermerkt.
- **Responsiv:** Screenshots aus dem Browsercheck (360 px mobil, Desktop, hell/dunkel) zeigen ein stabiles Layout ohne horizontales Scrollen; der Knopf "Angaben ergänzen/bearbeiten" sowie die Formularfelder des Dialogs sind ausreichend groß (`min-h-12` für Radio-Optionen, Standard-Button-Höhe ≥ 48 px). Der Dialog ist responsiv begrenzt (`w-[calc(100vw-2rem)]`, `max-h-[calc(100dvh-2rem)]`, `overflow-y-auto`).
- **Hell/Dunkel:** Screenshots beider Themen geprüft (Hinweis-Box, Buttons, Formular); Farben folgen Tokens (`bg-tertiary-container`/`text-on-tertiary-container` usw.), guter sichtbarer Kontrast in beiden Modi.
- **Barrierefreiheit:** Felder haben Labels (`htmlFor`/`id`), Fehler über `aria-describedby`/`aria-invalid`, Fokus wandert bei Validierungsfehlern automatisch zum ersten fehlerhaften Feld; Radiogruppe über `fieldset`/`legend`; Live-Region (`aria-live="assertive"`) mit begründetem Kommentar zu `empty:sr-only` statt `empty:hidden`; Dialog nutzt natives `<dialog>` mit Fokus-Falle und Fokus-Rückgabe; fehlender DSB wird zusätzlich als Text ("nicht benannt"/Liste fehlender Angaben) angezeigt, nicht nur farblich. axe-Hinweise aus dem Browsercheck betreffen nicht diese Seite bzw. nicht diese Änderung.
- **PWA/CDN:** Keine externen Schriften oder CDN-Referenzen im Diff.
- **Sprachen:** Mehrzeilige Felder (`whitespace-pre-line`, `wrap-anywhere`) und die Texte in de/en vorhanden; keine harten Breitenvorgaben, die bei längeren Übersetzungen (z. B. Finnisch/Griechisch) umbrechen würden. i18n-Schlüssel vollständig in `de.json` und `en.json` ergänzt.

Urteil: OK

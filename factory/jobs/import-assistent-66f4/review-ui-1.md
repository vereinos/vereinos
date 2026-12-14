# UI-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/pages/admin-import.tsx:356-365` – Der native `<input type="file">` zeigt Browser-Text „Choose File / No file chosen“ unabhängig von der App-Sprache (siehe Screenshot `core/import/mobile-dunkel/01-datei.png`); das ist eine bekannte Browser-Einschränkung (kein i18n-Haken der Anwendung) und betrifft auch den bestehenden Export-Assistenten in gleicher Form – keine Regression, nur zur Kenntnis.
2. [niedrig] Browserprüfung meldet für `/verwaltung/import` mobil zwei Ziele < 48 px (Radio `input.size-5` in `optionClass`-Label, Sprungmarke „Zum Inhalt springen“) und axe „ungeprüft“ für eine Zelle der waagrecht scrollenden Muster-/Fehlertabelle. Beides ist laut Bericht (`report.md`, `report.json`) als Hinweis, nicht als Fehler eingestuft, folgt demselben Muster wie `admin-export.tsx` und weiteren Seiten (`size-5 shrink-0 accent-primary` in 48-px-Label) und ist dort bereits akzeptiert. Lauf insgesamt grün (40/40, core/import in allen vier Ansichten grün).

## Prüfung
- Keine Inline-Styles, keine festen Farbwerte (`style={{...}}`, `#hex`, `rgb(` nicht gefunden in `admin-import.tsx`/`club-import.ts`).
- Durchgängig Material-3-Tokens (`text-body-large`, `rounded-extra-small`, `bg-surface-container-low`, `text-error` usw.) und wiederverwendete Komponenten (`Button`, `PageHeading`, `Forbidden`, `useReauth`-Dialog) statt Neubau.
- Muster- und Fehlertabellen in `scrollClass`-Containern (`overflow-x-auto`, `tabIndex={0}`, `role="region"`, `aria-labelledby`) – horizontales Scrollen bleibt auf die Tabelle begrent, keine Seitenrolle; Tastaturfokus und Screenreader-Bezeichnung vorhanden.
- Formularfelder mit `label`/`htmlFor`, `aria-describedby`, `aria-invalid`, `aria-required`; Fehlermeldungen über `aria-live="assertive"`, Fortschritt über `aria-live="polite"`; Schritt-Überschrift wechselt per `key` für Fokus-/Vorlese-Ankündigung.
- i18n vollständig über `t(...)` inkl. Pluralformen (`summary_one/_other`, `created_one/_other`); keine harten Texte gefunden. Lange Übersetzungen/Fehlertexte laufen in `flex-col`/`wrap-anywhere`-Containern und Scroll-Tabellen, kein fixes Breitenlimit, das bei DE/FI oder anderen Schriften umbrechen würde.
- Hell/Dunkel und 360 px laut Bericht `report.md` für `core/import` in allen vier Kombinationen grün; Screenshots (`01-datei.png`, `02-zuordnung.png`, `03-vorschau.png`, mobil hell/dunkel) zeigen saubere Darstellung ohne Überlappung oder Abschnitt.
- Kein CDN/externe Schrift im Diff; Radio-/Datei-Eingaben nativ mit Tailwind/Token-Klassen gestylt, keine neuen Abhängigkeiten.

Urteil: OK

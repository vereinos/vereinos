# UI-Review Runde 1

Geprüft: `git diff main...HEAD -- web`, Schwerpunkt `module-dialogs.tsx` (AddModuleDialog, CatalogEntry, RemoveModuleDialog, ModuleMenu) und `admin-modules.tsx` (JobProgress, JobOutcome, ModuleCard-Erweiterung). Statische Prüfung reichte; zusätzlich gezielt `vitest` für `admin-modules-manage.test.tsx`, `admin-modules.test.tsx` und `no-fixed-colors.test.ts` laufen lassen (142 Tests, alle grün).

## Befunde
Keine Befunde mit Schweregrad hoch oder mittel.

1. [niedrig] `module-dialogs.tsx:379-408` – `ModuleMenu` hat `role="menu"`/`role="menuitem"` mit nur einem Eintrag ohne Pfeiltasten-Navigation (nur Escape behandelt). Nach WAI-ARIA-Praxis sollten Menüs Pfeiltasten/Home/End unterstützen. Da aktuell nur „Entfernen" existiert, kein Nutzerschaden, aber bei einem zweiten Menüpunkt (z. B. „Start/Stopp", siehe Spec „Später") nachrüsten, sonst ist das Menü dann nicht per Tastatur vollständig bedienbar.
2. [niedrig] `admin-modules.tsx:518` – Inline `style={{ width: ... }}` in der bereits bestehenden `Usage`-Komponente (nicht Teil dieses Diffs) setzt nur eine berechnete Breite, keine Farbe; nur zur Vollständigkeit erwähnt, kein Handlungsbedarf in dieser Runde.

## Prüfung im Einzelnen
- **Material 3 / Tokens:** Alle neuen Klassen nutzen Tokens aus `@vereinos/ui` (`bg-error-container`, `text-on-error-container`, `bg-surface-container-high`, `text-primary` über `Button`-Varianten usw.). Keine Hex-/rgb-Werte, keine Inline-Styles für Farben. `no-fixed-colors.test.ts` prüft automatisch alle Quelldateien inkl. der neuen und ist grün. Komponenten wiederverwendet: `Dialog`, `TextField`, `Button`, `HelpLink`, `Checking` – keine Neubauten für Standardelemente.
- **Responsiv:** Dialog bleibt bei `w-[calc(100vw-2rem)]`/`max-h-[calc(100dvh-2rem)]` innerhalb 360 px, Inhalte in `flex flex-col`, Titel mit `wrap-anywhere`. Bedienelemente: `Button`-Varianten `min-h-12`/`size-12` (48 px), Options-Label im Löschdialog `min-h-12`, `TextField`-Eingabe `min-h-14`. Kein horizontales Scrollen zu erwarten (Grid `grid-cols-1 medium:grid-cols-2` nutzt Desktop-Breite sinnvoll).
- **Hell/Dunkel & Kontrast:** Ausschließlich Systemfarbpaare (`error`/`on-error-container`, `surface-container-*`/`on-surface*`, `primary`/`primary-foreground`), die bereits im Tokensatz für beide Themen als AA-konform gepflegt werden; keine neuen Rohfarben eingeführt.
- **Barrierefreiheit:** Dialoge nutzen die bestehende `Dialog`-Komponente (`showModal`, Fokus auf Überschrift, Rückgabe des Fokus, Escape). Menü setzt Fokus beim Öffnen auf ersten Eintrag, bei Schließen zurück auf den Button, schließt bei Klick außerhalb und bei Fokusverlust. Lösch-ID-Feld ist über `TextField` beschriftet, mit `aria-describedby` auf die Warnung verknüpft; Knopf ist erst bei exakter Übereinstimmung aktiv (`aria-disabled`, bleibt fokussierbar, Zustand per Text/Opacity, nicht nur Farbe). Fehler-Container im Löschdialog hat Symbol (`TriangleAlert`) **und** Text, nicht nur `bg-error-container`. Fortschrittskarte hat `role="progressbar"` mit `aria-valuetext`, Abschluss steht in einer `aria-live="polite"`-Region mit Symbol+Text je Ausgang (Erfolg/Fehler). Zustand der Modulkarte weiterhin über Icon **und** Text (nicht nur Farbe, unverändert aus Teil 1).
- **PWA:** Keine externen Schriften/CDNs, keine neuen Netzwerk-Abhängigkeiten außerhalb der bestehenden API-Clients.
- **Sprachen:** Neue de/en-Texte sind teils lang (z. B. `remove.purgeWarning`, `notReachable`), liegen aber in `flex flex-col`-Containern mit Standard-Textumbruch bzw. `wrap-anywhere` bei Titeln/IDs – kein fixiertes Breiten- oder `whitespace-nowrap`-Problem erkennbar. Das Projekt pflegt nur de/en (gemäß `CLAUDE.md`), Finnisch/Chinesisch/Griechisch/Bulgarisch sind hier nicht einschlägig.

Urteil: OK

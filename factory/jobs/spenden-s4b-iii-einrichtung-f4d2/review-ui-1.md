# UI-Review Runde 1
## Befunde
Geprüft: `web/spenden/src/pages/setup.tsx`, Änderungen an `settings.tsx`, `donations.tsx`, `lib/nav.ts`, Browsercheck-Bericht 20261125T180415Z (28/28 grün, alle vier Ansichten, axe/Überlauf/Zielgröße/CSP/Konsole).

- Material 3: nur Token-Klassen (`text-body-large`, `bg-surface-container-low`, `border-outline-variant`, `rounded-medium`, `text-primary`), keine festen Farben, keine Inline-Styles. Gemeinsame Komponenten `SetupWizard`, `Alert`, `Button` aus `@vereinos/ui` wiederverwendet; Felder aus `settings.tsx` exportiert statt kopiert.
- Responsiv: Zusammenfassungszeilen mit `flex-wrap` und `min-w-0`, kein Überlauf im Browsercheck (360 px mobil). Navigation: „Einstellungen“ und „Einrichtung“ unter „Mehr“ über `<vos-nav>`, im Ablauf geprüft.
- Hell/Dunkel: in beiden Themen grün, Kontrast durch Tokens und axe abgedeckt (axe-Hinweis „ungeprüft 27“ ist unspezifisch, kein Fehler).
- Barrierefreiheit: Fokus auf Überschrift beim Schrittwechsel, Fehler am Feld mit Fokus, `aria-invalid`, Knopf-`aria-label` mit Schrittname, Symbole `aria-hidden` und stets mit Text daneben (keine Information nur über Farbe), Alert mit `role="note"`, versteckter Submit nicht fokussierbar, Knöpfe während Aufrufen gesperrt. „Später“/„Jetzt nicht“ vorhanden.
- PWA: keine externen Ressourcen; Fehler- und Ladezustände (`Loading`, `ErrorView`, `ChangeError`) vorhanden.
- Sprachen: alle Texte über i18n (de/en), Container mit `min-w-0` und Umbruch; lange Texte (Deutsch/Finnisch) brechen das Layout nicht erkennbar.

1. [niedrig] web/spenden/src/pages/setup.tsx:Done – `<p>` enthält nur Text und Symbol; bei sehr langen Wörtern (Finnisch) fehlt `min-w-0`/`break-words` am Text-`span` → `min-w-0 break-words` ergänzen.
2. [niedrig] Kern-Karte → Assistent nicht im Browser geprüft (laut Build) → bei Gelegenheit nachholen.

Urteil: OK

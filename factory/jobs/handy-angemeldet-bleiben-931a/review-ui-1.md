# UI-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/components/devices.tsx:210` – Die Bestätigungs-Dialoge („Dieses Gerät abmelden?“, „Überall abmelden?“) nutzen den generischen `Dialog` ohne `role="alertdialog"`, obwohl es echte Ja/Nein-Sicherheitsabfragen sind → optional `role="alertdialog"` ergänzen, damit Screenreader es als dringliche Bestätigung ankündigen (rein kosmetisch, kein Blocker, da `Dialog` bereits Fokusfalle/ESC/aria-labelledby mitbringt).

Keine Befunde bei hoch/mittel. Im Einzelnen geprüft:
- **Material 3 / Tokens:** Checkbox (`sign-in.tsx`), Badges und Buttons (`devices.tsx`) verwenden ausschließlich bestehende Tailwind-Klassen auf M3-Tokens (`accent-primary`, `bg-secondary-container`, `bg-tertiary-container`, `text-on-surface-variant`, `rounded-small` …) – keine festen Farbwerte, keine Inline-Styles. `optionClass` im Sign-in ist wortgleich mit dem bereits in `module-dialogs.tsx`/`admin-terminal.tsx` verwendeten Muster für Checkbox-Labels. `Dialog`, `Button`, `HelpLink` sind wiederverwendete Komponenten, keine Neubauten.
- **Responsiv:** Checkbox-Label hat `min-h-12` (≥ 48 px Ziel), Geräteliste bricht per `medium:flex-row`/`flex-col` von Mobil auf Desktop um, Gerätename mit `break-words`/`flex-wrap`, keine festen Breiten → kein horizontales Scrollen bei 360 px zu erwarten.
- **Hell/Dunkel:** Es werden nur semantische Container-Token (`*-container`/`on-*-container`) verwendet, die in beiden Themen definiert sind; keine themenspezifischen Sonderfälle nötig.
- **Barrierefreiheit:** Checkbox hat `aria-describedby` auf den Hinweistext, Label ist mit dem Input verknüpft (umschließendes `<label>`), Live-Regionen (`aria-live`) für Status/Fehler der Geräteliste, Buttons mit sprechendem `aria-label` (Gerätename + „dieses Gerät“), Sektion mit `aria-labelledby`. „bleibt angemeldet“/„dieses Gerät“ sind Text-Badges, keine reine Farbcodierung. `HelpLink` liefert sr-only-Hinweis „(neuer Tab)“.
- **PWA:** Keine externen Schriften/CDNs, nur `lucide-react`-Icons (bereits Projektabhängigkeit) und interne API-Aufrufe (`/sessions`, `/login/finish`).
- **Sprachen:** de/en-Texte vollständig gepflegt (`de.json`/`en.json`), Layout nutzt `flex-wrap`/`break-words`, keine festen Breiten, die lange Übersetzungen (z. B. „Auf diesem Gerät angemeldet bleiben“) sprengen würden.

Urteil: OK

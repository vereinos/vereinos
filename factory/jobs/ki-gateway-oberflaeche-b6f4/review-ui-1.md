# UI-Review Runde 1

## Geprüft
- `web/app/src/pages/admin-ai.tsx`, `web/app/src/lib/ai.ts`, zugehörige i18n-Einträge (`de.json`, `en.json`), Einhängung in `app.tsx`/`admin-club.tsx`/`destinations.ts`.
- Bericht `.cache/browsercheck/20261109T123527Z` (Ablauf `core/ki`): 44/44 grün, `core/ki` in allen vier Projekten (desktop/mobile × hell/dunkel) „grün“.

## Befunde
Keine Befunde der Stufe hoch oder mittel.

Niedrig (keine Änderung nötig, nur Beobachtung):
1. [niedrig] `.cache/browsercheck/.../report.json` (Ablauf `core/ki`, mobil) – axe-Hinweis „Ziele < 48 px“ für die beiden `HelpLink`-Elemente (138×17 px, 287×17 px) und für die Aufgaben-Checkbox (`input.size-5.shrink-0`, 20×20 px). Das ist kein neues Problem: `HelpLink` (`web/app/src/components/help-link.tsx`) ist eine vorhandene, unveränderte Komponente mit demselben Verhalten auf allen anderen Seiten, und das Checkbox-Muster (`size-5` im `optionClass`-Label mit `min-h-12`) entspricht exakt dem bestehenden Muster in `admin-mail.tsx`, `admin-import.tsx`, `admin-export.tsx` usw. Der Browsercheck führt dies konsistent als „Hinweis“, nicht als Fehler.
2. [niedrig] `web/app/src/pages/admin-ai.tsx:96-99` – `selectClass`/`optionClass` sind lokal dupliziert statt aus einer gemeinsamen Select-Komponente zu stammen. Es gibt aber keine solche Komponente in `web/ui`; dasselbe Muster findet sich unverändert in `admin-mail.tsx` und `admin-import.tsx` (Vorbild laut Spec). Kein Verstoß gegen „Komponenten wiederverwendet statt neu gebaut“, da die Tokens (Farben, Formen, Abstände) durchgehend über Design-Tokens kommen (`border-outline`, `bg-transparent`, `text-on-surface`, `rounded-extra-small`, `accent-primary` usw.) und keine festen Farbwerte vorkommen.

## Einzelprüfungen
- **Material 3 / Tokens:** keine Hex-/rgb-/hsl-Werte oder Inline-Styles in `admin-ai.tsx`/`ai.ts` gefunden; durchgehend Tailwind-Tokens aus `web/ui` (`text-body-*`, `text-on-surface*`, `border-outline`, `rounded-*`, `accent-primary`). `TextField`, `Button`, `Dialog`, `HelpLink`, `PageHeading` werden wiederverwendet wie in der Spec gefordert.
- **Responsiv:** `core/ki` ist im Browsercheck bei 360 px (mobile-dunkel/-hell) grün, keine horizontale Rolle gemeldet; Formular ist `max-w-2xl` und nutzt auf Desktop den Platz sinnvoll, ohne unnötig breit zu laufen.
- **Hell/Dunkel:** beide Themen im Browsercheck grün für `core/ki`, keine Kontrast-Funde (axe) spezifisch für diese Seite.
- **Barrierefreiheit:** Felder haben `label`/`aria-describedby`/`aria-invalid`, Fehler werden fokussiert (`showFieldErrors`), Status/Fehler über `aria-live`-Regionen, Warnhinweise (`key_unreadable`, Drittland, Art. 28) kombinieren Icon und Text statt nur Farbe. Checkboxen/Radios in Labels mit Mindesthöhe 48 px (Label, nicht Input selbst – entspricht bestehendem Muster, siehe Befund 1).
- **PWA/Netz:** keine externen Schriften/CDNs in den neuen Dateien; CSP im Bericht unverändert (`default-src 'self'; frame-ancestors 'none'`).
- **Sprachen:** i18n-Schlüssel unter `ai.*` in `de.json` und `en.json` vollständig deckungsgleich (geprüft per Skript, keine fehlenden Schlüssel in beide Richtungen). Lange deutsche Texte (z. B. `ai.field.api_key.rehost`, `ai.removeText`) stehen in Absätzen mit `flex`/`gap`, kein fixiertes `width`/`white-space: nowrap`, das umbrechen verhindern würde. Länderliste über `Intl.DisplayNames` läuft in einem natives `<select>`, das lange Namen (kyrillisch, griechisch, chinesisch) ohne Layout-Bruch darstellt.

Urteil: OK

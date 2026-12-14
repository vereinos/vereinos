# UI-Review Runde 1
Geprüft: `web/ui/src/tokens.css`, `components/queen.tsx`, `pages/queen-form.tsx`, Hinweis in `inspection-form.tsx` und `round-page.tsx`, Ableger-Schritt in `split-wizard.tsx`, `hive-detail.tsx` (Diff main...HEAD, per Quelltext; browsercheck nicht ausgeführt).

## Befunde
1. [niedrig] web/ui/src/tokens.css:46-60 – Hell sind Weiß (1,0:1) und Gelb (1,7:1) gegen die Fläche kein 3:1-Kontrast. Das ist hier unkritisch: Der Punkt ist `aria-hidden`, trägt `border-outline` und der Farbname steht immer als Text daneben (Farbe nie allein). Rot 5,0:1, Grün 5,1:1, Blau 5,8:1 hell; dunkel alle ≥ 5,7:1 gegen `#1c1b1f`. → Kein Handlungsbedarf; den Rahmen beibehalten.
2. [niedrig] web/imkerei/src/lib/queens.ts:19 – `queenColorVar` scheint ungenutzt (Punkte laufen über Tailwind-Klassen). → Entfernen, falls wirklich unbenutzt.
3. [niedrig] web/imkerei/src/components/queen.tsx:248 – „Entfernen“ ist ein Outline-Knopf wie „Bearbeiten“; die Bestätigung im Dialog fängt das ab. → Optional destruktiv absetzen.

Positiv:
- Material 3: nur Tokens (`bg-queen-*`, `border-outline`, `text-on-surface-variant`), keine Inline-Styles. Die einzigen festen Farbwerte stehen in `tokens.css` (ausgenommen vom `no-fixed-colors`-Test, der nur `web/imkerei/src` prüft) und sind im Kopfkommentar begründet. Es gibt `.dark`-Varianten. `Button`, `Alert`, `Input`, `ConfirmDialog` und `selectClass` werden wiederverwendet.
- Responsiv: Knopfzeilen und Verlauf mit `flex-wrap`, Werte mit `break-words`, Checkbox/Radio-Zeilen `min-h-12`, Zusammenfassung einspaltig und ab `medium` zweispaltig. Keine feste Breite, die bei 360 px stört. Lange Texte (de/fi) und Schriften (zh/el/bg) brechen um, sie werden nicht abgeschnitten.
- Barrierefreiheit: Fokus auf die Schritt-Überschrift (`tabIndex=-1`), `aria-current="step"`, `aria-live` an der Live-Farbe, Radio-Gruppe im `fieldset` mit `legend`, `sr-only`-Präfix am Hinweis, Icons `aria-hidden`. Der Hinweis „Gezeichnet, blau (2025)“ nennt die Farbe als Text.
- PWA/Offline: Schreibknöpfe sind ohne Netz deaktiviert und mit `aria-describedby` begründet. Der Verlauf zeigt ohne Netz einen Text. `useKnownActiveQueen` fällt auf geladene Daten zurück. Keine externen Schriften oder CDNs.
- Assistent mit „Später“ und „Jetzt nicht“ wie gefordert. Der Ableger-Schritt nennt die Königin im Optionstext.

Urteil: OK

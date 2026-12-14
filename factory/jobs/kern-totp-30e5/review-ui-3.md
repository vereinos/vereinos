# UI-Review Runde 3

Geprüft wurde ausschließlich Commit c501c75 (`web: neutral code-lock text, show and guard checking state`):
`web/app/src/components/checking.tsx` (neu), `reauth-dialog.tsx`, `totp-dialog.tsx`, `locales/{de,en}.json`, `security.test.tsx`.

## Befunde

Keine Befunde der Stufe „hoch“ oder „mittel“.

1. [niedrig] `web/app/src/components/reauth-dialog.tsx:130,155` – Der abgeblendete Button bekommt `opacity-38` zusätzlich zu `aria-disabled`, aber nicht `pointer-events-none`. Visuell/für Screenreader ist das korrekt (`aria-disabled` + Textänderung im aktiven Button + `aria-live`-Ansage), der Klick auf den gedimmten Button landet aber weiterhin im `onClick`-Handler und wird erst dort über `inFlight.current` abgewiesen. Funktional unauffällig (Testfall deckt „weitere Klicks senden nichts“ ab), aber schon ein `cursor-not-allowed` oder `pointer-events-none` auf dem gedimmten Button würde das Verhalten auch optisch (Mauszeiger) konsistent machen → optionale Verbesserung, kein Pflichtbefund.
2. [niedrig] `web/app/src/components/checking.tsx:12` – `LoaderCircle` ist korrekt `aria-hidden` und dreht sich nur mit `motion-safe:animate-spin`; ohne `prefers-reduced-motion` bewegt sich nichts, der Text „Wird geprüft …“ bleibt trotzdem sichtbar. Keine Änderung nötig, nur als Positivbefund vermerkt.

## Prüfung im Detail

- **M3/Tokens:** Keine festen Farbwerte oder Inline-Styles. `opacity-38` ist kein Farbwert, sondern die bereits im Button (`web/ui/src/components/button.tsx`: `disabled:opacity-38`) etablierte M3-Opazität für inaktive Zustände – konsistent wiederverwendet statt neu erfunden. Alle Texte, Abstände und Farben (`text-error`, `text-on-surface-variant`, `bg-surface-container`, `focus-visible:outline-ring` …) kommen aus bestehenden Tokens/Komponenten (`Button`, `Dialog`, `TextField`). Keine neue Komponente wurde gebaut, wo eine vorhandene gereicht hätte; `Checking` kapselt sinnvoll den wiederholten Icon+Text-Block.
- **Kontrast/Erkennbarkeit des abgeblendeten Buttons:** Der gedimmte Button zeigt weiterhin seinen normalen Text/Icon mit `opacity-38` auf Primär- bzw. Outline-Hintergrund; der aktive Button zeigt stattdessen „Wird geprüft …“ in normaler Opazität. Da beide Zustände zusätzlich über Text (nicht nur Opazität) unterschieden werden, ist die Information nicht ausschließlich über Opazität/Farbe codiert. WCAG-2.2-AA-Kontrast für inaktive Bedienelemente ist nach 1.4.11 für tatsächlich deaktivierte Elemente ausgenommen; da hier `aria-disabled` statt `disabled` verwendet wird (bewusst, damit der Fokus bleibt, siehe Build-Notiz „wie member-form.tsx“), ist das ein etabliertes, bereits reviewtes Muster aus Runde 2/vorherigen Jobs.
- **Reduzierte Bewegung:** `motion-safe:animate-spin` korrekt umgesetzt; bei `prefers-reduced-motion: reduce` rotiert das Icon nicht, der Ladezustand bleibt aber durch Text + `aria-live="polite"`-Ansage erkennbar.
- **Barrierefreiheit:** `aria-disabled` statt `disabled` erhält den Fokus (durch Test belegt: `document.activeElement` bleibt auf dem Button); sr-only `aria-live="polite"`-Region sagt „Wird geprüft …“ an, unabhängig von der für Screenreader sonst nicht automatisch angesagten Textänderung im fokussierten Button selbst – richtig gelöst. Fehlermeldungen bleiben über `aria-live="assertive"` erreichbar. Der neue `codeLocked`-Text behauptet keinen falschen Code mehr (passt zur Ursache: Sperre kann auch bei richtigem Code durch gleichzeitige Versuche entstehen) und ist in der Einrichtung (ohne Passkey-Hinweis, mit Hinweis auf Ablauf der Einrichtung) sinnvoll getrennt von der Bestätigung (mit Passkey-Hinweis).
- **Responsiv/360 px:** Die Button-Texte wechseln zwischen Normaltext und dem kürzeren „Wird geprüft …“/„Checking …“; im `totp-dialog.tsx` stehen die Aktionsbuttons in einem bereits vorhandenen `flex flex-wrap justify-end gap-2`-Container, im `reauth-dialog.tsx` stehen die beiden Bestätigungs-Buttons jeweils einzeln mit `self-start` übereinander (Passkey-Button, darunter das Code-Formular) – kein horizontales Scrollen zu erwarten, da der Prüftext nie länger als der längste bestehende Button-Text ist.
- **PWA/keine CDNs:** `lucide-react` (bereits Projektabhängigkeit) liefert das Icon lokal, keine externe Schrift/CDN hinzugekommen.
- **Sprachen:** Nur de/en sind im Projekt vorgesehen (laut Spec/AK 11); andere Schriften (zh/el/bg) sind nicht Teil des Sprachumfangs dieses Jobs und daher nicht zu prüfen. Deutsche Texte („Wird geprüft …“, „Gerade gab es zu viele Versuche mit Codes. Bitte warte 15 Minuten …“) sind nicht länger als vergleichbare, bereits akzeptierte Strings aus Runde 1/2 und passen in die bestehenden, umbrechenden Button-/Dialog-Layouts.

## Statische Prüfungen

- `./scripts/check` (Node 22/pnpm): grün – Go-Tests, `go vet`, `gofmt`, Modul-Manifeste, `pnpm -C web typecheck` und `pnpm -C web test` (17 + 185 Tests) bestehen.
- Die beiden neuen Tests in `security.test.tsx` (Doppelklick-Schutz, neutraler Sperrtext in Bestätigung und Einrichtung) laufen durch und decken genau die geprüften Verhaltensweisen ab.
- Arbeitsverzeichnis nach der Prüfung wieder sauber (`git status --short --ignored` leer, `node_modules`/`.cache` entfernt).

Urteil: OK

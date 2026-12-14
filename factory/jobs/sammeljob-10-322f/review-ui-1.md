# UI-Review Runde 1

Geprüft: `web/app/src/components/push.tsx`, `web/app/src/pages/guest-sign-out.tsx`,
`web/app/src/index.css`, `web/app/src/locales/{de,en}.json`, `web/app/src/pages/club-wizard.tsx`.
(`packaging/epoch_test.go`, `web/e2e/src/check.ts`, `docs/browserpruefung.md` sind keine
Oberfläche und nicht Teil dieser Prüfung.)

## Befunde

Keine. Im Detail geprüft und unauffällig:

- **Push-Dialog:** kein Template-String mehr; `blocked` und `blockedBrave` sind zwei
  getrennte `<p>` in der `aria-live="assertive"`-Region – kein Satz, der zwei Übersetzungen
  verkettet, damit für Deutsch/Finnisch/Chinesisch/etc. unabhängig übersetzbar. Die Farbe
  (`text-error`) kommt weiterhin aus einem Design-Token, kein fester Wert. Im Zustand
  `unsupported` ist „Schließen“ jetzt `variant="default"` (Hauptknopf) statt Ghost – erfüllt
  „endet immer mit einem Hauptknopf“; die Button-Komponente selbst ist unverändert aus
  `@vereinos/ui` wiederverwendet (kein Neubau), Fokus-/Kontrastverhalten also wie an anderer
  Stelle bereits geprüft.
- **Abmelde-Hinweis:** neuer Text mit `text-body-medium text-on-surface-variant` – ruhiger
  Text über Token statt Fehlerfarbe, wie in der Spec gefordert. Liegt als eigener `<p>` unter
  dem Haupttext, kein Dialog, keine Information nur über Farbe. Beide Sprachen (de/en)
  vorhanden; der deutsche Text ist mit ~230 Zeichen die längere Variante, steht aber als
  normal umbrechender Fließtext in der Gast-Seite – kein Grund zur Annahme eines
  Layoutbruchs bei 360 px, da kein `nowrap`/feste Breite im Spiel ist.
- **`scroll-padding-top`/`-bottom` in `index.css`:** reine Abstandsangabe über
  `--spacing()`-Token (keine Farben), korrigiert, dass fokussierte/gescrollte Elemente unter
  der festen Kopf- bzw. unteren Navigationsleiste verschwinden (WCAG 2.4.11, „Fokus nicht
  verdeckt“). Ab `medium` wird `scroll-padding-bottom` auf 0 gesetzt, passend dazu, dass die
  Navigation dort zur Seitenleiste wird – wirkt für Mobil und Desktop jeweils korrekt.
  Betrifft nur Scroll-Verhalten, keine Theme-/Kontrastauswirkung.
- **club-wizard.tsx:** Effekt ist reine Zustandslogik (Schritt überspringen), keine neue
  UI-Struktur; serverseitige Rechteprüfung bleibt laut Spec maßgeblich, hier nur Anzeige.

Keine festen Farbwerte, keine Inline-Styles, keine neu gebauten Komponenten anstelle
vorhandener, keine Hinweise auf gebrochene Abstände bei 360 px oder in dunklem Theme.

Urteil: OK

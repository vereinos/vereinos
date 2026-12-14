# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `web/app/src/components/guest-apps.tsx`, `web/app/src/pages/{guest-access,guest-sign-out,guest-start}.tsx`, `web/app/src/lib/{guests,reload}.ts`, `web/app/src/components/guest-layout.tsx`, `web/app/src/components/sign-out-button.tsx`, `web/topbar/src/{topbar,data}.ts`, Locale-Dateien `web/app/src/locales/{de,en}.json`, `web/topbar/src/locales/{de,en}.json`.

- Material 3: Durchweg Tokens und bestehende Komponenten (`buttonVariants`, `Button`, `cn`, `text-headline-small`, `bg-surface-container`, `text-on-surface-variant` usw.); keine festen Farbwerte oder Inline-Styles gefunden. Neue Liste „Deine Apps“ (`guest-apps.tsx`) nutzt `buttonVariants({variant:'outline'})` statt eigenem Markup.
- Responsiv: `GuestLayout` ist 360 px zuerst (`max-w-xl`, `px-4`), Listenelemente in `GuestAppList` sind volle Breite (`w-full justify-between py-2`), damit über 48 px Zielgröße (Button-Padding + Icon); kein horizontales Scrollen durch `wrap-anywhere`/`whitespace-normal` bei langen Modulnamen.
- Hell/Dunkel: ausschließlich semantische Tokens (`bg-background`, `text-foreground`, `bg-secondary-container`), keine Theme-Sonderfälle nötig.
- Barrierefreiheit: Fokus wandert beim Schritt-/Ansichtswechsel auf die Überschrift (`guest-layout.tsx`, `heading.current?.focus()` abhängig von `step`), Listen mit `aria-labelledby`, Ladezustände mit `role="status"`, Fehler mit `role="alert"`/`aria-live="assertive"`, Icons mit `aria-hidden`. Abmelden erfordert einen Klick auf einen `<Button>` derselben Herkunft, kein reiner Link/GET.
- i18n: Alle neuen Texte (`guestStart.appsTitle/appsIntro/opening`, `guestAccess.apps.*`, `guestSignOut.*`, Topbar `guestAccess`/`signOut`) sind in de und en vollständig; andere Sprachen fallen laut bestehendem `text()`-Mechanismus (`[lang, 'en', 'de']`) auf Englisch zurück, wie im übrigen Paket üblich – kein Bruch des bisherigen Verfahrens.
- PWA/CDN: keine neuen externen Schriften oder CDN-Importe; Icons kommen weiterhin aus `lucide-react`.
- Topbar-Logik (`topbar.ts`): Gast-Fall blendet Zähler, „Verein“- und „Verwaltung“-Kachel korrekt aus, Profilmenü zeigt für Gäste ausschließlich „Mein Gastzugang“/„Abmelden“ – keine Information nur über Farbe, da Menüeinträge textbasiert sind.

Urteil: OK

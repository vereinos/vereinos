# UI-Review Runde 1

## Befunde
1. [niedrig] `web/imkerei/src/pages/overview.tsx:143-160` (Hints) – Checkbox „input.accent-primary.size-5“ im Durchsicht-Formular bleibt bei 20×20 px unter dem 48-px-Ziel; laut Browserbericht (`run3/report.json`, mobile-dunkel/-hell) ein bereits bekannter, vorbestehender Befund des Formulars (nicht durch dieses Diff eingeführt, siehe `build.md`: „Checkbox im Formular“). Keine Blockierung dieser Runde, aber zur Beobachtung vormerken, falls das Formular ohnehin angefasst wird.
2. [niedrig] `web/imkerei/src/pages/overview.tsx:95-101` (Due-Leerzustand) – „Stände“-Link im Browserbericht bei 45×48 px knapp unter dem Ziel (Brotkrume, bekannter Altbefund laut build.md); betrifft nicht die neue Übersichtsseite selbst, sondern eine Alt-Komponente.

## Prüfung
- **Material 3:** `overview.tsx`, `planning.tsx` (`ApiaryDue`, `Groups`) nutzen ausschließlich Tokens/Klassen aus `web/ui` (`text-title-large/-medium/-small`, `bg-surface-container-low`, `text-on-surface-variant`, `text-primary`, `Badge`, `Button`); keine festen Farbwerte oder Inline-Styles gefunden. `Groups` und `DueInspections`/`OfflineDue` werden wiederverwendet statt neu gebaut (`dueOfModule`/`dueOnDevice`-Helfer, `ApiaryDue` baut auf vorhandener `Groups`-Darstellung auf).
- **Überschriften-Hierarchie:** h1 „Übersicht“ (`PageHeader`), h2 je Abschnitt (`Section`, „Fällige Durchsichten“/„Hinweise“), h3 je Stand (`ApiaryDue`), h4 je Gruppe „Überfällig“/„Heute“ (`Groups level=4`) – entspricht Spec/Bedienung.
- **Menü:** `lib/nav.ts` fügt `{ to: '/', labelKey: 'nav.overview', icon: 'home', right: RIGHT_READ }` als ersten Eintrag ein, `activeItem('/')` liefert jetzt `'/'`; `home` ist laut `sdk/nav.md` ein gültiges Symbol für `<vos-nav>`. `nav.test.ts`/`app-nav.test.tsx` entsprechend angepasst (laut `build.md`).
- **i18n:** `nav.overview` und `overview.*` vollständig in `locales/de.json` und `en.json` vorhanden, Platzhalter (`{{item}}`, `{{date}}` usw.) in beiden Sprachen konsistent.
- **Bedienelemente/Ziele:** Links in `Due`/`Hints` nutzen durchgehend `min-h-12` (48 px); Lager-/Wartezeit-Hinweise verlinken klar auf `/inventory` bzw. `/hives/{id}`.
- **Browserbericht** (`WT/.cache/browsercheck/run3/report.md`, `report.json`): `imkerei/uebersicht` grün (Exit 0) in allen 4 Projekten (desktop/mobile × hell/dunkel), axe/console/CSP/Overflow-Selbsttest erkannt, 0 Befunde. Nur 3 Hinweise (keine Befunde) zu Zielgrößen < 48 px: Skip-Link (32×24), Brotkrume „Stände“ (45×48), Checkbox im Durchsicht-Formular (20×20) – laut `build.md` bereits bekannte Altlasten außerhalb der neuen Übersichtsseite, nicht durch dieses Diff verursacht.
- **Offline/PWA:** `OfflineOverview` zeigt Schnappschuss-Kopfzeile bzw. den klaren Hinweis „Ohne Netz ist die Übersicht nicht verfügbar …“ ohne Fehlerbildschirm, passend zur Spec. Keine externen Schriften/CDNs im Diff sichtbar.
- **Fehlerzustände:** Lager- und Wartezeit-Fehler blenden in `Hints` nur den jeweiligen Teil mit kurzem Text aus (`overview.stockError`/`overview.withdrawalError`), Rest der Seite bleibt nutzbar – entspricht Spec.

Urteil: OK

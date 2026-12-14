# UI-Review Runde 1
## Befunde
Keine Befunde hoch/mittel.

Geprüft: `web/app/src/components/module-publisher.tsx` (neu), `module-dialogs.tsx`, `module-update-dialog.tsx`, `pages/admin-modules.tsx`, Locales de/en, vitest- und e2e-Änderungen, Browsercheck-Berichte `WT/.cache/bc-aktionen/` und `WT/.cache/bc-update/` (beide Exit 0, 4/4 grün je Ablauf) samt Screenshots (Desktop/Mobil, hell/dunkel).

- Herausgeber-Zeile (`PublisherInfo`): nutzt nur Tokens (`text-on-surface-variant`, `bg-tertiary-container`/`text-on-tertiary-container`), Kennzeichen „Nicht von VereinOS“ mit Symbol (`ShieldAlert`) + Text, kein reines Farbsignal. `wrap-anywhere` auf dem Namen, in den Mobil-Screenshots bricht ein langer Herausgebername (hier `acme`) sauber um; Karte und Katalogeintrag zeigen es konsistent.
- Warnhinweis (`ThirdPartyWarning`): Material-3-Fehlercontainer (`bg-error-container`/`text-on-error-container`), Symbol + Text, kein Schließen-Knopf, Link zur Hilfeseite mit passendem Anker (`#nicht-von-vereinos` bzw. `#wechsel`), per vitest-Test (`compareDocumentPosition`) und Screenshots bestätigt vor den Rechten platziert; nicht bei `vereinos` gerendert (`return null`).
- Kontrast hell/dunkel: in den Screenshots (`07-modul-eines-anderen-anbieters.png`, mobil hell/dunkel) gut lesbar in beiden Themen; axe meldet „color-contrast (ungeprüft)“ für die betroffenen Container nur als Hinweis (axe kann Verschachtelung/teiltransparente Flächen nicht automatisch werten), kein Befund – optisch kein Kontrastproblem erkennbar.
- 360 px: Mobil-Screenshots (390×844, de) zeigen keine horizontale Rolle, Warnhinweis und Kennzeichen brechen um, bleiben vollständig lesbar; Bedienelemente (Installieren, Abbrechen, Hilfe-Link) wirken im Screenshot ausreichend groß; bestehender Hinweis „Ziele < 48 px (mobil)“ ist laut Build-Bericht unverändert zu vorher (Hilfe-Links), kein neuer Befund.
- Dialoge: `module-dialogs.tsx` (Installationszustimmung) zeigt Herausgeber + Kennzeichen + Warnung je Katalogeintrag; `module-update-dialog.tsx` zeigt Herausgeber + Kurzwarnung (`short`); beide über `PublisherInfo`/`ThirdPartyWarning` wiederverwendet statt neu gebaut.
- Scroll-Fix im e2e-Ablauf (`module-update.spec.ts`): vor dem letzten Check wird nach `window.scrollTo(0, 0)` gescrollt, damit die fixierte Leiste das Menü der Karte nicht verdeckt (Ursache: zusätzliche Herausgeber-Zeile verschiebt die Karte); Browsercheck-Report bestätigt 4/4 grün nach der Korrektur, kein offener axe-`target-size`-Befund mehr im Bericht.
- i18n: alle neuen Texte (`modules.publisher.*`, `jobCodes.publisher_differs`) in de + en vorhanden, inhaltlich deckungsgleich; Formatierungsplatzhalter `{{name}}` konsistent.
- PWA/CDN: keine neuen externen Schriften, Icons oder CDN-Abhängigkeiten (lucide-react bereits vorhandene Abhängigkeit).

Urteil: OK

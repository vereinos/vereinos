# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Exit 0)

Geprüft: Commits dd0c0751 und 981d784f, Gesamtstand gegen main.

## Befunde
Keine Befunde hoch/mittel.

Zur Behebung von Runde 1 (Dialoge verschwinden nach 409):
- `item.tsx`: Der `Dialog`-State hält `chargeId`, `openCents`, `creditCents` und `creditAfter` beim Öffnen fest. Gerendert wird nur noch nach `dialog.kind`, nicht mehr nach `credit` oder `current_charge_id`. Der Dialog bleibt also mit dem Fehlertext offen, auch wenn der neu geladene Verlauf Saldo 0 zeigt.
- Die neuen Tests ändern den Fake-Server vor dem 409 (Restzahlung, Erstattung des ganzen Guthabens). Sie warten auf den Neuladen-Aufruf und auf „Saldo0,00 €“ und prüfen dann Dialog und Text. Das deckt den Fall ab, den Runde 1 beanstandet hat.
- `creditAfter = max(0, amount − balance)` stimmt: Beim Storno von 90 € mit 30 € Ist und Saldo 60 € ergibt sich 30 €. Für die einzige stornierbare Fassung (die aktuelle) passt die Rechnung. Der Test mit 20 € Guthaben deckt sie ab.
- Der Hinweis „Nichts offen“ und der Satz zum Unterschied von Verrechnen und Erstatten sind getestet. Die Umbenennung zu „Fassung“ ist in Code, Locale, Tests und Doku durchgängig.

Zur Scroll-Anpassung in `guthaben.spec.ts`: Sie verdeckt kein echtes Problem.
- Der Klick auf „Stornieren“ scrollt die Seite bei 360 px, und die Krümel liegen dann unter der Kopfleiste. Das ist normales Verhalten einer mitlaufenden Leiste. Der Zielgrößen-Fund von axe betrifft ein Element, das der Nutzer mit Scrollen erreicht.
- Dieselbe Technik (`scrollTo(0, 0)` vor `vos.check`) steht schon in imkerei, sdk/nav, core/modul-rollen und module-update.
- Kein anderer Schritt der Datei ist betroffen. Die Schrittprüfung läuft weiter am Seitenanfang, wo die ganze Seite sichtbar ist.

1. [niedrig] web/e2e/flows/beitraege/guthaben.spec.ts:37 – Der Kommentar spricht von „too small target“. Genauer ist „vom Kopf verdeckt“. → Optional anpassen, kein Blocker.

Urteil: OK

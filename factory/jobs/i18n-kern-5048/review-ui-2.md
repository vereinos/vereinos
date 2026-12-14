# UI-Review Runde 2

Geprüft wurde ausschließlich Commit `5978a91` (Hinweis auf dem Sprach-Schritt des Einrichtungsassistenten):
`web/app/src/pages/club-wizard.tsx`, `web/app/src/locales/{de,en}.json`, `web/app/src/pages/club-wizard.test.tsx`, `web/app/src/test/render.tsx`.

## Befunde

Keine. Der Commit ändert nur Ablauflogik (`storeLanguage` wird jetzt abgewartet, neuer Zustand `languageFailed`) und zwei i18n-Texte (`clubWizard.language.saveFailed` de/en); es werden keine neuen DOM-Elemente, Klassen oder Stile eingeführt.

- **Material 3:** Keine neuen Farbwerte, Abstände oder Komponenten. Der Fehlerhinweis läuft weiter über den vorhandenen `<div aria-live="assertive">`-Block mit Tokens (`text-body-medium text-error`), der Button bleibt `@vereinos/ui/components/button`.
- **Responsiv:** Keine Layout-Änderung; der neue Text ist länger, steht aber in einem umbrechenden Block mit voller Breite (kein `truncate`/feste Breite) – kein Risiko für horizontales Scrollen ab 360 px.
- **Hell/Dunkel/Kontrast:** Unverändert, da nur bestehende Tokenklassen weiterverwendet werden.
- **Barrierefreiheit:** Der Hinweis bleibt – wie gefordert – auf Schritt 1 (Sprache) sichtbar, weil `leave()`/`submit()` bei Fehlschlag nicht navigieren; die `aria-live="assertive"`-Region kündigt ihn weiterhin an. „Weiter“, „Später“ und „Jetzt nicht“ warten konsistent (`busy`), ein zweiter Klick auf dieselbe Aktion geht ohne Konto weiter – das ist über Text (`{{action}}`-Platzhalter) und nicht nur über Farbe vermittelt.
- **PWA/Sprachen:** Keine externen Quellen; die neuen de/en-Texte sind vollständige Sätze, keine abgeschnittenen Strings, die lange Übersetzungen (z. B. Finnisch) im umbrechenden Container problematisch machen würden.

Im aktuellen `browsercheck --core`-Bericht (`.cache/browsercheck/20261109T102621Z`) gibt es nur vorbestehende Hinweise (Ziel < 48 px bei `input.size-5.accent-primary` in „Profil und Einstellungen“, axe „ungeprüft“ beim Benachrichtigungs-Badge) – diese betreffen nicht den Sprach-Schritt des Assistenten und keinen in Runde 2 geänderten Code; sie sind als Hinweise (kein Fehler) markiert und Exit 0 bestätigt.

Urteil: OK

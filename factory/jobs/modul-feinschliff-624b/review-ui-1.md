# UI-Review Runde 1
## Befunde
Keine. Die Änderungen nutzen durchgehend bestehende Design-Tokens (`text-error`, `text-body-medium`, `text-on-surface-variant`, `outline-ring`, `opacity-38`) und wiederverwendete Komponenten (`Button`, `Checking`, `HelpLink`); keine festen Farbwerte oder Inline-Styles gefunden.

- Wartezustand (`admin-modules.tsx`, `ModuleActions`): geklickter Knopf zeigt `<Checking />` (`auth.security.checking`), alle Knöpfe der Zeile `aria-disabled`, `opacity-38` nur bei Sperrgrund – wie in Spec/Akzeptanzkriterium 1 gefordert. Per e2e-Schritt „Wartet“ bestätigt (Screenshot zeigt Rückmeldung im Flow).
- Fehlerort (`data-action-error` unter der Knopfzeile bzw. unter „Alle Module sichern“, `aria-live="assertive"`, `empty:hidden`): einheitlich umgesetzt, Fehlerregion im `ModuleActionDialog` entfernt. Screenshot `06-wartet-fehler-unter-der-karte.png` zeigt den roten Fehlertext in beiden Farbschemata korrekt unter den Knöpfen der betroffenen Karte, nicht im Dialog.
- Terminal (`admin-terminal.tsx`, `terminal-confirm-dialog.tsx`): Ergebnisregion ist jetzt `role="status"`, wird erst nach Schließen/Entfernen von `inert` gefüllt (zweistufiges `shown`-Flag); `expired` erzeugt kein Dialog-Problem mehr. Deckt sich mit Akzeptanzkriterium 5.
- Hilfe (`docs/hilfe/{de,en}/module.md`): Abschnitt „Starten, anhalten und sichern“ jetzt Einleitungssatz + 5-Punkte-Liste; im gerenderten Screenshot (`07-hilfe.png`, 360 px) bricht die Liste sauber um, keine horizontale Rolle, Anker/Links erhalten.
- Fokusrahmen auf `<pre>` (`help.tsx`): nutzt vorhandene Fokus-Token (`focus-visible:outline-ring`, analog zu den bestehenden Link-Stilen), behebt den vorbestehenden axe-Befund „scrollable-region-focusable“ an Codeblöcken.
- Browsercheck-Berichte (`WT/.cache/browsercheck/module-aktionen/` und `terminal/`): beide Exit 0, 4/4 grün (Desktop/Mobil × Hell/Dunkel), CSP greift. Verbleibende Hinweise (axe „color-contrast (ungeprüft)“, `HelpLink`-Ziel < 48 px) sind laut Spec ausdrücklich „Nicht im Umfang“ und bereits vorbestehend, kein neuer Befund.
- 360-px-Screenshots zeigen keinen Umbruch-/Überlauf-Fehler der Knopfzeile oder der Fehlertexte; Beschriftungen bleiben lesbar.

Keine Hinweise auf neue feste Farben, neue externe Schriften/CDNs oder PWA-Regressionen in den geänderten Dateien.

Urteil: OK

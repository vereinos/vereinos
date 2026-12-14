# UI-Review Runde 1

## Befunde

Keine. Geprüft wurden `web/imkerei/src/pages/inspection-form.tsx` (Hinweis „Vorbelegt aus …“, Feldhinweise bei übernommenen Werten, Knopf „Übernommene Werte leeren“), `web/imkerei/src/components/plan-next.tsx` (Karte „Nächste Durchsicht planen“) und `web/imkerei/src/pages/hive-detail.tsx` (Einbindung der Karte), außerdem die i18n-Quellen (`locales/de.json`, `locales/en.json`) sowie der Browserbericht `WT/.cache/browsercheck/run1` mit Screenshots.

- **Material 3 / Tokens:** Neuer Code verwendet durchgehend Tokens und bestehende Komponenten (`Alert`/`AlertDescription`, `Button`, `Input`, `Field` aus `@vereinos/ui` bzw. `components/field.tsx`; Klassen wie `bg-surface-container-low`, `text-title-large`, `text-on-surface-variant`, `rounded-large`). Keine festen Farbwerte oder Inline-Styles gefunden.
- **Responsiv:** Screenshots 360 px (mobile-hell/-dunkel) und Desktop für „Durchsicht erfassen“, „Nächste Durchsicht vorgeschlagen“ und die Offline-Abläufe zeigen sinnvoll fließendes Ein-/Zwei-Spalten-Layout, keine horizontale Rolle, Formular bleibt bei 360 px lesbar.
- **Hell/Dunkel:** Beide Themen geprüft (Screenshots), Hinweis-Box, Karte und Formular wirken in beiden Themen konsistent und kontrastreich.
- **Barrierefreiheit:** Karte hat `aria-labelledby`, Fokus geht laut Code (`useEffect(() => heading.current?.focus(), [])`) nach dem Speichern auf die Kartenüberschrift, Rückmeldungen über `role="status"` (Karte „geplant“/„ohne Netz“ auf der Volk-Seite, „Übernommene Werte geleert.“ im Formular). Übernahme ist nicht nur farblich markiert, sondern per Text-Hinweis je Feld und Banner. Im Browserbericht (`report.json`) treten für die neuen Elemente (Karte, Hinweis-Banner, Feldhinweise) keine axe- oder Zielgrößen-Hinweise auf; die vorhandenen Hinweise (`target`/`axe`, z. B. Skip-Link, Checkbox-Inputs, Diagramm-Text) betreffen unveränderten Bestandscode und sind im Bericht als Hinweise, nicht als Befunde (0 Befunde je Lauf) ausgewiesen.
- **PWA:** keine externen Schriften/CDNs im Diff, CSP im Bericht unverändert `'self'` (+ lokaler API-Host).
- **Sprachen:** de/en-Schlüssel für `inspection.record.*` und `planNext.*` vollständig; deutscher Hinweistext „Vorbelegt aus der Durchsicht vom {{date}}: {{fields}}. Bitte prüfen.“ bricht laut Screenshot bei 360 px nicht um das Layout.
- **Browserbericht:** `exit-code` = 0, alle 76 Läufe (19 Abläufe × 4 Projekte) laut `report.json` `passed`, darunter `imkerei/planung`, `imkerei/planung-offline`, `imkerei/volk-offline`, `imkerei/bearbeiten-offline` mit je 0 Findings. Kleinere Beobachtung (keine UI-Änderung nötig): `report.md` listet in der Tabelle nur 3 von 19 Abläufen (am-stand, bearbeiten-offline, behandlungen) statt aller, obwohl `report.json` alle 76 Läufe als „passed“ enthält – das ist ein Darstellungsproblem des `report.md`-Tools, nicht der geprüften Oberfläche, und ändert nichts am Gesamturteil.

Urteil: OK

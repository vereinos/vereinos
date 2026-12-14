# UI-Review Runde 1

Betroffen: `web/app/src/pages/connect.tsx`, `web/app/src/lib/mcp.ts`, `web/app/src/locales/{de,en}.json`, zugehörige Tests. Änderung ergänzt zwei neue Kern-Werkzeuge (`my_events`, `my_unread`) in der Liste auf `/verbinden` und zeigt unter `my_events` denselben Personen-Hinweis wie bei Modulwerkzeugen.

## Befunde

Keine. Im Einzelnen geprüft:

- **Material 3:** Der neue Hinweis-Block (`<span className="block text-body-small text-on-surface-variant" data-personal="">`) ist exakt der bestehende Block, der schon für `moduleTools[].personal` verwendet wird (gleiche Klassen, gleicher i18n-Schlüssel `mcp.connect.personal`) – echte Wiederverwendung, keine neue Komponente, keine festen Farben oder Inline-Styles.
- **Responsiv:** Screenshot `mobile-hell/02-zustimmung.png` (360 px) zeigt die erweiterte Liste ohne Umbruchprobleme oder horizontales Scrollen; die Liste wächst nur vertikal.
- **Hell/Dunkel:** `desktop-hell`, `desktop-dunkel`, `mobile-hell`, `mobile-dunkel` für `core/ki-anwendungen` jeweils „passed“ laut Browsercheck-Bericht (`.cache/browsercheck/20261111T073218Z/report.json`); die axe-Kontrast-Hinweise in diesem Bericht betreffen andere Stellen (Dialog „Trennen bestätigen“, Benachrichtigungs-Badge auf `/konto/sicherheit`) und sind nicht Teil dieser Änderung.
- **Barrierefreiheit:** Hinweistext ist reiner Zusatztext im selben `<li>` (kein eigenes interaktives Element, kein Fokus-Handling nötig); Information steht als Text, nicht nur über Farbe. `connect.test.tsx` prüft den Hinweis per `data-personal` und Text.
- **PWA:** keine externen Schriften/CDNs hinzugefügt, nur lokale Tokens und i18n-Strings.
- **Sprachen:** de- und en-Texte vorhanden (`mcp.tools.my_events`, `mcp.tools.my_unread`); der Hinweistext selbst ist unverändert und bereits für längere Übersetzungen erprobt (Modulwerkzeuge nutzen ihn seit längerem); keine neuen Layout-Zwänge (Flex-Spalte, kein fixer Breite/Höhe).

Insgesamt unauffällige, konsequente Wiederverwendung eines bestehenden Musters.

Urteil: OK

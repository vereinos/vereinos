# UI-Review Runde 1

## Befunde

Betroffen: `web/app/src/pages/role-edit.tsx`, `web/app/src/components/editor-page.tsx`, `web/app/src/components/role-editor.tsx`, `web/app/src/pages/roles.tsx`, `web/app/src/app.tsx`, `web/app/src/locales/{de,en}.json`.

Geprüft:
- **Material 3 / Tokens:** Nur Klassen aus `web/ui`-Token-Set (`text-title-large`, `bg-secondary-container`, `text-on-surface-variant`, `outline-ring` usw.), keine Hex-/RGB-Werte oder `style=`-Attribute im Diff gefunden. `Button`, `TextField`, `Dialog`, `ConfirmDialog`, `HelpLink`, `PageHeading` werden wiederverwendet statt neu gebaut; die neue `EditorPage`-Hülle ist bewusst generisch für den späteren „nur am Computer“-Zustand.
- **Responsiv:** Layout mit `max-w-3xl`, `flex-col`, `wrap-anywhere`/`flex-wrap`, kein `grid` mit fixen Spaltenbreiten außer dem zweispaltigen `dl` in der Zusammenfassung (`auto_1fr`, bricht bei langen Werten durch `wrap-anywhere`). Checkbox-Zeilen und Gruppenköpfe sind `min-h-12` (≥48 px). Keine festen Breiten, die bei 360 px Probleme machen würden.
- **Hell/Dunkel & Kontrast:** Ausschließlich semantische Token-Paare (`bg-surface-container-low`/`text-on-surface-variant` usw.), die laut Theme-System für beide Modi passend kontrastiert sind; kein Befund.
- **Barrierefreiheit:** Schrittweise Formularführung mit `aria-live` für Zähler-Ansagen und Fehler, `aria-expanded`/`aria-controls` an den Gruppenköpfen, `fieldset`/`legend` je Gruppe, `aria-describedby` verknüpft Erklärung, „benötigt“-Hinweis und Sperrgrund korrekt, Fokus wandert beim Schrittwechsel auf die Überschrift, Rückfragedialog hat sinnvollen Fokus (siehe `DiscardDialog`/`ConfirmDialog`). Checkbox-Zustand ist nicht nur farblich markiert, sondern durch Text ergänzt (Zähler, „automatisch ergänzt“, „benötigt: …“).
- **PWA/Ressourcen:** Keine neuen externen Schriften, Icons oder CDN-Referenzen; `lucide-react`-Icon wie im restlichen Code üblich.
- **Sprachen:** de/en-Schlüssel sind vollständig deckungsgleich (automatisierter Abgleich: keine fehlenden Schlüssel in beide Richtungen); lange Texte sind über `wrap-anywhere`/`flex-wrap` abgesichert, die Hilfe-Anker (`#voraussetzungen`, `#ausweitung`) existieren in beiden Sprachdateien unter `docs/hilfe/de|en/rollen.md`.

Keine Befunde mit Schweregrad hoch oder mittel gefunden.

Urteil: OK

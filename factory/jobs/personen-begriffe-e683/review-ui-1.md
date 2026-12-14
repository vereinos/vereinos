# UI-Review Runde 1
Statisch geprüft (Diff main...HEAD: id-details, role-editor, roles, role-edit, module-catalog, module-guest-rights, module-install-wizard, module-update-dialog, member-edit).

## Befunde
1. [niedrig] web/app/src/pages/role-edit.tsx (Summary, `{t('roles.editor.id')}:`) – Doppelpunkt fest im Code, nicht über i18n → Schlüsselwert mit Doppelpunkt oder `<dt>/<dd>` verwenden.
2. [niedrig] web/app/src/components/role-editor.tsx (RightLabel) und role-edit.tsx (Removed, label) – mehrere gleichlautende Einträge „Ein weiteres Recht (unter „Details“)“ untereinander sind nicht unterscheidbar; der Text verweist auf „Details“ auch dort, wo es nur indirekt (Karte darunter) steht → akzeptabel, ggf. Modulname anhängen, wenn bekannt.
3. [niedrig] web/app/src/components/id-details.tsx – `<summary>` ohne eigenen sichtbaren Fokusstil; es gilt der Browser-/Basis-Fokusring (tokens.css:221 setzt `outline-color`) → im Browsercheck bestätigen, dass der Ring auf `summary` sichtbar ist.
4. [niedrig] web/app/src/components/module-catalog.tsx / module-update-dialog.tsx – IdList enthält alle Kennungen, die Liste oben nur Klartext; bei Mischung bekannt/unbekannt fehlt die Zuordnung → akzeptabel, da Kennungen nur Zusatz sind.

Positiv:
- Nur Tokens (text-label-large, text-primary, text-on-surface-variant, text-body-*), keine festen Farben, keine Inline-Styles; eine gemeinsame Komponente `IdDetails` ersetzt die lokale Kopie im Installationsassistenten (Wiederverwendung).
- 360 px: `summary` min-h-12 (48 px), Kennungen mit `wrap-anywhere`, Name/Modulname ebenfalls `wrap-anywhere`/`min-w-0`; keine horizontale Rolle zu erwarten, auch bei langen deutschen/finnischen Texten und CJK. Kennungen mit `translate="no"`.
- Barrierefreiheit: natives `<details>/<summary>` (Tastatur, Rolle, Zustand ohne Zusatzcode); bei Kennungsfehler öffnet `focusId()` das Details vor dem Fokus (Zeilen 228-232, 309, 363), sodass Fehler nicht in zugeklapptem Bereich versteckt bleibt; Feld behält Label, Hinweis, Fehlertext. Information nicht nur über Farbe.
- Offline/PWA: keine externen Schriften oder Ressourcen hinzugefügt.
- Hell/Dunkel: nur Tokenfarben, daher Kontrast über Themen abgedeckt.

Urteil: OK

# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `web/chat/src/components/group-info.tsx`, `menu.tsx`, `add-members.tsx`, `new-group.tsx`,
`new-role-group.tsx`, `confirm-dialog.tsx`, `locales/{de,en}.json` sowie der Browsercheck-Bericht
unter `WT/.cache/browsercheck/chat-r1/report.md` (20/20 grün: 360 px/Desktop, hell/dunkel, axe, CSP,
Konsole, kein Überlauf).

- **Menü ⋮ in der Gruppeninfo:** nutzt die vorhandene `Menu`-Komponente (WAI-ARIA „Menu Button“,
  Rollen `menu`/`menuitem`, Pfeiltasten/Home/End/Escape, Fokus kehrt zum Knopf zurück) statt eines
  Neubaus. `aria-label` „Aktionen für {{name}}“ ist eindeutig je Zeile. Knopf (`size="icon"`) und
  Menüpunkte (`min-h-12`) sind ≥ 48 px. Nur Material-3-Tokens (`bg-surface-container`,
  `text-on-surface`, `hover:bg-on-surface/8` usw.), keine festen Farben oder Inline-Styles.
- **Fokus nach Dialogabschluss:** `ConfirmDialog` merkt sich generisch das auslösende Element und
  fokussiert es wieder, sonst den übergebenen `fallback` (hier die Mitgliederüberschrift). Für
  „Entfernen“ (Zeile verschwindet) greift der Fallback, für „Leitung übergeben“ (Zeile bleibt)
  bekommt der Menüknopf automatisch den Fokus zurück – deckt die Spezifikation in beiden Fällen ab.
- **Ladezustand „Gruppe anlegen“:** Knopftext wechselt zu „Wird angelegt …“/„Creating …“ (i18n,
  kein hartkodierter Text), Knopf bleibt über `disabled={busy}` gesperrt, zusätzlich eine
  Ref-Sperre (`sending`) gegen einen zweiten Klick vor dem erneuten Render. Gleiche Lösung in
  `new-group.tsx` und `new-role-group.tsx`.
- **Sichtbare Bestätigung beim Hinzufügen:** Der Text „{{name}} ist jetzt in der Gruppe.“ steht
  jetzt dauerhaft im DOM unter der Suche (`role="status"`, `text-primary`, `break-words`, kein
  `sr-only`) und wird bei der nächsten Aktion (Tippen in der Suche, nächstes Hinzufügen) geleert.
  `text-primary` ist ein in `web/ui` definiertes M3-Token (auch sonst im Projekt verwendet) und
  erfüllt als normaler Text auf `surface` den Kontrast.
- **Mitgliederzeile:** Name trägt `truncate`/`min-w-0 flex-1`, Status „Leitung“ und das Menü sind
  `shrink-0` – bei 360 px und langen Übersetzungen (de/fi) oder anderen Schriftsystemen (zh/el/bg)
  bricht die Zeile nicht um bzw. läuft nicht über; Dialogtitel/-text nutzen `break-words`.
- Keine neuen externen Schriften/CDNs, CSP unverändert streng (`report.md`: CSP-Header enthält nur
  `'self'` und die lokale Entwicklungs-URL).

Die axe-Hinweise „aria-valid-attr-value (ungeprüft)“ im Bericht betreffen die bereits vorhandene
Komponente `aria-controls`/`useId` und sind laut Build-Notizen vorbestehend, nicht durch diese
Änderung verursacht; der Lauf ist insgesamt grün.

Urteil: OK

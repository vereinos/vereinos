# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `stock-item-dialog.tsx` (Lager „Vorhandenes Mittel“ – Label „Einheit des Mindestbestands“ statt verstecktem `aria-label`, Feldpaar mit `medium:grid-cols-2` statt fester `[minmax(0,1fr)_auto]`-Spalte, damit es unter 768 px untereinander statt gequetscht nebeneinander steht), `treatment-fields.tsx` (Hinweise „Wartezeit unbekannt …“ und „Ohne Charge fehlt sie im Bestandsbuch.“ über das bestehende `hint`-Prop von `Field`, also `aria-describedby`, keine Information nur über Farbe), `action-form.tsx`, `feed-types.tsx`, `treatment-products.tsx` (Mengenfelder über neuen `numberText`-Helfer, sprachabhängig, kein `maximumFractionDigits`-Runden mehr), `lib/actions.ts` (Listenanzeige nutzt `enteredQuantity`/`enteredUnit`).

- `medium:`-Breakpoint ist das in diesem Modul durchgängig verwendete Raster-Präfix (u. a. `treatment-fields.tsx:252`, `treatment-products.tsx:133/163`, `hive-form.tsx:92`, `apiary-form.tsx:118`), keine Ad-hoc-Lösung.
- Keine festen Farben oder Inline-Styles in den geänderten Dateien; alle neuen Texte in `locales/de.json` und `en.json` (de Quelle), `i18n.test.tsx` laut Build-Protokoll grün.
- `inventory.test.tsx` greift jetzt über `field()`/`getByLabelText` statt über ein verstecktes `aria-label` auf das Einheit-Select zu – damit gibt es laut Akzeptanzkriterium 10 genau ein sichtbares Label „Einheit“ und eines „Einheit des Mindestbestands“.
- Browserbericht `WT/.cache/browsercheck/sammel/report.md`: Exit 0, alle 12 Abläufe (am-stand, bearbeiten-offline, behandlungen) in allen vier Projekten (Desktop/Mobil × hell/dunkel) grün, 0 Befunde. Die vorhandenen Hinweise (axe ungeprüft, Ziele < 48 px mobil) betreffen bestehende Leisten-/Karten-Elemente außerhalb dieses Diffs, nicht die geänderten Dialoge.
- Keine neuen externen Schriften/CDNs, keine PWA-relevanten Änderungen in diesem Diff.

Urteil: OK

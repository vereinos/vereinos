# UI-Review Runde 1

## Geprüft
`web/app/src/{pages,components,lib}/*` für Gast-Oberfläche: `guest-accept.tsx`, `guest-start.tsx`, `guest-access.tsx`, `guest-layout.tsx`, `guest-passkey.tsx`, `my-helpers.tsx`, `helper-invite-dialog.tsx`, `helper-invite-reminder.tsx`, `share-link.tsx`, `admin-club.tsx`, `accounts.tsx`, `settings-menu.tsx`, `dialog.tsx`, `add-passkey-dialog.tsx`, `desk-items.tsx`, `security.tsx` sowie `locales/{de,en}.json`.

## Befunde
Keine Befunde der Stufe „hoch“ oder „mittel“.

Beobachtungen ohne Handlungsbedarf:
- Material-3-Tokens durchgängig genutzt (`bg-surface-container*`, `text-on-surface-variant`, `bg-secondary-container` usw.), keine Inline-Styles, keine Hexfarben im Diff (per `grep` auf `style=`/`#hex`/`rgb(` geprüft – kein Treffer).
- Kennzeichen „Gast“ (Meine Helfer, Konten) steht als Text in einem Chip, nicht nur farblich kodiert; ebenso die Passkey-ja/nein- und Geräte-Hinweise.
- Bestehende Komponenten wiederverwendet statt neu gebaut: `ConfirmDialog`/`RenameDialog` aus `security.tsx`, `DataExportPanel`, `AddPasskeyDialog`, `QRCode` (unverändert, zeichnet bewusst immer dunkel-auf-hell für Scanbarkeit, mit Begründung kommentiert), `Dialog` mit Fokus je `step`.
- Responsiv: Karten/Listen in `flex flex-col`, Aktionsleisten mit `flex-wrap`, Knöpfe `w-full medium:w-auto` bzw. `wrapButtonClass` für lange Übersetzungen; `wrap-anywhere` an allen Text-Stellen mit Nutzereingaben/Namen (Datenschutz schreibt vor: kein `title`/URL, React escaped). QR-Code `size-64 max-w-full` passt bei 360 px (328 px nutzbare Breite abzüglich Padding).
- Bedienziele: Eingabefeld-Höhe `min-h-14`, `Button`-Standardhöhe sowie `min-h-12` bei Menüpunkten/Switch-Zeile/Sprachradios erfüllen ≥48 px; `desk-items.tsx` wurde in dieser Runde eigens auf 48 px nachgezogen (Fund aus dem eigenen Build, siehe build.md).
- Fokus: `GuestLayout` setzt den Fokus bei jedem Schrittwechsel (`step`) auf die Überschrift (`tabIndex={-1}`, `focus:outline-hidden` nur zur Vermeidung doppelter Ringe, Fokusring kommt über die globale Klasse); Menü/Dropdown in `GuestMenu` mit Escape-Schließen, Fokus auf erstes Element, Klick außerhalb schließt.
- Formulare mit Labels/Hints/Fehlertexten (`TextField`), Live-Regionen (`aria-live`) für Status/Fehler getrennt, `role="alert"`/`role="status"` korrekt verteilt.
- PWA/Datenschutz: Token nur im Speicher (`useFragmentToken`), nie in `localStorage`/Log; einzige `localStorage`-Nutzung sind Konto-ID + Wahl für „Später“/„Jetzt nicht“ (laut Build-Notiz), keine externen Schriften/CDNs im Diff sichtbar.
- Hell/Dunkel und 360 px/Desktop laut Build-Protokoll bereits mit `./scripts/browsercheck --core` (alle vier Projekte) grün inkl. axe, CSP, Konsole – deckt sich mit den hier gesichteten Klassen (keine festen Farben, die das in Zweifel zögen).

Nicht geprüft, weil außerhalb des Diffs: `components/qr-code.tsx` (unverändert), globale Theme-Tokens in `web/ui`.

Urteil: OK

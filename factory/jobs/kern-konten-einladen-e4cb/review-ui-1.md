# UI-Review Runde 1

## Befunde

Keine Befunde. Die Oberfläche (`/konten`, `/einladung`, Abschnitt „Zugang zur Verwaltung“ in `member-edit.tsx`, `invite-dialog.tsx`, Willkommenshinweis in `security.tsx`) wurde geprüft:

- **Material 3:** Ausschließlich Tokens aus `web/ui` (`bg-surface-container-low`, `bg-tertiary-container`, `text-on-*`, `rounded-large`/`rounded-medium`/`rounded-extra-small`, `text-title-*`/`text-body-*`). Keine Inline-Styles, keine Hex-/RGB-/HSL-Werte in den neuen Dateien. `Dialog` und `QRCode` werden wiederverwendet statt neu gebaut; `Button`-Varianten (`outline`, `ghost`) existieren bereits in `web/ui`.
- **Responsiv:** `flex-wrap`, `min-w-0` + `wrap-anywhere` an den Stellen mit Mitglieds-/Anzeigenamen (lange Übersetzungen, CJK/Griechisch/Bulgarisch brechen das Layout nicht); Buttons über das `size-default`-Preset (`min-h-12`), Eingabefeld im Einladungsdialog `min-h-14` – alle Bedienelemente ≥ 48 px. QR-Code `size-64 max-w-full`, kein horizontaler Überlauf bei 360 px laut Build-Protokoll (Browser-Prüfung Runde 1).
- **Hell/Dunkel:** nur semantische Tokens (`on-surface`, `on-surface-variant`, `on-tertiary-container`, `on-error-container`), keine fixen Farben – funktioniert in beiden Themen ohne Zusatzaufwand.
- **Barrierefreiheit:** sichtbarer Fokus über `focus-visible:outline-*` (Link in `MemberLink`, Linkfeld im Dialog); Labels (`label htmlFor` im Dialog, `TextField` mit Hinweistext in `invite.tsx`); Rollen (`role="status"`, `role="alert"`, `role="note"`) und `aria-live`-Regionen für Status/Fehlermeldungen; `aria-label` am Widerrufen-Button mit Namen; Zustände (kein Zugang/eingeladen/Konto) über Text und Icon, nicht nur Farbe; `aria-disabled` statt `disabled` erhält den Fokus (konsistent mit `member-form.tsx`).
- **PWA/CSP:** keine externen Schriften, CDNs oder URLs in den neuen Dateien; der QR-Code wird lokal aus vom Kern gelieferten Bitdaten als SVG gerendert (kein externer Dienst); `navigator.clipboard` ist eine Browser-API ohne Netzwerkzugriff und degradiert mit Hinweistext bei Fehler.
- **Sprachen:** `de.json`/`en.json` vollständig und deckungsgleich (Schlüsselvergleich ohne Abweichung); Texte für lange Strings durch `wrap-anywhere`/`flex-wrap` abgefangen.

Urteil: OK

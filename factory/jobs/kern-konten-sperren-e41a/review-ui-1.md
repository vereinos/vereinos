# UI-Review Runde 1

## Befunde

Geprüfte Dateien: `web/app/src/components/account-actions.tsx` (+ `.test.tsx`), `web/app/src/components/dialog.tsx`, `web/app/src/lib/accounts.ts`, `web/app/src/pages/accounts.tsx`, `web/app/src/pages/sign-in.tsx`, `web/app/src/pages/member-edit.tsx`, `web/app/src/locales/{de,en}.json`.

- **Material 3 / Tokens:** Keine festen Farben oder Inline-Styles gefunden (grep auf `#`, `rgb(`, `hsl(`, `style=` in den geänderten Dateien ergab nichts). Status-Chip nutzt `bg-error-container`/`text-on-error-container`, ein bereits andernorts (`sign-in.tsx`, `account-roles.tsx`, `recover.tsx`, `invite.tsx`) verwendetes Tokenpaar – kein neues Kontrastrisiko. `account-actions.tsx` baut nichts neu, sondern verwendet `Button` und `Dialog` aus `web/ui`/`components` wieder. `dialog.tsx` bekommt nur ein zusätzliches optionales Prop `initialFocus`, die bestehende M3-Struktur (native `<dialog>`, `showModal`, Tokens) bleibt unverändert.
- **Responsiv (360 px / Desktop):** Status-Chip-Zeile und Aktions-Buttons stehen in `flex flex-wrap gap-2`-Containern, zusammen mit den Rollen-Chips (#43, ebenfalls `flex flex-wrap`) in einer vertikal gestapelten `<li>`. Bei 360 px brechen die Zeilen um, es entsteht keine horizontale Rolle; auf Desktop nutzt die Liste die vorhandene Breite der Sektion. Die Dialogbreite ist weiterhin `w-[calc(100vw-2rem)] max-w-lg`, funktioniert also auch schmal.
- **Bedienelemente ≥ 48 px:** `Button`-Default (`min-h-12` = 48 px) wird für Sperren/Entsperren/Löschen verwendet, kein `size="icon"` ohne Text. Erfüllt.
- **Hell/Dunkel:** Keine neuen harten Farbwerte, nur Tokens, die in beiden Themes definiert sind (`tokens.css`); kein spezifisches Hell/Dunkel-Problem erkennbar.
- **Barrierefreiheit:** Jede Aktionsschaltfläche hat `aria-label` mit Anzeigenamen; Rückfrage-Dialog je Aktion mit Standardfokus auf „Abbrechen“ über das neue `initialFocus`-Prop (per `useEffect`/`.focus()` korrekt umgesetzt, Fokus kehrt beim Schließen zum Auslöser zurück). Status wird nicht nur über Farbe vermittelt (Schloss-Icon + Text „Gesperrt“ + Grundtext). Meldungen laufen über vorhandene `aria-live`-Regionen in `accounts.tsx`/`sign-in.tsx`. Escape schließt den Dialog korrekt über `onCancel`. Tastaturbedienung ist in `account-actions.test.tsx` durch Fokusprüfungen (`document.activeElement`) abgedeckt.
- **PWA / keine CDNs:** Nur `lucide-react`-Icons (bereits Projektabhängigkeit) und lokale i18n-Strings, keine externen Schriften oder CDN-Verweise hinzugekommen.
- **Sprachen:** `de.json` und `en.json` enthalten vollständige, parallele Einträge unter `accounts.manage.*`; es gibt im Projekt aktuell nur de/en (keine fi/zh/el/bg-Locales), daher kein zusätzliches Risiko durch andere Schriftsysteme. Die längeren deutschen Sätze (z. B. Sperr-/Löschtexte) stehen in normal umbrechenden `<p>`-Elementen, nicht in starren Breiten – kein Umbruchproblem zu erwarten.
- **Zusammenspiel mit Rollen-Chips (#43):** `AccountRoles` blendet bei `status=disabled` den „Vergeben“-Button aus (`editable = canWrite && !isDisabled(account)`), wie in der Spec als Schnittstellen-Punkt verlangt. Rollen-Chips und Konto-Aktionen stehen untereinander in eigenen `flex flex-wrap`-Zeilen innerhalb derselben `<li>`, kein Überlauf zu erwarten, auch wenn ein Konto viele Rollen und gleichzeitig „Entsperren“+„Löschen“ zeigt.
- **Tests:** `pnpm test` (vitest) lokal grün (19 Dateien, 282 Tests), inkl. `account-actions.test.tsx` mit den in der Spec (AK13) geforderten Fällen (Chip+Grund, Aktionen je Zustand, keine Aktion bei eigenem Konto/`may_manage=false`, Rückfrage, `reauth_required`-Wiederholung, Fehlermeldungen inkl. Neuladen bei `not_found`/`member_left`, de+en).

Keine Befunde mit Schweregrad „hoch“ oder „mittel“ gefunden.

Urteil: OK

# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `web/imkerei/src/components/foreign-entries.tsx` (neu), `components/layout.tsx` (`bare`), `app.tsx`, `locales/de.json`/`en.json` (`foreignEntries.*`, `queue.wrongAccountCount_*`), `pages/queue.tsx`.

- **Material 3:** Nur Tokens aus `web/ui` (`text-headline-small`, `text-body-large`, `text-body-medium`, `text-on-surface-variant`). Keine Inline-Styles, keine festen Farbwerte. Komponenten wiederverwendet: `Button` (`variant="destructive"`, Standardgröße `min-h-12` = 48 px), `Alert`/`AlertDescription`, `ConfirmDialog`. Kein Neubau vorhandener Bausteine.
- **Responsiv:** `flex flex-col items-start gap-4` und `flex flex-wrap gap-2` für die Knöpfe; lange Übersetzungen (de/en) brechen durch `whitespace-normal` auf den Knöpfen und fließenden Text um, keine feste Breite, keine horizontale Rolle zu erwarten. Knöpfe erfüllen die 48-px-Vorgabe über die gemeinsame `Button`-Komponente.
- **Hell/Dunkel:** Ausschließlich Tokens (`bg-destructive`, `text-on-surface-variant` usw.) aus dem gemeinsamen Theme, daher in beiden Modi mit dem erwarteten Kontrast konsistent zum Rest der App.
- **Barrierefreiheit:** Titel+Text in `role="alert"`, Autofokus auf dem sicheren Primärknopf wie in der Spezifikation gefordert; `ConfirmDialog` mit Fokus auf „Abbrechen“ (bestehende, geprüfte Komponente); Fehlertexte ebenfalls in `role="alert"`; `useTitle` setzt den Dokumenttitel, da keine Routen-Navigation stattfindet. Keine Information nur über Farbe (destruktive Aktion ist zusätzlich durch Text und Rückfrage erkennbar). `Layout bare` entfernt Menü und Warteschlangen-Chip korrekt, TopBar mit Sprungmarke bleibt erhalten.
- **PWA/Offline:** Seite zeigt nur die lokal vorhandene Anzahl, lädt nichts nach (Test bestätigt `GET /api/me` als einzigen Aufruf); Verwerfen funktioniert auch offline (`offlineOk`); Anmelden mit vorigem Konto scheitert kontrolliert mit Hinweistext statt Navigation, wenn `/logout` fehlschlägt. Keine externen Schriften/CDNs eingeführt.
- **Sprachen:** Pluralformen (`_one`/`_other`) in de und en vollständig für `foreignEntries.*` und `queue.wrongAccountCount_*`; längere deutsche Sätze passen durch flexibles Layout ohne feste Breiten/Höhen.
- **`/queue` bei `wrongAccount`:** zeigt jetzt nur die Anzahl statt Namen/Notizen, Verwerfen-Dialog wird in diesem Zustand nicht mit Inhalten befüllt (Zustandslogik in `pages/queue.tsx` entsprechend angepasst).

Keine Befunde der Stufe „hoch“ oder „mittel“.

Urteil: OK

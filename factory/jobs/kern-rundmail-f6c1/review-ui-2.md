# UI-Review Runde 2
Geprüft: Nacharbeit in `web/app/src/pages/admin-broadcast.tsx` (Mailbox-Hinweis, Vorschau mit Fußtext/Widerspruchs-Hinweis, Fehlertexte), Route/Kachel mit `somewhere` (`app.tsx`, `destinations.ts`, `lib/admin.ts`). Browsercheck `20261120T135213Z` (core/rundmail) und `…T135250Z` (core/abmelden): je Exit 0, 4/4 grün (360 px/Desktop, hell/dunkel).

## Befunde
1. [niedrig] admin-broadcast.tsx:484 – Fußtext mit `whitespace-pre-wrap` ohne `break-words`; ein sehr langer Vereinsname ohne Leerzeichen könnte bei 360 px überlaufen. → `break-words` ergänzen.
2. [niedrig] Browsercheck-Hinweis „axe ungeprüft 1“ (Dialog-Kontrast) besteht fort; Tokens sind Standard. → bei Gelegenheit manuell prüfen.
3. [niedrig] admin-broadcast.tsx (Select) – weiterhin eigener Select-Nachbau; Bauteil in `web/ui` später anlegen.

## Zusammenfassung
- Material 3: nur Token-Klassen (`text-primary`, `text-error`, `border-outline-variant`, `rounded-medium`), keine festen Farben/Inline-Styles; Link `min-h-12`.
- Mailbox-Hinweis: Info-Icon `aria-hidden`, Information als Text, Link zur Einrichtung nur mit Recht, sonst Hinweistext; Zeile umbricht (`items-start`, `shrink-0`).
- Vorschau: Zähler als Liste, Betreff/Text `break-words`, Hinweise als Text statt nur Farbe, Fehler `text-error` mit Text und Live-Region; Knöpfe wrappen (`flex-wrap`).
- Route/Kachel mit `somewhere`: reine Sichtbarkeitslogik, keine UI-Änderung; Rechte-Guard greift, Kachel mit Hinweistext.
- Barrierefreiheit, PWA/Offline, Sprachen: wie Runde 1, keine neuen Mängel.

Urteil: OK

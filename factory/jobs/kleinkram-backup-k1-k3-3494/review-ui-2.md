# UI-Review Runde 2
Geprüft: Commit 51e16c0c (Oberfläche: backup-setup-dialog.tsx, offsite-wizard.tsx, admin-backup.tsx, Locales).

## Befunde
1. [niedrig] web/app/src/locales/de.json:4518 und en.json:4518 – Schlüssel `next` ist zwei Leerzeichen zu weit eingerückt (reine Formatierung, keine Wirkung) → beim nächsten Anfassen angleichen.
2. [niedrig] web/app/src/components/backup-setup-dialog.tsx:293 – neuer Satz nutzt `text-body-medium text-on-surface-variant` (Tokens, kein Inline-Style, kein fester Farbwert), steht als normaler Absatz im Fluss und bricht auf 360 px um. Kein Handlungsbedarf; der Satz ist länger in Finnisch, aber umbruchsicher. Kein Befund, nur bestätigt.
3. [niedrig] web/app/src/pages/admin-backup.tsx:362 – der Hinweis bleibt als `role="status"` mit `empty:sr-only` immer im DOM; ohne Passwort bleibt er leer, es entsteht keine leere Fläche und kein Layoutsprung. Screenreader bekommen die Meldung nur, wenn ein Passwort eingegeben war. Kein Handlungsbedarf.

## Bewertung
- Material 3: nur Tokenklassen, vorhandene Komponenten, keine festen Farben.
- Responsiv/Sprachen: reiner Textabsatz, umbricht; Bedienelemente unverändert.
- Hell/Dunkel: `on-surface-variant` auf Dialog-Fläche ist ein Standardpaar, Kontrast unverändert zum übrigen Fließtext.
- Barrierefreiheit: Satz steht vor den Schaltflächen im Lesefluss; Information nicht nur über Farbe.
- PWA: keine externen Ressourcen, kein Netzbezug neu.
- Text über i18n (de + en vorhanden, `discard.text` ohne „vernichten“).

Urteil: OK

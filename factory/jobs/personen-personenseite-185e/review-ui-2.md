# UI-Review Runde 2
Statische Prüfung der Behebungen aus Runde 1. Kein Browserlauf.

## Befunde
1. [behoben] Befund 1 (Überlauf): `chipClass` in person-access.tsx:53 hat `max-w-full`, die Herkunfts-Spans (Zeilen 492–528) haben `wrap-anywhere`, der Gruppen-Span zusätzlich `min-w-0`, der Link `chipLinkClass` (Zeile 355) ebenfalls `wrap-anywhere`.
2. [behoben] Befund 2 (Trefferfläche): Rollen- und Gruppen-Links nutzen `chipLinkClass` mit `min-h-12` (48 px). Der negative Rand `-my-2` hält den Chip kompakt.
3. [behoben] Befund 3 (Ansage): member-groups.tsx:290 ist ein immer gerendertes `role="status"` mit `empty:hidden`. Hinweis und Fehler werden angesagt.
4. [behoben] Befund 5 (Grund-Chips): person-rights.tsx:198–200 rendert die Gründe als `<ul>`/`<li>`. Die Chips haben `wrap-anywhere`.
5. [niedrig] Befund 4 bleibt offen. Der Kontrast der gesperrten Begründung im Dunkel-Thema ist statisch nicht prüfbar → axe im `./scripts/browsercheck` bestätigen. Das blockiert nicht.

Urteil: OK

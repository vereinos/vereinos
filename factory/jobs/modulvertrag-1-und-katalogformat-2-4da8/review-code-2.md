# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Commit d5d09baad, Arbeitsbaum sauber). ./scripts/browsercheck nicht erneut ausgeführt (laut Auftrag; der Kalender-Ablauf in `--core` scheitert nur abends und steht im Backlog).

## Befunde aus Runde 1
1. [mittel] Schlüsselwechsel nur aus `rotated` – behoben. `syncKey` vergleicht nach jedem Abrufversuch den Stand des Supervisors (nur `source: browser`) mit `module_publishers`; Tests decken verlorene Antwort, `catalog import` mit `not_newer`, nicht erreichbaren Anbieter und Antwort ohne `rotated` ab, je genau ein Eintrag und eine Mitteilung pro Konto, dazu die Gegenfälle (Server-Anbieter, unbekannt).
2. [niedrig] Alte `<p>.replacement` – behoben: an den Schlüssel gebunden (zweite Zeile), Test `TestReplacementKeyStale`.
3. [niedrig] Rückweg auf 2026.12.5 – behoben (Doku).
4. [niedrig] `too_new`-ID von VereinOS – behoben (reserviert), Test `TestTooNewPublisherRule`.
5. [niedrig] Unbrauchbare `<p>.replacement` – unverändert; die Abhilfe „neu eintragen“ steht für „unlesbar“ in `docs/supervisor-schnittstelle.md`. Nicht blockierend.
6. [niedrig] Muster in `scripts/catalog-sign` – behoben, mit Testfall.

Die weiteren Änderungen (doppelte und anders geschriebene Feldnamen in Format 2, abgelöster Schlüssel nicht als neuer Ersatz, `too_new`-Zeilen mit Anbieter, Filter und Hinweis, Texte) sind durch Tests abgedeckt; keine Regression gefunden.

## Befunde
1. [niedrig] core/internal/modules/publishers.go:678 – `removePublisher`/`addPublisher` halten `fetchMu` nicht. Wird ein Anbieter genau zwischen `Publishers()` und dem Lesen des Abos in `keyRotated` entfernt und mit anderem Schlüssel neu eingetragen, meldet der Kern einen Wechsel, der keiner war (der nächste Abruf korrigiert den Fingerabdruck mit einer zweiten Meldung). Praktisch kaum erreichbar (zwei Handgriffe mit frischer Bestätigung in Millisekunden); keine Änderung nötig.

Urteil: OK

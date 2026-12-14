# UX-Review Runde 2

## Befunde

1. [niedrig] `split.undo.reason.*` (de/en) – Die acht neuen Sätze pro Grund sind kurz, konkret und ohne Fachjargon formuliert (z. B. „Er hat schon Durchsichten.“ / „It already has inspections.“). `daughterChangedAt` nennt jetzt Datum **und** Uhrzeit über `formatDateTime`, das war der Kernpunkt aus Runde 1 UX 1. Kein Blocker, nur zur Kenntnis: Die Formulierung „etwa der Name oder das Datum des Ablegers“ bleibt nach wie vor eine Vermutung über den Grund der Änderung (das Modul kennt den genauen Feldnamen nicht), ist aber ehrlicher als vorher und reicht für den Zweck.

2. [niedrig] `web/imkerei/src/components/split-action.tsx` (`NoticeDialog`) – Helfer ohne OWNER-Rolle sehen jetzt dieselben konkreten Gründe wie die Halterin (`ConflictReasons` wird auch im `NoticeDialog` als `children` gerendert) sowie den neuen Satz „Trotzdem zurücknehmen kann nur die Halterin oder der Halter des Stands.“ – klarer als vorher („Das kann nur …“), weil er die konkrete Handlung benennt, die Helfer nicht ausführen können, statt nur „das“. Barrierefreiheit ist mitgedacht: `aria-describedby` verweist bei vorhandenem `lead` auf Begründung und Text zusammen.

3. [niedrig] Alle drei Befunde aus Runde 1 sind laut Diff und build.md (Runde 2) umgesetzt: konkrete Gründe im Konflikt-Dialog (`reasons`/`SPLIT_CONFLICT_REASONS`), Datumskorrektur mit Zeitstempel (`daughterChangedAt`, `formatDateTime`), Helferhinweis, kurze Texte über i18n in de und en. Serverseitig bleibt die Schutzregel unverändert (dieselben sechs Bedingungen, `force` nur für OWNER); das war laut Runde-1-Review eine akzeptable Alternative (b) zur Zählregel-Änderung und wurde explizit so vom Orchestrator entschieden (Review-Punkt UX 1 in build.md).

4. Browserbericht `.cache/browsercheck/20261103T181823Z` – Exit 0, 0 Befunde in allen vier Projekten (Desktop/Mobil, hell/dunkel) für den Ablauf `grundablauf`, der laut Build-Notiz bewusst den `ConfirmDialog` mit Fokus/Escape mitprüft. Hinweise (axe ungeprüft 2, Touch-Ziele < 48 px (mobil) 7) sind laut Bericht nur Hinweise, kein Fehler, deutlich geringer als in Runde 1 und für diese Runde ohne Handlungsbedarf.

Urteil: OK

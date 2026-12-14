## Runde 1
Status: FERTIG
Commits: 6ef058a Stabilize core/backup browser flow
Geändert:
- `web/e2e/flows/core/backup.spec.ts` – Schritt „Server übernimmt den Schlüssel nicht“ springt erst mit `page.clock.fastForward(31_000)` vor, wenn die erste Abfrage des Stands (GET `/api/v1/system/backup`) beantwortet ist; die kommt erst, wenn der POST `/recipient` fertig verarbeitet ist.
- `web/e2e/src/check.ts` – `vos.check` wartet vor Screenshot/axe, bis endliche Animationen und Übergänge fertig sind (höchstens 2 s; endlose wie Spinner ausgenommen), damit axe keine Zwischenfarbe misst.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“). `./scripts/browsercheck --core --flow core/backup` – 5× hintereinander grün in allen 4 Projekten mit beiden Änderungen (20261120T104531Z … T104734Z), davor weitere 6 grüne Läufe; je 8 axe-„ungeprüft“-Hinweise wie bisher (Inhalt des Dialogs über dem Scrim). Gegenprobe gemeinsamer Code: `--flow core/kern-update` (ebenfalls page.clock) grün 4/4.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Ursache ist der Test, nicht der Assistent: „wartet“ erscheint schon während der POST läuft (für die Person richtig). Der Trace des roten Laufs 20261120T102720Z (desktop-hell) zeigt `fulfill` 202 bei 13990 ms und `clockFastForward` 6 ms später, danach keine Abfrage mehr: Das 15-s-Zeitlimit von `apiCall` feuerte im Sprung und brach den POST bzw. das Lesen seiner Antwort ab → `ApiError` → allgemeiner Fehler. Einen echten Rennfall zwischen Polling und Antwort gibt es nicht: `waitForKey` startet erst nach dem POST.
- Kontrastbefund: nicht nachgestellt, kein Bericht des Gesamtlaufs mehr vorhanden. Die Wartezeit auf Übergänge ist eine begründete Vermutung (Hover-`transition-colors` des gerade geklickten Knopfs, nur auf Desktop mit Maus); bleibt der Befund im Gesamtlauf, mit Bericht neu ansehen. Könnte auch den sporadischen `color-contrast` in `imkerei/planung` (backlog Z. 327) betreffen.
- Job kern-backup-ausser-haus-1e6a ändert ebenfalls `backup.spec.ts` (neuer Schritt am Ende); beim Merge ggf. kleiner Konflikt, beide Seiten behalten.

# Security-Review Runde 1
## Befunde
1. [niedrig] web/app/src/lib/transport.ts:245-282, web/app/src/lib/auth.ts:189 – Der nach „Später“ in `sessionStorage` abgelegte Stand (Konfigurationswerte aus der Positivliste, Rollen-Definitionen; laut docs/stand.md weder geheim noch personenbezogen) bleibt nach einer Abmeldung im selben Tab liegen. Meldet sich dort ein anderes Konto an, bietet die Seite „Mit der gewählten Datei weitermachen“ an. Das gibt keine Rechte frei (Plan und apply prüft der Kern), weicht aber von „endet mit der Sitzung“ ab. Dasselbe Muster gibt es schon bei `inbox-admin.ts`. → optional: beim Abmelden `forgetStored()` aufrufen oder den Eintrag mit der Konto-ID versehen und bei einer anderen ID verwerfen.

## Ohne Befund geprüft
- Zugriff: Route und Kachel nur mit `core.transport.apply` (die Oberfläche blendet nur aus). Kern-Endpunkte `/api/v1/transport/{plan,apply}` und `/api/v1/stand` sind unverändert und prüfen die Rechte auf dem Server (19b-i). Den Download blendet die Seite ohne `core.system.read` und `core.roles.read` aus; einen 403 des Kerns zeigt sie als festen Text.
- Reauth: `apply` läuft über `withReauth`. Nach `403 reauth_required` folgt eine Wiederholung mit derselben `plan_id` (vitest AK 4). `ReauthCancelled` zeigt keine Meldung. `plan_changed` berechnet den Plan neu und verlangt erneut eine Freigabe in Schritt 3, es gibt kein automatisches apply.
- Hochgeladene Datei: Größe wird vor dem Lesen geprüft (`f.size > 1 MiB`, ohne Anfrage), danach `JSON.parse` mit try/catch, nur Objekte werden angenommen. Der Kern prüft streng nach (`invalid_stand`, `413`). Das erneute Serialisieren über `apiCall` ist inhaltlich gleich; Plan und apply bekommen dieselbe Fassung.
- Anzeige fremder Inhalte: Modul-IDs, Versionen, Pfade und Dateinamen laufen nur als React-Text in die Seite, es gibt kein `dangerouslySetInnerHTML` und kein `console`. Unbekannte Blocker-, Notiz- und Auftrags-Codes erscheinen als „unknown“ bzw. „failed“. Plan-ID ist auf `^[0-9a-f]{64}$` geprüft.
- Fehlertexte: `errorText` zeigt nur i18n-Texte anhand des Codes. Fehlertexte, Pfade und Rohantworten des Supervisors oder Kerns erscheinen nicht.
- Download: Blob-URL wird widerrufen. Dateiname wird bereinigt (`[^a-z0-9.-]` entfernt). Steuer- und Formatzeichen ab U+007F werden wie beim Kern als `\uXXXX` maskiert, das bleibt gültiges JSON.
- sessionStorage: wird nur bei „Später“ beschrieben. „Jetzt nicht“, der Start (202) und ein erfolgreicher Auftrag löschen den Eintrag (vitest AK 7). Der Inhalt ist ohne Geheimnisse und ohne personenbezogene Daten (core/internal/stand: format, core, config aus der Positivliste, modules, roles ohne Zuweisungen).
- `toJobs` (modules.ts:316): Die Positivliste `JOB_ACTIONS` filtert nur und lockert keine Prüfung. Bekannte Aktionen werden weiter streng geparst.
- browsercheck: Die CSP des Kerns ist unverändert und gilt im Ablauf. `expectAnswer` nimmt nur genau `503` auf `/api/v1/modules/jobs` aus. `page.route` ersetzt nur Antworten und spielt nichts ein.
- Lieferkette: keine neuen Abhängigkeiten (`ArrowRightLeft` kommt aus dem vorhandenen `lucide-react`). Kern, Supervisor und Container sind nicht geändert.
- Tests: vitest `lib/transport.test.ts`, `pages/admin-transport.test.tsx`, `lib/modules.test.ts`: 92 von 92 grün.

Urteil: OK

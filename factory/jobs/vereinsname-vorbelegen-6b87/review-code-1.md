# Code-Review Runde 1
Worktree: /home/[geschwärzt]/vereinos/.worktrees/vereinsname-vorbelegen-6b87, Commit 038a4140.
Prüfungen: ./scripts/check – grün (letzte Zeile `✓ all checks passed`, `# skipped 0`, `# pass 78`, `# fail 0`).
`./scripts/browsercheck --module spenden`: Lauf 1 Exit 1 (`Tests: 43 bestanden, 1 gescheitert`; Fluss spenden/jahreslauf desktop-hell, `POST /api/receipts/print: net::ERR_CONTENT_LENGTH_MISMATCH`, nicht im Diff berührt, parallel liefen andere Browserläufe). Lauf 2 am selben Commit: Exit 0, `Tests: 44 bestanden`. Der Fehler ist ein Einzelfall außerhalb dieser Änderung; als Hinweis vermerkt.

## Befunde
1. [niedrig] web/spenden/src/pages/setup.tsx:65-74 – Wird das Feld vor der späten Antwort getippt und wieder geleert, ist es bei Ankunft leer und wird vorbelegt. Das entspricht „leeres Feld“ der Spec und überschreibt keine Eingabe; nach der Antwort wird nie wieder vorbelegt (`offered`). → keine Änderung nötig.
2. [niedrig] web/spenden/src/pages/setup.tsx:196 – Der Hinweis „vorbelegt“ bleibt auch nach dem Speichern von Schritt 1 sichtbar, solange das Feld den Namen hält (Zurück zu Schritt 1). Nicht widersprüchlich zum Abweichungshinweis (der Name stimmt dann überein). → optional.
3. [niedrig] modules/spenden/internal/coredir/club_test.go:379-386 – `waitClubCalls` pollt mit 5-ms-Schlaf und 5-s-Frist; kein Zeitverlass auf kurze Fristen, die Uhr der Pausen ist injiziert. → ok.
4. [niedrig] modules/spenden/internal/coredir/club.go – Logik entspricht finanzen/club.go (Zeitlimit 2 s, Pause ab Ende des Abrufs, `fetching` per defer, ein Abruf, ETag/304, 404 = Debug + Pause ClubMaxAge, Abbruch ohne Pause, Warnung gedrosselt). Der Name erscheint nie im Log (Fehler aus `statusError`/`ErrUnavailable` ohne Wert; Test prüft das). Duplikat zu finanzen ist durch das Modulprinzip (kein gemeinsames Paket) begründet.

Geprüft ohne Befund: `GET /api/settings` ruft den Kern nicht auf (eigener Endpunkt `core-club`, eigener Query-Key); Fehler → `200 {name:null}`; Recht `spenden.einrichten`; Late Answer überschreibt nie Eingabe (Updater prüft erneut, `offered` einmalig); Neu-Einhängen per key setzt den Entwurf ohnehin auf die Einstellungen zurück, Vorbelegung nur bei nie gespeichertem Namen; Vorbelegt- und Abweichungshinweis schließen sich aus (savedName null vs. nicht null); i18n de/en vollständig und gleiche Schlüssel; Version 2026.11.15; Kommentare englisch und am Warum.

Beurteilung der fünf Abweichungen im Bericht: eigene Konstanten ClubRetryAfter/ClubMaxAge (richtig, `RetryAfter` ist dort anders belegt), Trimmen im Endpunkt (richtig), „vorbelegt“ verschwindet bei Änderung (richtig, sonst unwahr), Ausschluss der Hinweise (richtig), `Config.Logger` nil = verwerfen (einfach, nötig). Alle vertretbar.

Urteil: OK

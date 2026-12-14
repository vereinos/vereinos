# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Go, Web: 65 Tests, 0 Fehler, 0 übersprungen)

Geprüft: Commit 7e839de6 gegen review-code-1, review-security-1, review-ux-1, review-ui-1 und build.md „Runde 2“.

## Prüfung der Nacharbeit
- **Code-1 #1 (Einrichten blockiert):** Behoben. `setUp` schickt `address_consent`. Für ein Modul mit `core.register.address` ohne Zustimmung zeigt `SignInMissing` den Kasten, und der Knopf wartet bis zum Häkchen (`aria-disabled`, sichtbarer Hinweis, `aria-describedby`). Der Kern-Tabellentest hat „set up without tick“ (409) und „set up with tick“ (202, Zeile angelegt). Vitest und e2e (`modul-anschrift`) decken den Ablauf ab.
- **job_id-Aufräumen:** Korrekt. `storeAddressConsent` bindet die Zeile an den Auftrag. `ON CONFLICT DO NOTHING` lässt eine ältere Zustimmung samt ihrer `job_id` unberührt, ein späterer gescheiterter Auftrag löscht sie daher nicht (Test „update fails, consent from before“). Install: `recordEnd` setzt `job_id` auf NULL (gelungen) oder löscht die Zeile (gescheitert). Update: `settleLocked` löscht bei gescheitertem oder nach 7 Tagen verworfenem Auftrag, `applyUpdate` löst die Bindung. Bei `signInFailed` wird nichts gespeichert. Die Abfragen filtern auf `module_id AND job_id`, andere Aufträge sind nicht betroffen. `WithoutCancel` und Logging bei Fehler sind angemessen. `TestAddressConsentFollowsJob` deckt Anmeldung gescheitert, Install und Update gelungen oder gescheitert und die ältere Zustimmung ab und prüft Verhalten über die Datenbank.
- **Vertrag `vos-address.v1`:** Unverändert. Der Commit berührt von `sdk/` nur den Prosa-Satz in `kern-erreichen.md` („oder bei ‚Einrichten‘“). `sdk/contracts/vos-address.v1.json` und `module.schema.json` sind im Commit nicht enthalten.
- **Security-1 #1, UI-1 #1–#4, UX-1 #2–#6:** Wie in build.md beschrieben umgesetzt (Umbruch, Fokusrahmen, `aria-required`, Hinweis unter dem Knopf, Hilfelink, „festgehalten“, „Neu in dieser Version:“). Die Datenverzeichnis-Texte (`records.go`, Migration) nennen `job_id` samt Frist.
- Code-1 #2 bleibt bewusst offen (fail-closed, siehe unten).

## Befunde
1. [niedrig] core/internal/modules/manage.go:307 (`recordEnd`) – Das Aufräumen läuft nur, wenn das Ende eines Auftrags beobachtet wird (Abruf der Aufträge). Geht ein Kern-Neustart dazwischen, bleibt bei einem gescheiterten Update eine Zeile mit `job_id` bestehen, bis `settleLocked` den Auftrag wieder sieht (spätestens nach 7 Tagen). Bei einem gescheiterten Install entfernt zusätzlich der Trigger auf `oidc_clients` die Zeile. → Hinnehmbar, kein Handlungsbedarf in dieser Runde.
2. [niedrig] core/internal/modules/manage.go (Speicherfehler der Zustimmung) – Ein Fehler wird nur geloggt (Code-1 #2). → Wie in Runde 1: fail-closed, später ein Hinweis im Auftragsergebnis.
3. [niedrig] factory/jobs/kern-ka-anschrift-module-7c40/spec.md – Spec nennt noch `member_address`, kein „409 nach Antrags-Eintrag“ und kein Häkchen bei „Einrichten“. → Nach dem Merge angleichen (in build.md vermerkt).

Urteil: OK

# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] `web/app/src/components/account-actions.tsx:76` – `report` wird über `grantsHave(useGrants(), …)` ermittelt, obwohl `roles.grants` (aus `effectiveGrants(view.own)`) im selben Hook bereits vorliegt und für `enabled` genutzt wird. Zwei verschiedene Quellen für Rechte in derselben Funktion sind nicht falsch (laut Build-Notiz bewusst wie in `member-edit.tsx`), aber unnötig uneinheitlich – könnte bei künftigen Abweichungen der beiden Grant-Quellen zu widersprüchlichem UI führen. Kein Blocker, nur zur Vereinfachung notierbar.
2. [niedrig] `web/app/src/pages/account-data.tsx` – lädt für Name/Art immer die volle Kontoliste (`listAccounts`) und filtert lokal nach `id`. Spec verlangt genau das ("Name und Art aus `listAccounts`"), daher kein Abweichen von der Vorgabe; bei vielen Konten ist das trotzdem eine unnötig große Antwort nur für einen Namen. Da laut Spec so vorgesehen, keine Änderung nötig.

Beide Punkte sind kosmetisch und entsprechen bewusst getroffenen, in `build.md` dokumentierten Entscheidungen. Inhaltlich deckt der Diff alle Akzeptanzkriterien ab:
- AK1–4: `core/internal/dataexport/http_test.go` (`TestHandlerAccounts`, `TestHandlerAccountLockedGuest`, `TestHandlerAccountOfMemberSharesJob`) prüft 403/404/202/409/429 mit Retry-After, Fremdeinsicht (`null`), gesperrten Gast mit `core/person.json kind=guest`, `core/helpers.json`, Modul-Export mit paarweisem `sub`, sowie gemeinsamen Auftrag Mitglied/Konto.
2. AK5–6: `core/cmd/vos-core/guests_admin_wiring_test.go` zeigt reale Verdrahtung: Gast-Sitzung bekommt 401/403 auf allen Konto-Routen und bleibt angemeldet, `TestGuestRoutes` bleibt grün (separat vorhanden); Löschen eines Gasts mit zwei bzw. null Gastgebern beendet Beziehungen, schreibt `account.delete`/`erasure.start` korrekt.
- AK7–8: `web/app/src/pages/account-data.test.tsx`, `accounts.test.tsx` decken Forbidden/Panel/Namen, Knopf nur mit Recht, Gast-spezifische Rückfrage ohne Mitglied/Rollen/Authenticator sowie unveränderte reguläre Rückfrage ab.
- AK9: `de.json`/`en.json` enthalten alle neuen Texte inkl. angepasstem Hinweistext für `guests.hint`.
- AK10: `web/e2e/flows/core/gaeste.spec.ts` verlängert den Ablauf exakt wie gefordert (Konten → Gast ohne Gastgeber → Auskunft → Passkey-Bestätigung → bereit → Löschen der Auskunft → zurück → Kontolöschung mit Gast-Rückfrage → Konto weg).
- AK11: `./scripts/check` lief grün (gofmt, vet, Go-Tests aller Pakete inkl. `dataexport`, `vos-core`).

Die Lösung bleibt eng am Bestand (gleiche Hülle wie `members/{id}`, Refactoring `member` → `other` generisch über die Verzeichnisfunktion), keine neuen Abhängigkeiten, keine toten Codepfade. Die dokumentierte Abweichung (Seitentitel ohne Namen aus Datenschutzgründen) ist sinnvoll begründet und durch Test abgedeckt (`document.title` bleibt generisch). Die kleine A11y-Korrektur in `account-roles.tsx` (Knopfgröße, `aria-label`) ist außerhalb des engen Umfangs, aber notwendig für AK10 (von der Browserprüfung gefunden) und ordentlich dokumentiert; sie betrifft denselben Locale-Key-Bereich wie ein anderer paralleler Job nur in anderen Schlüsseln, laut Build-Notiz kein echter Konflikt.

Keine Befunde mit Schweregrad hoch oder mittel gefunden.

Urteil: OK

# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Builder-Meldung); selbst ausgeführt: go test -count=1 für structdir, oidc, moduledir, vos-core, sdk/... – grün
## Befunde
1. [niedrig] core/internal/structdir/structdir.go:allMemberships/allMembers – Je Seite wird die ganze Tabelle gelesen, Pseudonyme berechnet und sortiert (O(n) je Seite). Bei Vereinsgrößen unkritisch und vom Builder dokumentiert (Pseudonym-Sortierung ohne Zuordnungstabelle verlangt das). → Keine Änderung; bei sehr großen Beständen später einen Cache erwägen.
2. [niedrig] structdir.go:pageOf – Cursor setzt über binäre Suche fort und ist nur bei eindeutigem Sortierschlüssel korrekt. Geprüft: (member, department, started_on) ist eindeutig (Überlappungs-Trigger in 0040), `accounts.member_id` ist UNIQUE (0008), also keine doppelten Register-Zeilen. → Keine Änderung.
3. [niedrig] Cache-Control: Spec nennt `no-store`, bei 200/304 gilt `private, no-cache` (WriteJSON). Gleiches Muster wie memberdir/roledir/helperdir, begründet und in kern-erreichen.md dokumentiert. → Akzeptiert.
## Abgleich Spec
AK 1–11 durch Tests bzw. scripts/check abgedeckt (Pseudonym-Golden, Ablehnungen je Pfad, ETag/304, wirksames Ende, Register-Schlüssel, 2 500 Mitglieder seitenweise, Cursor ohne IDs, Log-Test, Manifest-Testdaten, modules.ts). Abweichungen (400 invalid_request bei Query, leere Parameter = nicht gesetzt, formal gültiger Cursor ohne Signatur) sind begründet. Memberships/Register nicht im Schema, keine Migration, keys.go unverändert.
Urteil: OK

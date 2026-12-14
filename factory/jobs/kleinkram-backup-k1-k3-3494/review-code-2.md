# Code-Review Runde 2
Prüfungen: ./scripts/check – grün

Geprüft: Commit 51e16c0c und der Gesamtstand gegen main.

## Befunde
1. [niedrig] core/cmd/vos-core/offsite.go:52 – Die Produktionsoptionen setzen `CheckAddress: offsite.CheckPublicAddress`. Der Dialer-`Control` greift nach der Namensauflösung, also auch bei DNS-Rebinding. `Proxy: nil` und `CheckRedirect` sind unverändert. Das ist korrekt, und `TestOffsiteRefusesLocalTarget` prüft es mit dem Produktionswert für `setup` und `push` (`address_refused`, keine Verbindung, keine Konfig geschrieben). Kein Handlungsbedarf.
2. [niedrig] packaging/systemd/vos-backup-offsite.service, packaging_test.go, check-units – Die Unit sperrt jetzt nur `link-local multicast` und hat kein `IPAddressAllow`. Das weicht bewusst vom Spec-Wortlaut ab: Ein lokaler Resolver auf 127.0.0.1 oder ::1 bliebe sonst blockiert. Die Begründung steht in der Unit und in der Doku, der Test verlangt `IPAddressDeny` und verbietet `IPAddressAllow`, check-units prüft dasselbe, und die Zahl der Units bleibt 15. Akzeptabel. Die Spec nennt in Kriterium 8 noch `IPAddressAllow`; wer sie fortschreibt, sollte das angleichen.
3. [niedrig] core/internal/backupstatus/offsite.go:352ff – Der Folge-Eintrag `backup.offsite_request_failed` entsteht bei jedem Scheitern von `writeRequest`, auch bei `ErrRequestPending`. Das ist stimmig, denn der erste Eintrag soll keine Anfrage vortäuschen. Die Tests `TestOffsiteRequestWriteFails` und `TestOffsiteStaleRequest` decken beide Wege ab, Details wie beim ersten Eintrag, ohne URL, Benutzer oder Passwort. Kein Handlungsbedarf. Die Doku nennt beide Fälle.
4. [niedrig] web/app/src/components/offsite-wizard.tsx:161 und pages/admin-backup.tsx:170 – `onLater(hadPassword)` setzt den Passwort-Hinweis nur mit eingegebenem Passwort. Der Test deckt beide Fälle ab: erst „Später“ ohne Passwort, Hinweis leer, danach mit Passwort, Hinweis da. Korrekt.
5. [niedrig] docs/backup.md (Sicherheit) – Der Aufzählungspunkt „Eigener Benutzer“ ist sehr lang geworden. Der Inhalt stimmt und nennt den LXC-Fall, eine Aufteilung in zwei Punkte wäre lesbarer. Optional.

Die Akzeptanzkriterien 1–12 sind durch Tests oder durch die Doku abgedeckt, und `scripts/check` ist grün. Keine hohen oder mittleren Befunde.

Urteil: OK

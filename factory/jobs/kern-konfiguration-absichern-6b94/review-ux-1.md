# UX-Review Runde 1

Betroffen: Fehlermeldungen (`core/internal/config/config.go`), Warnung beim Start (`core/cmd/vos-core/main.go`), `docs/konfiguration.md`. Zielgruppe: Vereins-Admins mit Debian-Server, die `vos-core` meist selten anfassen.

## Befunde
1. [niedrig] `core/internal/config/config.go:200` (Besitzerfehler) – Die Meldung nennt nur UIDs (`uid 1001`, `uid 998`), keine Benutzernamen. Für einen Admin, der selten mit `chown`/`id` arbeitet, ist „uid 998“ abstrakter als ein Name wie `vos-core`. Das Muster ist allerdings exakt wie in der Spec vorgegeben und wird von Akzeptanzkriterium 1/2 getestet, also keine Änderung nötig – als Idee fürs „Später“: optional den Benutzernamen per `user.LookupId` ergänzen, wenn die Auflösung gelingt, sonst die UID allein.
2. [niedrig] `docs/konfiguration.md`, Abschnitt „Konfigurationsdatei“ – Die Behebung zeigt nur `chown root …`. Ein Admin, bei dem `vos-core` unter einem eigenen Dienstbenutzer läuft (nicht `root`), könnte daraus fälschlich schließen, er müsse immer auf `root` chownen. Ein Halbsatz wie „oder auf den Benutzer, unter dem `vos-core` läuft“ direkt neben dem Befehl würde das klarer machen.
3. [niedrig] Warnzeile bei Netz-Erreichbarkeit – Text ist bewusst nur Englisch (laut Spec-Annahme), während die restliche Doku Deutsch ist. Für die Zielgruppe (Admin liest Journal/Terminal) ist das vertretbar, weil die Doku die Zeile wörtlich zitiert und erklärt; kein Handlungsbedarf, nur zur Kenntnis.

Keine Befunde bei hoch oder mittel. Im Einzelnen positiv:
- Fail-closed bleibt erhalten, keine neue Rückfrage/kein neuer Schalter – passt zu „Rückgängig statt Rückfrage“, da es hier nichts zum Rückgängigmachen gibt (Start wird einfach verweigert, Fix ist eindeutig: chown).
- Die neue Fehlermeldung nennt Pfad, beide UIDs und die Behebung (`chown`) in einem Satz – konsistent mit dem bestehenden Stil anderer Dateifehler (`is world-writable …, chmod o-w`).
- Die Warnung zur Netz-Erreichbarkeit blockiert nichts, ist ruhig formuliert und sagt klar, wo die Verantwortung liegt; `addr` ist das einzige geloggte Feld (keine Daten zu viel).
- `docs/konfiguration.md` erklärt alle vier geforderten Punkte an sinnvoller Stelle, mit Ankerlink von der Kurzerwähnung zum neuen Abschnitt „Erreichbarkeit im Netz“. Zitierte Log-/Fehlerzeilen stimmen wörtlich mit dem Code überein (geprüft per `grep`).
- Die neue Fehlermeldung „is not host:port, e.g. 127.0.0.1:8300“ behebt den früheren UX-Befund und ist in Code und Doku identisch angepasst.
- Der neue Abschnitt „Wo landen die Meldungen?“ beantwortet genau die Frage, die ein Admin nach einem fehlgeschlagenen Start stellen würde (stderr, Journal, Exit-Code-2-Hinweis für Dienst-Manager).
- Zustand „läuft als Dienst, kein Terminal sichtbar“ ist bedacht (Journal-Hinweis); Zustand „Konfiguration fehlerhaft“ zeigt alle Fehler gesammelt statt nur den ersten.

Urteil: OK

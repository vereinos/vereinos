# UX-Review Runde 1

Backend-Job ohne Oberfläche (`core/internal/members`, `core/cmd/vos-core`, Doku). Keine Material-3-Komponenten, keine i18n-Strings, kein Assistent betroffen.

## Befunde

1. [niedrig] `docs/mitglieder.md` Abschnitt „Fehler“ – die Tabelle führt 400/401/403/404/413/415, aber nicht den neuen Fall „500 `internal`, wenn der angemeldete Principal ungültig ist (leere ID oder unbekannter Typ)“ aus AC5. In der Praxis kommt das nur bei einem Fehler in `access`/Session-Aufbau vor, ist also kaum ein Problem für Vorstände/Kassierer als API-Nutzer, aber für CLI- oder Modul-Entwickler, die auf dokumentierte Codes bauen, überraschend. → Einen Satz ergänzen, z. B. „Ein ungültiger angemeldeter Principal (sollte bei funktionierender Anmeldung nicht vorkommen) ergibt `500 internal`.“

Keine weiteren Befunde. Die neuen Dokuabschnitte (`docs/mitglieder.md` „Prüfprotokoll“, `docs/datenschutz/pruefprotokoll.md` „Aktionen des Mitgliederbereichs“) sind klar, konsistent mit bestehender Terminologie (Akteur, Ziel, Prüfprotokoll) und ohne Fachjargon für die Zielgruppe (Vereinsvorstand mit technischem Grundverständnis, da es sich um Betriebs-/Datenschutzdokumentation handelt). Die Querverweise und Anker (`#prüfprotokoll`) folgen der im Repo üblichen Umlaut-Schreibweise. Fehlermeldungen der API (400/401/403/404/413/415, Feldcodes) bleiben unverändert und wiederholen weiterhin keine Eingaben. Das neue Fail-closed-Verhalten (keine Änderung ohne Eintrag, `500` statt stiller Teilausführung) ist in `docs/mitglieder.md` verständlich begründet („Sicherheit vor Verfügbarkeit“).

Urteil: OK

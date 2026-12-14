# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
Keine.

Positiv aufgefallen:
- Kern-Endpunkt (`core/internal/auth/desktop_view.go`) deckt alle Akzeptanzkriterien ab: 204 mit genau einem Audit-Eintrag (`area`, keine weiteren Daten), 400 `invalid_body` bei unbekanntem Bereich/Feld/leerem Bereich, 401 ohne Sitzung, 429 `too_many` mit `Retry-After` ab dem 31. Aufruf je Konto/Stunde, begrenzte In-Memory-Map (`desktopViewMaxAccounts`, fail-closed). Tabellengetriebener Test plus eigener Test für die Limiter-Begrenzung und ein Abgleich der Bereichsliste Go↔TypeScript per Regex-Test – verhindert stilles Auseinanderlaufen.
- Abweichung Gast 403→401 ist im Code-Kommentar, im Test (`"guest"`-Fall) und im `build.md` begründet (Route ist nicht auf `GuestRoutes`, konsistent mit dem bestehenden fail-closed-Muster für Gastkonten). Nachvollziehbar und keine Sicherheitslücke.
- Die Erweiterung um `terminal` und `members` (Entscheidung Maintainer 2026-11-17) ist spec-konform umgesetzt: Terminal sperrt nur Öffnen/Neu-Verbinden, eine laufende Sitzung bricht nicht ab (`!live && desktop.notice`, `start()` prüft `desktop.blocked`); Mitglied-löschen zeigt bei Sperre den Hinweis statt des Lösch-Knopfs.
- Frontend-Regel (`PHONE_QUERY`) und `isPhone`/`watchPhone` entsprechen der Spec-Matrix (Vitest deckt alle sechs Fälle plus Neuauswertung bei Drehung ab). Hinweis erscheint nur dort, wo es ohne Sperre tatsächlich schreibende Bedienelemente gäbe (roles.tsx: `mayWrite && desktop.notice`; accounts.tsx: `(roles.canWrite || actions.enabled) && desktop.notice`), sodass Nur-Lesende nicht unnötig zum Computer geschickt werden.
- Ausnahme-Fluss ist sauber: Audit-Aufruf vor `sessionStorage`, Konto-Bindung (`hasDesktopView` prüft Konto-ID), Abmelden löscht alle Einträge (`forgetDesktopViews`), Fehlerfall zeigt Meldung statt Freischaltung. Dialog wird per Portal in `document.body` gerendert, damit ein Submit auf der Transport-Seite nicht in den umgebenden Wizard-`<form>` durchschlägt – im Browserlauf gefunden und mit `e.stopPropagation()` behoben, nachvollziehbar dokumentiert.
- Ressourcen: kein Polling, Ereignis-basiert (`matchMedia`-`change`-Listener, `useSyncExternalStore`), Limiter-Map ist beschränkt und säubert sich selbst.
- i18n vollständig (de/en, `desktopOnly.*`), Hilfeseiten auf Deutsch unter `docs/hilfe/`, Entwickler-Doku auf Deutsch (`docs/nur-am-computer.md`), Code/Kommentare auf Englisch – konform zu `CLAUDE.md`.
- Keine neue Abhängigkeit.

Urteil: OK

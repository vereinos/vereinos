# UI-Review Runde 1

## Befunde
1. [niedrig] `web/chat/src/components/new-role-group.tsx:112` – Radiobutton selbst ist 20×20 px (`size-5`); Ziel ≥ 48 px erreicht nur über das umschließende Label (`min-h-12`, ganze Zeile klickbar), wie in `web/app` schon üblich. Kein eigener Vorschlag nötig, da Muster übernommen und vom Browsercheck nur als Hinweis (nicht als Fehler) geführt.

## Prüfung im Einzelnen
- **Material 3:** Alle neuen Flächen (`new-role-group.tsx`, `group-info.tsx`, Kopfzeilen-Unterzeile, Rollenhinweis) nutzen ausschließlich Tokens (`text-title-large`, `bg-secondary-container`, `text-on-surface-variant`, `rounded-medium` usw.) und vorhandene Komponenten (`Button`, `Input`, `Label`, `Textarea`, `Menu`, `Link`). Keine festen Farbwerte oder Inline-Styles gefunden.
- **Responsiv:** Formular und Gruppeninfo haben eigene Handy-Kopfzeile mit Zurück-Pfeil (`compact`) bzw. teilen sich bei Desktop die Fläche mit der Liste (`app.tsx`). Lange Rollen-/Gruppennamen über `truncate`/`break-words`. Laut Browserbericht (`.cache/browsercheck/20261110T085159Z/report.md`) 360 px und Desktop beide grün, keine Seitenrolle.
- **Hell/Dunkel:** Browserprüfung lief für alle vier Kombinationen (mobil/Desktop × hell/dunkel) grün; keine fest codierten Farben, die ein Thema brechen könnten.
- **Barrierefreiheit:** Fokus springt nach Öffnen auf die Überschrift (`heading.current?.focus()`), Fehler als `role="alert"`, Status-Meldungen als `role="status"`, Labels über `<Label htmlFor>`/`aria-describedby`, „Gruppe öffnen“ hat nach Korrektur im Build ein eindeutiges `aria-label` (behebt den axe-Befund `label-content-name-mismatch` aus dem ersten Lauf). Leitung wird zusätzlich zur Position per Text „Leitung“ markiert, nicht nur über Farbe/Reihenfolge. axe-Lauf im Bericht ohne neue Befunde.
- **PWA:** Keine neuen externen Schriften/CDNs; CSP im Bericht unverändert restriktiv (`default-src 'self' …`).
- **Sprachen:** Lange Hinweistexte (Rollenhinweis, Rollengruppen-Hinweis in der Gruppeninfo) stehen in Absätzen mit `break-words`, Gruppenname/-beschreibung ebenfalls; Formularfelder begrenzen Eingabe serverseitig konsistent über `MAX_NAME`/`MAX_DESCRIPTION`. Nur de/en befüllt, übrige Sprachen bleiben leer wie vorgesehen.

## Hinweise
- Browsercheck-Bericht zeigt 16/16 grün (`chat/rollengruppe`, `chat/grundablauf`, `chat/suche`, `sdk/nav`), keine neuen axe-Befunde, keine Konsole-/CSP-/Überlauf-Probleme.

Urteil: OK

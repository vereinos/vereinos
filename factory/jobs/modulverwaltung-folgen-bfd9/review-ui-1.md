# UI-Review Runde 1

Geprüfter Umfang: `web/app/src/pages/admin-modules.tsx`, `web/app/src/lib/modules.ts`, `web/app/src/locales/{de,en}.json` sowie die zugehörigen Tests `admin-modules.test.tsx` und `admin-modules-manage.test.tsx`. Die restlichen Diff-Dateien sind Go-Code/Doku ohne Oberflächenbezug.

## Befunde

Keine Befunde hoch/mittel/niedrig.

Beobachtungen (ohne Handlungsbedarf):
- Der neue Zweig in `SignInMissing` (`noSurface` → `HelpLink` auf `#anmeldung`) nutzt ausschließlich vorhandene Komponenten (`HelpLink`, `Button`) und bestehende Tailwind-Tokens (`text-body-medium`, `text-on-surface-variant`, `wrapButtonClass`). Keine festen Farbwerte, keine Inline-Styles, kein neu gebautes UI-Element.
- `catalog`-Abruf läuft nur bei `canManage` und blockiert die restliche Seite nicht; ein fehlgeschlagener Katalog-Abruf (503) oder ein fehlender Katalogeintrag zeigt wie gefordert weiterhin den Link `#nach-dem-installieren` ohne Fehlermeldung (durch Test abgedeckt).
- Information "Einrichten möglich/nicht möglich" hängt nicht nur an Farbe: Entscheidung ist Knopf vs. Hilfe-Link (Text + Icon `Info`/`CircleHelp`), nicht an Statusfarbe.
- Fokus/Tastatur: `HelpLink` trägt die bestehende `focus-visible:outline-ring`-Klasse (Design-Token), unverändert übernommen. Neuer Text ist ein `<a>` mit `target="_blank"` und `sr-only`-Hinweis auf neuen Tab (`help.newTab`), wie bei bestehenden Hilfe-Links.
- i18n: Neue Schlüssel `modules.signInHelp` und `modules.jobCodes.image_not_found` sind in de und en vollständig vorhanden; Vitest-Test `admin-modules-manage.test.tsx` prüft über `parseMissingKeyHandler`, dass kein Schlüssel fehlt (de und en), inkl. des neuen Codes.
- Responsiveness: Die neue Ausgabe im `JobOutcome`-Banner nutzt die bereits vorhandene Textauszeichnung `min-w-0 grow`, die auch den längeren deutschen Text zu `image_not_found` umbricht; diese Komponente selbst wurde nicht verändert. `wrap-anywhere`/`wrapButtonClass` an Titeln bzw. Knöpfen ebenfalls unverändert vorhanden.
- Tests decken die in der Spec geforderten Fälle ab: `ingress: true` → Knopf, `ingress: false` → Hilfe-Link `#anmeldung`, Katalog-Fehler/fehlender Eintrag → `#nach-dem-installieren` ohne Fehlermeldung, sowie den Meldungstext zu `image_not_found` (nicht der Internetverbindungstext).

Urteil: OK

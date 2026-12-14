# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
Keine.

Stichproben gegen die Akzeptanzkriterien:
1. `server.WithCanonicalHost` + `TestWithCanonicalHost`/`TestWithCanonicalHostNoOpenRedirect`/`TestWithCanonicalHostLeavesModuleHosts` decken Host-Normalisierung (Groß/Klein, Punkt, Standardport), GET/HEAD-Beschränkung, reservierte Pfade, leeren Host, vertrauten Proxy, offene Umleitung (`//evil.example`) und Modul-Subdomains über `ingress.Wrap` ab; Ziel kommt ausschließlich aus `public_url` (`config.ParsePublicURL`), `X-Forwarded-Host` wird nirgends gelesen.
2. `auth/http.go` liefert `public_origin`; `sign-in.tsx`/`sign-in.test.tsx` zeigen den Hinweis nur bei abweichendem Ursprung, mit Link auf Pfad+Query+Fragment; `auth-context.tsx` erhält `publicOrigin` beim Abmelden.
3. `backup.Keygen` setzt `0644` explizit per `Chmod` (unabhängig von umask), mit Rollback bei Fehler; `RecipientsState` liefert `ok|missing|unreadable|invalid`; Supervisor meldet `recipients_unreadable` bei `fs.ErrPermission`, `no_recipients` bleibt für fehlende Datei – beides testgestützt.
4. `backup_key` in der Modulübersicht, `ModuleUpdateDialog` zeigt vorab Hinweise (`missing`/`unreadable`/`invalid`) nur bei Modulen mit eigener Datenbank, Knopf bleibt aktiv; `admin-modules.tsx` zeigt den Hilfelink auch bei `recipients_unreadable`.
5. `navigation.tsx`: `BAR_MAX=5`, `hiddenInBar` versteckt ab Position `BAR_MAX-1`; „Mehr“-Button mit `aria-expanded`/`aria-controls`, schließt bei Escape (Fokus zurück auf Button) und bei Navigation; als aktiv markiert, wenn die aktuelle Seite darunter liegt.
6. `account-data.tsx` ruft `listAccounts` nicht mehr auf, nutzt Router-State (`accountDataState`/`toAccountDataState`), zeigt ohne State den generischen Titel, nur noch eine Überschrift (h1), `aria-labelledby` zeigt darauf.
7. `manifest/guestrights_test.go`: gemeinsame Fall-Tabelle testet Kern (`validateGuestRights`) gegen SDK (`vosconform.CheckGuestRights`) auf gleiches Urteil; `MaxGuestRights` wird gegen `maxItems` aus `sdk/module.schema.json` geprüft. Der admin-Satz steht in `gaeste.md`, `kern-erreichen.md` und `records.go` (de+en).
8. `roles.HoldersOfAny` ersetzt die Schleife über `HasRight` je Gastgeber durch eine Abfrage; `helperdir.pairs` filtert jetzt direkt auf `holders`. Testabdeckung vergleicht mit `HasRight` (admin, ausdrückliches Recht, Recht außerhalb des Katalogs) und prüft die „eine Abfrage“-Eigenschaft.

Dokumentation (`konfiguration.md`, `backup.md`, Hilfe-Texte, `installation.md`) ist stimmig zur Implementierung und nennt Befehle, Rechte und Umleitungsverhalten korrekt. Keine neue Abhängigkeit, keine Migration.

Urteil: OK

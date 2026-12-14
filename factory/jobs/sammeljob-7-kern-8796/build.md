## Runde 1
Status: FERTIG
Commits: 1db9434 core: redirect to public_url, backup key hints, More in the bar
Geändert:
- core/internal/server/server.go (+Test): `Option` wirkt jetzt auf einen internen `handler` (Mux + optionaler UI-Wrapper); neue `WithCanonicalHost(publicURL, trustedPeer)` nur um den webui-Fallback, 302 + `no-store`, Ziel nur aus `config.ParsePublicURL`; reservierte Pfade (`/vos`, `/api`, `/mcp`, `/oidc`, `/.well-known`) nie, auch ungemountete.
- core/internal/clientaddr: `Resolver.TrustedPeer(r)` prüft nur `RemoteAddr` (+Test).
- core/cmd/vos-core/main.go: Verdrahtung mit `c.publicURL`, `c.clients.TrustedPeer`.
- core/internal/auth/http.go: `public_origin` in `GET /auth/status` (+Test).
- web/app sign-in.tsx, lib/auth.ts, auth-context.tsx: Hinweis über dem Anmeldeknopf mit Link auf `public_origin` + Pfad/Query/Fragment; `publicOrigin` überlebt Abmelden.
- core/internal/backup: `Keygen` → `f.Chmod(0o644)`; `RecipientsState` (ok/missing/unreadable/invalid); Rechte-Fehler beim Lesen der Empfängerdatei wrappen jetzt `fs.ErrPermission` (`fileErrf`). Tests unter umask 077 und für alle Zustände.
- core/internal/supervisor: Code `recipients_unreadable` in `newBackupTarget` (gilt für Backup und Update), `JobCodes`; Test mit nicht lesbarer Datei, `no_recipients` unverändert.
- core/internal/modules: `jobCodes`, `Options.BackupRecipients` → `backup_key` in `GET /api/v1/modules` (+Tests); Verdrahtung mit `backup.DefaultRecipients`.
- core/cmd/vos/stand_apply.go: Text für `recipients_unreadable` (+Test).
- web/app modules.ts (`JOB_CODES`, `backupKey`), module-update-dialog.tsx (Hinweis nur bei Modul mit eigener Datenbank, Knopf bleibt), admin-modules.tsx (Hilfelink auch bei `recipients_unreadable`).
- web/app navigation.tsx: `hiddenInBar` neu (ab > `BAR_MAX` die ersten 4 + „Mehr“), `More`-Disclosure (aria-expanded/-controls, Escape/Klick außerhalb/Navigation schließen, erster Link bekommt Fokus); neue navigation.test.tsx, admin-area.test.tsx angepasst.
- web/app account-data.tsx, accounts.ts, account-actions.tsx, page-heading.tsx (`id`), test/render.tsx (`state`): Name/Art per Router-State, kein `listAccounts`, h2 weg, `aria-labelledby` = h1.
- core/internal/access/access.go: Kommentar `PrivacyManage`.
- core/internal/roles: `HoldersOfAny` (+Test gegen `HasRight`: admin, ausdrückliches Recht, Recht außerhalb des Katalogs); helperdir nutzt es einmal je Abruf, `pairs` filtert auf Inhaber (+Test „eine Abfrage“, Wiring-Test mit admin als Gastgeber).
- core/internal/manifest/guestrights_test.go: gemeinsame Fall-Tabelle gegen `validateGuestRights` und `vosconform.CheckGuestRights`, `MaxGuestRights` = Schema-`maxItems`.
- Doku: konfiguration.md (Umleitung, `Host` unverändert weitergeben), installation.md (Hinweis zum Update + Fehlersuche „zu viele Weiterleitungen“), backup.md, supervisor-schnittstelle.md, hilfe/{de,en}/backup.md (chmod), datenschutz/gaeste.md, sdk/kern-erreichen.md, records.go (de+en) mit dem admin-Satz.
- e2e: anmelden.spec (127.0.0.1 → localhost), einrichtung.spec (Leiste 4 + „Mehr“ offen mit axe).
- Locales: nur neue Schlüssel `auth.signIn.otherAddress(Link)`, `nav.more`, `modules.jobCodes.recipients_unreadable`, `modules.update.backupKey.*`.
Prüfungen: ./scripts/check – grün (`# skipped 0`). ./scripts/browsercheck --core – Exit 1 nur durch `core/gaeste` (alle 4 Projekte, Gast landet nach „Später“ im Modul imkerei → 502). Derselbe Befund steht im Basislauf von sammeljob-8 (`.worktrees/sammeljob-8-texte-360e/.cache/browsercheck/job8-gaeste-base`), ist also schon auf main da (Reihenfolge der Abläufe: admin ist durch modul-gaeste Gastgeber in imkerei). Alle anderen 25 Abläufe grün, auch anmelden und einrichtung mit den neuen Schritten.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Migration, keine neue Abhängigkeit.
- Browserprüfung und Vite: browsercheck setzt `VOS_PUBLIC_URL=http://localhost:8300` und öffnet `http://localhost:8300` → keine Umleitung. Vite leitet nur `/api` und `/vos` weiter (beide reserviert), die Oberfläche kommt von Vite selbst → nie umgeleitet; mit falscher `public_url` zeigt die Anmeldeseite den Hinweis.
- Open Redirect: `//evil.example` beantwortet ServeMux zuerst mit einer relativen Pfad-Bereinigung (`/evil.example`), danach greift die Umleitung auf `public_url`; der Test folgt den Sprüngen. `X-Forwarded-Host` wird nie gelesen, Hosts/Pfade nicht geloggt.
- Navigation in „Mehr“: Nach einem Klick auf ein Ziel geht der Fokus wie nach jeder Navigation auf die h1 der neuen Seite (PageHeading), nicht zurück auf „Mehr“; Escape gibt ihn an „Mehr“ zurück. Das weicht bewusst vom Wortlaut „der Fokus kehrt zurück“ ab, weil sonst die Seitenansage verloren ginge.
- i18n-Schlüssel des Hinweises liegen unter `auth.signIn.*` (dort liegen alle bestehenden Texte der Anmeldeseite), nicht unter einem neuen Wurzel-`signIn`.
- `backup_key` `invalid` (leere Datei, falsche Rechte für andere, falsches Format) zeigt einen eigenen Hinweis mit dem Pfad; `missing` nur bei fehlender Datei.
- Die Versionsangabe im Update-Hinweis von installation.md lautet „Neu nach 2026.11.6“, weil die nächste Release-Nummer noch nicht feststeht.
- Root-Fall in den Rechte-Tests: Backup-/Modules-Tests erwarten unter root `ok`, `TestBackupRecipientsUnreadable` überspringt unter root (wie bestehende Tests); bei `./scripts/check` (eigener Benutzer) wird nichts übersprungen.

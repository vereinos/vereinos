# Sammeljob 7: Kern-Kleinkram (fremder Host, Backup-Schlüssel, Navigation, Gastkonten-Reste)

## Ziel
Wer den Kern unter einer anderen Adresse als `public_url` öffnet (VM-Test: `localhost:8300` statt `verein.localhost:8300`), scheitert heute ohne Meldung an der Passkey-Anmeldung. Ein Modul-Update meldet nur „Fehler auf dem Server“, wenn die Schlüsseldatei für Backups fehlt oder nicht lesbar ist. Unter 600 px sind Verein und Rollen in der Verwaltung nicht zu erreichen. Danach leitet der Kern auf die richtige Adresse um, Update und Schlüsselerzeugung sagen, was zu tun ist, und die Reste aus gastkonten-3/-4 sind erledigt.

## Umfang
1. **Umleitung auf `public_url`** (`core/internal/server`, Verdrahtung in `core/cmd/vos-core/main.go`)
   - Neue Option `server.WithCanonicalHost(publicURL string, trustedPeer func(*http.Request) bool)`. Sie gilt nur für den Oberflächen-Handler `/` (webui). `/vos/health`, `/api/…`, `/oidc`, `/.well-known/…`, `/mcp` und Modul-Hosts (die `ingress.Wrap` vorher bedient) bleiben unberührt.
   - Leitet nur GET/HEAD auf nicht reservierte Pfade um, und nur wenn `r.Host` (kleingeschrieben, ohne Punkt am Ende, Standardport ergänzt) nicht Host und Port von `public_url` ist. Ziel ist `302` auf `<public origin>` + `r.URL.RequestURI()` mit `Cache-Control: no-store`. Kein `301`/`308`, weil sich `public_url` ändern kann. Das Fragment (`/gast#token`) behält der Browser.
   - Das Ziel kommt nur aus `public_url`, nie aus `Host` oder `X-Forwarded-Host`, damit es keine offene Umleitung gibt. Ein leerer `Host` und Anfragen, deren direkter Absender in `trusted_proxies` steht, werden nicht umgeleitet: Ein Proxy, der `Host` umschreibt, soll keine Schleife erzeugen, dort greift der Hinweis. Dafür bekommt `clientaddr.Resolver` eine exportierte Prüfung `TrustedPeer(r)`.
   - Hinweis auf der Anmeldeseite (`web/app/src/pages/sign-in.tsx`): `GET /api/v1/auth/status` liefert zusätzlich `public_origin`. Ist `location.origin` davon verschieden, zeigt die Seite über dem Anmeldeknopf einen Hinweis mit Link auf `public_origin` + aktuellem Pfad. Neue i18n-Schlüssel stehen unter `signIn.*`.
   - Doku: `docs/konfiguration.md` (Abschnitt `public_url`/Reverse-Proxy: Umleitung, `Host` unverändert lassen).
2. **Backup-Schlüssel**
   - `backup.Keygen` (`core/internal/backup/keys.go`) setzt die Empfängerdatei nach dem Anlegen ausdrücklich auf `0644` (`f.Chmod`), unabhängig von der umask.
   - Der Supervisor (`newBackupTarget`) meldet eine nicht lesbare Empfängerdatei (`fs.ErrPermission`) mit dem neuen Code `recipients_unreadable`. Dazu kommen Einträge in `modules/jobs.go`, `web/app/src/lib/modules.ts` (`JOB_CODES`), `core/cmd/vos/stand_apply.go` und der Text `modules.jobCodes.recipients_unreadable` mit `sudo chmod 644 /etc/vereinos/backup-recipients.txt`. Der Hilfelink wie bei `no_recipients` erscheint auch hier.
   - Vorabprüfung: Der Kern (Benutzer `vereinos`, der dieselbe Datei für sein eigenes Backup liest) prüft die Datei mit `backup.RecipientsState(path)` → `ok|missing|unreadable|invalid`. Das Ergebnis steht als `backup_key` in der Modulübersicht (`core/internal/modules/handler.go`). `ModuleUpdateDialog` zeigt bei einem anderen Wert als `ok` vorab einen Hinweis mit dem passenden Befehl (`sudo vos-core backup keygen` bzw. `chmod`). Der Knopf bleibt aktiv, denn der Supervisor entscheidet.
   - Doku: `docs/backup.md` (Rechte der Datei, neuer Code).
3. **Navigation Verwaltung** (`web/app/src/components/navigation.tsx`): Unter 600 px zeigt die Leiste bei mehr als `BAR_MAX` erlaubten Zielen die ersten `BAR_MAX − 1` und ein Ziel „Mehr“ (`nav.more`). „Mehr“ öffnet eine Liste der übrigen Ziele (Escape und Navigation schließen sie, der Fokus kehrt zurück). Liegt die aktuelle Seite darunter, ist „Mehr“ als aktiv markiert. `hiddenInBar` wird entsprechend angepasst. Die Leiste ab 600 px bleibt unverändert.
4. **Kleinkram gastkonten-3**
   - `account-data.tsx` lädt keine Kontenliste mehr: Die Seite *Konten* gibt Name und Art per Router-State mit (`Link state`, nicht in der URL). Ohne State, etwa nach einem Neuladen, erscheint der generische Titel. Es gibt keinen neuen Endpunkt.
   - `access.go`: Der Kommentar zu `PrivacyManage` nennt auch die Auskunft jedes Kontos (Gäste, gesperrte Konten, Konten ohne Mitglied).
   - Die doppelte Überschrift fällt weg: Auf `account-data.tsx` entfällt die h2 `dataExport.member.title`, und der Abschnitt bekommt sein `aria-labelledby` von der Seitenüberschrift.
5. **Kleinkram gastkonten-4**
   - Satz „Die eingebaute Rolle admin hat jedes Recht jedes Moduls; Beziehungen eines Admins als Gastgeber gehen an jedes Modul mit `core.helpers.read`“ in `docs/datenschutz/gaeste.md`, `sdk/kern-erreichen.md` (Helferverzeichnis) und `core/internal/records/records.go` (Recipients de/en der Datenart Gäste). Den Stand nach gastkonten-4b vorher prüfen: Steht der Satz schon da, nichts doppeln.
   - Ein Test in `core/internal/manifest` prüft eine gemeinsame Fall-Tabelle gegen `validateGuestRights` und `vosconform.CheckGuestRights` mit gleichem Urteil. Zusätzlich gilt `MaxGuestRights` = `maxItems` aus `sdk/module.schema.json`.
   - `helperdir`: Statt `HasRight` je Gastgeber gibt es eine Abfrage `roles.Service.HoldersOfAny(ctx, rights)` mit derselben Regel wie `hasRight` (Katalog, admin implizit außer bei ausdrücklichen Rechten). `pairs` nimmt nur Zeilen von Inhabern in `out` auf.
- Annahmen: Es gibt keine Migration (falls doch: 0043, melden). Neue Texte nur in eigenen Schlüsseln (`signIn.*`, `nav.more`, `modules.*`). Die Texte von sammeljob-8 (Gäste, Meine Helfer, Am-Computer-Hinweis, Rollen-Editor) bleiben unberührt.

## Nicht im Umfang
- Umleitung oder Hinweis in Modul-Oberflächen und in der oberen Leiste. Auswertung von `X-Forwarded-Host`.
- Neuer Endpunkt `GET /api/v1/accounts/{id}`.
- Vorabprüfung des Backup-Schlüssels bei Installation, Entfernen und Transport. Eine Abfrage beim Supervisor.

## Akzeptanzkriterien
1. Tabellentest `server`: `Host: localhost:8300` bei `public_url http://verein.localhost:8300` → `GET /mitglieder?x=1` ergibt `302` mit `Location: http://verein.localhost:8300/mitglieder?x=1` und `no-store`. Keine Umleitung bei richtigem Host (auch `VERein.localhost.:8300`), bei `https` ohne Port gegen Standardport, bei POST, bei `/vos/health`, `/api/v1/auth/status`, `/oidc/…`, `/mcp`, leerem Host, vertrautem Proxy als Absender und Modul-Subdomain (über `ingress.Wrap`). `Host: evil.example` mit Pfad `//evil.example` führt nur zu `public_url`.
2. vitest `sign-in`: Weicht `public_origin` von `location.origin` ab, erscheint der Hinweis mit Link, sonst nicht. `./scripts/browsercheck --core` bleibt grün.
3. Test `backup`: `Keygen` unter umask `077` erzeugt eine Datei mit Modus `0644`. Ein Supervisor-Test mit nicht lesbarer Datei endet mit Code `recipients_unreadable`, eine fehlende Datei weiter mit `no_recipients`.
4. Test `modules`-Handler: `backup_key` ist `ok`/`missing`/`unreadable` je nach Datei. vitest `admin-modules-update`: Bei `missing` zeigt der Update-Dialog vorab den keygen-Hinweis, bei `unreadable` den chmod-Hinweis, und ein fehlgeschlagener Job mit `recipients_unreadable` zeigt seinen Text statt „Fehler auf dem Server“.
5. vitest `navigation`: Mit 7 Admin-Zielen zeigt die Leiste unter 600 px 4 Ziele und „Mehr“. „Mehr“ listet Konten, Verein und Rollen, auf `/verwaltung/rollen` ist „Mehr“ aktiv. Mit ≤ 5 Zielen erscheint kein „Mehr“. axe ohne Befund bei 360 px.
6. vitest `account-data`: Die Seite ruft `listAccounts` nicht auf. Mit Router-State zeigt sie „Auskunft für {{name}}“, ohne State den generischen Titel. Es gibt genau eine Überschrift mit „Auskunft“.
7. Test `manifest`: Die gemeinsame Fall-Tabelle ergibt in Kern und SDK gleiche Urteile, und `MaxGuestRights` entspricht dem Schema. `grep` findet den admin-Satz in `gaeste.md`, `kern-erreichen.md` und `records.go` (de + en).
8. Test `helperdir`: Die Ergebnisse sind wie bisher (admin, ausdrückliches Recht, Gast-Gastgeber, Recht außerhalb des Katalogs). Für die Rechte gibt es höchstens eine Abfrage statt einer je Gastgeber. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Umleitung: Das Ziel kommt nur aus der Konfiguration, die Prüfung nur nach `r.Host`, `X-Forwarded-Host` wird nie gelesen. Hosts und Pfade landen nicht im Log. APIs und Health antworten weiter unter jedem Host. CORS und Origin-Prüfung bleiben unverändert.
- `public_origin` in `/auth/status` ist ohne Anmeldung sichtbar. Das ist unkritisch, weil es die öffentliche Adresse ist.
- `0644` für die Empfängerdatei: Sie enthält nur öffentliche Schlüssel, und die Prüfung „nicht schreibbar für andere“ bleibt.
- `backup_key` verrät nur den Zustand, nie den Inhalt und keinen Pfad über den Standard hinaus.
- Router-State statt Kontenliste bedeutet weniger personenbezogene Daten im Browser. Der Name kommt nicht in `document.title`.
- `HoldersOfAny` darf nicht mehr freigeben als `hasRight`. Gäste sind nie Gastgeber.

## Bedienung
Es gibt keinen Assistenten, nur Hinweise und eine Navigation. Alle Texte kommen über i18n (de + en). Farben kommen aus den M3-Tokens. „Mehr“ folgt dem M3-Muster (höchstens 5 Ziele in der Leiste), und die Liste ist per Tastatur bedienbar.

## Vorbild
Home Assistant und Nextcloud (`trusted_domains`/`overwrite.cli.url`): Die kanonische Adresse kommt aus der Konfiguration, eine andere Adresse leitet um oder zeigt einen Hinweis. M3 Navigation Bar mit Überlauf.

## Später
- Supervisor-Abfrage „Backup bereit?“ als verlässliche Vorabprüfung für alle Aktionen mit Backup.
- `GET /api/v1/accounts/{id}`, falls weitere Seiten Einzelkonten brauchen.

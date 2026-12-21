# Version des Kerns in der Verwaltung zeigen

## Ziel
Wer den Verein verwaltet, findet heute die Version von VereinOS nur im Statustext der Startseite, im Web-Terminal oder unter `/vos/health`. Bei Rückfragen, Fehlermeldungen und nach einem Update muss man sie aber schnell nennen können. Danach steht sie fest unten in der Seitenleiste der Verwaltung und als Zeile „Version“ auf der Seite Verein.

## Umfang
- **Quelle, kein neuer Endpunkt:** `GET /vos/health` (`core/internal/server/server.go`) antwortet ohne Anmeldung und ohne Recht mit `{"status":"ok","version":…}`; `web/app/src/lib/health.ts` (`fetchHealth`) liest das schon für die Startseite. `/api/v1/system/health` (braucht `core.system.read`) wird **nicht** benutzt. Damit gibt es keine Rechtefrage: jede Person, die die Verwaltung oder die Seite Verein öffnen darf, sieht die Version.
- **Neu `web/app/src/lib/core-version.ts`:** Hook `useCoreVersion()` auf Basis von `fetchHealth`, gibt `loading | ok(version) | error` zurück. Ein erfolgreiches Ergebnis wird für die Lebensdauer der Seite zwischengespeichert (ein Abruf für Seitenleiste und Seite Verein); ein Fehler wird nicht gespeichert, der nächste Aufruf versucht es erneut. Nach Neuladen (z. B. nach einem Kern-Update) gilt die neue Version.
- **Seitenleiste (`web/app/src/components/navigation.tsx`), nur in der Verwaltung (`isAdminPath`), nur ab 600 px (Rail):** ein Block direkt über dem Knopf zum Ein- und Ausklappen; er bekommt `medium:mt-auto`, der Knopf nicht mehr.
  - Mit Beschriftung (96 px): normaler Text `nav.version.text` („VereinOS 2026.12.6“), `text-label-small text-on-surface-variant`, zentriert, umbricht am Leerzeichen und notfalls irgendwo (`[overflow-wrap:anywhere]`), `select-text`, also markier- und kopierbar.
  - Ohne Beschriftung (80 px): Info-Symbol (`lucide` `Info`, `aria-hidden`) in einem fokussierbaren Element (`tabIndex=0`, `role="img"`, `aria-label` = `nav.version.text`) mit `Tooltip mode="label"` aus `@vereinos/ui` – Tooltip bei Zeigen und Tastaturfokus, kein `title`-Attribut (siehe `no-title-tooltip.test.ts`).
  - Laden: Block leer (keine Layoutsprünge über feste Mindesthöhe). Fehler: Block fehlt ganz, keine Meldung in der Leiste.
- **Unter 600 px:** keine Rail, sondern Navigationsleiste unten (keine Schublade). Dort keine Version; am Handy steht sie auf der Seite Verein und wie bisher auf der Startseite.
- **Seite Verein (`web/app/src/pages/admin-club.tsx`):** unter den Kacheln (und über „Gäste erlauben“) ein Abschnitt als `<dl>`: Begriff `admin.club.version.label` „Version“, Wert `admin.club.version.value` („VereinOS 2026.12.6“), als markierbarer Text. Laden: `admin.club.version.loading`; Fehler: `admin.club.version.error` (ohne Knopf, Neuladen der Seite genügt). Auch am Handy sichtbar.
- **Entwicklungsversion:** der Wert wird unverändert angezeigt: `dev`, `dev+abc1234`, `dev+abc1234.dirty` (höchstens 17 Zeichen, `core/internal/version`). Kein Umformatieren, kein Link.
- **Texte (de / en)** in `web/app/src/locales/{de,en}.json`:
  - `nav.version.text`: „VereinOS {{version}}“ / „VereinOS {{version}}“
  - `admin.club.version.label`: „Version“ / „Version“
  - `admin.club.version.value`: „VereinOS {{version}}“ / „VereinOS {{version}}“
  - `admin.club.version.loading`: „Version wird abgefragt …“ / „Checking the version …“
  - `admin.club.version.error`: „Die Version ließ sich gerade nicht abfragen.“ / „The version could not be checked right now.“
- **Tests:** Vitest für `core-version.ts` (Zwischenspeicher, Fehler nicht gespeichert), `navigation` (Verwaltung zeigt Text mit / Info-Symbol ohne Beschriftung, Mitgliederbereich zeigt nichts, Fehler zeigt nichts, `dev+abc1234.dirty` erscheint wörtlich) und `admin-club` (Zeile mit Version, Laden, Fehler). Browserprüfung: `web/e2e/flows/core/seitenleiste.spec.ts` um einen Schritt in `/verwaltung` erweitern (beide Zustände der Rail, Tooltip bei Fokus, am Handy keine Version in der Leiste) und eine Prüfung der Zeile auf `/verwaltung/verein` (Desktop und 360 px).
- `docs/`: ein Satz in der Beschreibung der Seite Verein bzw. der Seitenleiste, wo die Version steht (falls die Seite dort beschrieben ist).

## Nicht im Umfang
- Kein neuer Endpunkt, keine Änderung an `/vos/health` oder am Kern (Go).
- Keine Versionen der Module, kein Hinweis auf verfügbare Updates (eigene Backlog-Zeile „Kern-Update-Hinweis“).
- Keine Version im Mitgliederbereich oder in der Leiste unten am Handy.
- Kein Kopieren-Knopf (Markieren genügt).

## Akzeptanzkriterien
1. Ab 600 px steht in `/verwaltung` unten in der Rail über dem Einklapp-Knopf der Text „VereinOS <Version>“ aus `/vos/health`; er lässt sich mit der Maus markieren und kopieren.
2. Bei eingeklappter Rail steht dort ein Info-Symbol; Zeigen und Tastaturfokus öffnen den Tooltip „VereinOS <Version>“, ein Screenreader liest denselben Text (zugänglicher Name des Elements); kein `title`-Attribut.
3. Im Mitgliederbereich (`/`, `/kalender` …) zeigt die Rail keine Version.
4. Unter 600 px zeigt die Navigationsleiste keine Version; `/verwaltung/verein` zeigt die Zeile „Version: VereinOS <Version>“ ohne waagerechtes Scrollen bei 360 px.
5. `/verwaltung/verein` zeigt die Zeile auf Desktop und Handy; beim Laden den Ladetext, bei Fehler von `/vos/health` den Fehlertext; die Seitenleiste zeigt bei Fehler nichts.
6. `dev+abc1234.dirty` erscheint wörtlich und ohne Überlauf aus der 96-px- bzw. 80-px-Rail (Vitest und Browserprüfung mit Entwicklungs-Kern).
7. Seitenleiste und Seite Verein lösen zusammen höchstens einen erfolgreichen Abruf von `/vos/health` je Seitenaufruf aus (Vitest mit gezähltem `fetch`).
8. Alle Texte kommen über i18n (de + en), `./scripts/i18ncheck` grün; nur Material-3-Tokens (`no-fixed-colors.test.ts` grün).
9. `./scripts/browsercheck --core` grün für die erweiterten Flows (360 px / Desktop, hell / dunkel, CSP, Konsole, axe ohne Befund).
10. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Nur Anzeige; kein Rechtewechsel. `/vos/health` ist schon heute ohne Anmeldung erreichbar, die Version wird dadurch nicht öffentlicher.
- Keine personenbezogenen Daten, nichts wird gespeichert außer dem Wert im Speicher der Seite; nichts im `localStorage`.
- Modulgrenzen unberührt (nur Kern-Oberfläche).

## Bedienung
Kein Assistent. Version als normaler Text (nicht nur Symbol), außer in der eingeklappten Rail, wo Tooltip und zugänglicher Name den Text tragen. Texte über i18n, Farben über Tokens.

## Vorbild
Home Assistant (Einstellungen → Info zeigt die Core-Version als markierbaren Text) und YunoHost (Version im Fuß der Web-Administration). Wir übernehmen: feste Stelle, reiner Text, aus vorhandener Statusabfrage.

## Später
- Versionen der installierten Module auf der Modulseite gebündelt.
- Hinweis „Neue Version verfügbar“ neben der Version (hängt an der Backlog-Zeile zum Kern-Update-Hinweis).

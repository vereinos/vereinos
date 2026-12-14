# Kleinkram aus dem VM-Test 2026-11-16 (#48, #49a, #49b, #49c)

## Ziel
Beim VM-Test sind vier kleine Fehler aufgefallen. Wer in Brave Mitteilungen einschaltet, bekommt nur „ließen sich nicht einschalten“ und erfährt nicht, warum. Der Vorstand findet das Postfach der Verwaltung nicht in der Navigation. Die erste Person hat ein Konto, ist aber kein Mitglied, deshalb funktioniert ihr Postfach nicht. install.sh gibt die nächsten Schritte doppelt und teils falsch aus. Danach nennt jede Meldung ihren Grund, die Navigation ist vollständig, die erste Person kann sich als Mitglied anlegen, und die Ausgabe am Ende stimmt.

## Umfang
**1. Push-Fehler unterscheiden (#48), nur `web/app`**
- `lib/push.ts`: `enablePush` wirft `PushEnableError` mit `kind`: `'unsupported'` (kein `PushManager`/`serviceWorker` zur Laufzeit), `'subscribe'` (`pushManager.subscribe` oder Registrierung des Service Workers scheitert, typisch AbortError/NotAllowedError, Push-Dienst blockiert). Fehler beim Kern (`serverKey`, `report`) bleiben `ApiError`, also `'error'`. `'denied'` bleibt Rückgabewert wie bisher. `requestPermission` bleibt der erste Aufruf im Klick.
- `isBrave(): Promise<boolean>` über `navigator.brave?.isBrave()`, mit Fehlerfang und Ergebnis im Cache. Abgefragt wird beim Öffnen des Dialogs und der Geräteseite, nicht erst im Klick.
- `components/push.tsx`: `DialogState` bekommt `'blocked'` und `'unsupported'`. Texte: `notifications.push.blocked` (allgemein: Browser lässt keine Anmeldung beim Mitteilungsdienst zu, etwa durch eine Datenschutz-Einstellung oder einen Blocker) und `notifications.push.blockedBrave` („In Brave: `brave://settings/privacy` öffnen, ‚Google-Dienste für Push-Nachrichten verwenden‘ einschalten, Brave neu starten, dann noch einmal versuchen.“). Dazu kommt `HelpLink` auf `helpHref('mitteilungen', 'blockiert')`. Dieselbe Unterscheidung gilt auf der Geräteseite (Einschalten aus der Liste).
- Neue Hilfeseite `docs/hilfe/de/mitteilungen.md` und `en/mitteilungen.md`. Abschnitte mit festen IDs: `{#einschalten}`, `{#verweigert}` (Website-Einstellungen), `{#blockiert}` (Push-Dienst blockiert, Unterabschnitt Brave), `{#iphone}`. Der Hinweis zu Brave erklärt, dass dann Google den Dienst stellt (passt zum Einwilligungstext).

**2. Postfach in der Verwaltungsnavigation (#49a), `web/app`**
- `components/destinations.ts`: Das Postfach (`INBOX_ADMIN_PATH`, `RIGHT_INBOX_MANAGE`, Hinweis `admin.home.inbox`) wandert aus `ADMIN_TILES` in `ADMIN_DESTINATIONS`. Reihenfolge: Übersicht, Mitglieder, Postfach, Konten, Verein, Rollen. Die Kachel bleibt erhalten, weil Ziele mit Hinweis Kacheln sind.
- `components/navigation.tsx`: Die Leiste (Rail) ab 600 px zeigt alle erlaubten Ziele (M3 erlaubt bis 7). Die Leiste unten unter 600 px zeigt höchstens fünf (CSS `max-medium:hidden` ab dem sechsten). Ist ein ausgeblendetes Ziel gerade aktiv, ersetzt es auf dem Handy das fünfte. Unterseiten (`/zustellen`, `/druckliste`, `/<id>`) markieren „Postfach“ als aktiv (NavLink ohne `end`).

**3. Erste Person als Mitglied (#49b), Kern + `web/app`, keine Migration** (`accounts.member_id` gibt es seit 0008)
- `POST /api/v1/members/self` in `core/internal/members/http.go`, Recht `access.MembersWrite`, nur für Sitzungen eines Kontos (kein API-Token/Modul, sonst 403). Body `{given_name, family_name, joined_on}`, dieselbe Prüfung wie bei `Create`. In **einer** Transaktion: Mitglied anlegen (Prüfprotokoll `ActionCreate`) und Konto binden. Gebunden wird über einen Hook `members.Service.SetLinkAccount(func(ctx, tx, by, accountID, memberID) error)`, den `vos-core` mit einer neuen Funktion `auth.Service.LinkMemberTx` verdrahtet: `UPDATE accounts SET member_id=? WHERE id=? AND member_id IS NULL AND disabled_at IS NULL AND member_erased_at IS NULL`, eigener Audit-Eintrag `account.member_link` (Konto-ID, Mitglieds-ID, keine Namen). Bei 0 Zeilen: Rollback, 409 `account_has_member`. Antwort 201 mit dem Mitglied.
- `GET /api/v1/auth/status`: `account.member` (bool) ergänzen, damit der Assistent den Schritt kennt.
- `core/internal/club/club.go`: `LastStep = 4`. Der Vereins-Assistent (`pages/club-wizard.tsx`, `lib/club.ts` `WIZARD_STEPS = 5`) bekommt nach „Verein“ den Schritt „Du im Verein“ (Index 2), danach kommen Domain und Sicherheit. Der Schalter „Ich bin selbst Mitglied des Vereins“ ist standardmäßig aus. Ist er an, erscheinen Vorname und Nachname (vorbelegt aus dem Anzeigenamen, an der letzten Leerstelle geteilt, änderbar) und Eintrittsdatum (Pflicht, leer). „Weiter“ legt das Mitglied an. Ist der Schalter aus, geht es ohne Anlegen weiter. „Später“ und „Jetzt nicht“ funktionieren wie in den übrigen Schritten. Hat das Konto schon ein Mitglied, zeigt der Schritt nur „Dein Konto gehört zu einem Mitglied“. Ohne `members.write` wird er übersprungen.
- Annahme: Ein in einer älteren Version gemerkter Schritt ≥ 2 öffnet danach einen Schritt früher. Das ist harmlos und wird nicht migriert.
- Doku: `docs/mitglieder.md` (Endpunkt), `docs/verein.md` (Assistent).

**4. Eine Ausgabe nach install.sh (#49c), `packaging/`**
- `maintscripts/postinst`: Der Block „Next steps“ erscheint nur, wenn `VOS_INSTALL_SH` leer ist (install.sh exportiert es schon).
- `install.sh`: Ohne `--domain` kommt keine DNS-Tabelle mit `<your domain>`. Stattdessen steht dort: Domain später in der Verwaltung (Verein → Domain) oder erneut mit `--domain`, dazu der bestehende SSH-Tunnel-Hinweis. Mit `--domain` bleibt die Ausgabe wie heute.
- Tests in `packaging/packaging_test.go`, Beschreibung in `docs/installation.md`.

## Nicht im Umfang
- Eigenes Pseudo-Push ohne Browserdienst, Firefox/Safari-Sonderfälle über die allgemeine Meldung hinaus.
- Ein bestehendes Konto nachträglich an ein bestehendes Mitglied binden (Verwaltung → Konten).
- Weitere Mitgliedsfelder (Adresse, Geburtsdatum, Abteilung) im Assistenten.
- Umbau der Verwaltungsnavigation (Gruppen, Drawer).

## Akzeptanzkriterien
1. vitest `push`: `subscribe` wirft `DOMException('…','AbortError')` → der Dialog zeigt `blocked`. Mit gemocktem `navigator.brave.isBrave()=true` zeigt er `blockedBrave` mit `brave://settings/privacy` und einem Hilfelink auf `/hilfe/mitteilungen#blockiert`.
2. vitest: Erlaubnis `denied` → weiterhin `denied`. `POST …/devices` antwortet 500 → `enableError`. Fehlt `PushManager` → `unsupported`-Text.
3. `go test ./docs/hilfe` grün. Die Seite `mitteilungen` gibt es auf de und en mit denselben IDs. i18n-Tests finden alle neuen Schlüssel in de und en.
4. vitest `admin-area`/`app-shell`: Mit `inbox.manage` erscheint „Postfach“ in der Verwaltungsnavigation, ohne das Recht nicht. Auf `/verwaltung/postfach/druckliste` ist „Postfach“ aktiv (`aria-current="page"`). Mit allen Rechten hat die Navigation 6 Einträge, davon unter 600 px 5 sichtbar.
5. Go-Test members: `POST /api/v1/members/self` legt ein Mitglied an und setzt `accounts.member_id`. Das Prüfprotokoll enthält `member.create` und `account.member_link`. Ein zweiter Aufruf gibt 409 `account_has_member`, und es bleibt kein zusätzliches Mitglied übrig (Rollback). Ohne `members.write` → 403. Mit API-Token → 403. Bei ungültigem Datum → 400 mit `fields.joined_on`.
6. Go-Test auth: Nach dem Binden liefert `/api/v1/auth/status` `account.member=true`.
7. Go-Test club: `step=4` wird angenommen, `step=5` abgelehnt.
8. vitest `club-wizard`: Schritt 3 von 5 hat den Schalter aus. „Weiter“ ruft dann keinen Endpunkt auf. Ist er an, werden die Felder geprüft und `POST /members/self` gesendet. „Später“ und „Jetzt nicht“ sind vorhanden. Bei `account.member=true` gibt es nur einen Hinweis.
9. Ablauf: Frische Installation, Einrichtung, Schritt „Du im Verein“ an und Weiter. Das Postfach unter `/postfach` zeigt dann die Einwilligungsfrage statt „gehört zu keinem aktiven Mitglied“.
10. Go-Test packaging: `postinst configure ''` mit `VOS_INSTALL_SH=1` gibt kein „Next steps“ aus, ohne die Variable schon. Ohne `--domain` enthält die Ausgabe von `install.sh` nicht `<your domain>`.
11. `./scripts/check` grün. `./scripts/browsercheck --core` hat keine neuen Funde (Assistent und Navigation bei 360 px).

## Sicherheit & Datenschutz
- `members/self` bindet nur das **eigene** Konto der Sitzung, niemals eine Konto-ID aus dem Body. Rechte wie beim Anlegen eines Mitglieds.
- Daten: nur die Pflichtfelder (Vor-/Nachname, Eintrittsdatum). Die Datenart „Mitglied“ hat Zweck und Löschfrist schon (Austritt + Aufbewahrung). Neue Einträge im Verarbeitungsverzeichnis sind nicht nötig. Keine Namen in Logs und Audit-Details.
- Folge des Bindens: Für dieses Mitglied greifen die bestehenden Trigger (0026/0036). Austritt oder Löschung des letzten wirksamen Admins wird blockiert. Löscht man das Mitglied, wird das Konto wie bei Einladungen gekennzeichnet. Das kommt in den Hilfetext des Schritts.
- Modulgrenze: members kennt die Tabelle `accounts` nicht. Das Binden läuft über den Hook, den `vos-core` verdrahtet.
- Brave-Hinweis: Wer Googles Push-Dienst einschaltet, übermittelt Daten an Google. Der Einwilligungsdialog nennt Google schon. Die Hilfe sagt es ausdrücklich.

## Bedienung
- Der Assistentenschritt ist opt-in (Schalter aus), mit „Später“ und „Jetzt nicht“ wie im übrigen Vereins-Assistenten. Alle Texte laufen über i18n (`clubWizard.member.*`, `notifications.push.blocked*`) in de und en. Material-3-Tokens, keine festen Farben.
- Fehlermeldungen stehen in der bestehenden `aria-live`-Region des Dialogs.

## Vorbild
- hitobito: Login und Person sind ein Datensatz. Wir übernehmen, dass die erste Person gleich als Person im Verein geführt wird, aber nur auf Wunsch.
- Material 3: Navigation Rail mit 3–7 Zielen, Navigation Bar mit 3–5.

## Später
- In der Verwaltung → Konten ein bestehendes Konto an ein Mitglied binden oder lösen.
- Navigation unter 600 px mit „Mehr“-Ziel statt ausgeblendetem sechsten Eintrag.

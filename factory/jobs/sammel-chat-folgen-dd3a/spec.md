# Chat: kleine Folgen aus chat-oberflaeche-d79d und chat-zaehler-948c (Sammeljob)

## Ziel
In den Reviews von chat-oberflaeche-d79d und chat-zaehler-948c sind niedrige Befunde liegen geblieben: Ein Entwurf kann auf einem geteilten Gerät beim falschen Konto landen, nach `/vos/erase` bleibt der Name noch im Verzeichnis-Cache, ein gescheitertes Abmelden passiert ohne Hinweis, und der Zähler-Melder führt Kennungen zu lange im Speicher und schreibt beim Herunterfahren Fehler ins Log. Dieser Job behebt sie im Modul Chat, ohne neue Funktionen und ohne Kern-Änderung. Danach ist das Modul datensparsamer, bedienbarer und hat ein ruhigeres Log.

## Umfang
Geprüft am Stand 94008ad: Kein Punkt ist durch SDK-Vertrag Teil a oder `sdk/vosauth` erledigt, denn der Chat nutzt weiter `vostoken`/`login` (Umstellung ist SDK Teil b-ii). Gestrichen bzw. verschoben ist nur das Abzeichen, siehe „Später“.

Oberfläche (`web/chat`):
1. **Entwurf mit Konto:** `lib/renew.ts` speichert den Entwurf als `{subject, conversation, text}`. `take()` gibt ihn nur noch zurück. `lib/chat.ts` übernimmt ihn erst nach erfolgreichem `GET /me`, und nur wenn `me.subject` gleich dem gespeicherten `subject` ist. Sonst wird er verworfen. Ein Entwurf ohne `subject` (alte Form) wird verworfen.
2. **Abmelden gescheitert:** Scheitert `POST /logout` (Netz oder kein 2xx), geht die Oberfläche trotzdem in `signed-out` und merkt sich `logoutFailed`. `session-page.tsx` zeigt dann einen Hinweis (`role="alert"`), dass die Sitzung auf diesem Gerät bis zu einer Stunde gültig bleiben kann, mit dem Knopf „Erneut versuchen“, der nur `POST /logout` wiederholt. Texte in `locales/de.json` und `en.json`.
3. **Enter-Hinweis sichtbar:** In `composer.tsx` wird `composer.hintDesktop` auf Geräten ohne Touch sichtbar als `text-body-small text-on-surface-variant` unter dem Feld angezeigt, statt `sr-only`. `aria-describedby` bleibt.
4. **Pfeiltasten im Menü** (`components/menu.tsx`, gilt für alle Menüs): ↓/↑ gehen zum nächsten bzw. vorigen `menuitem` und springen am Ende wieder an den Anfang, `Home`/`End` gehen zum ersten bzw. letzten. Escape und Tab bleiben, wie sie sind. Roving `tabIndex` (-1 außer dem fokussierten Eintrag).
5. **Manifest:** `public/manifest.webmanifest` bekommt `theme_color: "#1e6b52"` (Farbe des Icons) und `background_color: "#ffffff"` wie `web/app`. Das Icon behält seine feste Farbe: App-Icons sind wie in `web/app` von der Token-Pflicht ausgenommen (review-ui-1 von d79d), es gibt also nichts zu ändern.

Modul (`modules/chat`):
6. **Erase leert das Verzeichnis:** `internal/directory` bekommt `Invalidate()`. Es leert `people`, `names` und `etag` und setzt `success` zurück, sodass der nächste Zugriff neu lädt. Die gelaufenen Zeitstempel bleiben, damit der Kern nicht öfter abgefragt wird. `vos.Handler` bekommt das optionale Feld `Directory interface{ Invalidate() }` (nil erlaubt) und ruft es in `erase` neben `Hub.Forget()` auf, auch wenn `Store.Erase` nach dem Commit mit Fehler endet. `cmd/vos-chat/main.go` verdrahtet es.
7. **Cookie-Länge begründen:** In `internal/login/login.go` werden die beiden `64` zu einer Konstanten `maxSessionCookieLen`. Ein Kommentar erklärt, dass Sitzungs-Cookies 43 Zeichen haben (`random`) und dass ein längerer Wert ohne Hash und ohne DB-Abfrage abgewiesen wird. Die Prüfung bleibt.
8. **`confirmed` vergisst:** In `internal/counter` löscht eine bestätigte Meldung mit `unread == 0` den Eintrag (`delete`), statt 0 zu speichern. Nach einem vollen Durchlauf, in dem alle Stapel `sent` waren, enthält `confirmed` nur noch Kennungen aus `AccountSubjects` mit Wert ungleich 0. Gelöschte Konten fallen dabei heraus.
9. **Kein ERROR beim Herunterfahren:** `Flush` und `runFull` loggen nicht, wenn `ctx.Err() != nil` oder `r.ctx.Err() != nil` gilt. Sie kehren still zurück, so wie `call` mit `stopped`.
10. **`Retry-After` als Datum:** `retryAfter` liest zusätzlich `http.ParseTime`. Die Wartezeit ist Datum minus `opts.Now()`, gedeckelt auf `MaxRetryAfter`. Liegt das Datum in der Vergangenheit oder ist es ungültig, ergibt das 0. Dafür bekommt die Funktion `now` als Parameter.
11. Version in `modules/chat/module.json` auf `2026.11.0`, README/CHANGELOG des Moduls kurz nachziehen, falls vorhanden.

## Nicht im Umfang
- Abnahmen von Hand (Kriterien 11, 13 und 15 der Vorjobs), Kern-Änderung `visible` je Konto, alle Folgen aus chat-dateien-2541.
- Umstellung auf `sdk/vosauth` (SDK Teil b-ii), Menü auf `<vos-nav>`.
- Keine Migration (weder Kern noch Chat), kein neuer Endpunkt, keine Änderung an `web/topbar` oder `sdk/`.

## Akzeptanzkriterien
1. Vitest (`renew.test.tsx`): Ein Entwurf, den Konto A gespeichert hat, erscheint nach Rückkehr mit `/me` = A im Eingabefeld. Bei `/me` = B erscheint er nicht und ist danach aus `sessionStorage` entfernt. Bei `/me` = 401 erscheint er nicht. Ein Entwurf in alter Form ohne `subject` wird verworfen.
2. Vitest: Antwortet `POST /logout` mit 500 oder mit einem Netzfehler, zeigt die Abmelde-Seite den Hinweis mit `role="alert"`. „Erneut versuchen“ ruft `POST /logout` noch einmal auf, und bei 204 verschwindet der Hinweis. Antwortet `POST /logout` mit 204, gibt es keinen Hinweis.
3. Vitest: Ohne Touch ist der Enter-Hinweis sichtbar (nicht `sr-only`) und über `aria-describedby` mit dem Feld verbunden. Mit Touch fehlt er.
4. Vitest an einem Menü mit drei Einträgen: ↓ ↓ ↓ landet wieder auf dem ersten Eintrag, ↑ vom ersten auf dem letzten, `End`/`Home` funktionieren, Escape gibt den Fokus an den Knopf zurück.
5. Das Manifest enthält `theme_color` und `background_color` (Test oder `./scripts/browsercheck` ohne neue Befunde). `no-fixed-colors.test.ts` bleibt grün.
6. Go-Test `vos_test.go`: Nach `/vos/erase` meldet ein Fake-Verzeichnis genau einen `Invalidate`-Aufruf, auch wenn das Store-Fake einen Fehler nach dem Commit liefert. `directory_test.go`: Nach `Invalidate` liefert `Name` für eine bekannte Kennung nicht mehr den alten Namen, ohne dass vorher neu geladen wurde, und der nächste Zugriff lädt mit leerem `If-None-Match`.
7. Go-Test `counter_test.go`: Nach der Meldung `0` ist die Kennung nicht mehr in `confirmed`. Nach einem vollen Durchlauf ohne Konto X (das vorher mit 3 bestätigt war) ist X nicht mehr in `confirmed`. Ein Durchlauf, der scheitert, ändert `confirmed` nicht.
8. Go-Test: `Close()` während eines laufenden `UnreadTotals`, das `context.Canceled` liefert, erzeugt keinen Log-Eintrag mit Level ERROR (über einen `slog`-Test-Handler).
9. Tabellentest `retryAfter`: `"30"` ergibt 30 s, ein HTTP-Datum 20 s in der Zukunft ergibt 20 s, ein Datum in der Vergangenheit ergibt 0, `"x"` ergibt 0, ein Wert über dem Deckel ergibt `MaxRetryAfter`.
10. `./scripts/check` ist grün. `./scripts/browsercheck` zeigt für den Chat keine neuen Befunde (360 px und Desktop, hell und dunkel).

## Sicherheit & Datenschutz
- Der Entwurf (Nachrichtentext) bleibt im `sessionStorage` des Tabs. Neu ist, dass er an die pseudonyme Kennung gebunden ist und bei einem anderen Konto sofort gelöscht wird. So ist ein geteiltes Gerät geschützt. Die Kennung ist eine Modul-Pseudonym-ID und kein Name.
- Erase entfernt jetzt auch Namen aus dem Verzeichnis-Cache im Speicher (Recht auf Löschung, keine Reste bis zum nächsten Abruf). Die Abruf-Drosselung bleibt, damit kein Erase den Kern überlastet.
- `confirmed` hält Kennungen nur noch, solange sie einen Wert ungleich 0 haben. Logs enthalten weiter keine Kennungen und keine Zahlen je Konto.
- Der Abmelde-Hinweis nennt die echte Restlaufzeit (`SessionTTL` = 1 h) und keine Kennung.
- Modulgrenzen: Alles bleibt im Modul. Kein Kern-Paket wird importiert, `sdk/` und `web/topbar` bleiben unverändert.

## Bedienung
Es gibt keinen neuen Assistenten. Der Abmelde-Hinweis ist eine Meldung mit genau einer Aktion und braucht kein „Später“. Alle neuen Texte stehen in de und en über i18n, Farben kommen nur aus Tokens (`text-error`, `text-on-surface-variant`). Die Menütasten folgen dem WAI-ARIA-Muster „Menu Button“.

## Später
- **Abzeichen im offenen Chat-Tab aktualisieren:** Das ist größer als gedacht. `<vos-topbar>` lädt die Zähler nur beim Start, bei Sichtbarkeit nach 60 s oder per Klick neu. Der Chat kann die Leiste nur über einen neuen, dokumentierten Weg auffrischen, etwa eine Methode `refresh()` oder ein Ereignis in `sdk/topbar.md`, und der Wert im Kern ist erst nach bis zu 5 s aktuell. Das ist eine Vertragsänderung an `web/topbar`/`sdk`. Eigener kleiner Job, Eintrag bleibt im Backlog.

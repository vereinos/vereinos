# Spenden Kleinkram: Rücksprung nach Anmeldung, Kern-Abfragen, Vereinsname, Texte

## Ziel
Aus den Reviews von S5-ii, S5-iii, „Kern-Abfragen“ und „Vereinsname vorbelegen“ sind kleine Lücken offen. Wer im Modul abgemeldet wird (z. B. Link aus der Mail auf `/mine`), landet nach der Anmeldung auf `/` statt auf der Seite, die er geöffnet hatte. Dazu kommen zwei Grenzen und eine Regel im Kern-Client, mehrdeutige Texte und Hinweise sowie fehlende Browser-Belege. Danach ist das Modul spenden (2026.11.16 → 2026.11.17) an diesen Stellen fertig.

## Umfang
Nur `modules/spenden/`, `web/spenden/`, `docs/hilfe/{de,en}/spenden-*.md`, `web/e2e/flows/spenden/`.
- **Rücksprung** (`internal/session`): `GET /login?next=<ziel>` merkt sich das Ziel nur serverseitig im `pending` des Logins (nicht im Cookie, nicht im Log). `Callback` leitet mit 303 dorthin, sonst auf `/`. Gültig ist nur ein Pfad aus der festen Liste der Seiten (`/`, `/donors`, `/donor`, `/import`, `/receipts`, `/run`, `/numbers`, `/settings`, `/setup`, `/mine`), dazu eine Query von höchstens 256 Byte. Die Query wird mit `url.ParseQuery` gelesen und neu kodiert. Alles andere wird still verworfen. `web/spenden/src/lib/session.ts` hängt `next` mit `pathname + search` an, bei `/` ohne `next`. Den Link „Anmelden“ im blockierten Fall in `app.tsx` behandelt es genauso.
- **coredir**: `Addresses` bekommt eine Gesamtgrenze `AddressesTimeout = 10 s` um die Schleife (unter `WriteTimeout` 30 s; `previewRun` fragt alle Mitglieder in einem Aufruf). Bei Überschreitung kommt `ErrUnavailable`; bereits Beantwortetes bleibt in `Requests`/`Found`. Die Grenze lässt sich in Tests absenken. `MemberKnown` nach D5. `refreshRegister`, Fall `epoch != c.epoch`: Kommentar, dass ein verworfener Abruf `failedAt` und damit die Pause nicht ändert. `decodeClubName` weist Steuer- und Formatzeichen ab (`unicode.IsControl`, `unicode.Cf`, wie `store.unsafeRune`), dann gibt es „keinen Namen“.
- **Oberfläche**: Kommentar an `useChange` (`web/spenden/src/api/hooks.ts`): Aufruf-Callbacks von `mutate` gehen verloren, wenn die Invalidierung die Komponente aushängt, dann `mutateAsync` verwenden. `void` vor der Promise-Kette in `settings.tsx`. Linktexte am Schalter Mail: `settings.memberMail.help` heißt „Hilfe zu dieser Einstellung“ / „Help on this setting“, `mailHelp` heißt „E-Mail-Versand einrichten (Administration)“ / „Setting up email (administration)“. Leerzustand `/mine` nach D1. Hinweise am Vereinsnamen nach D3/D4. Der Hinweis zum Vereinsnamen kommt spät und steht deshalb in einer `aria-live="polite"`-Region, die schon beim ersten Rendern da ist. Hinweise in `Field` bekommen `break-words`.
- **Doku**: Versionssatz in `spenden-bestaetigungen.md` (de/en) nach D2. README-Kopf „Stand: S5-iii“ mit S5-i bis S5-iii (Meine Spenden, Mail, Für mich, Vereinsname vorbelegen). `module.json` auf 2026.11.17.
- **Browserabläufe**: In `mine.spec.ts` ein Test mit einer Testperson ohne Spender-Eintrag. Angenommen ist `ole`: kein Mitglied, kein Recht in spenden, das Modul liefert leere Listen. Dazu eine Fokusprüfung nach dem Klick im App-Raster.

## Nicht im Umfang
Keine Migration, keine neuen Rechte oder Routen, keine Änderung an Manifest-Rechten, `sdk/`, Kern, `web/ui` oder anderen Modulen.

## Akzeptanzkriterien
1. Ein tabellengetriebener Go-Test in `internal/session` deckt den Rücksprung ab. `next=/run?year=2025` führt nach dem Callback per 303 auf `/run?year=2025`, `next=/mine` auf `/mine`. Ohne `next` geht es auf `/`, ebenso bei `//evil.example`, `https://evil.example`, `/\evil`, `/api/me`, `/vos/health`, `/login`, `/foo`, bei Query > 256 Byte und bei Steuerzeichen. Ein zweiter Login überschreibt das Ziel eines ersten nicht.
2. vitest: Ein 401 auf `/donor?id=x` führt nach `/login?next=%2Fdonor%3Fid%3Dx`, auf `/` nach `/login` ohne `next`.
3. Go-Test: Ein Kern, der jeden Adressblock knapp unter dem Blocklimit beantwortet, beendet `Addresses` nach der (abgesenkten) Gesamtgrenze mit `ErrUnavailable`. Die bis dahin beantworteten Blöcke stehen in `Requests`.
4. Go-Test zu `MemberKnown` nach D5. Bei frischem Cache, fehlendem Pseudonym und laufender Pause (`FailRetryAfter`) ist das Ergebnis `(false, nil)`, das ergibt in `POST /api/donors` `422 unknown_member`.
5. Go-Test: Ein Kern-Name mit U+202E oder U+0007 ergibt in `GET /api/core-club` `{"name":null}`, ein gültiger Name wie bisher.
6. Die Kommentare an `useChange` und am Epoch-Fall in `refreshRegister` sind vorhanden. In `settings.tsx` steht `void save.mutateAsync(…)`. `pnpm typecheck` ist grün.
7. Die neuen Linktexte stehen in de und en. Der Ablauf `einrichtung` findet beide Links unter den neuen Namen mit unveränderten Zielen (`/hilfe/spenden-mail`, `/hilfe/e-mail`).
8. Der Leerzustand `/mine` zeigt die Texte nach D1 in de und en, geprüft in `mine.test.tsx`.
9. Die Hinweise am Vereinsnamen folgen D3/D4. Ein vitest prüft: Die Region mit `aria-live="polite"` ist vor der Antwort von `core-club` im DOM, danach steht der Hinweis darin. Der Hinweistext hat `break-words`. Bei D3-Option B erscheint für „TSV e.V.“ gegen „TSV e. V.“ kein Hinweis.
10. `spenden-bestaetigungen.md` (de/en) enthält keine Versionsnummer und keinen Satz zu „Kern“/„Release“ mehr, der Ersatz folgt D2. Der README-Kopf nennt „Stand: S5-iii“. `module.json` steht auf 2026.11.17. `./scripts/check` ist grün.
11. Browserablauf: Die Testperson ohne Spender-Eintrag öffnet `/mine` und sieht h1 „Meine Spenden“ und den Leerzustand, kein „Kein Zugriff“. Es gibt eine Aufnahme „Meine Spenden, leer“ (360 px/Desktop, hell/dunkel, axe ohne Befund).
12. Browserablauf: Nach dem Klick auf „Meine Spenden“ im App-Raster liegt `document.activeElement` nicht im (geschlossenen) Raster-Dialog. Der erste Tab erreicht ein sichtbares Element vor `main`. `./scripts/browsercheck --module spenden` ist grün.

## Sicherheit & Datenschutz
`next` ist nur ein Pfad aus der festen Liste derselben Herkunft. Es gibt keine offene Weiterleitung, keine Ziele unter `/api`, `/vos`, `/login`, `/callback` oder `/logout`. Das Ziel wird nicht geloggt und verfällt mit dem Login (`LoginTTL`). Die Gesamtgrenze verhindert, dass ein langsamer Kern eine Anfrage über `WriteTimeout` hinaus bindet. `decodeClubName` ist Tiefenverteidigung, denn Kern und `PUT /api/settings` lehnen solche Zeichen schon ab. Keine neuen personenbezogenen Daten, Rechte unverändert.

## Bedienung
Alle Texte über i18n (de + en). Es gibt keinen neuen Assistenten. Das Verhalten des Einrichtungs-Assistenten ändert sich nicht, nur der Hinweis nach D4.

## Vorbild
Rücksprung wie „stored location“ bei Devise/hitobito: Das Ziel wird serverseitig gemerkt und nur als relativer Pfad aus einer Liste angenommen.

## Entscheidungen für den Maintainer
- **D1 Leerzustand `/mine`.** (A) `mine.empty` lautet „Für dich sind noch keine Spenden erfasst.“, `emptyNext` lautet „Das ist normal, wenn du dem Verein noch nichts gespendet hast. Fehlt etwas, frag bei der Kasse deines Vereins nach.“ (B) unverändert. **Empfehlung A.**
- **D2 Versionssatz in der Hilfe.** (A) ersetzen durch „Beim Update fragt die Verwaltung, ob die Seite für alle Mitglieder erscheinen darf. Mitglieder ohne Spende sehen dort einen kurzen Hinweis.“ (B) ersatzlos streichen. **Empfehlung A.** Die Version bleibt im README.
- **D3 Abweichungshinweis bei „e.V.“/„e. V.“.** (A) Satz anhängen: „Passt der Name hier zum Freistellungsbescheid, ist nichts zu tun.“ (B) Vergleich ohne Leerzeichen, Punkte und Groß-/Kleinschreibung. (C) A und B. **Empfehlung C:** Reine Schreibweise löst nichts mehr aus, und echte Abweichungen sehen nicht mehr wie eine Aufgabe aus.
- **D4 „Weiter“ speichert.** `setup.club.prefilled` endet mit „Gespeichert wird er mit „Weiter“.“ / „It is saved with “Next”.“ (A) ja, (B) nein, weil der Wortlaut freigegeben ist. **Empfehlung A.**
- **D5 `MemberKnown` in der Pause.** (A) Ist der Cache frisch, antwortet die Funktion auch in der Pause aus dem Cache: fehlt das Pseudonym, kommt 422 `unknown_member`. Das ist gleich wie direkt nach einem gescheiterten Abruf, wo der frische Cache schon heute 422 liefert. (B) 503 lassen und das Warum kommentieren. **Empfehlung A.** Ein frischer Cache ist maßgeblich, und eine Pause von höchstens 3 s ändert daran nichts.

## Nicht in diesem Job
- Erledigt bzw. gestrichen: `waitFetches`/`waitIdle` pollen bewusst. `fakecore` ist ein echter `httptest`-Server, und `testing/synctest` behandelt Netz-I/O nicht als blockierend. Ein Haken nur für Tests im Produktcode wäre schlechter.
- Backlog: „Spenden: Mailstatus beim Kern abfragen (`GET /api/v1/module/mail/{id}`), `not_configured`/fehlgeschlagen im Zähler zeigen – braucht Abfrage im Worker und vermutlich Spalte/Migration.“
- Backlog: „Gemeinsame Switch-Komponente in `web/ui` (Material 3), dann in spenden, web/app und imkerei verwenden.“
- Backlog: „Bezeichnung der Kern-Vereinsdaten angleichen: Kern sagt de ‚Vereinseinstellungen‘/en ‚club settings‘, spenden und beitraege sagen de ‚Vereinsverwaltung‘ – modulübergreifend einheitlich machen.“
- Backlog: „Browserprüfung: Zustand ‚Vereinsname vorbelegt‘ im Einrichtungs-Assistenten aufnehmen – braucht eine leere Modul-Datenbank oder eine feste Reihenfolge der Abläufe in `scripts/browsercheck` (Abläufe teilen sich eine Moduldatenbank je Lauf).“
- Backlog (Untersuchung): „Spenden: Abbruch mitten im Body (`ERR_CONTENT_LENGTH_MISMATCH`, früher `ERR_INCOMPLETE_CHUNKED_ENCODING`) bei `POST /api/receipts/print` unter parallelen Läufen untersuchen.“ Befund am Code: `writeReceipt` setzt die Länge korrekt (`page`+`footer`), es gibt keinen Wrapper, der den Body ändert. Ursache ist also ein Verbindungsabbruch: `WriteTimeout` 30 s ab dem Lesen der Header, ein Neustart des Testmoduls oder ein Abbruch durch den Browser. Beim nächsten Auftreten `duration_ms` in `module.log` prüfen (nahe 30000 bestätigt `WriteTimeout`). Größeres Risiko für `WriteTimeout` ist `POST /api/receipts/runs` mit bis zu 500 Ausstellungen in einer Anfrage. Erst mit Beleg `http.ResponseController.SetWriteDeadline` je Route oder ein Zeitbudget mit `remaining` einführen.

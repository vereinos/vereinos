# Installations-Assistent mit Abschluss „Nächste Schritte“

## Ziel
Wer ein Modul hinzufügt, bekommt heute einen langen Bestätigungsdialog. Danach läuft eine Leiste, und zum Schluss erscheint die Meldung „ist installiert“. Dass die neuen Rollen noch niemand hat und was als Nächstes zu tun ist, sagt die Seite nicht. Danach führt ein Assistent in wenigen Schritten durch Rechte, Rollen und Zusammenfassung. Er zeigt ruhig, wie lange es schon läuft, und endet mit „Nächste Schritte“, die man auf später verschieben kann.

## Umfang
Nur Oberfläche in `web/app`, keine Go-Dateien, keine Migration, keine neuen Rechte und keine neuen Endpunkte. Genutzt werden `getCatalog`, `getModules` (`setup.state`), `installModule`, `getJobs` (`startedAt`), `applyRoleHints`, `principalsOf` und `roleGroups`.
- **Assistent** `components/module-install-wizard.tsx`. Er ersetzt `InstallDialog` in `module-catalog.tsx` und läuft im vorhandenen `Dialog`. Oben steht „Schritt n von m“, beim Schrittwechsel geht der Fokus auf die Schrittüberschrift.
  1. **Was <Name> darf:** Herausgeber und `ThirdPartyWarning`, die `PermissionList` in Alltagssprache, `AddressConsentBox` (falls nötig), Gäste und Buchungsvorschläge. Rollen- und Rechte-Kennungen stehen nur unter „Details ▸“.
  2. **Rollen:** nur bei offenen Rollenvorschlägen (`openRoleHints`), sonst „Schritt n von 2“. Der Schritt beginnt mit dem Satz „Damit jemand mit <Name> arbeiten kann, braucht er eine Rolle.“ und nutzt `RoleHintsSection`.
  3. **Zusammenfassung:** was hinzukommt (Name, gewählte Rollen, ggf. „darf Anschriften lesen“), „Das dauert meist 1–2 Minuten, du kannst die Seite dabei verlassen“ und „Danach: …“ mit den nächsten Schritten. Darunter „Hinzufügen“, dann der Passkey (`withReauth`).
  - „Weiter“ ist gesperrt mit Begründung, solange eine Pflichtangabe fehlt (Anschriften-Häkchen). Die Prüfung `catalog_differs` mit Neuladen bleibt wie heute.
- **Fortschritt** (im Assistenten nach dem Start und in `JobBar`): Name, „seit m:ss“, „meist 1–2 Minuten“ und ein Balken ohne Prozent. Vom Supervisor kommen keine Phasen. Ab einer Stunde zeigt die Anzeige „seit über n Stunde(n)“ (i18n-Plural) statt `sinceHour`. Nach **5 Minuten** (Konstante `JOB_SLOW_MS`) erscheint bei install/update ruhig: „Das dauert länger als üblich. Du musst nichts tun.“, dazu ein Hilfe-Link. „Schließen“ lässt den Vorgang weiterlaufen, die Leiste übernimmt.
- **Neuladen:** Die Rollenwahl liegt heute nur in `rolesAfter` (Ref) und geht beim Neuladen verloren. Neu legt die Seite `{jobId, module, choices}` in `sessionStorage` ab (Schlüssel `vos.modules.install`, nur Modul- und Rollenkennungen, keine personenbezogenen Daten). Die Seite liest den Eintrag nach dem Neuladen und wendet die Rollen nach Erfolg an wie bisher. Endet der Job, wird der Eintrag gelöscht. Den Namen liefert weiter der Katalog.
- **Abschluss** `components/module-install-finish.tsx`. Er erscheint im Assistenten, wenn der noch offen ist, sonst als Abschnitt über den Reitern statt `JobOutcome`, und zwar bei erfolgreichem Install. Die Überschrift „<Name> ist bereit.“ bekommt den Fokus. Darunter steht die Zeile zu den Rollen: „n Rollen sind angelegt – noch hat sie niemand.“ bzw. das Rollenergebnis bei Fehler wie heute. Dann folgen die **Nächsten Schritte** als Liste mit Haken:
  1. „Einstellungen vornehmen“ (nur mit `setup`, vorhandener `SetupNowLink`). Erledigt bei `setup.state === 'done'`.
  2. „Rollen an Personen vergeben“ (nur wenn Rollen übernommen wurden). Der Link führt zu Konten (`ACCOUNTS_PATH`), dazu „Rolle ansehen“ je Rolle (`roleEditPath`). Erledigt, wenn jede übernommene Rolle eine Person (`principalsOf`) oder Gruppe (`roleGroups`) hat. Ohne `core.roles.read` gibt es keinen Haken, nur den Link.
  3. „Öffnen“ (Ingress-Link wie auf der Karte). Erledigt nach Klick.
  - Die Knöpfe heißen **„Später“** und **„Jetzt nicht“**.
- **Merken** `lib/module-next-steps.ts`: `localStorage`, Schlüssel `vos.modules.next.<id>` mit `{state: 'later'|'dismissed', roles: string[], opened: boolean}`, nach dem Muster von `dismissedUpdate`. Der Eintrag gilt nur für diesen Browser, so kommen keine neuen Kern-Daten dazu.
  - „Später“: Die Karte zeigt im bestehenden Hinweis-Vorrang an letzter Stelle „Nächste Schritte (k von m erledigt)“. Ein Klick öffnet den Abschluss erneut, Erledigtes wird live abgehakt. Sind alle Schritte erledigt, wird der Eintrag gelöscht und der Hinweis entfällt.
  - „Jetzt nicht“: Der Eintrag wird `dismissed`, die Karte zeigt nichts. Die Detailseite zeigt die nächsten Schritte, solange nicht alle erledigt sind.
  - Bei einem entfernten Modul löscht die Seite den Eintrag beim nächsten Laden der Liste.
- **Neue Karte:** Sie steht bis zum Neuladen oben in „Installiert“ und ist hervorgehoben (Token-Farbe, `motion-safe`).
- **Fehler:** Der Klartext kommt wie heute aus `JobOutcome`, mit `ServerDetails` zum Aufklappen und neu mit „Nochmal versuchen“. Der Knopf öffnet den Assistenten für dasselbe Modul erneut.
- **Text `modules.backupAllDialog.text`** de/en ohne Datenbanknamen, z. B. „Während seiner Sicherung ist ein Modul kurz nicht erreichbar, je nach Datenmenge bis etwa eine Minute. Angehaltene Module, die sich nur im Betrieb sichern lassen, werden übersprungen; ihre letzten Sicherungen bleiben.“
- Alle Texte unter `modules.wizard.*` und `modules.finish.*` in de und en. Kurzbeschreibungen kommen wie gehabt aus `modules.summary.<id>`.
- Hilfe `docs/hilfe/{de,en}/module.md`: Abschnitte „Modul hinzufügen“ und „Nach dem Hinzufügen“ neu fassen, höchstens 60 Zeilen. browsercheck-Ablauf `web/e2e/flows/core/module-aktionen.spec.ts` um Assistent und Abschluss erweitern, mit Screenshots.

## Nicht im Umfang
- Fortschrittsphasen vom Supervisor, geräteübergreifendes Merken (Kern-Ablage oder Schreibtisch-Karte), Rolle vorgewählt auf der Kontenseite.
- Installieren am Handy: Es bleibt gesperrt (`useDesktopOnly('modules')`), der Katalog bleibt lesbar.
- Update-Dialog, „Alle aktualisieren“, Manifestfeld `summary`.

## Akzeptanzkriterien
1. „Hinzufügen“ öffnet den Assistenten „Schritt 1 von 3“: Rechte → Rollen → Zusammenfassung → Passkey. Ohne offene Rollenvorschläge sind es 2 Schritte. Der Fokus springt auf die Schrittüberschrift. Kennungen erscheinen nur unter „Details“ (vitest).
2. Anschriften-Zustimmung, Fremdanbieter-Warnung, Rollenwahl und Passkey bleiben Pflicht. Ohne Häkchen ist „Weiter“ gesperrt und begründet. `installModule` bekommt dieselben Argumente wie heute. Die bestehenden Install-, Anschriften- und Rollentests (`admin-modules*.test.tsx`) bleiben grün bzw. sind angepasst.
3. Der Fortschritt zeigt „seit m:ss“ und „meist 1–2 Minuten“, ab 60 min „seit über n Stunde(n)“ und ab 5 min den Hinweis „länger als üblich“ mit Hilfe-Link (vitest mit Fake-Timern, tabellengetrieben über 0:05/4:59/5:00/61 min/125 min).
4. Wer die Seite neu lädt, während die Installation läuft, sieht den Katalognamen und die verstrichene Zeit. Nach Erfolg werden die vor dem Neuladen gewählten Rollen angewendet, und der Abschluss erscheint. Der `sessionStorage`-Eintrag wird danach gelöscht (vitest).
5. Der Abschluss nennt die Rollen „noch hat sie niemand“ und die nächsten Schritte: Einstellungen nur mit `setup`, Rollen nur mit übernommenen Rollen, Link zu Konten. Die Überschrift hat den Fokus (vitest für mit/ohne Assistent × mit/ohne Rollen).
6. „Später“ zeigt auf der Karte „Nächste Schritte (k von m erledigt)“, auch nach dem Neuladen. Erledigtes ist abgehakt (Setup `done`, Rolle mit Person oder Gruppe, Öffnen geklickt). Sind alle erledigt, verschwinden Hinweis und Eintrag. „Jetzt nicht“ blendet den Hinweis aus, die Detailseite zeigt die Schritte weiter (vitest).
7. Ein Fehlschlag zeigt Klartext, „Für die Person, die den Server betreut ▸“ und „Nochmal versuchen“, das den Assistenten erneut öffnet. Die neue Karte steht oben und ist hervorgehoben. `modules.backupAllDialog.text` (de/en) enthält weder „SQLite“ noch „PostgreSQL“ (Locale-Test).
8. `./scripts/check` ist grün, `scripts/i18ncheck` ohne fehlende Schlüssel. `./scripts/browsercheck --core` für `core/module-*` ist grün: bei 360 px gesperrt mit Satz, Desktop mit Assistent und Abschluss, hell/dunkel, axe ohne Befund. Die Hilfe hat ≤ 60 Zeilen.

## Sicherheit & Datenschutz
- Keine neuen Rechte. Installieren erfordert weiter `RIGHT_MODULES_MANAGE`, einen Computer und den Passkey, die APIs prüfen selbst. `principalsOf`/`roleGroups` werden nur mit `core.roles.read` abgefragt. Gespeichert werden nur der Wahrheitswert „hat jemand“ und keine Konto-IDs.
- `localStorage` und `sessionStorage` enthalten nur Modul-ID, Rollenkennungen, Zustand und `opened`, keine personenbezogenen Daten. Die Einträge entfallen, sobald die Schritte erledigt sind oder das Modul entfernt ist.
- Anschriften-Zustimmung und Fremdanbieter-Warnung dürfen in keinem Schrittpfad übersprungen werden. Der Passkey wird erst bei „Hinzufügen“ abgefragt.
- Keine festen Farben (`no-fixed-colors.test.ts`), CSP unverändert. Namen und Kurzbeschreibungen werden nur als Text gerendert.

## Bedienung
Assistent mit „Zurück“/„Weiter“. Vor dem Start steht „Abbrechen“ statt „Später“/„Jetzt nicht“, weil noch nichts zu merken ist. Der Abschluss hat „Später“ (Schritte auf der Karte festhalten) und „Jetzt nicht“ (ausblenden). Am Handy bleibt alles lesbar, „Hinzufügen“ ersetzt der Satz „Hinzufügen geht am Computer“. Alle Texte laufen über i18n (de + en), in Alltagssprache ohne „Supervisor“.

## Vorbild
YunoHost: Vor der Installation zeigt es die Rechte und Fragen, danach `POST_INSTALL`-Hinweise mit nächsten Schritten. Home Assistant: Der Config-Flow endet mit „Erfolg“ und direkt nutzbaren Folgeaktionen. Wir übernehmen die Aufteilung in Schritte und den Abschluss mit Handlungsliste.

## Später
- Geräteübergreifende „Nächste Schritte“ als Karte unter „Offene Assistenten“ auf dem Schreibtisch.
- Kontenseite mit vorgewählter Rolle (`?rolle=`) für „Personen zuweisen“.
- Fortschrittsphasen vom Supervisor, falls Rückmeldungen das verlangen.

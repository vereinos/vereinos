# Browserprüfung für Kern-Seiten (echter Kern, Passkey per virtuellem Authenticator)

## Ziel
Die Kern-Oberfläche (`web/app`) wird heute nur mit vitest gegen `fake-server.ts` geprüft. Echte CSP, Auslieferung durch `core/internal/webui`, Anmeldung und Layout bei 360 px prüft niemand automatisch, auch nicht neue Kern-Seiten wie „Meine Daten“ oder „Löschungen“. Danach prüft `./scripts/browsercheck --core` Kern-Seiten mit denselben Prüfungen wie Module (360 px und Desktop, hell und dunkel, CSP, Konsole, axe, Überlauf). Dafür laufen der **unveränderte** `vos-core` und eine echte Anmeldung mit Passkey.

## Umfang
**Entscheidung: echter `vos-core`, kein Testmodus, kein Produktivcode.** Chromium hat über CDP einen virtuellen WebAuthn-Authenticator (`WebAuthn.enable`, `addVirtualAuthenticator`, `getCredentials`/`addCredential`). Damit läuft die echte Passkey-Zeremonie. Ein Admin mit Passkey gilt als Konto mit Faktor (`factorState.restricted()` ist false), TOTP ist also nicht nötig. Auch die erneute Bestätigung für heikle Änderungen läuft über den Passkey. Weil es weder eine Anmeldung ohne Passkey noch einen Build-Tag gibt, kann auch nichts davon in einen Produktivbuild gelangen. Das ist sicherer als jeder Schalter. Der Testkern `vos-testcore` bleibt unverändert und ist weiter für Module zuständig.

1. **Image** `core/cmd/vos-core/Dockerfile.browsercheck`: Es baut `web/app` (Node-Stufe mit denselben gepinnten Images wie `vos-testcore/Dockerfile`) nach `core/internal/webui/static` und `vos-core` mit denselben Flags wie `scripts/release`. Es baut `FROM scratch`, als Benutzer 65532. Das Image ist nur zum Testen da: Ein Test in `packaging/packaging_test.go` hält fest, dass `scripts/release` und `build-deb` es nicht verwenden. Der Image-Tag ist `vereinos-browsercheck/core:<kennung>`. Es gilt dasselbe Kennungsschema wie bisher.
2. **`scripts/browsercheck --core`**: Der Kern-Container läuft im internen Netz (`--internal`), mit `--read-only`, `--cap-drop ALL`, `no-new-privileges`, `/data` als tmpfs, `VOS_ADDR=127.0.0.1:8300` und `VOS_PUBLIC_URL=http://localhost:8300`. Es gibt keinen Supervisor und keinen Docker-Socket. Das Skript wartet auf Bereitschaft (höchstens 60 s, sonst Exit 2 mit `core.log`) und liest den Einmal-Code aus dem Kern-Log. Der Runner bekommt ihn als `VOS_E2E_SETUP_CODE`, in `core.log` im Ausgabeordner wird er geschwärzt. Der Runner läuft wie bisher im Netz-Namensraum des Kerns. `--core` und `--module` schließen sich aus, `--flow core/<ablauf>` ist erlaubt. Ohne `--core` bleibt alles wie heute. Annahme: Ohne Supervisor startet der Kern mit leerer Modulliste. Fehlt etwas, kommt es per Konfiguration oder Umgebung, nicht per Codeänderung.
3. **Einrichtung** (`web/e2e/flows/core/setup.ts`, Playwright-Projekt `core-setup`, Abhängigkeit aller Kern-Projekte): Es legt den virtuellen Authenticator an, führt die echte Einrichtung durch (Einmal-Code, Admin „Erika Vorstand“, Passkey) und legt dann über die HTTP-API des Kerns mit der Admin-Sitzung Testdaten an:
   - drei erfundene Mitglieder;
   - eine Rolle neben admin;
   - einen offenen Löschantrag für ein Mitglied.

   Die Sitzung (storageState) und der Passkey (aus `getCredentials`, nur in `/tmp` des Runners) gehen an alle Abläufe. Braucht „Meine Daten“ ein mit dem Konto verknüpftes Mitglied, verknüpft die Einrichtung den Admin über die API. Abläufe ändern keine gemeinsamen Daten, die andere lesen, und melden die gemeinsame Sitzung nicht ab.
4. **Helfer** `web/e2e/src/core.ts`: Authenticator anlegen, Passkey einspielen, API-Aufrufe mit Sitzung. `playwright.config.ts` bekommt im Modus `core` die Projekte `core-setup` und die vier Darstellungen mit `baseURL` `http://localhost:8300`. `env.ts`, `report.ts` und `allow.ts` werden für den Modus `core` erweitert (Bericht: „Browserprüfung core“).
5. **Erste Abläufe** in `web/e2e/flows/core/`, jeder mit `check.ts` (CSP, Konsole, axe, Überlauf) auf jeder besuchten Seite:
   - `anmelden`: neuer Kontext, Passkey einspielen, Anmeldeseite, Anmelden mit Passkey, Startseite, Abmelden (eigene Sitzung);
   - `schreibtisch`: Startseite `/` mit Kacheln und Leiste;
   - `mitglieder`: `/verwaltung/mitglieder`, Liste mit den drei Testmitgliedern, Mitgliedsseite öffnen, Felder sichtbar, zurück;
   - `meine-daten`: `/konto/meine-daten`, Seite und Export-Aktion sichtbar;
   - `loeschungen`: `/verwaltung/loeschungen` mit dem offenen Antrag;
   - `rollen`: `/verwaltung/rollen`, Rollen admin und Testrolle, Rechte einer Rolle ansehen.
6. **Doku** `docs/browserpruefung.md`: Abschnitt „Kern-Seiten“ mit Aufbau, Aufruf `--core`, Testdaten und der Begründung „virtueller Authenticator statt Testmodus“. „Warum nicht der echte Kern?“ und „Was nicht geprüft wird“ werden angepasst. Die Zeile in `CLAUDE.md` unter Befehle wird ergänzt.

## Nicht im Umfang
- Änderungen an `core/internal/*` oder `core/cmd/vos-core/*.go`. Ein Testmodus, Build-Tags und ein eigenes Testbinary des Kerns.
- Module hinter dem echten Kern (Supervisor, Docker-Socket) und die Modul-Leiste mit Kern-Sitzung.
- TOTP, Wiederherstellung, Einladung und externer OIDC-Anbieter als Abläufe.
- Eine Prüfseite für das Verarbeitungsverzeichnis (Job dsgvo-verzeichnis-0027). Sie kommt später auf dieser Infrastruktur.
- Ein gemeinsamer Lauf von Modul und Kern in einem Aufruf.

## Akzeptanzkriterien
1. `./scripts/browsercheck --core` endet mit Exit 0 und hat Ergebnisse für alle sechs Abläufe × vier Darstellungen. Screenshots liegen in `.cache/browsercheck/<zeit>/`.
2. `./scripts/browsercheck --core --flow core/mitglieder` läuft nur Einrichtung und diesen Ablauf.
3. Eine absichtlich eingebaute Inline-Style-Verletzung oder ein `console.error` auf einer Kern-Seite (lokal, nicht committet) führt zu Exit 1 mit Befund `csp` bzw. `console`. Der Ablauf ist in der Doku beschrieben.
4. Kern nicht bereit, Einmal-Code nicht im Log oder Bau gescheitert: Exit 2 mit klarer Meldung und `core.log`. Danach ist `docker ps` leer, und das Netz ist entfernt.
5. `git diff main -- core/internal core/cmd/vos-core/*.go` ist leer.
6. `packaging/packaging_test.go` schlägt fehl, wenn `scripts/release` oder `packaging/build-deb` `Dockerfile.browsercheck` verwenden.
7. Im Ausgabeordner (Logs, Bericht, Trace) steht weder der Einmal-Code noch der private Schlüssel des Passkeys. Ein Test in `report.test.ts` bzw. ein Skript-Test prüft die Schwärzung.
8. `./scripts/browsercheck` ohne `--core` verhält sich unverändert (Imkerei, Selbsttest, sdk/nav).
9. `./scripts/check` ist grün (Typen, vitest von `web/e2e`, Go-Tests).

## Sicherheit & Datenschutz
- Kein neuer Anmeldeweg: Der Produktivkern wird nicht verändert. Der virtuelle Authenticator existiert nur im Chromium des Runners.
- Der Kern läuft auf `127.0.0.1` in einem internen Docker-Netz ohne Weg nach draußen. Das Image ist kein Release-Bestandteil (AK 6).
- Testdaten sind erfunden und liegen auf tmpfs. Mit dem Container ist alles weg, Löschfrist also „Ende des Laufs“. Einmal-Code und Passkey-Schlüssel stehen in keinem Artefakt (AK 7).
- Modulgrenzen bleiben unberührt. Die Einrichtung nutzt nur die öffentliche HTTP-API des Kerns, wie die Oberfläche.

## Vorbild
Home Assistant und YunoHost testen ihre Oberfläche gegen einen echten, frisch eingerichteten Server statt gegen Mocks. Von Home Assistant übernehmen wir die Onboarding-Einrichtung als erster Testschritt. Die WebAuthn-Tests von Chromium und Playwright benutzen den virtuellen CDP-Authenticator.

## Später
- Prüfseite Verarbeitungsverzeichnis (nach dsgvo-verzeichnis-0027).
- Weitere Abläufe: Mitglied anlegen und bearbeiten, Konten, Postfach, Kalender, Benachrichtigungen, Verein und E-Mail, Module, Sicherheit (TOTP einrichten), Einladung mit zweiter Person (Mitglied ohne Admin-Rechte).
- Modul- und Kern-Prüfung in einem Aufruf. Selbsttest gegen den echten Kern.
- Module hinter dem echten Kern mit Supervisor.

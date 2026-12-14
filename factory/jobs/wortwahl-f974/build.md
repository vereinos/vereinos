# Build wortwahl-f974

## Runde 1
Status: FERTIG
Commits: 56499f680 Use Funktion and Zugang in texts the core generates
Geändert:
- `core/internal/i18n/locales/de.json` – Einladungsmail („deinen Zugang zu {{club}}/VereinOS einrichten“), Auskunftsbericht (`sections.core`, `noAccount`, `sections.scoped_roles`, `count.scoped_roles`), TOM „Funktionen und Rechte“, Push zum Gast-Passkey „unter Mein Zugang → Meine Helfer“ (Menü gegengeprüft: `auth.account.title` = „Mein Zugang“, darunter `helpers.menu` = „Meine Helfer“).
- `core/internal/i18n/locales/en.json` – nur wo eine Regel greift: 3 × „tell the administrators of your club“ → „tell the administration of your club“ (wie de „Administration deines Vereins“); `ingress.page.no_module.admin` (Betreiber) bleibt als Ausnahme.
- `core/internal/records/records.go` – nur `De`: Konto/Kontos/Konten → Zugang/Zugangs/Zugänge (mit Artikeln: „der Zugang“, „seinen Zugang“, „Mitgliedern und Zugängen“ …), Rolle(n) → Funktion(en), Kontokennung → Zugangskennung, Kontosprache → Sprache des Zugangs, Konto-ID → Zugangs-ID, Gastkonto/-konten → Gastzugang/-zugänge (wie web/app), Rollenzuordnungen → Funktionszuordnungen, Rollenverzeichnis → Funktionsverzeichnis, Berechtigungsnamen wie in web/app („Funktionen und ihre Vergabe sehen“, „Funktionen lesen“). Wo das Konto *handelt* (Wahl ändern, „Später“ wählen, Schreibtisch anordnen, Abo-Link widerrufen, KI-Anwendung verbinden, Modul öffnen), steht „die Person“; Frist („längstens/sofort mit dem Zugang“) bleibt am Zugang. „Vorstand“ beim Postfach und „Vorstandsmitglieder (§ 26 BGB)“ bleiben.
- `core/internal/records/records.go` En, eine Stelle (`helpers.recipients`): „the built-in role admin … an admin as host“ → „the built-in administration role … a person with administration as host“ (Begründung unten).
- `core/internal/vocabulary/` (neu) – gemeinsame Regeln (Muster wie `docs/hilfe/vocabulary_test.go`, „rolle“ ohne „Kontrolle“) und Prüffunktion `Problems` mit Ausnahmen je Schlüssel (auch `prefix.*`), Ausnahme ohne Grund und veraltete Ausnahme sind Fehler; Tabellentest der Prüffunktion.
- `core/internal/i18n/vocabulary_test.go` (neu) – prüft alle Texte aus `locales/de.json` und `en.json`; Ausnahmen: `dataexport.contactText`, `dataexport.sstatus.error`, `ropa.representation` (de+en, echter Vorstand), `ingress.page.no_module.admin` (en, Betreiber des Servers).
- `core/internal/records/vocabulary_test.go` (neu) – läuft per Reflection über alle `Text` von `records.Core` und der optionalen Mitgliedsfelder, Schlüssel `records.<id>.<json-feld>`; Ausnahmen nur `inbox_deliveries.recipients`, `inbox_consents.data_categories`, `inbox_consents.recipients`, `controller.data_subjects`; Test des Reflection-Durchlaufs.
- `web/topbar/src/locales/de.json`, `web/topbar/src/topbar.test.ts` – „Zugang und Sicherheit“.
- `web/app/src/vocabulary.test.ts` – läuft zusätzlich über `web/topbar/src/locales/{de,en}.json` (eigene Mindestzahl 20, ohne Ausnahmen; `> 1000` nur für web/app).
- `core/cmd/vos-core/recover.go` – `guestHint`: „(Mein Zugang → Meine Helfer → Neuen Link senden)“.
- Goldene Dateien neu erzeugt (`-update`): invitemail (de, de-noclub), dataexport (full-de, noaccount-de), ropa (de .json/.md, empty-de, fields-de, en .json), ingress (unreachable, upgrade: en-Text), oidc (invalid_client, invalid_redirect_uri: en-Text); Tests mit festen Texten: `sections_test.go`, `export_test.go`, `dataexport_wiring_test.go`.

Prüfungen:

| Prüfung | Ergebnis |
| --- | --- |
| `./scripts/check` | grün („all checks passed“) |
| Gegenprobe Go-Vokabeltest: „dein Konto und die Rolle“ testweise in `mail.invite.introNoClub` | rot mit `konto (Konto)` und `rolle (Rolle)`, danach zurückgesetzt |
| `browsercheck --core --flow core/meine-daten` | 4/4 grün |
| `browsercheck --core --flow core/verarbeitungsverzeichnis` | 4/4 grün |
| `browsercheck --core --flow core/gaeste` | 4/4 grün |
| `browsercheck --flow sdk/nav` (obere Leiste) | 4/4 grün |
| `git diff --stat main` unter `modules/`, `web/{finanzen,spenden,chat,beitraege,imkerei}` | leer |

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Abweichung von „En bleibt“ in records.go an genau einer Stelle: Der neue Records-Vokabeltest prüft wie verlangt alle `Text{De,En}` mit denselben Regeln; „role admin“/„an admin“ in `helpers.recipients` ist die Rechtevergabe, keine Ausnahme mit echtem Grund. Statt einer Scheinausnahme habe ich den Satz angeglichen (Inhalt unverändert). Die en-Ausnahmen „board“ beim Postfach/§ 26 sind echte Vorstände.
- Records: bitte die Umformulierungen „das Konto“ → „die Person“ (nur bei Handlungen) auf Aussagegleichheit prüfen; Fristen und Empfänger sind unverändert. `denen es zugestimmt hat` → `denen er zugestimmt hat` (Bezug Zugang).
- Die Regeln liegen jetzt in `core/internal/vocabulary`; `docs/hilfe` kann das Paket nicht importieren (`internal` unter `core/`) und behält seine Kopie, web/app ebenso (TypeScript).
- `sdk/topbar.md`, `README.md`, `docs/*.md` nennen noch „Konto und Sicherheit“ bzw. alte Wörter – laut Spec Entwicklerdoku, bewusst gelassen.

Status: FERTIG

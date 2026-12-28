# Kommandozeile `vos`

Mit `vos` pflegt die Administration Mitglieder und Rollen auch im Terminal, gleichwertig zur Oberfläche. `vos` nutzt dieselbe HTTP-API des Kerns wie die Oberfläche (siehe [Architektur](architektur.md), Abschnitt 3); die Rechte prüft allein der Kern. Die CLI braucht nur die Go-Standardbibliothek und nutzt aus dem Kern nur die Pakete `version`, `manifest` und `stand` (Format und Vergleich der [Stand-Datei](stand.md)); alle drei importieren keine weiteren Kern-Pakete.

Module installieren und starten gehört nicht zu `vos`, sondern zum eigenen Programm `vos-supervisor`, dem einzigen mit Zugriff auf Docker: siehe [Supervisor](supervisor.md). Im Web-Terminal heißt `vos` auch `vos-supervisor` und zeigt dort Module und Backups an (siehe [unten](#vos-supervisor-im-web-terminal)).

## Adresse

`vos` spricht mit dem Kern unter `--url` oder der Umgebungsvariable `VOS_URL`, sonst unter `http://127.0.0.1:8300`. Erlaubt sind `https://host[:port]` und `http://` nur für Loopback-Adressen (`127.0.0.1`, `::1`, `localhost`): Sonst würde das Sitzungstoken unverschlüsselt übertragen; `vos` bricht dann mit Exit-Code 2 ab. Eine Anfrage wartet höchstens 30 Sekunden.

## Anmelden

Anmelden geht weiterhin nur mit Passkey, im Browser. Daraus entsteht der Code für die CLI:

1. Im Browser unter *Einstellungen → Konto → Sicherheit → Kommandozeile* auf **Anmeldecode erzeugen** klicken. Liegt die letzte Bestätigung mehr als 10 Minuten zurück, fragt die Seite erst nach Passkey oder Code aus der Authenticator-App.
2. Den angezeigten Code kopieren. Er gilt 5 Minuten und einmal; ein neuer Code ersetzt den alten. Die Seite zeigt ihn nur jetzt. Der Code endet mit der Browser-Sitzung, die ihn erzeugt hat: Nach Abmelden, „Überall abmelden“ oder Beenden dieser Sitzung ist er wertlos.
3. `vos login` ausführen und den Code einfügen. `vos` liest ihn von stdin, nicht als Argument, damit er nicht in der Shell-Historie landet. Das Terminal zeigt den Code beim Einfügen an (kein verdecktes Eingabefeld, um ohne zusätzliche Abhängigkeit auszukommen); im Zweifel danach den Bildschirm leeren:

   ```sh
   vos login --url https://verein.example
   ```

Danach hat die CLI eine eigene Sitzung (endet 2 Stunden nach dem letzten Befehl, höchstens 12 Stunden nach der Anmeldung; „Auf diesem Gerät angemeldet bleiben“ gilt nur für die Anmeldung im Browser). Pro Gerät gibt es eine CLI-Sitzung: `vos login` ersetzt eine gespeicherte Sitzung, auch eine für eine andere Adresse, ohne Rückfrage (die alte Sitzung endet im Kern dann nach ihrer Frist oder über *Sicherheit → Geräte*). `vos` speichert `{url, token, expires_at}` in `<Konfigurationsordner>/vereinos/session.json` (Linux `~/.config`, macOS `~/Library/Application Support`, Windows `%AppData%`), Datei mit Rechten `0600`, Ordner `0700`. Spätere Befehle senden das Token als `Authorization: Bearer …` und nur an die Adresse, zu der die Sitzung gehört.

`vos logout` beendet die Sitzung im Kern und löscht die Datei, die Datei auch dann, wenn der Kern nicht erreichbar ist (die Sitzung endet dort dann spätestens nach ihrer Frist).

## Bestätigung

Rollen vergeben und entziehen, ein Mitglied auf Antrag löschen, jeder Export (`vos export`), jeder Import (`vos import members`) und jede Rundmail (`vos mail broadcast --yes`) verlangt wie in der Oberfläche eine Bestätigung aus den letzten 10 Minuten. Die CLI-Sitzung übernimmt den Zeitpunkt der Bestätigung im Browser, der den Code erzeugt hat; das Fenster läuft also nie länger als dort.

Antwortet der Kern mit `403 reauth_required`, fragt `vos` nach einem Code aus der Authenticator-App, bestätigt damit die Sitzung (`POST /api/v1/auth/reauth/totp`, gleiche Sperre nach 5 Fehlversuchen wie im Browser) und wiederholt den Befehl genau einmal. Der Code ist beim Tippen sichtbar; er gilt nur 30 Sekunden und kein zweites Mal. Ist der Code falsch, ändert sich nichts. Konten ohne Authenticator-App erzeugen im Browser einen neuen Anmeldecode und führen `vos login` erneut aus; dieser Code trägt die frische Bestätigung aus dem Browser. Kommt der Text einer Rundmail über stdin (`--text-file -`), kann `vos` dort keinen Code mehr lesen; dann sagt es das, und man nimmt eine Datei oder meldet sich frisch an.

## Befehle

| Befehl | Wirkung |
| --- | --- |
| `vos account language [<code>\|--clear] [--json]` | zeigt die Sprache des eigenen Kontos mit Code und Namen in der Sprache selbst (`fr (Français)`, `none` ohne Wahl; mit `--json` die Antwort des Kerns), setzt sie (`vos account language fr`) oder entfernt die Wahl (`--clear`), dann gilt wieder die Browser-Sprache. Ein Code außerhalb der festen Liste (`de`, `en`, `zh-Hans` usw.) endet mit Exit-Code 2 und der Liste, ohne den Kern aufzurufen. Persönliche Einstellung wie im Browser: kein Recht, keine frische Bestätigung (`GET`/`PUT /api/v1/me/language`) |
| `vos members list [--status active\|left\|all] [--json]` | alle Mitglieder (blättert in Seiten zu 500); Tabelle mit ID, Nachname, Vorname, Eintritt, Status, Austritt |
| `vos members add --given-name … --family-name … --joined-on JJJJ-MM-TT [--department <id> [--fee-type <id>]]` | legt ein Mitglied an und gibt seine ID aus. Mit `--department` entsteht in derselben Transaktion eine Zugehörigkeit zu dieser [Abteilung](abteilungen.md) ab dem Eintritt, mit `--fee-type` mit dieser Beitragsart der Abteilung (`--fee-type` ohne `--department` endet mit Exit-Code 2). Mit einer [Rolle mit Geltungsbereich](rollen.md#schreiben-mit-geltungsbereich) ist `--department` Pflicht; fehlt es, sagt `vos` das und verweist auf `vos departments list` |
| `vos members leave <id> --on JJJJ-MM-TT` | trägt den Austritt ein |
| `vos members erase <id> --yes` | löscht ein Mitglied sofort auf Antrag, mit Konto und dessen Daten in den Modulen ([Löschen auf Antrag](mitglieder.md#löschen-auf-antrag)); gibt „erasure queued“ aus. Ohne `--yes` nennt der Befehl, was gelöscht wird, und endet mit Exit-Code 2, ohne den Kern aufzurufen. Recht `core.privacy.manage`; `409 self` für das eigene Mitglied |
| `vos roles list [--json]` | Rollen mit ihren Rechten; darunter getrennt die [Zuweisungen mit Geltungsbereich](rollen.md#rollen-mit-geltungsbereich) (Rolle, Konto, Abteilung; nicht in `--json`) |
| `vos roles rights` | Rechtekatalog |
| `vos roles assign <rolle> <principal> [--department <id>]` | vergibt eine Rolle an ein Konto; mit `--department` nur für diese Abteilung samt Unterabteilungen |
| `vos roles unassign <rolle> <principal> [--department <id>]` | entzieht sie (mit `--department` die Zuweisung mit Geltungsbereich) |
| `vos groups list [--json]` | alle [Gruppen](hilfe/de/gruppen.md); Tabelle mit Schlüssel, Name, Art (`manual`, `rule`) und Zahl der Mitglieder heute. Recht `core.groups.read` |
| `vos groups members <schlüssel\|id> [--json]` | Mitglieder einer Gruppe heute; Tabelle mit Nachname, Vorname und Herkunft (`manual` von Hand, `rule` aus Regel). Den Schlüssel löst `vos` über `GET /api/v1/groups` auf; ein unbekannter endet mit Exit-Code 2, ohne ihn zu wiederholen. Recht `core.groups.read` |
| `vos departments list [--json]` | [Abteilungen](abteilungen.md) aus `GET /api/v1/departments`; Tabelle mit Kennung, Pfad („Fußball / Jugend“) und Zahl der Mitglieder heute; `-` heißt, der Kern zählt die Abteilung für dieses Konto nicht (mit Geltungsbereich: Abteilungen außerhalb). Recht `core.members.read` oder `core.departments.write`; mit einer [Rolle mit Geltungsbereich](rollen.md#rollen-mit-geltungsbereich) nur die Abteilungen des Bereichs, deren Pfad dann bei der obersten Abteilung des Bereichs beginnt. `--json` gibt die Liste des Kerns unverändert aus |
| `vos mail broadcast (--department <id> \| --group <id\|name> \| --club) --subject <betreff> --text-file <datei\|-> [--lang de\|en] [--mandatory [--basis <grundlage>]] [--dry-run] [--yes]` | schreibt eine [Rundmail](e-mail.md#rundmail) wie *Verwaltung → Rundmail*. Prüft zuerst lokal (genau ein Ziel, `--club` nur mit `--mandatory`, `--basis` nur mit `--mandatory`, Text nicht leer, höchstens 1 MiB; sonst Exit-Code 2 ohne Aufruf), dann `GET …/broadcasts/targets`: Ist das Postfach nicht bereit, Exit-Code 1 mit Hinweis auf die Einrichtung. Abteilung über die ID, Gruppe über die ID oder den genauen Namen; unbekannt oder mehrdeutig ist Exit-Code 2 mit den passenden Kandidaten (ohne das Eingegebene zu wiederholen). Dann `POST …/preview`; die Zahlen stehen auf stderr (Empfänger, ohne Adresse, abbestellt mit „they do not get it“, bei Pflichtmitteilung „they get it anyway“). `--dry-run` endet danach mit 0, ohne `--yes` endet der Befehl mit Exit-Code 2 („add --yes to send“). Mit `--yes` geht `POST …/broadcasts` mit [Bestätigung](#bestätigung) raus, auf stdout steht die `id` des Laufs. Der Text kommt aus einer Datei oder von stdin, nie aus einem Argument; der Betreff steht in der Shell-Historie, also keine Personendaten hinein. `--lang` (Sprache des Fußes) ist `de`, wenn nichts angegeben ist. Eigene Meldungen für `not_configured`, `password_missing`, `no_recipients`, `rate_limited` (mit der Zahl aus `fields.max`), `403` mit `core.mail.mandatory` und `400` bei `basis`, `subject`, `text`; keine Meldung wiederholt Betreff oder Text. `vos` speichert, cacht und loggt weder Betreff noch Text noch Zahlen. Recht `core.mail.broadcast` (für eine Pflichtmitteilung wie im Browser) |
| `vos mail broadcasts [--json]` | die Läufe als Tabelle: ID, Start, Ziel (`all members` für den ganzen Verein), Status, gesendet/fehlgeschlagen/Empfänger, Kennzeichen `mandatory` und `paused`; mit `--json` die Antwort des Kerns unverändert. Nie Betreff oder Text |
| `vos mail cancel\|pause\|resume <id>` | bricht einen Lauf ab, hält ihn an oder setzt ihn fort ([Anhalten und Fortsetzen](e-mail.md#anhalten)); ein beendeter Lauf (`409 finished`) ergibt Exit-Code 1 mit eigener Meldung |
| `vos stand show [--out <datei>]` | holt den [Stand](stand.md) des Kerns (Versionen, Module, Konfiguration, Rollen, Abteilungen und Gruppen; ohne Geheimnisse und personenbezogene Daten), Rechte `core.system.read`, `core.roles.read` und `core.groups.read`; ohne `--out` nach stdout, `--out` legt die Datei mit `0600` neu an und überschreibt nie. Erreicht der Kern den Supervisor nicht, gibt es keinen Stand (Exit-Code 1). Bei `403` nennt die Meldung die fehlenden Rechte aus der Antwort des Kerns |
| `vos stand diff <a.json> <b.json>` | vergleicht zwei Stand-Dateien offline, ohne Anmeldung und ohne `--url`: eine Zeile je Unterschied (`~ pfad: alt -> neu`, `- pfad: wert` nur in a, `+ pfad: wert` nur in b). Exit-Code wie `diff`: `0` gleich, `1` verschieden, `2` falscher Aufruf oder ungültige Datei |
| `vos stand plan [--with-departments] <ziel.json> <ist.json>` | plant offline wie `diff` den [Transport](stand.md#transport-planen) von Test (Ziel) nach Produktion (Ist): nummerierte Schritte `backup`, `core_update`, `module_update`, `module_install`, `verify` mit den passenden Befehlen, dann `blocked:`- und `note:`-Zeilen. Exit-Code `0` nichts zu tun, `1` Plan mit Schritten, `2` falscher Aufruf oder ungültige Datei, `3` Hindernisse (dann ohne Schritte); dazu Gruppen und Bindungen Rolle → Gruppe, mit `--with-departments` auch Abteilungen und Beitragsarten ([Vereinsstruktur im Plan](stand.md#vereinsstruktur-im-plan)) |
| `vos stand apply [--with-departments] <ziel.json>` | [wendet einen Transport an](stand.md#transport-anwenden): zeigt den Plan, den der Kern vom eigenen Stand zum Ziel rechnet, und gibt dessen Rollen-Schritte und Modul-Updates frei; im Web-Terminal mit Bestätigung im Browser daneben. Die Rollen passt der Kern zuerst an, alle oder keine. Der Supervisor sichert alle Module und aktualisiert dann eines nach dem anderen; `vos` gibt eine Zeile je Schritt aus und prüft danach, ob der Plan leer ist. Recht `core.transport.apply`. Exit-Code `0` erledigt und bestätigt oder nichts zu tun, `1` fehlgeschlagen oder Stand inzwischen geändert, `2` falscher Aufruf oder ungültige Datei, `3` abgelehnt (Hindernis, neues Modul oder unbekanntes Recht; die Ausgabe nennt den nächsten Schritt), `130` Strg-C (der Auftrag läuft weiter). Braucht der Plan ein **Kern-Update**, fragt `vos` nach und löst es aus ([Kern-Update](stand.md#kern-update), nur mit frischer Sitzung, nicht im Web-Terminal); dann `0` aktualisiert, `1` Rückweg (oder auch der Rückweg gescheitert), `2` abgelehnt, nichts geändert, `3` nicht ausgelöst; `--log` gibt danach das Protokoll von `vos-upgrade` aus; Struktur-Schritte zeigt es mit ihrer Reichweite („affects N people“), bestätigen kann es sie noch nicht (`confirmation_required`, [Vereinsstruktur anwenden](stand.md#vereinsstruktur-anwenden)) |
| `vos stand core-update status [--log]` | zeigt das letzte [Kern-Update](stand.md#kern-update): Phase oder Ergebnis mit Code und Hinweis zu Löschungen, mit `--log` das Protokoll von `vos-upgrade`. Recht `core.transport.apply` |
| `vos export members\|roles\|role-assignments\|departments\|department-memberships\|groups\|group-members\|calendar\|<modul>.<art> [--format xlsx\|csv\|json\|vcard\|ics] [--columns a,b] [--status active\|left\|all] [--sep ','\|';'\|tab] [--lang de\|en] [--out <datei>]` | lädt dieselbe Datei wie der [Export](export.md#kommandozeile-vos-export) im Browser: Standard CSV mit der Vorauswahl an Spalten, `--lang de` gibt der Mitgliederliste deutsche Überschriften (CSV, XLSX), ohne `--out` nach stdout (XLSX nur mit `--out`); `--out` legt die Datei mit `0600` neu an, überschreibt nie und löscht sie, wenn der Download abbricht; die Arten kommen aus `GET /api/v1/club-export/kinds`, also auch die der Module wie `imkerei.hives`; eine unbekannte Art und eine ohne Recht bekommen bewusst dieselbe Meldung „unknown kind … or not allowed“ mit den erlaubten Arten (so verrät die CLI nicht, welche Arten es sonst gibt) – fehlt die gesuchte Art in der Liste, ist es also ein Tippfehler oder ein fehlendes Recht |
| `vos import members --file <datei> [--sep ','\|';'\|tab] [--sheet N] [--map feld=Spalte]… [--enable FELD]… [--joined-on DATUM] [--fill-postal] [--fill-phone] [--row-date ZEILE=DATUM]… [--distinct ZEILE]… [--omit ZEILE]… [--confirm-names N] [--dry-run]` | importiert eine Mitgliederliste (CSV, XLSX oder ODS; aus XLSX und ODS das Tabellenblatt N ab 1, ohne `--sheet` das erste; bei mehreren Blättern nennt die Vorschau „Sheet N of M“, nie Blattnamen) wie der [Import-Assistent](import.md#kommandozeile-vos-import-members): zeigt auf stderr Zuordnung, Zusammenfassung, geänderte Felder je Zeile und Fehler (Zeile, Feld, Code, nie Zellinhalte) und importiert nur ohne Fehler; Zeilen mit der ID eines Mitglieds ändern es; `--enable`, `--joined-on`, `--fill-postal`, `--fill-phone`, `--row-date`, `--distinct` und `--omit` beantworten die [Rückfragen](import.md#rückfragen); `--confirm-names N` [bestätigt](import.md#bestätigung-bekannter-namen), dass N neue Mitglieder entstehen, deren Namen schon in der Mitgliederliste stehen; `--dry-run` endet nach der Vorschau |

Optionen dürfen auch nach den Argumenten stehen. Mitgliederdaten gibt `vos` nur auf stdout oder in die Datei von `vos export --out` aus; es speichert und cacht nichts davon und schreibt nichts in ein Log.

## Fehler und Exit-Codes

`0` Erfolg, `1` Fehler vom Kern oder Netz, `2` falscher Aufruf (`vos stand diff`: `1` heißt „verschieden“; `vos stand plan`: `1` heißt „Plan mit Schritten“, `3` „Hindernisse“; `vos stand apply`: `3` „abgelehnt“, `130` Strg-C, siehe oben). `vos version` (oder `--version`) zeigt die Version, `vos help` (oder `-h`, `--help`) die Hilfe auf stdout mit Exit-Code 0; ohne Argumente oder bei einem unbekannten Befehl erscheint die Hilfe auf stderr mit Exit-Code 2 (ein unbekannter Befehl endet auch bei `vos-core` und `vos-supervisor` so). Fehler des Kerns erscheinen als Meldung, etwa `401` als „not signed in, run vos login“, `403` als „not allowed: this needs the right core.roles.read; ask an administrator“ mit den fehlenden Rechten aus der Antwort (bei mehreren „one of the rights … or …“ oder „the rights … and …“, siehe [Antwort bei fehlendem Recht](rollen.md#antwort-bei-fehlendem-recht); ohne genannte Rechte, also bei den Regeln gegen Rechteausweitung, eine allgemeine Meldung oder die des Befehls wie bei `vos members leave`), `409 last_admin` (die letzte Administration bliebe ohne Rolle oder träte aus, siehe [Immer ein Admin](rollen.md#immer-ein-admin)), `400` mit den betroffenen Feldern und ihren Codes, `429` mit der Wartezeit aus `Retry-After`. Die Texte der CLI sind englisch.

## API

- `POST /api/v1/auth/cli/code` `{}`: braucht eine Sitzung (`401`) mit frischer Bestätigung (`403 reauth_required`); Antwort `201 {"code", "expires_at"}`. Der Code (32 Byte Zufall, base64url) liegt nur als SHA-256 im Arbeitsspeicher des Kerns; Prüfprotokoll `auth.cli_code_issued`.
- `POST /api/v1/auth/cli/login` `{"code"}`: Antwort `200 {"token", "expires_at", "account": {"id", "display_name"}}` ohne Cookie. Ein falscher, abgelaufener, benutzter oder ersetzter Code, ein Code, dessen ausstellende Sitzung beendet ist, und ein gesperrtes Konto ergeben `401 invalid_token`. Prüfprotokoll `auth.login` mit `via=cli_code`, Fehlschläge `auth.login_failed` mit `reason=cli_code` bzw. `account_disabled`, je Grund und Minute zusammengefasst: der erste sofort mit `count=1`, die weiteren nach Ablauf der Minute als ein Sammeleintrag mit `count` und `minute`. Es gilt das Rate-Limit aller Anmeldeanfragen.
- Jede Anfrage an den Kern darf statt des Cookies `Authorization: Bearer <token>` senden. Ist der Header da, gilt nur er. Die Prüfung des `Origin` bleibt davor; Browser senden den Header nicht von selbst.

## `vos-supervisor` im Web-Terminal

Im [Web-Terminal](supervisor.md#terminal) liegt `/usr/bin/vos-supervisor` als Symlink auf `vos`. Unter diesem Namen bietet `vos` eine feste Liste von Befehlen an. Sie gehen mit derselben Sitzung und Adresse wie `vos` an den Kern, mit den Rechten des Kontos (lesen: `core.system.read` oder `core.modules.manage`; ändern: `core.modules.manage`), und nie direkt an den Supervisor:

| Befehl | Wirkung |
| --- | --- |
| `vos-supervisor list [--json]` | die Module mit Version und Zustand (`GET /api/v1/modules`); läuft der Kern ohne Supervisor oder erreicht ihn nicht (`supervisor: off\|unavailable`), steht ein Hinweis auf stderr; ist kein Modul installiert, steht nach der Kopfzeile „no modules installed.“ auf stderr (nicht mit `--json`) |
| `vos-supervisor status <id> [--json]` | ein Modul: Name, Version, Zustand, installiert seit, URL, Anmeldung, Störung, Speicher und CPU; ein unbekanntes Modul ergibt Exit-Code 1; läuft der Kern ohne Supervisor oder erreicht ihn nicht (`supervisor: off\|unavailable`), steht wie bei `list` ein Hinweis auf stderr |
| `vos-supervisor backup list [<id>] [--json]` | die Modul-Backups, neueste zuerst, mit Datei, Größe und Zeit in UTC (`GET /api/v1/modules/backups`) |
| `vos-supervisor start <id>` | ein angehaltenes Modul starten |
| `vos-supervisor stop <id>` | ein Modul bis `start` anhalten |
| `vos-supervisor backup create <id>` | ein Modul sichern, mit den Standardwerten des Servers |
| `vos-supervisor backup create --all` | alle Module mit eigener Datenbank sichern |
| `vos-supervisor help` | Hilfe (auch `-h`, `--help`) |

`start`, `stop` und `backup create` bestätigt die Person im Browser neben dem Terminal, jede Aktion einzeln und mit frischem zweitem Faktor. Der Befehl schreibt „Please confirm in the browser next to the terminal (until HH:MM UTC) …“, wartet auf die Bestätigung (höchstens 2 Minuten) und dann auf das Ende des Auftrags. Exit-Code 0 bei Erfolg; 1, wenn die Anfrage abgelehnt wird, abläuft oder der Supervisor sie ablehnt, oder wenn der Auftrag fehlschlägt (mit einer Meldung je Code, etwa `not_installed`, `locked`, `updating`); 130 nach Ctrl-C. Ctrl-C vor der Bestätigung zieht die Anfrage zurück, danach läuft der Auftrag weiter. Ist schon eine Anfrage offen, kommt ein Hinweis darauf mit Exit-Code 1. Außerhalb des Web-Terminals gibt es diese Befehle nicht (Hinweis, Exit-Code 1). Ablauf und Prüfungen: [Supervisor-Befehle in der Shell](terminal.md#supervisor-befehle-in-der-shell).

`backup create` nimmt keine Optionen der echten Kommandozeile (`--out-dir`, `--keep-days`, `--recipients`; Exit-Code 2). `install`, `update`, `remove`, `backup restore`, `backup verify`, `logs`, `serve`, `relay` und `terminal-agent` sind im Terminal gesperrt (Exit-Code 2 mit Verweis auf den Browser oder SSH). Jede andere Option wie `--dir` ist ein Bedienfehler (Exit-Code 2). In all diesen Fällen schickt `vos-supervisor` keine Anfrage. Die Liste dient der Bedienung; die Grenze ist der Kern (siehe [Supervisor-Befehle in der Shell](terminal.md#supervisor-befehle-in-der-shell)). Exit-Codes und Meldungen wie bei `vos`.

## Server-Programm `vos-supervisor`

`vos-supervisor` betreibt die Module als Container und ist das einzige Programm mit Zugriff auf Docker. Es läuft unter einem eigenen Benutzer (`vereinos-supervisor`) neben dem Kern; die Einzelheiten stehen in [Supervisor](supervisor.md).

```sh
vos-supervisor serve --socket /run/vereinos-supervisor/supervisor.sock --socket-group vereinos   # für den Kern, bis SIGTERM
vos-supervisor stop <id>     # Modul anhalten
vos-supervisor start <id>    # wieder starten
```

- `serve` beantwortet den Kern über einen Unix-Socket: Zustand und Verbrauch der Module, den [Katalog](supervisor-schnittstelle.md#katalog) unter `/usr/share/vereinos/catalog` (`--catalog` ändert das) und Aufträge zum Installieren und Entfernen aus der Oberfläche. Nur der eigene Benutzer und die Gruppe aus `--socket-group` dürfen ihn nutzen.
- `install --manifest …`, `list` und `remove <id> [--purge]` gibt es weiter auf der Kommandozeile, siehe [Befehle](supervisor.md#befehle).
- Ein `serve` und ein Befehl auf der Kommandozeile schließen sich über die Sperrdatei gegenseitig aus: Der zweite endet mit Exit-Code 1 bzw. einem Auftrag `locked`.

## Server-Befehl: externe Anmeldung

Nicht Teil von `vos`, sondern des Kerns: `vos-core external-login` schaltet die Anmeldung über einen externen OpenID-Anbieter frei (Google, Microsoft oder ein anderer OIDC-Anbieter). Er läuft wie `vos-core recover` auf dem Server als Besitzer der Datenbank, liest dieselbe Konfiguration und schreibt ins Prüfprotokoll mit dem Akteur `system/cli` (braucht also die vorhandene `core.key`). Datenschutz und API: [Anmeldung](datenschutz/anmeldung.md), Abschnitt „Externe Anbieter“; ausgehende Verbindungen: [Konfiguration](konfiguration.md#ausgehende-verbindungen).

```sh
# 1. Anbieter eintragen (ausgeschaltet). Das Client-Secret kommt nur über stdin:
sudo -u vereinos vos-core external-login set --id google --preset google \
  --client-id 1234.apps.googleusercontent.com --client-secret-stdin < secret.txt
# Microsoft braucht die Tenant-ID (GUID); "common" geht nicht, weil der Aussteller dann je Person anders ist:
sudo -u vereinos vos-core external-login set --id microsoft --preset microsoft --tenant <guid> \
  --client-id <app-id> --client-secret-stdin
# Ein anderer Anbieter mit seiner Aussteller-URL (https):
sudo -u vereinos vos-core external-login set --id keycloak --issuer https://id.verein.example/realms/verein \
  --name "Vereins-Login" --client-id vereinos --client-secret-stdin

# 2. Die ausgegebene Redirect-URI <public_url>/api/v1/auth/external/callback beim Anbieter exakt eintragen.

# 3. Einschalten: prüft vorher die Konfiguration des Anbieters (Discovery, Aussteller exakt).
sudo -u vereinos vos-core external-login enable google

vos-core external-login list              # Kennung, Name, Aussteller, Client-ID, an/aus, Zahl der Verknüpfungen – kein Secret
vos-core external-login disable google    # ausschalten; Verknüpfungen bleiben
vos-core external-login remove google     # entfernen; löscht alle Verknüpfungen und nennt ihre Zahl
vos-core external-login identities --account <konto-id>   # Verknüpfungen eines Kontos mit der Kennung `sub` (Auskunft)
```

- `set` liest das Secret aus der ersten Zeile von stdin, nie aus einem Argument (sonst stünde es in der Shell-Historie und der Prozessliste). Es liegt verschlüsselt in der Datenbank (AES-256-GCM, Schlüssel aus `core.key`); `list`, Logs und Prüfprotokoll zeigen es nie. Die Redirect-URI steht auf stdout, Hinweise auf stderr.
- `set` für einen vorhandenen Anbieter ändert Name, Client-ID und Secret und lässt ihn an oder aus. Die Aussteller-URL lässt sich nicht ändern, weil die Verknüpfungen zu genau einem Aussteller gehören: erst `remove`, dann `set`.
- Höchstens 5 Anbieter. Kennung: 2–32 Zeichen aus `a–z`, `0–9` und `-`.
- `enable` schaltet nur ein, wenn die Discovery des Anbieters per https antwortet und denselben Aussteller nennt; sonst Exit-Code 1. Die Oberfläche bietet die externe Anmeldung erst mit dem nächsten Ausbau an; bis dahin steht nur die API bereit, darauf weist `enable` hin.
- Konten entstehen nie über den Anbieter allein: Ein Mitglied verknüpft den Anbieter beim Annehmen einer Einladung oder später auf der Sicherheitsseite. Hat ein Konto einen Passkey oder eine Authenticator-App, fragt der Kern nach dem Anbieter diesen Faktor ab. Konten ohne eigenen Faktor sind nach 10 Anmeldungen (Admins sofort) auf das Einrichten eines Faktors beschränkt.
- `identities --account <konto-id>` zeigt für eine Auskunft nach Art. 15 DSGVO die Verknüpfungen eines Kontos: Anbieter, Name, die Kennung `sub`, Zeitpunkt der Verknüpfung und der letzten Anmeldung damit. Die API und die Oberfläche zeigen `sub` nie. Der Befehl liest nur, schreibt nichts ins Prüfprotokoll und braucht keine `core.key`. Die Ausgabe enthält personenbezogene Daten: nur an die betroffene Person weitergeben.
- Die Verbindungen zum Anbieter gehen nur an öffentliche Adressen (siehe [Ausgehende Verbindungen](konfiguration.md#ausgehende-verbindungen)); ein Anbieter im eigenen Netz scheitert bei `enable`.
- Exit-Codes: `0` Erfolg, `1` Datenbankfehler, unbekannter Anbieter oder unbekanntes Konto, Discovery gescheitert, `2` falscher Aufruf, ungültige Eingabe, Konfiguration, fehlende `core.key` (außer `list` und `identities`) oder falscher Benutzer.

## Server-Befehl: KI-Anbieter

Nicht Teil von `vos`, sondern des Kerns: `vos-core ai` richtet den KI-Anbieter ein, den die Assistenten um Vorschläge bitten dürfen (zuerst die Zuordnung der Spalten beim Import). Ab Werk ist die KI aus. Der Befehl läuft wie `vos-core external-login` auf dem Server als Besitzer der Datenbank und schreibt ins Prüfprotokoll mit dem Akteur `system/cli` (braucht also die vorhandene `core.key`). Dasselbe geht in der Oberfläche unter *Verwaltung → Verein → KI* mit dem Recht `core.ai.manage`. Datenschutz, Grenzen und Prüfprotokoll: [KI-Gateway](datenschutz/ki.md).

```sh
# Ein llama.cpp-Server im eigenen Netz, ohne Schlüssel:
sudo -u vereinos vos-core ai set --base-url http://127.0.0.1:8080/v1 --model eurollm-9b \
  --tasks import.mapping --country local
# Ein Anbieter in der EU mit Schlüssel (nur über stdin) und Auftragsverarbeitungsvertrag:
sudo -u vereinos vos-core ai set --base-url https://api.mistral.ai/v1 --model mistral-small-latest \
  --api-key-stdin --tasks import.mapping --country FR --recipient "Mistral AI SAS" --processor-contract < key.txt
# Außerhalb von EU/EWR nur mit Garantie der Übermittlung:
sudo -u vereinos vos-core ai set … --country US --safeguard scc

vos-core ai show     # Einrichtung ohne Schlüssel (nur "api_key: set")
vos-core ai test     # sendet einen festen Text ohne Personenbezug, meldet Erfolg, Dauer und Modell
vos-core ai remove   # löscht die Einrichtung samt Schlüssel; die KI ist wieder aus
```

- Anbieter-Typ ist `openai` (Standard, `--kind openai`): die Chat-Completions-API, wie sie llama.cpp `server`, Ollama, vLLM, Mistral und andere anbieten. Der Kern ruft `<base-url>/chat/completions` auf.
- `--base-url` mit `https://` und einem ASCII-Host (einen internationalen Namen als Punycode `xn--…`); `http://` nur zu Loopback- oder privaten Adressen (etwa ein llama.cpp im eigenen Netz). Ein Name muss dafür nur auf solche Adressen auflösen; geprüft wird auch bei jeder Verbindung.
- `--tasks` nennt die freigegebenen Aufgaben mit Komma, heute nur `import.mapping`. Eine andere Aufgabe geht nicht hinaus.
- `--country` ist der ISO-3166-Code des Landes der Verarbeitung oder `local`. `local` gilt nur für einen Anbieter unter einer Loopback- oder privaten Adresse (dieselbe Regel wie für `http://`), sonst verweigert `set` die Einrichtung. Außerhalb von EU/EWR verweigert `set` die Einrichtung ohne `--safeguard adequacy` (Angemessenheitsbeschluss) oder `--safeguard scc` (Standardvertragsklauseln); innerhalb und bei `local` gibt es kein `--safeguard`. Das Verzeichnis von Verarbeitungstätigkeiten übernimmt Anbieter, Land und Garantie.
- Ohne `--processor-contract` weist `set` bei einem Anbieter außerhalb des Vereins auf den Auftragsverarbeitungsvertrag nach Art. 28 DSGVO hin.
- `set` ersetzt die ganze Einrichtung: Ohne `--api-key-stdin` ist danach kein Schlüssel gesetzt. Der Schlüssel (höchstens 1024 Zeichen) kommt aus der ersten Zeile von stdin, nie aus einem Argument, und liegt nur verschlüsselt in der Datenbank.
- Exit-Codes: `0` Erfolg, `1` Datenbankfehler oder `test` gescheitert, `2` falscher Aufruf, ungültige Eingabe, Konfiguration, fehlende `core.key` oder falscher Benutzer.

## Server-Befehl: Modul-Oberflächen

Ebenfalls Teil des Kerns: `vos-core ingress` trägt ein, wo der Kern die Oberfläche eines Moduls erreicht. Sie öffnet sich dann unter der Adresse des Moduls, `<id>-<zufall>.<host aus public_url>`, etwa `https://imkerei-k7m2qx9a.verein.example`. Alle Unterbefehle laufen wie `vos-core oidc-client` auf dem Server als Besitzer der Datenbank. Die Einrichtung Schritt für Schritt (DNS, vorgelagerter Proxy, Neustart, Test) und die Fehlersuche stehen in [Ingress](ingress.md).

```sh
sudo -u vereinos vos-core ingress set imkerei --upstream http://imkerei:3000
sudo -u vereinos vos-core ingress set imkerei --upstream unix:/run/vereinos/ingress/imkerei.sock
sudo -u vereinos vos-core ingress list            # ID, Adresse im Browser, Upstream, letzte Änderung
sudo -u vereinos vos-core ingress remove imkerei
```

- Nur für Module, die als OIDC-Client registriert sind und im Manifest `ingress` angeben.
- Modul-ID: 2–32 Zeichen, Kleinbuchstaben, Ziffern und `-`, beginnt mit einem Buchstaben und endet nicht auf `-` (sie wird Teil des Hostnamens).
- `public_url` braucht einen Hostnamen: Mit einer IP-Adresse gibt es keine Subdomains, `set` endet dann mit Exit-Code 2.
- Der Kern liest die Einträge beim Start: Nach `set` und `remove` `vos-core` neu starten, etwa mit `sudo systemctl restart vos-core`.
- `set` ohne Argumente oder mit `--help` zeigt Aufruf und Beispiel.
- `set` und `remove` schreiben ins Prüfprotokoll (`ingress.set`, `ingress.remove`, Akteur `system/cli`, Ziel `module/<id>`) und brauchen die vorhandene `core.key`, `list` nicht.
- Exit-Codes: `0` Erfolg, `1` Datenbankfehler, `2` falscher Aufruf, unbekannter Client, Manifest ohne `ingress`, ungültiger Upstream, ungültige Modul-ID, `public_url` mit IP-Adresse, kein Eintrag bei `remove`, fehlende `core.key` oder falscher Benutzer.

## Server-Befehl: Modul prüfen

`vos-core module-health <id>` ruft `GET /vos/health` eines Moduls an seinem Upstream auf (eingetragen mit `vos-core ingress set`), mit einem Aufruf-Token des Kerns wie bei jedem Aufruf der Pflicht-Endpunkte (siehe [Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md)). So lässt sich prüfen, ob das Modul läuft und das Token annimmt.

```sh
sudo -u vereinos vos-core module-health imkerei   # z. B. "imkerei: 200 OK in 12ms"
```

- Läuft wie `vos-core oidc-client` auf dem Server als Besitzer der Datenbank und braucht die vorhandene `core.key` und `public_url`: Das Token ist mit dem Signaturschlüssel der Anmeldung signiert. Fehlt `core.key`, endet der Befehl mit Exit-Code 2 und legt keine an.
- Der Befehl legt nie einen Signaturschlüssel an. Gibt es noch keinen (der Kern ist noch nie gestartet) oder passt er nicht zur `core.key`, endet er mit Exit-Code 1 und dem Hinweis, den Kern einmal zu starten.
- Ausgabe auf stdout: Modul-ID, Statuscode und Dauer. Die Antwort des Moduls selbst zeigt der Befehl nicht; sie darf höchstens 1 MiB groß sein. Zeitlimits wie beim Ingress: Verbindung 2 Sekunden, Antwort-Header 15 Sekunden, gesamt 30 Sekunden. Weiterleitungen verfolgt er nicht.
- Antwortet das Modul mit `401`, nennt der Befehl die üblichen Ursachen: Uhrzeit von Server und Modul (höchstens 30 Sekunden auseinander), der Aussteller und die Modul-ID, die das Modul erwartet, und der JWKS unter `<public_url>/oidc/jwks`.
- Schreibt nichts ins Prüfprotokoll. Das Token erscheint weder in der Ausgabe noch in einem Log.
- Exit-Codes: `0` Antwort `2xx`, `1` jede andere Antwort, Modul nicht erreichbar oder zu langsam, kein Signaturschlüssel, Datenbankfehler, `2` falscher Aufruf, unbekanntes Modul, Modul ohne Upstream, Konfiguration, fehlende `core.key` oder falscher Benutzer.

## Server-Befehl: Konfiguration ändern

`vos-core config` ändert einzelne Schlüssel der Konfigurationsdatei des Kerns ohne Texteditor. Die Datei gehört `root`, deshalb läuft der Befehl mit `sudo` (nicht als Dienstbenutzer):

```sh
sudo vos-core config set public_url https://verein.example   # prüft den Wert wie ein Start, legt die Datei bei Bedarf an
sudo vos-core config set tls acme
sudo vos-core config unset addr                              # Schlüssel entfernen, Standard gilt
vos-core config get public_url                               # Wert aus der Datei oder Standard
sudo systemctl restart vos-core                              # erst der Neustart übernimmt die Änderung
```

- Erlaubt sind alle Schlüssel aus [Einstellungen](konfiguration.md#einstellungen). Ein ungültiges Ergebnis (auch die Regeln für `"tls": "acme"`) ändert nichts und nennt jeden Fehler.
- Ist ein Schlüssel zusätzlich per `VOS_*`-Variable gesetzt, warnt der Befehl, dass der Wert in der Datei dann nicht wirkt.
- Exit-Codes: `0` Erfolg (auch wenn der Wert schon gesetzt war), `2` bei jedem Fehler.
- Als `root` schreibt der Befehl nur in einen Ordner, der `root` gehört und für niemanden sonst schreibbar ist (Standard `/etc/vereinos` mit `0755` passt); eine leere Liste wird als `[]` geschrieben.
- Einzelheiten (atomares Schreiben, Rechte, Besitzer): [Konfiguration](konfiguration.md#ändern-ohne-texteditor).

## Server-Befehl: TLS-Zertifikate

Mit `"tls": "acme"` holt der Kern die Zertifikate seiner Hosts selbst (siehe [TLS mit ACME](tls.md)). `vos-core tls` zeigt den Stand und hebt Wartezeiten auf. Die Befehle laufen wie `vos-core ingress` auf dem Server als Besitzer der Datenbank.

```sh
sudo -u vereinos vos-core tls status                 # Host, Zustand, Grund, gültig bis, nächster Versuch
sudo -u vereinos vos-core tls retry verein.example   # Wartezeit und Pause eines Hosts aufheben
sudo -u vereinos vos-core tls retry                  # … aller Hosts
```

- `status` zeigt den Stand in der Datenbank, wie ihn der laufende Kern zuletzt geschrieben hat, und unter der Tabelle zu jedem Problem einen Hinweis mit Abhilfe.
- `retry` schreibt ins Prüfprotokoll (`tls.retry`, Akteur `system/cli`) und braucht die vorhandene `core.key`, `status` nicht. Es nennt die Hosts, die der Kern innerhalb einer Minute neu versucht, und getrennt die Hosts mit gültigem Zertifikat, für die nichts bestellt wird.
- Exit-Codes: `0` Erfolg, `1` Datenbankfehler, `2` falscher Aufruf, ungültige Konfiguration, unbekannter Host, fehlende `core.key` oder falscher Benutzer.

## Server-Befehl: Backup

`vos-core backup` sichert die Daten des Kerns (`core.db`, `core.key`, Postfach-PDFs) verschlüsselt und spielt sie wieder ein; die Moduldatenbanken sichert `vos-supervisor backup` (siehe [Supervisor](supervisor.md#backup)). Schlüssel, Ablageorte, Rotation und die Wiederherstellung auf einem leeren System: [Backup und Wiederherstellung](backup.md).

```sh
sudo vos-core backup keygen                                    # einmalig; Identität nur auf dem Bildschirm, sofort sicher aufbewahren
sudo -u vereinos vos-core backup create                        # Pfad der neuen Datei auf stdout
vos-core backup verify <datei>                                 # nur die .sha256
vos-core backup verify <datei> --identity <datei>              # alles, auch integrity_check der Datenbank
sudo systemctl stop vereinos
sudo -u vereinos vos-core backup restore <datei> --identity - --replace
sudo systemctl start vereinos
```

- `create` läuft als Besitzer von `core.db` (wie `vos-core recover`), auch während der Kern läuft, und schreibt `backup.create` ins Prüfprotokoll (Akteur `system/cli`, Ziel `backup/<dateiname>`). Optionen: `--out-dir`, `--keep-days` (Standard 14; die 3 neuesten bleiben), `--recipients` (Standard `/etc/vereinos/backup-recipients.txt`).
- `restore` braucht einen angehaltenen Kern (sonst Exit-Code 1), bei vorhandenen Daten `--replace`; der bisherige Stand wandert nach `<data_dir>/before-restore-<zeit>/`. Danach steht `backup.restore` im Prüfprotokoll.
- `--identity -` liest die Identität von stdin; sie wird nirgends gespeichert und erscheint in keiner Ausgabe.
- Exit-Codes: `0` Erfolg, `1` Laufzeitfehler (Platte, Kern läuft), `2` Aufruf, Konfiguration, Benutzer, Rechte, Version, keine passende Identität, fehlende oder leere Empfängerdatei, `3` Backup beschädigt.

`vos-core update snapshot` und `vos-core update restore-snapshot --sha256 <hash>` ruft beim [Kern-Update mit Rückweg](installation.md#automatisch-mit-rückweg) der root-Dienst `vos-upgrade` als `vereinos` bei gestopptem Kern auf; von Hand nur nach einem gescheiterten Rückweg (die Befehle stehen dann im Protokoll von `vos-upgrade status`). Einzelheiten: [Backup, Kopie vor einem Kern-Update](backup.md#kopie-vor-einem-kern-update).

## Server-Befehl: neuer core.key

Fehlt `<data_dir>/core.key`, obwohl es `core.db` schon gibt, startet der Kern nicht (Exit-Code 2) und verweist auf das Kern-Backup. Nur wenn kein Backup den Schlüssel hat, legt dieser Einmal-Befehl einen neuen an; verschlüsselte Felder in Modulen, TOTP, die Kette des Prüfprotokolls und die Anmeldung bei Modulen sind dann verloren ([core.key verloren oder ersetzt](backup.md#corekey-verloren-oder-ersetzt)).

```sh
sudo systemctl stop vereinos
sudo -u vereinos vos-core --new-core-key
sudo systemctl start vereinos
```

- Läuft als Besitzer von `core.db` (vor dem ersten Start: von `data_dir`), wie `vos-core recover`, und nur bei angehaltenem Kern (Sperre `core.lock`). Startet keinen Server.
- Überschreibt nie einen vorhandenen `core.key`; es gibt keine Rotation. Die Folgen und nächsten Schritte stehen auf stderr; der Schlüssel erscheint nirgends.
- Exit-Codes: `0` Schlüssel angelegt, `1` Kern läuft, kein `data_dir`, Fehler der Platte, `2` ungültige Konfiguration, falscher Benutzer, `core.key` gibt es schon (nichts geändert).

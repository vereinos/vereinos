# Konzept: Systemlandschaft Test/Produktion mit Transportaufträgen (#52)

Stand 2026-11-16, überarbeitet nach Security- und Code-Review am selben Tag (Abschnitt 16). Grundlage: Entscheidung des Maintainers vom 2026-11-16 (bindend) und der dort angenommene Vorschlag (1)–(5) aus Issue #52. Dieses Dokument baut nichts, es legt Begriffe, Architektur, Sicherheitsmodell und die Reihenfolge der Jobs fest. Offene Punkte stehen am Ende als E1…E14 mit Empfehlung.

## 1. Ziel

Ein Verein ändert seine VereinOS-Installation nie mehr „am offenen Herzen“. Jede Änderung an Modulen, Rollen und Einstellungen entsteht in einem **Testsystem**, wird dort ausprobiert, protokolliert freigegeben und dann als **Transportauftrag** in die **Produktion** gebracht – mit Backup vorher und Rückweg bei Fehlern. Die Produktion ist gegen direkte Änderungen gesperrt, das Testsystem bekommt regelmäßig die Einstellungen der Produktion zurück, damit es nicht veraltet. Wer verwaltet, wechselt mit einem Klick in der oberen Leiste zwischen beiden und sieht immer, wo er gerade ist.

Leitplanke: **Sicherheit vor Bequemlichkeit.** Ein übernommenes Testsystem darf die Produktion nie übernehmen können. Die Produktion vertraut dem Test nichts, was sie nicht selbst prüft. Ein übernommenes Web-Konto der Produktion darf die Sperre nicht aufheben können.

Was es heute schon gibt (#19 b–d): Stand-Datei (`GET /api/v1/stand`), `vos stand diff|plan|apply`, die Seite *Verwaltung → Transport* mit Datei-Upload (≤ 1 MiB), Freigabe mit `core.transport.apply` und frischer Bestätigung, Supervisor-Auftrag `transport` mit Backup und Rückweg je Modul, Rollen über `roles.ApplyDefinitions`, Konfiguration als Handschritt, Kern-Update mit `vos-upgrade` und Rückweg (#19c). Dieses Konzept **ersetzt den Datei-Weg nicht sofort**, sondern setzt die Landschaft darauf: Der Kern der Produktion rechnet weiterhin selbst `stand.Plan(Ziel, eigener Stand)`, nur kommt das Ziel künftig aus einem signierten Auftrag statt aus einer hochgeladenen Datei.

## 2. Begriffe (für Leser ohne SAP-Wissen)

| Begriff | Bedeutung bei VereinOS | Bei SAP heißt das |
| --- | --- | --- |
| **Systemlandschaft** | Produktion und Testsystem eines Vereins, gekoppelt | Transportlandschaft (DEV → QAS → PRD; wir haben nur zwei Stufen) |
| **Produktion** | die Installation, mit der der Verein arbeitet, mit echten Mitgliedern; root setzt `landscape_role = production` | Produktivsystem (PRD) |
| **Testsystem (Test)** | zweite, getrennte Installation zum Ausprobieren; eigene, erfundene Daten, eigene Adresse `test.<domain>` | Entwicklungs-/Qualitätssystem (DEV/QAS) |
| **Einzelsystem** | Installation ohne Landschaftsrolle (heutiger Zustand) | – |
| **Anpassung** (Customizing) | alles, was das Verhalten des Systems festlegt: Module und Versionen, Rollen-Definitionen, transportierbare Einstellungen, später Gruppen und Vereinsstruktur | Customizing und Repository-Objekte |
| **Stammdaten / Bewegungsdaten** | Personen, Konten, Rollen*zuweisungen*, Zugehörigkeiten, Termine, Inhalte der Module – werden **nie** transportiert | Stamm- und Bewegungsdaten |
| **Transportauftrag** | benannte, signierte Sammlung von Anpassungen aus dem Test mit Beschreibung, Protokoll und Zustand | Transportauftrag (TR) |
| **Freigabe** | protokollierte Entscheidung einer berechtigten Person in der **Produktion**, dass ein Auftrag eingespielt werden darf | Freigabe + Import |
| **Import** | Einspielen eines freigegebenen Auftrags in die Produktion (Backup → Änderungen → Prüfung → bei Fehler Rückweg) | Import (tp/STMS) |
| **Kopplung** | einmaliger, beidseitig bestätigter Austausch von Schlüsseln zwischen Produktion und Test | RFC-Verbindung/Vertrauensstellung |
| **Sperre** | in einer Produktion (Rolle `production`) sind Anpassungen über Oberfläche, API und Kern-Socket abgelehnt – unabhängig von der Kopplung | Mandantenänderbarkeit „nicht änderbar“ (SCC4) |
| **Notfall-Änderung** | befristete, begründete, protokollierte Aufhebung der Sperre für eine Person (ohne Landschafts-Einstellungen) | Firefighter-Zugang |
| **Systemkopie / Abgleich** | Produktion → Test: Test bekommt die Anpassungen der Produktion zurück | Systemkopie / Mandantenkopie (Refresh) |
| **Abweichung** (Drift) | Anpassung, die in der Produktion anders ist als im letzten Stand, den der Test kennt | – |

## 3. Architektur

### 3.1 Zwei Varianten

- **A: Ein Server** (Standard von `install.sh`): Produktion und Test auf demselben Debian-Server, getrennt durch Benutzer, Ordner, Docker-Daemons und Sockets. Günstig, aber teilt Kernel, `apt`, Arbeitsspeicher und Platte.
- **B: Zwei Server**: Test ist eine ganz normale Installation auf eigenem Server. Sicherer (kein gemeinsamer Kernel), teurer. Heute schon möglich; nur die Kopplung kommt dazu.

Beide Varianten sprechen nach der Kopplung **nur über HTTPS** miteinander; Variante A nutzt keine Abkürzung über das Dateisystem außer beim ersten, lokalen Koppeln durch root (Abschnitt 4.3) und dem Eingangs-Socket (3.2).

### 3.2 Getrennte Instanzen auf einem Server (Variante A)

Die Produktion bleibt **genau so, wie sie heute ist** (Pfade, Benutzer, Units). Bestehende Installationen brauchen keine Umzüge. Der Test bekommt parallele Namen mit `-test`; die heutigen Unit-Dateien bleiben unverändert, die Template-Units kommen **zusätzlich** ins Paket (Dateiliste in Job 9a):

| Was | Produktion (unverändert) | Test |
| --- | --- | --- |
| Benutzer | `vereinos`, `vereinos-supervisor` | `vereinos-test`, `vereinos-test-supervisor` (eigene subuid/subgid-Bereiche) |
| Units | `vos-core`, `vos-supervisor`, `vos-docker`, Backup-Timer | `vos-core@test`, `vos-supervisor@test`, `vos-docker@test`, eigene Backup-Timer (Template-Units, `%i` = `test`), alle in `vereinos-test.slice` |
| Daten | `/var/lib/vereinos`, `/var/lib/vereinos-supervisor`, `/var/lib/vereinos-docker` | `/var/lib/vereinos-test`, `/var/lib/vereinos-test-supervisor`, `/var/lib/vereinos-test-docker` (je 0700) |
| Konfiguration | `/etc/vereinos/core.json` | `/etc/vereinos-test/core.json` (über `VOS_CONFIG`) |
| Sockets | `/run/vereinos-supervisor` (2750 `vereinos-supervisor:vereinos`), `/run/vereinos-docker` | `/run/vereinos-test-supervisor` (2750 `vereinos-test-supervisor:vereinos-test`), `/run/vereinos-test-docker` (0700) |
| Eingang | 80/443 öffentlich | `/run/vereinos-test-ingress/{https,http}.sock` (Ordner 2750 `vereinos-test:vereinos`, nur der Kern der Produktion verbindet sich), kein TCP-Port |
| Backups | `/var/backups/vereinos` | `/var/backups/vereinos-test` (eigener age-Empfänger erlaubt) |
| Programme | aus dem Paket (`/usr/bin/vos-core` …) | eigene, versionierte Kopie unter `/usr/lib/vereinos/instances/test/<version>/` (root, 0755, für `vereinos-test` nicht beschreibbar), `current` als Link (E3) |

Kein Benutzer der einen Instanz ist Mitglied einer Gruppe der anderen (Pflicht-Test in Job 9a: `id vereinos`, `id vereinos-test`, Zugriffsrechte auf alle Ordner). Zwei rootless Docker-Daemons heißt: Der Supervisor des Tests kann die Container der Produktion nicht sehen, auch nicht über Docker.

**Eingang (Ports 80/443):** Mit ACME (HTTP-01) braucht jeder Kern Port 80 und 443. Der Kern der Produktion bekommt deshalb eine kleine **Weiterleitung nach Hostname** (E2). Machbar ist das, weil `core/cmd/vos-core/main.go` den rohen Listener an `ServeTLS` gibt und `certs.Manager.GetCertificate` nur nach SNI entscheidet; es ist aber ein **eigener Umfang (Job 9b)**, kein Konfigurationsdetail:

- **443:** Ein vorgeschalteter Listener liest den ClientHello (auch über mehrere TCP-Segmente und TLS-Records verteilt) bis höchstens 16 KiB und 10 s, normalisiert den SNI-Namen (Kleinschreibung, Punkt am Ende entfernt) und reicht für `test.<domain>` und `*.test.<domain>` die **verschlüsselten** Bytes samt gelesenem Anfang unverändert an `https.sock` weiter, mit vorangestelltem **PROXY-Protokoll v2** (echte Client-Adresse). Der Test nimmt PROXY v2 nur auf diesem Socket an, nirgends sonst. Die Produktion sieht weder Klartext noch Cookies noch Zertifikate des Tests; der Test macht TLS und ACME selbst.
- **Grenzen** nur für weitergeleitete Verbindungen: höchstens 256 gleichzeitig, Zeitlimit bei Leerlauf, sauberes Schließen in beide Richtungen beim Durchreichen (Halb-Schließen, Abbruch einer Seite beendet die andere, keine hängenden Goroutinen). Unvollständiger, zu großer oder kaputter ClientHello: Verbindung schließen. Die Produktion selbst ist davon nicht betroffen (eigenes Kontingent).
- **80:** Für dieselben Hosts reicht die Produktion nur `/.well-known/acme-challenge/…` an `http.sock` weiter (Antwort ≤ 4 KiB, 5 s), alles andere leitet sie auf HTTPS um.
- Beide Kerne antworten **`421 Misdirected Request`**, wenn `Host` nicht zum eigenen Namensraum passt (SNI ≠ `Host`).
- `trusted_proxies` der Produktion darf `127.0.0.1`/`::1` nicht enthalten, wenn die Weiterleitung an ist (Prüfung in `config`).
- Ist der Test aus, scheitern nur die Verbindungen zu Test-Hosts. Ohne Test (oder in Variante B) ist die Weiterleitung aus.
- Tests: Fuzz-Test des SNI-Parsers, fragmentierter ClientHello, zu großer ClientHello, Peek-Timeout (Slow-Loris), Grenze 256, Schließen beider Seiten, 421.

**DNS:** `test.<domain>` deckt der vorhandene Eintrag `*.<domain>` ab. Für die Modul-Hosts des Tests (`imkerei-k7m2qx9a.test.<domain>`) braucht es einen **dritten Eintrag** `*.test.<domain>`, denn ein Platzhalter gilt nur für eine Ebene. Der Domain-Schritt der Einrichtung prüft ihn mit.

**Programmversionen:** Produktion und Test müssen verschiedene Kern-Versionen haben können, sonst gäbe es kein „erst Test, dann Produktion“. Das Paket installiert nur eine Version. **`vos-upgrade` kann das heute nicht:** Es installiert über `apt-get install` systemweit in die dpkg-Datenbank, mit festem Unit-Namen `vos-core` und festen Pfaden (`core/cmd/vos-upgrade/run.go`, `exec.go`: `/usr/bin/vos-core`, `apt-get`, `dpkg`). Für den Test braucht es einen **eigenen Umbau** (Job 9c), keinen Aufruf des Bestehenden:

- Eigene Template-Units `vos-core-upgrade@test.path` und `vos-core-upgrade@test.service` (root). Die Instanz ergibt sich **nur aus dem Unit-Namen** und dem fest überwachten Pfad `/var/lib/vereinos-test/core-update/request.json`, nie aus dem Inhalt der Anfrage.
- Im Test-Modus ruft der Dienst **nie** `apt-get` oder `dpkg -i` auf und fasst keine Datei der Produktion an (`/usr/bin`, `vos-core.service`, `/var/lib/vereinos`). Er entpackt mit `dpkg-deb -x` in einen neuen, root-eigenen Ordner (0755, für `vereinos-test` nicht beschreibbar) und stellt `current` atomar um; höchstens zwei alte Kopien bleiben.
- Signatur gegen das **installierte** `/usr/share/vereinos/allowed_signers` der Produktion, nie gegen eine Datei aus der Test-Kopie. Für Pfade unter `/var/lib/vereinos-test` gelten dieselben Regeln wie heute (`O_NOFOLLOW`, Größen), `flock` je Instanz.
- Gesundheitsprüfung über den Test-Socket, Rückweg = Link `current` zurückstellen plus Kopie der Test-`core.db`.
- Pflicht-Test: Eine Anfrage im Ordner des Tests ändert nichts an `dpkg -l vereinos` und `/usr/bin`.
- Grenze: `dpkg-deb -x` führt keine Maintainer-Skripte und keine `Depends` aus. Ein Release mit neuen tmpfiles, Units oder Debian-Abhängigkeiten läuft im Test anders als in der Produktion; solche Releases kennzeichnet das Release-Manifest, die Produktion zeigt das bei der Freigabe als Hinweis, die Hilfe erklärt es.

Der Modulkatalog des Tests kommt aus derselben Kopie, so passen Kern- und Modulversionen des Tests zusammen (E3).

### 3.3 Ressourcen bei 2-GB-Servern

Grobe Schätzung im Leerlauf (zu messen im Job 9a): Kern 40–60 MB, Supervisor 15 MB, rootless Docker 60–90 MB, je Modul 64–96 MB plus PostgreSQL je Modul 30–50 MB. Eine Produktion mit drei Modulen liegt bei 600–800 MB, ein gleicher Test noch einmal so viel. Das passt auf **4 GB** gut, auf **2 GB** nur knapp.

Unter rootless Docker liegen die Container in `user@<uid>.service` des Docker-Benutzers, **nicht** in den Units des Tests. Eine Slice allein über `vos-*@test` erfasst den größten Verbraucher also nicht. Regeln für den Test auf einem Server:

- **Alles in eine Slice:** Drop-in hängt `user-<uid vereinos-test-supervisor>.slice` unter `vereinos-test.slice`; dort **harte** Grenzen `MemoryMax` und `TasksMax` für den ganzen Test, `CPUWeight=20`, `IOWeight=10`.
- **Produktion schützen:** `MemoryLow` und `ManagedOOMPreference=avoid` für die Units der Produktion, `OOMScoreAdjust=500` für alles im Test (der OOM-Killer trifft zuerst den Test).
- **Module kleiner:** Der Supervisor des Tests setzt `memory_mb` und `cpu` der Module auf die Hälfte (Untergrenze 48 MB).
- **Platte:** Ein Wächter (Timer des Tests) hält alle Module des Tests an und stoppt Backups des Tests, wenn auf dem Dateisystem von `/var` weniger als 15 % frei sind; Meldung in beiden Verwaltungen. Wer mag, legt `/var/lib/vereinos-test-docker` auf ein eigenes Dateisystem oder setzt eine Projekt-Quota (Hilfe).
- **Test schläft:** Module des Tests halten an, wenn 2 Stunden niemand den Test benutzt hat, und starten beim nächsten Aufruf der Modul-Oberfläche oder beim Erstellen eines Auftrags (Job 9d).
- `install.sh` warnt unter 3,5 GB und empfiehlt dann Variante B oder ein größeres Paket; ab weniger als 1,8 GB schlägt es einen Test auf demselben Server nicht mehr vor (E4).
- Akzeptanz in Job 9a: Unter Speicherdruck (Test füllt seinen Speicher) und Plattendruck (Test füllt `/var` bis zur Schwelle) bleiben Kern, Backups und SQLite-Schreibzugriffe der Produktion gesund.

## 4. Kopplung und Vertrauen

### 4.1 Schlüssel

Jede Instanz erzeugt beim ersten Start einen **Landschaftsschlüssel** (Ed25519, der private Teil verschlüsselt mit `core.key` in der Kern-Datenbank, wie die übrigen Geheimnisse; im Kern-Backup enthalten). Vorhandenes Paket `core/internal/jws` signiert und prüft. Den öffentlichen Teil veröffentlicht jede Instanz unter `/.well-known/vereinos-landscape` (nur Schlüssel, Fingerabdruck, Rolle). Gespeichert wird beim Gegenüber nur: öffentlicher Schlüssel, Fingerabdruck, Adresse (`https://…`, fest, nur Schema/Host/Port), Rolle, Zeitpunkt und Konto-ID der Kopplung.

### 4.2 Wer darf was

| Verbindung | Richtung | Inhalt | Prüfung |
| --- | --- | --- | --- |
| Aufträge abholen | Produktion → Test (Produktion fragt) | Liste und Inhalt freigemeldeter Aufträge | Antwort vom Test signiert; die Produktion prüft Signatur, Größe (≤ 4 MiB), Format wie heute bei der Stand-Datei und rechnet den Plan **selbst** |
| Rückmeldung | Produktion → Test | Zustand eines Auftrags (importiert, abgelehnt, zurückgerollt), ohne Konto-IDs der Produktion | von der Produktion signiert |
| Systemkopie holen | Test → Produktion (Test fragt) | Stand der Produktion (ohne Personen) | Anfrage vom Test signiert, Antwort von der Produktion signiert; Ratenbegrenzung |
| Anmeldung am Test | Browser → Produktion (OIDC) | Kennung, Anzeigename, `amr`, `auth_time`, Recht auf Test-Zugang | Test ist OIDC-Client der Produktion (Abschnitt 10) |

Die Produktion nimmt **keine** Aufträge entgegen, die der Test schickt („push“); sie holt nur ab, wenn eine Person der Produktion es auslöst oder ein Zeitplan läuft (E6). Damit gibt es in der Produktion keinen Endpunkt, über den der Test etwas ändern kann.

**Ausgehende Verbindungen zum Gegenüber** (Abholen, Rückmeldung, Systemkopie, Kopplung) haben denselben SSRF-Schutz wie CIMD: nur `https`, keine privaten, Loopback- oder Link-local-Adressen (Ausnahme: der feste Socket-Weg der Variante A), keine Weiterleitungen, Zeitlimit 10 s, Antwort ≤ 4 MiB, höchstens 50 offene Aufträge je Abruf, JSON mit Tiefen- und Größenbegrenzung.

### 4.3 Ablauf der Kopplung

**Ein Server, durch `vereinos-setup-test` (root):** root erzeugt in beiden Instanzen den Schlüssel (`vos-core landscape init`), liest die öffentlichen Schlüssel mit `vos-core landscape export-key` und trägt sie gegenseitig ein (`vos-core landscape trust --role test|production --url … --key …`). Kein Netz, kein Einmal-Code nötig: root ist ohnehin Herr über beide.

**Zwei Server, in der Oberfläche:**

1. Produktion, *Verwaltung → Systemlandschaft*: „Testsystem koppeln“ (Recht `admin`, frische Bestätigung). Die Produktion zeigt einen **Einmal-Code** (10 Minuten, einmal gültig, 128 Bit, als Wortfolge) und ihren Fingerabdruck.
2. Test, *Verwaltung → Systemlandschaft*: „Mit Produktion koppeln“, Adresse der Produktion und Einmal-Code eingeben. Der Test holt den Schlüssel der Produktion über HTTPS, zeigt ihren Fingerabdruck zum Vergleich mit Schritt 1, zeigt **seinen eigenen Fingerabdruck** und schickt seinen Schlüssel, seine Adresse und den Code.
3. **Nachweis der Kontrolle:** Bevor die Produktion etwas anzeigt, holt sie selbst `https://<angegebene Adresse>/.well-known/vereinos-landscape` (mit SSRF-Schutz) und vergleicht den Schlüssel mit dem übermittelten. Abweichung = Abbruch.
4. Produktion zeigt „Testsystem `test.verein.example`, Fingerabdruck …, möchte gekoppelt werden“ und fordert zum **Vergleich mit dem Fingerabdruck auf dem Bildschirm des Tests** auf. Ist der Host nicht `test.<Host von public_url>`, steht eine eigene Warnung da. Erst ein Klick mit frischer Bestätigung durch ein `admin`-Konto koppelt. Prüfprotokoll `landscape.pair` in beiden Systemen.
5. Der Kopplungs-Endpunkt der Produktion ist ratenbegrenzt, vergleicht den Code in konstanter Zeit und hält höchstens eine offene Anfrage. Die Weiterleitungs-URI des OIDC-Clients „Test“ wird genau aus der geprüften Adresse abgeleitet, nie frei angegeben.

**Entkoppeln** geht in der Produktion jederzeit (admin, frische Bestätigung, Protokoll). Es trennt **nur das Vertrauen**: Schlüssel des Tests und OIDC-Client „Test“ werden gelöscht, offene Aufträge verfallen, Sitzungen im Test enden. **Die Sperre bleibt** (Abschnitt 7). Schlüsselwechsel = Entkoppeln und neu Koppeln (E9).

### 4.4 Bedrohungsmodell

| Angreifer | Ziel | Abwehr |
| --- | --- | --- |
| **Übernommenes Testsystem** (Admin-Konto, Modul, ganzer Server in Variante B) | Produktion übernehmen, Rechte ausweiten, Daten abziehen | Produktion holt nur ab; jeder Auftrag ist nur ein **Ziel-Stand**, den die Produktion selbst gegen ihren Stand plant (`stand.Plan`). Modulversionen nur aus dem **Katalog der Produktion** (Digests, Signatur, Herausgeber), Rollen nur über `ApplyDefinitions` mit der Person, die in der Produktion freigibt, nie Zuweisungen, nie `admin`, Konfiguration nur aus `TransportableConfig`. Jede Freigabe braucht eine Person der Produktion mit `core.transport.apply` (bei neuen Modulen zusätzlich `core.modules.manage`) und frischer Bestätigung. Kein Auftrag enthält Code, Befehle, URLs oder Images. Angaben des Tests (Titel, Beschreibung, Testnachweis, erwarteter Plan) erscheinen nur als reiner Text „nicht geprüft“. Die Systemkopie gibt nur den Stand ohne Personen heraus. |
| **Übernommenes `admin`-Konto der Produktion** | Sperre umgehen | Sperre hängt an `landscape_role` (nur root); Entkoppeln hebt sie nicht auf; Notfall-Änderung befristet, mit Grund, Pflicht-Benachrichtigung aller Admins, ohne Landschafts-Einstellungen (Abschnitte 7, 8). |
| Übernommener Test auf **demselben Server** | Ausbruch auf den Host, root-Dienst missbrauchen, Produktion aushungern | Getrennte Benutzer, rootless Docker je Instanz, Test-Units gehärtet wie die der Produktion; `vos-upgrade` im Test-Modus ohne `apt`/`dpkg -i`, Instanz nur aus dem Unit-Namen (3.2); harte Grenzen für Speicher, Tasks, Platte (3.3); Eingang über Socket mit eigenen Grenzen. Restrisiko gemeinsamer Kernel: bewusst angenommen bei Variante A, Hinweis in `install.sh`; wer es nicht will, nimmt Variante B. |
| **Fremder Host bei der Kopplung** (Einmal-Code mitgelesen) | sich als Test ausgeben, ID-Tokens abgreifen | Nachweis der Kontrolle über `.well-known`, Fingerabdruck-Vergleich auf beiden Seiten, Host-Warnung, frische Bestätigung; kein stilles `prompt=none` ohne vorherige Zustimmung des Kontos (Abschnitt 10). |
| **Gleiche Site** (`test.<domain>` und `<domain>`) | CSRF, Passkey-Missbrauch, Cookie Tossing | Cookies des Kerns `__Host-` und `SameSite=Strict`; `sameOrigin` prüft `Origin` exakt gegen `public_url`. WebAuthn: `RPOrigins` exakt `public_url`, keine „related origins“ (`/.well-known/webauthn`), Pflicht-Test in Job 2 (Assertion/Registrierung mit Origin des Tests wird abgelehnt). Modul-Cookies künftig `__Host-` und Origin-Prüfung in Modulen (Regel in `sdk/`, geprüft von `vosconform`). Eigene Domain für den Test wählbar (E5). |
| **Viele/langsame Verbindungen zu `test.<domain>`** | Kern der Produktion lahmlegen | Grenzen der SNI-Weiterleitung (3.2), eigenes Kontingent, Peek-Timeout. |
| Mitlesen/Ändern auf dem Weg | Auftrag austauschen | HTTPS plus Signatur je Auftrag; Auftrag gebunden an Kopplungs-ID, Auftrags-ID und Ziel-Fingerabdruck; Wiederholung abgelehnt (jede ID genau einmal). |
| Übernommenes Konto in der Produktion mit `core.transport.apply` | ungeprüfter Import | Vier-Augen-Prinzip schaltbar (E7); neue Module nur mit `core.modules.manage`; Rollen-Regeln wie heute; Prüfprotokoll. |
| Übernommene Produktion | Test missbrauchen | Test enthält keine echten Personen (E13); kein Mehrwert für den Angreifer. |

## 5. Was transportierbar ist – und was nie

| Objekt | Transport | Seit |
| --- | --- | --- |
| Kern-Version | ja, als eigener Auftrag „Kern-Update“ (Abschnitt 11) | 19c |
| Module: Versionen, Updates | ja, nur Versionen aus dem Katalog der Produktion | 19b |
| Module: **neu installieren** | ja (neu gegenüber heute `install_by_hand`): die freigebende Person braucht **zusätzlich `core.modules.manage`** (nur, was sie auch von Hand dürfte); derselbe Zustimmungsdialog wie unter *Verwaltung → Module* anhand des **Katalog-Manifests der Produktion**, Egress hervorgehoben; Auftrag nennt `publisher`, weicht er vom Katalog ab: Ablehnung `publisher_differs`; Protokoll nennt den Herausgeber | Job 5 |
| Module entfernen | nein im ersten Schritt (Daten!); später als eigene Art mit zusätzlicher Bestätigung „Daten behalten / löschen“ | Später |
| Rollen-Definitionen (eigene) | ja, wie heute | 19d |
| Konfiguration aus `TransportableConfig` | ja; die Datei-Werte bleiben Handschritt (Kern schreibt `core.json` nie), bis sie in die Datenbank wandern (E10) | 19d |
| Einstellungen aus der Datenbank (Verein, Mail ohne Zugangsdaten, KI-Aufgaben ohne Schlüssel) | später, je Bereich mit Positivliste | Später |
| Gruppen-Definitionen mit Regel, Rolle → Gruppe, Abteilungsbaum und Beitragsarten als Struktur (Schlüssel `key`) | ja, nach E7 der Vereinsstruktur („Transport Teil 3b“), mit „wirkt für N Personen“ | Job 11 |
| Einstellungen **innerhalb** von Modulen | später über einen neuen, optionalen Modul-Vertrag `/vos/settings-export` und `/vos/settings-import` (Positivliste je Modul im Manifest) | Später (E11) |
| **Landschafts-Einstellungen** (Vier-Augen, Benachrichtigung, Wartezeit, Notfall-Fristen) | nur per Auftrag oder durch root; nie über Notfall-Änderung | Job 7 |
| **Nie:** Mitglieder, Konten, Faktoren, Rollen- und Gruppenzuweisungen an Personen, Zugehörigkeiten, Termine, Nachrichten, Inhalte der Module, Geheimnisse (Schlüssel, Passwörter, Client-Secrets), instanzgebundene Werte (`public_url`, Adressen, TLS, `log_level`, Landschaftsrolle, Kopplung) | – | – |

## 6. Lebenszyklus eines Transportauftrags

```
Test:        offen ──▶ zur Freigabe gemeldet ──┐          (zurückziehen möglich)
                                               ▼
Produktion:  abgeholt ──▶ geprüft ──▶ freigegeben (A) ──▶ [Vier-Augen: bestätigt (B ≠ A)]
                              │                                   │
                              ▼                                   ▼
                          abgelehnt                     Import: Backup → Kern/Module/Rollen → Prüfung
                                                                  │
                                              ┌───────────────────┼─────────────────────┐
                                              ▼                   ▼                     ▼
                                         importiert         zurückgerollt         teilweise (Handarbeit)
                                              │
                                              ▼
                                  Abgleich Produktion → Test (automatisch)
```

- **Offen (Test):** Der Test zeigt die Unterschiede zwischen seinem Stand und dem zuletzt gesehenen Stand der Produktion (aus der letzten Systemkopie). Die Person wählt Einträge aus (Module, Rollen, Struktur), gibt einen Titel (≤ 120 Zeichen) und eine Beschreibung (≤ 2000 Zeichen, Hinweis: keine Personendaten) ein. Ein Auftrag hält den **Ziel-Stand nur der gewählten Einträge** und den Fingerabdruck des Produktions-Stands, auf dem er beruht.
- **Testnachweis:** vor „Zur Freigabe melden“ eine Checkliste (Modul läuft, Rollen ausprobiert, Notiz). Pflicht ist nur ein Häkchen „im Test geprüft“ mit Notiz; der Test signiert alles. Melden braucht im Test eine frische Bestätigung (Abschnitt 10).
- **Abgeholt/geprüft (Produktion):** Signatur, Format, Größe, dann `stand.Plan` gegen den eigenen Stand. Ist der Plan anders als im Test erwartet (Abweichung), zeigt die Produktion das hervorgehoben.
- **Freigabe:** Person mit `core.transport.apply` in der Produktion, frische Bestätigung. Oben steht der **von der Produktion berechnete Plan** wie heute in Schritt 2 der Transport-Seite. Darunter, abgesetzt und überschrieben mit „Angaben des Testsystems (nicht geprüft)“: Titel, Beschreibung, Testnachweis, erwarteter Plan – nur als reiner Text, Steuer-, Format- und Bidi-Zeichen als `\uXXXX` wie heute bei Rollennamen. Mit Vier-Augen gibt Person A frei und Person B startet den Import; A ≠ B wird über die Konten der Produktion geprüft, nicht über Angaben des Tests.
- **Import:** bestehender Weg (`apply`, Supervisor-Auftrag `transport`) plus Kern-Backup vor jedem Import (neu: heute sichert `apply` nur die Module), Modul-Installationen mit Zustimmung, Prüfung „Plan danach leer“.
- **Rückweg:** wie heute je Modul automatisch; zusätzlich „Auftrag zurücknehmen“ für Rollen (aus dem gespeicherten Vorher-Stand, ein Klick, als eigener Gegenauftrag protokolliert).
- **Protokoll:** Jeder Wechsel ist ein Eintrag im Prüfprotokoll der Produktion (`transport.order.fetched|released|confirmed|rejected|imported|rolled_back`) mit Auftrags-ID, Konto-IDs, Zeit, `plan_id`, Ergebnis; ohne Inhalte der Beschreibung. Die Aufträge selbst bleiben als Historie **so lange wie das Prüfprotokoll** (heute `audit.DefaultRetention`, 1 Jahr); wird ein Konto endgültig gelöscht, ersetzt ein Platzhalter seine Konto-ID. Eintrag „Transportaufträge“ mit Zweck und Frist in `/vos/records` bzw. im Verarbeitungsverzeichnis (E12).

## 7. Sperre der Produktion

**Woran sie hängt:** an `landscape_role = production` in `core.json` – den Wert setzt nur root (Job 1). Rolle `production` heißt gesperrt, **ob gekoppelt oder nicht**. Ausnahmen:

- **Übergang bis zur ersten Systemkopie:** root setzt beim Einrichten `landscape_lock: "pending"` (macht `vereinos-setup-test`). Das hebt die Sperre nur auf, solange in der Kern-Datenbank keine erfolgreiche Systemkopie vermerkt ist und höchstens 14 Tage ab dem ersten Start mit `pending`. Danach gilt die Sperre, auch wenn der Wert noch in der Datei steht (Hinweis „bitte entfernen“).
- **Notfall-Änderung** (Abschnitt 8), befristet und nur für eine Person.
- **root** ändert die Rolle (Neustart nötig, fällt als Abweichung und im Protokoll auf).

Entkoppeln in der Oberfläche trennt nur das Vertrauen zum Test; die Sperre bleibt.

**Fail-closed:** Kann der Kern den Sperrzustand (Rolle, Übergang, Notfall) nicht sicher bestimmen – etwa Datenbank unlesbar, Zeit unplausibel –, antworten alle gesperrten Routen `409 landscape_locked`.

**Umsetzung zentral im Kern:** Jede schreibende Route ist in einer Tabelle als `anpassung` oder `daten` eingeordnet. Ein Test schlägt fehl, solange eine Route fehlt (Muster wie `standConfigKeys`), **und** zur Laufzeit gilt eine schreibende Route ohne Eintrag als gesperrt. Dieselbe Middleware gilt für HTTP-API, Modul-Verwaltung, Befehle über `core.sock` (Terminal), WebSocket-Upgrades und künftige MCP-Schreibwerkzeuge. Gesperrte Routen antworten `409 landscape_locked` mit Hinweis „Im Testsystem ändern und transportieren“ und Link.

| Gesperrt (Anpassung) | Frei (Daten und Betrieb) |
| --- | --- |
| Module installieren, aktualisieren, entfernen; Katalog-Import im Kern; Restore eines Moduls **mit anderer Version** | Module anhalten/starten, Backups, Restore der Daten eines Moduls bei gleicher Version (Betrieb, protokolliert) |
| Rollen anlegen, umbenennen, Rechte ändern, löschen | Rollen **zuweisen** und entziehen (Person = Daten) |
| Datei-Transport (`/api/v1/transport/plan|apply` mit Upload) | Mitglieder, Konten, Einladungen, Zugehörigkeiten, Termine, Postfach |
| Kern-Update ohne Auftrag | DSGVO-Werkzeuge, Export, Import von Mitgliedern |
| Gruppen-Definitionen, Rolle → Gruppe, Abteilungsbaum, Beitragsarten (sobald da) | Prüfprotokoll lesen, Terminal (Rechte wie heute) |
| Landschafts-Einstellungen (Vier-Augen, Benachrichtigung, Wartezeit, Notfall-Fristen) – auch im Notfall | TLS-Status, Domain-Prüfung, Entkoppeln |
| später: Einstellungen aus der Datenbank, Einstellungen in Modulen (über Claim `landscape_locked`, das Modul sperrt sich selbst) | – |

**Bewusste Ausnahme (E11):** Bis der Vertrag für Modul-Einstellungen da ist, sperren Module ihre eigenen Einstellungen **nicht**. Das ist eine ausdrückliche Abweichung von „alle Änderungen über das Testsystem“, keine Lücke; Drift-Meldungen für Modul-Einstellungen gibt es erst mit E11.

**Was die Sperre nicht kann:** root auf dem Server (`vos-core config set`, `vos-supervisor install`). Das ist gewollt (letzter Ausweg). Solche Änderungen fallen als **Abweichung** auf: Die Produktion vergleicht ihren Stand nach jedem Start und täglich mit dem Stand nach dem letzten Import und meldet Unterschiede auf der Startseite der Verwaltung und im Prüfprotokoll (`landscape.drift`).

## 8. Notfall-Änderung

- Nur Konten mit Rolle `admin` (nicht schon `core.transport.apply`), frische Bestätigung, **Grund** (Pflicht, 20–500 Zeichen), Dauer 15 Minuten bis 8 Stunden (Standard 1 Stunde).
- **Benachrichtigung aller `admin`-Konten ist Pflicht** und geht **vor** dem Aktivieren hinaus (Postfach und E-Mail, nicht abschaltbar). Scheitert die Zustellung, wird die Notfall-Änderung trotzdem aktiv, mit Vermerk im Protokoll und auf der Startseite.
- Hebt die Sperre nur **für diese Person** und nur für die Dauer auf, **nie für Landschafts-Einstellungen** (Vier-Augen, Benachrichtigung, Wartezeit E1, Kopplung, Notfall-Fristen). Jede einzelne Änderung braucht weiter die frische Bestätigung. Rotes Band „Notfall-Änderung aktiv bis 15:30 – Grund …“ in Kern und Modulen, für alle Verwaltenden sichtbar.
- Bei eingeschaltetem Vier-Augen (E7) bestätigt eine zweite Person die Notfall-Änderung nachträglich; bis dahin steht eine Warnung auf der Startseite.
- Prüfprotokoll `landscape.emergency.open|close` plus die normalen Einträge jeder Änderung, mit Verweis auf die Notfall-ID.
- Nach dem Ende entsteht ein **Rückstand**: Die Änderungen (Unterschied des Stands vor und nach) stehen in der Produktion als „Muss zurück in den Test“. Die nächste Systemkopie bringt sie in den Test; erst dann gilt der Rückstand als erledigt. Solange er offen ist, zeigt jede Freigabe eine Warnung, sperrt aber nicht (sonst blockiert ein vergessener Rückstand jeden Sicherheitsfix).

## 9. Systemkopie und Abgleich Produktion → Test

**Was wird kopiert:** der Stand der Produktion mit allen transportierbaren Objekten (Abschnitt 5) – Modul-Versionen, Rollen-Definitionen, Konfiguration der Positivliste, später Struktur. Der Test spielt ihn ein wie einen Auftrag, **ohne Sperre und ohne Vier-Augen**, mit Backup des Tests vorher. Module, die nur im Test stehen und in keinem offenen Auftrag sind, bleiben stehen (Hinweis); offene Aufträge bleiben erhalten, ihre Basis wird aktualisiert, Konflikte werden angezeigt.

**Wann:** Knopf „Systemkopie holen“ im Test; automatisch monatlich (E8); automatisch nach jedem erfolgreichen Import (die Produktion meldet dem Test „importiert“, der Test holt dann den Stand).

**Personen im Test (DSGVO):**

- **Keine echten Personen** (E13). Im Test laufen per Definition Module, die die Produktion noch nicht geprüft hat; ein solches Modul mit `core.members.read` und Egress könnte echte Mitglieder abziehen. Deshalb gibt es **keinen** Weg, Mitgliederdaten der Produktion in den Test zu bringen, und keinen Endpunkt in der Produktion, der sie herausgibt.
- Der Test bringt einen **Testdaten-Generator** mit (erfundene Mitglieder, Abteilungen, Termine; eindeutig als „Beispiel“ erkennbar, `example.org`-Adressen).
- **Option „pseudonymisiert“ (später, eigene Entscheidung):** Struktur und Zahlen der Produktion ohne Namen, E-Mail, Anschrift, IBAN, Geburtsdatum. Bleibt personenbezogen (Art. 4 Nr. 5 DSGVO). Voraussetzungen für eine spätere Freigabe stehen unter „Später“ (Abschnitt 14).
- Konten im Test entstehen nur über die Anmeldung über die Produktion (Abschnitt 10), mit pseudonymer Kennung und Anzeigename; Löschfrist: 90 Tage ohne Anmeldung, und sofort, wenn das Konto in der Produktion gelöscht wird oder das Recht `core.landscape.test` verliert (Back-Channel-Logout/Erase wie bei Modulen). Das lokale Notfall-Konto des Tests ist davon ausgenommen.

## 10. Oberfläche

- **Umschalter** in der oberen Leiste (Kern und Module, `web/topbar`): segmentierter Schalter „Produktion | Test“, nur für Konten mit Zugang zu beiden (Recht `core.landscape.switch`, ab Werk bei `admin`; E14). Er öffnet denselben **Pfad** (nur `location.pathname`, nie Query oder Fragment – dort stehen Einladungs- und Wiederherstellungs-Token) im anderen System; die Zieladresse entsteht mit `new URL(pathname, peer_url)` und muss denselben Origin wie `peer_url` haben, sonst Startseite der Verwaltung. Link ohne Referrer.
- **Markierung des Tests:** dauerhaftes Band oben „TESTSYSTEM – Änderungen hier wirken nicht im Verein“, in den Fehler-/Warnfarben aus den Material-Tokens (keine feste Farbe), dazu `[Test]` vor jedem Seitentitel und ein eigenes Favicon. Auch auf Anmelde- und Einrichtungsseite und in jeder Modul-Oberfläche über die Leiste. Kann nicht abgeschaltet werden. Das Band ist eine **Hilfe gegen Verwechslung, keine Sicherheitsgrenze** (ein Modul kann es mit eigenem CSS verdecken); verlässlich sind die Adresse und die Anmeldeseite des Kerns. So steht es in der Hilfe.
- **Markierung der Produktion:** Kennzeichen „Produktion“ im Umschalter, kein Band (Alltag soll ruhig aussehen). Bei Notfall-Änderung rotes Band.
- **Anmeldung am Test über die Produktion (OIDC):** Der Test ist OIDC-Client der Produktion (eingerichtet bei der Kopplung, Weiterleitungs-URI aus der geprüften Adresse). Zugang hat, wer in der Produktion `core.landscape.test` hat **und einen zweiten Faktor eingerichtet hat** – für den Client „Test“ stellt die Produktion Codes nur dann aus. Die Produktion gibt dafür neu `amr` (z. B. `hwk`, `otp`) und `auth_time` aus; der Test verlangt einen zweiten Faktor in `amr` und lehnt sonst ab. **Kein stilles `prompt=none`**, bevor das Konto in der Produktion einmal ausdrücklich zugestimmt hat („Testsystem … darf Ihre Anmeldung nutzen“, widerrufbar); danach kommt man ohne weitere Eingabe zurück. **Frische Bestätigung im Test** (Melden eines Auftrags, Systemkopie, Kopplung) läuft über `max_age=0` bzw. `prompt=login`: Die Produktion verlangt erneut Passkey oder Code, der Test prüft `auth_time`. Im Test gibt es zusätzlich ein lokales Notfall-Konto (für Ausfall der Produktion), das `vereinos-setup-test` anlegt.
- **Seiten:** *Verwaltung → Systemlandschaft* (Kopplung, Zustand, Abweichungen, Notfall-Änderung, Systemkopie), *Verwaltung → Transport* wird zur Liste der Aufträge (Test: erstellen/melden; Produktion: abholen/freigeben/importieren). Der Datei-Upload bleibt für Einzelsysteme und als Ausweg ohne Kopplung (in der Produktion gesperrt).
- Assistenten mit „Später“ und „Jetzt nicht“ (Kopplung, erste Systemkopie), alle Texte über i18n (de + en), Hilfe-Seiten in `docs/hilfe/{de,en}/`. Die Hilfe empfiehlt eine eigene Domain für den Test (E5) und erwähnt, dass ein übernommener Test Passkeys für `<domain>` im Authenticator anlegen kann (verwirrend, aber ohne Zugang zur Produktion).

## 11. Kern-Updates in der Landschaft

1. Neues Release erscheint. Im **Test** löst eine Person das Update aus (Variante B: `vos-upgrade` wie heute; Variante A: Test-Modus von `vos-upgrade`, Abschnitt 3.2).
2. Der Test läuft mit der neuen Version; der Auftrag „Kern-Update auf 2026.12.0“ entsteht automatisch und enthält **nur die Zielversion**. Er kann erst gemeldet werden, wenn der Test **mindestens 24 Stunden** gesund lief (E1; bei Releases mit Kennzeichen „Sicherheit“ 1 Stunde). Das Kennzeichen kommt nur aus den **signierten Release-Daten**, nie aus dem Auftrag. Die Gesundheit meldet der Test selbst – für die Produktion ist sie ein **Hinweis, keine Prüfung**.
3. Die **Produktion** holt den Auftrag, lädt das Paket **selbst von `release_url`** wie heute (nie vom Test), prüft Signatur und Version gegen ihr installiertes `allowed_signers`, Freigabe wie oben, dann `vos-upgrade` mit Rückweg wie heute. Hinweis, wenn das Release-Manifest Änderungen an Maintainer-Skripten, Units oder Abhängigkeiten kennzeichnet (im Test bei Variante A nicht geprüft).
4. Module, die die neue Version braucht, kommen danach als normaler Auftrag.

Updates von Debian (Docker, Kernel, Bibliotheken) laufen weiter über `unattended-upgrades` und betreffen beide Instanzen gleichzeitig; das gehört nicht in die Landschaft (Hinweis in der Hilfe).

## 12. Migration bestehender Einzelinstallationen

- Nach dem Update auf die Version mit Landschaft bleibt alles wie bisher (Rolle „Einzelsystem“, keine Sperre).
- *Verwaltung* zeigt einen Assistenten „Testsystem einrichten“: Variante A (auf demselben Server: ein Befehl als root, `sudo vereinos-setup-test`, der Benutzer, Units, Kopie und Kopplung anlegt, `landscape_role = production` mit `landscape_lock: "pending"` setzt und die erste Systemkopie macht) oder Variante B (zweiter Server: Anleitung, Rolle durch root auf beiden Servern, Kopplung in der Oberfläche).
- „Später“ erinnert; „Jetzt nicht“ ist hier die **ausdrückliche Entscheidung „ohne Testsystem“**: mit frischer Bestätigung, Grund (optional) und Eintrag im Prüfprotokoll `landscape.standalone_confirmed`. Danach kein Hinweis mehr, im Menü jederzeit wieder startbar.
- Neue Installationen: `install.sh --test same-server|separate|none`; `none` nur mit `--without-test` als ausdrückliche Bestätigung (ohne Terminal Pflicht). Standard im Dialog ist „same-server“, wenn der Speicher reicht.

## 13. Risiken

| Risiko | Gegenmaßnahme |
| --- | --- |
| Komplexität für Laien-Vereine | Assistenten, ein Befehl für Variante A, Übergang `pending` bis zur ersten Systemkopie |
| Speicher und Platte bei Variante A | eine Slice mit harten Grenzen inkl. Docker-Benutzer, `MemoryLow` und OOM-Vorrang für die Produktion, Platten-Wächter, Test schläft, Warnung in `install.sh`, Messung unter Druck im Job 9a |
| Gemeinsamer Kernel/`apt` bei Variante A | ehrlich dokumentieren; Variante B für höhere Ansprüche |
| root-Dienst `vos-upgrade` für zwei Instanzen | eigener Test-Modus ohne `apt`/`dpkg -i`, Instanz nur aus Unit-Namen, Pflicht-Test „Produktion unverändert“ |
| SNI-Weiterleitung gefährdet Stabilität der Produktion | eigene Grenzen, Peek-Timeout, Fuzz-Tests, Socket statt TCP |
| Gleiche Site Test/Produktion | exakte `Origin`- und WebAuthn-Origin-Prüfung, `__Host-`-Cookies auch in Modulen; eigene Domain wählbar (E5) |
| Sperre zu streng, Notfall wird Alltag | Notfall-Zähler auf der Startseite; Daten bleiben frei; Rückstand sichtbar |
| Übernommenes Admin-Konto umgeht Sperre | Sperre an Rolle (root), Entkoppeln ohne Wirkung auf Sperre, Notfall ohne Landschafts-Einstellungen, Pflicht-Benachrichtigung |
| Abweichung durch root-Befehle | tägliche Drift-Erkennung, Meldung |
| Einstellungen in Modulen nicht transportierbar | ausdrückliche Ausnahme bis E11 |
| Ausfall des Tests blockiert dringende Fixes | Notfall-Änderung; Produktion arbeitet ohne Test normal weiter |
| Verlust des Landschaftsschlüssels | im Kern-Backup; sonst neu koppeln |
| Zwei Wege (Datei und Auftrag) driften auseinander | beide nutzen `stand.Plan` und `apply`; der Datei-Weg ist in der Produktion gesperrt |
| Test besteht, Produktion scheitert (Maintainer-Skripte) | Kennzeichen im Release-Manifest, Hinweis bei der Freigabe |

## 14. Aufteilung in Jobs (Reihenfolge)

1. **Instanzrolle, Markierung, Umschalter (Link)** – Konfiguration `landscape_role`/`landscape_peer_url` (nur root), Band im Test, Umschalter als Link. Klein, ohne Kopplung, sofort nützlich für Variante B. *(spec.md)*
2. **Kopplung** – Landschaftsschlüssel, `/.well-known/vereinos-landscape`, `vos-core landscape init|export-key|trust`, Pairing mit Einmal-Code, Nachweis der Kontrolle, Fingerabdruck beidseitig, SSRF-Schutz, Entkoppeln (ohne Wirkung auf die Sperre), Prüfprotokoll. Pflicht-Tests gleiche Site: WebAuthn mit Origin des Tests abgelehnt, keine related origins; Regel `__Host-` und Origin-Prüfung für Module in `sdk/` und `vosconform`.
3. **Anmeldung am Test über die Produktion** – Test als OIDC-Client, `amr`/`auth_time`, nur Konten mit zweitem Faktor, Zustimmung vor `prompt=none`, `max_age`/`prompt=login` für frische Bestätigung, Rechte `core.landscape.test`/`switch`, Konten im Test entstehen bei Anmeldung, Löschung, Notfall-Konto.
4. **Transportaufträge im Test** – Auftrag aus Unterschied erstellen, Testnachweis, signieren, melden (frische Bestätigung), zurückziehen; Endpunkt zum Abholen.
5. **Abholen, Freigabe, Import in der Produktion** – Prüfung, Plan, Angaben des Tests als reiner Text „nicht geprüft“, Freigabe, Vier-Augen, Kern-Backup vor Import, Modul-Installation mit `core.modules.manage` und `publisher`-Prüfung, Rückmeldung, Historie mit Frist und `/vos/records`.
6. **Systemkopie und Abgleich P → T** – Knopf, monatlich, nach Import; Testdaten-Generator.
7. **Sperre der Produktion und Notfall-Änderung** – Sperre an `landscape_role`, `pending`, fail-closed, Routentabelle mit Pflicht-Test und Laufzeit-Standard „gesperrt“ für alle Wege (HTTP, `core.sock`, WebSocket, MCP), `409 landscape_locked`, Notfall mit Pflicht-Benachrichtigung und ohne Landschafts-Einstellungen, Rückstand, Drift-Erkennung. Erst nach 5 und 6, sonst steht die Produktion still.
8. **Kern-Update in der Landschaft** – Auftragsart Kern-Update (nur Zielversion), Wartezeit, Sicherheits-Kennzeichen aus signierten Release-Daten, Hinweis auf Maintainer-Skripte.
9. **Ein Server:**
   - **9a** Benutzer, Ordner, Slice, Grenzen, Platten-Wächter, Messung unter Druck. Dateien: neu `packaging/systemd/vos-core@.service`, `vos-supervisor@.service`, `vos-docker@.service`, `vos-core-backup@.service`/`.timer`, `vos-supervisor-backup@.service`/`.timer`, `vereinos-test.slice`, Drop-in für `user-<uid>.slice`; geändert `packaging/sysusers.conf`, `packaging/tmpfiles.conf`, `packaging/maintscripts/{preinst,postinst,prerm,postrm}`, `packaging/build-deb`, `packaging/check-units`, `packaging/packaging_test.go`. Die neun heutigen Units bleiben unverändert.
   - **9b** SNI-/ACME-Weiterleitung (eigener Umfang nach 3.2: fragmentierter ClientHello, Peek-Timeout, Schließen beim Durchreichen, Grenzen, Fuzz-Tests, Unix-Socket mit PROXY v2, 421, `trusted_proxies`-Prüfung), DNS-Prüfung `*.test.<domain>`.
   - **9c** Test-Modus von `vos-upgrade` (eigene Template-Units, `dpkg-deb -x`, Instanz aus Unit-Namen, Signatur gegen `allowed_signers` der Produktion, Rückweg, Pflicht-Test). **Groß**, Umfang vergleichbar mit #19c; vor dem Bau eigenes Security-Review der Spec.
   - **9d** Test schläft.
10. **`install.sh` und Migration** – `--test`, `vereinos-setup-test`, Assistent „Testsystem einrichten“ mit ausdrücklicher Entscheidung.
11. **Struktur transportieren (E7 Vereinsstruktur, „Teil 3b“)** – Gruppen, Rolle → Gruppe, Abteilungen, Beitragsarten über `key`.

Später: Modul-Einstellungen per Vertrag (E11), Module entfernen per Auftrag, Datenbank-Einstellungen per Positivliste, drei Stufen (Entwicklung/Test/Produktion), eigener datenloser Eingangsdienst als eigene Unit statt Weiterleitung im Kern. **Pseudonymisierte Kopie** mit eigener Entscheidung; Mindestbedingungen dann: Produktion schiebt einmalig, ausgelöst in der Produktion, verschlüsselt an den Landschaftsschlüssel des Tests (kein Abhol-Endpunkt); nur solange im Test genau die Module der Produktion mit denselben Versionen und Zustimmungen laufen und kein zusätzliches Modul mit Egress; Backups des Tests ausgeschlossen oder mit derselben Frist; Löschung und Auskunft der Produktion an den Test weitergeleitet; Hinweis auf DSFA und Zweckänderung (Art. 6 Abs. 4 DSGVO); Bedrohungsmodell anpassen.

## 15. Entscheidungen

**Entschieden 2026-11-16 (Maintainer):** alle Empfehlungen angenommen, E1 und E8 mit Ergänzung (fett markiert).

| # | Frage | Empfehlung |
| --- | --- | --- |
| E1 | Wartezeit im Test vor einem Kern-Update in der Produktion? | 24 h, bei Sicherheits-Releases 1 h; Kennzeichen nur aus signierten Release-Daten. Wartezeit änderbar nur per Auftrag oder root, nie im Notfall. **Ergänzung Maintainer – dringender Weg („Urgent Call“):** Ist die Produktion nach einem Transport oder Kern-Update gravierend gestört, gibt es zwei Wege ohne Wartezeit: (a) Rückgängig machen des letzten Transports bzw. Kern-Updates jederzeit (Rückweg auf den Stand vor dem Import, wie bei #19c); (b) dringender Korrektur-Transport bzw. dringendes Kern-Update aus dem Test ohne Wartezeit. Beides nur `admin`, Grund Pflicht, frische Bestätigung, Benachrichtigung aller Admins vorab, Prüfprotokoll; Vier-Augen (falls an) nachträglich. Die Notfall-Änderung aus Abschnitt 8 bleibt zusätzlich. |
| E2 | Eingang bei einem Server: SNI-Weiterleitung im Kern oder vorgeschalteter Proxy (Caddy/HAProxy)? | SNI-Weiterleitung im Kern (Standardbibliothek, keine neue Abhängigkeit, Produktion sieht keinen Klartext), als eigener Job 9b mit Grenzen, Peek-Timeout, Fuzz-Tests, Unix-Socket mit PROXY v2 und 421. Eigener Eingangsdienst als spätere Option. |
| E3 | Wie läuft der Test auf einem Server mit eigener Kern-Version? | Programme aus dem signierten Paket mit `dpkg-deb -x` nach `/usr/lib/vereinos/instances/test/<version>/` – über einen **neuen Test-Modus** von `vos-upgrade` (heute nur `apt-get`), eigene Template-Units, Instanz nur aus Unit-Namen, nie `apt`/`dpkg -i`, Signatur gegen `allowed_signers` der Produktion. Kein Container für den Kern. |
| E4 | Mindestspeicher für Test auf demselben Server? | Empfehlung 4 GB; unter 3,5 GB Warnung, unter 1,8 GB nur Variante B. Voraussetzung: Slice inkl. Docker-Benutzer mit harten Grenzen und Platten-Wächter (3.3). Leitplanke „2 vCPU, 4 GB mit Kern + 5 Modulen“ gilt für die Produktion allein; das in architektur.md ergänzen. |
| E5 | Test unter `test.<domain>` oder eigene Domain? | `test.<domain>` als Standard (ein DNS-Eintrag mehr), eigene Domain wählbar und in der Hilfe als sicherere Wahl empfohlen; exakte `Origin`- und WebAuthn-Prüfung Pflicht. |
| E6 | Holt die Produktion Aufträge automatisch (Zeitplan) oder nur auf Knopf? | Alle 15 Minuten nachsehen (mit SSRF-Schutz und Grenzen aus 4.2) und Hinweis zeigen; **einspielen nie automatisch**. |
| E7 | Vier-Augen-Prinzip Standard an oder aus? | Aus, je Verein einschaltbar (nur per Auftrag oder root); vorgeschlagen ab zwei Konten mit `core.transport.apply`. Notfall-Änderung umgeht es nicht still (nachträgliche Bestätigung). |
| E8 | Systemkopie monatlich automatisch – auch wenn offene Aufträge im Test liegen? | Ja, offene Aufträge bleiben, Konflikte werden angezeigt; Zeitpunkt einstellbar. **Ergänzung Maintainer:** Abstand frei einstellbar (täglich, wöchentlich, monatlich oder eigener Abstand in Tagen, mindestens 1 Tag), dazu jederzeit per Knopf; Einstellung in der Produktion durch `admin` mit frischer Bestätigung, im Prüfprotokoll. |
| E9 | Lebensdauer der Landschaftsschlüssel? | Keine Ablaufzeit; Wechsel/Widerruf durch Entkoppeln (Sperre bleibt) und Neukoppeln; Fingerabdruck sichtbar in beiden Systemen. |
| E10 | Konfiguration aus `core.json` bleibt Handschritt? | Ja für Variante B; bei Variante A später ein root-Helfer für die Positivlisten-Werte, wenn Bedarf belegt ist. |
| E11 | Modul-Einstellungen transportierbar machen? | Ja, als optionaler Vertrag mit Positivliste im Manifest; eigener Konzept-Job nach Job 7. Bis dahin **ausdrückliche Ausnahme**: Module sperren ihre Einstellungen nicht, Drift dafür erst mit E11. |
| E12 | Aufbewahrung der Auftrags-Historie? | Gleiche Frist wie das Prüfprotokoll (heute 1 Jahr); Konto-ID beim endgültigen Löschen durch Platzhalter ersetzt; Eintrag in `/vos/records`; keine Konto-IDs in der Rückmeldung an den Test. |
| E13 | Echte Mitgliedsdaten im Test erlauben? | **Nein**, bis die pseudonymisierte Kopie mit eigener Entscheidung kommt (Bedingungen in Abschnitt 14, „Später“). |
| E14 | Zählt der zweite Faktor der Produktion bei der Anmeldung am Test? Wer darf umschalten? | Ja, **nur mit Auflagen**: Produktion gibt `amr` und `auth_time` aus und stellt dem Client „Test“ nur Codes für Konten mit zweitem Faktor aus; Test verlangt zweiten Faktor in `amr`; frische Bestätigung über `max_age`/`prompt=login`; kein `prompt=none` vor Zustimmung. Umschalten und Test-Zugang ab Werk nur `admin`, als eigene Rechte vergebbar. |

## 16. Review 2026-11-16: eingearbeitet

Security-Review (`review-security-konzept.md`, Befunde 1–20, Bewertungen E1–E14) und Code-Review (`review-code-konzept.md`, Befunde 1–5) sind vollständig eingearbeitet: Sperre an `landscape_role` mit Übergang `pending`, fail-closed und Laufzeit-Standard (§7); Echtdaten im Test Nein (§9, E13); `vos-upgrade` richtiggestellt, Test-Modus als eigener Umbau 9c (§3.2, E3); Modul-Installation mit `core.modules.manage` und `publisher` (§5); Kopplung mit Nachweis der Kontrolle, SSRF-Schutz, Fingerabdruck beidseitig (§4.2, §4.3); OIDC mit `amr`, `auth_time`, Zustimmung, `max_age`/`prompt=login` (§10, E14); SNI-Weiterleitung als eigener Umfang (§3.2, 9b); Ressourcen inkl. Docker-Benutzer, harte Grenzen, OOM, Platte (§3.3); Angaben des Tests als reiner Text (§6); Notfall ohne Landschafts-Einstellungen, Pflicht-Benachrichtigung (§8); niedrige Befunde (WebAuthn, Modul-Cookies, Umschalter-Pfad, Band, Kern-Update-Herkunft, Restore, Socket-Rechte, Historie-Frist, Maintainer-Skripte, E11-Ausnahme, Dateiliste 9a). Spec Job 1 angepasst (Umschalter, `ParsePublicURL`, Durchleitung `auth/status`, Kriterium 5, Hilfe).

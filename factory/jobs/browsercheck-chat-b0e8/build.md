## Runde 1
Status: FERTIG
Commits: 47380e9 browsercheck: run the chat module with --module chat
Geändert:
- `scripts/browsercheck`: `--module chat` (`rights=""`, Probe mit `-members-optional`), Hilfetext nennt imkerei und chat, `--module chat --break-secret` wird mit Exit 2 und Begründung abgelehnt; Speicher und CPU weiter aus `module.json` (96 MB, 0,5), `IMKEREI_*` bleiben gesetzt, `route_module` unverändert.
- `core/cmd/vos-testcore/testcore.go`: leere Rechte nur bei Manifest ohne `provides.rights`; Attrappen `POST /api/v1/module/notifications` und `/counters` (`discard`: Basic-Auth über `clientOK`, sonst 401; höchstens 64 KiB lesen und verwerfen, 202 ohne Body, nichts geloggt, Verzeichnis-Status bleibt unberührt); `Status.exitCode(membersOptional)`.
- `core/cmd/vos-testcore/main.go`: `probe [-members-optional]` (`probeCmd`, falsches Argument ist Exit 3), Usage und Flag-Text zu `-rights`.
- `core/cmd/vos-testcore/testcore_test.go`: tabellengetrieben `TestNewChecksRights` (leer mit/ohne `provides.rights`, fremdes Recht beim Chat), `TestRunEmptyRights`, `TestDiscard` (beide Attrappen × richtiges/falsches/kein Secret/fremder Client/großer Body, Antwort ohne Body-Inhalt, 405 bei GET), `TestStatusExitCode` und `TestStatusCallsHealthWithCallToken` mit `-members-optional`, `TestProbeCmdArgs`.
- `core/cmd/vos-testcore/browsercheck_test.go`: Checkout-Attrappe hat auch `modules/chat`; `TestBrowsercheckChat` prüft mit Docker-Stub leeres `-rights`, `--memory 96m`, `probe -members-optional`, `VOS_E2E_MODULE=chat` und die Ablehnung von `--break-secret` vor Docker.
- `web/e2e/Dockerfile`, `Dockerfile.dockerignore`: Locale-Dateien des Chats in den Runner.
- `web/e2e/flows/chat/steps.ts`: `t`, `bar`, `signIn`, `message`, Knöpfe der beiden Menüs ⋮, `openMenuByKeyboard`.
- `web/e2e/flows/chat/grundablauf.spec.ts`: Ablauf `chat/grundablauf` mit den sechs Schritten der Spec, 7× `vos.check`.
- `docs/browserpruefung.md`: Aufruf, Laufzeit, Attrappen, Testperson ohne Rechte, Fehlerzeile zu `--break-secret`, Chat-Grenzen unter „Was nicht geprüft wird“, Tastatur-Absatz, Ablaufzeile, „Neuen Ablauf anlegen“ Punkt 5.

Prüfungen:
- `./scripts/check` – grün (inkl. e2e typecheck und unit).
- `./scripts/browsercheck --module chat` – Exit 0, `chat/grundablauf` und `sdk/nav` 8/8 grün, Selbsttest erkannt axe/console/csp/overflow, `csp.module` gesetzt. Kalt (nach Bau) 42 s, warm 12 s. `module.log` ohne Warnung (kein 404/401), `docker ps --filter name=vos-bc-` danach leer.
- `--module chat --flow grundablauf` und `--flow chat/grundablauf` – je nur `chat/grundablauf`, 4/4 grün.
- `--module chat --break-secret` – Exit 2 mit Begründung (AK 7, Variante: ausdrücklich abgelehnt und dokumentiert).
- Gegenprobe (lokal, zurückgenommen): `console.error('browsercheck test')` in `App` → Exit 1, Befund Konsole „in 4 Läufen: alle 4 Projekte“.
- `./scripts/browsercheck` (Imkerei) – Exit 0, 80/80 grün (274 s).
- `./scripts/browsercheck --core` – Exit 0, 28/28 grün (69 s).
Protokolle: `WT/.cache/browsercheck/{chat1,chat-warm,flow-a,flow-b,gegenprobe,imkerei,core}/`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Abweichung von der Spec, die sie nicht vorsah: Die Probe des Testkerns wartete bisher auf einen erfolgreichen Abruf des Mitgliederverzeichnisses. Der Chat ruft es erst auf `/neu` ab, der Aufbau wäre also nach 60 s mit Exit 2 gescheitert. Deshalb `probe -members-optional` (nur für den Chat gesetzt): bereit, sobald `/vos/health` antwortet; ein bereits abgelehnter Abruf bleibt Exit 3. Die Imkerei ist unverändert.
- Die Attrappen setzen den Verzeichnis-Status bewusst nicht auf `refused` und loggen nichts (Spec: „nichts wird geloggt“), auch nicht bei falschem Secret.
- axe meldet nur Hinweise (ungeprüft): `aria-valid-attr-value` an beiden ⋮-Knöpfen bei offenem Menü (`aria-controls` mit `useId`-Wert) und `color-contrast` am Tagestrenner unter dem offenen Menü am Handy. Kein Befund, daher kein Eingriff in den Chat.
- `TestRunEmptyRights` ruft für den Chat nur `New` mit leeren Rechten, nicht `run`, denn `run` würde auf 127.0.0.1:8399 lauschen (auf dem Rechner belegt).

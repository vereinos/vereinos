# Wartezeit der Modul-Adresse nach dem Hinzufügen ehrlich anzeigen

## Ziel
Mit `"tls": "acme"` ist die Seite eines neu hinzugefügten Moduls bis zu 5 Minuten nicht erreichbar. Der Grund: Der Zertifikats-Manager liest neue Hosts nur alle 5 Minuten (`syncInterval`) und bestellt erst danach das Zertifikat. Der Fertig-Dialog meldet trotzdem „<Modul> ist bereit“, und „Einstellungen jetzt vornehmen“ und „Öffnen“ führen auf eine Browser-Fehlerseite. Nach diesem Job sagt die Oberfläche vorher und währenddessen ehrlich, dass man warten muss. Sie gibt die Knöpfe von selbst frei, sobald das Zertifikat da ist (Maintainer-Entscheidung 2026-12-18, Teil von 2026.12.6).

## Umfang
1. **Kern, Lesestelle** `GET /api/v1/modules/{id}/address` in `core/internal/modules` (über `h.manage(false, …)`, also Recht `core.modules.manage`). Antwort `200 {"tls": "acme"|"off", "state": "ready"|"waiting"|"paused"}`. Regeln:
   - `tls` ist nicht `acme`, oder das Modul hat keine Adresse (kein Eintrag in `URLs()`): `ready`.
   - Sonst wird der Host aus `URLs()[id]` gelesen:
     - Hat er ein gespeichertes Zertifikat mit `NotAfter` in der Zukunft: `ready` (auch wenn er `paused` ist, denn das Zertifikat wird weiter ausgeliefert).
     - Steht er ohne Zertifikat auf `paused`: `paused`.
     - Sonst, also `pending` oder noch nicht in `tls_hosts`: `waiting`.
   - Modul nicht registriert: `404 not_found`.
   - Neue Felder in `modules.Options`: `TLS string` und `CertState func(ctx, host) (certs.HostStatus, bool, error)`. Verdrahtet werden sie in `core/cmd/vos-core/modules_wiring.go` über das vorhandene `certs.Status`. Bei Bedarf kommt eine kleine Abfrage für einen einzelnen Host in `certs/store.go` dazu.
   - Die Antwort enthält nur diese zwei Felder: keinen Hostnamen, keinen Grund, keine Zeiten.
2. **Kern, Katalog:** Die Antwort von `GET /api/v1/modules/catalog` bekommt auf oberster Ebene `"address_wait": true|false`. Der Wert ist `true` genau bei `tls` = `acme`. Daran entscheidet der Assistent über den Hinweis vor dem Hinzufügen.
3. **Hinweis vor dem Hinzufügen** (`web/app/src/components/module-install-wizard.tsx`, Schritt „summary“): Hinweisfeld (Material-3-Container aus `web/ui`, keine Fußnote). Es erscheint nur bei `address_wait` und wenn der Katalogeintrag `ingress: true` hat. Wortlaut:
   - Titel und Text de wie vom Maintainer gebilligt (Auftrag, Teil 1), en sinngemäß.
   - Info-Symbol „Warum dauert das?“ als aufklappbarer Text (Knopf mit `aria-expanded`), kein Tooltip.
   - Link „Mehr dazu in der Hilfe“ auf `/hilfe/domain#modulseite`.
4. **Fertig-Dialog** (`module-install-finish.tsx`, `web/app/src/lib/module-next-steps.ts`): Nach erfolgreichem Hinzufügen fragt er `…/{id}/address` alle 5 s ab, höchstens 10 Minuten lang, nur solange der Dialog offen ist. Je Zustand:
   - `waiting`: Überschrift „<Modul> läuft“ (neuer Schlüssel neben `modules.finish.ready`) und Statussatz „Das Modul läuft. Seine Seite ist in bis zu 5 Minuten erreichbar. Bis dahin kann dein Browser eine Fehlermeldung zeigen. Das ist normal.“ in einer Region mit `aria-live="polite"`. In `modules.setup.offered` wird „ein paar Sekunden“ durch einen Wartezeit-Text mit „bis zu 5 Minuten“ ersetzt. Der alte Text bleibt für `tls` = `off`.
   - `ready`: Überschrift „<Modul> ist bereit“, Knöpfe frei. Die Live-Region meldet „Die Seite von <Modul> ist jetzt erreichbar.“
   - `paused`: Überschrift „<Modul> läuft“, Text: Die Adresse konnte nicht eingerichtet werden. Dazu ein Link auf Verwaltung → Verein → „Domain und Zertifikate“ (`/verwaltung/verein/domain`). Die Knöpfe bleiben gesperrt.
   - Ende nach 10 Minuten ohne `ready`: Die Abfrage hört auf. Der Text sagt „dauert länger als erwartet“ und verweist auf denselben Link. Ein Knopf „Erneut prüfen“ startet eine neue Runde.
   - Fehler der Abfrage (Netz, 5xx): Sie läuft weiter, ohne den Zustand zu ändern. `403`: Knöpfe frei wie heute (Annahme: Wer hinzufügen darf, hat das Recht; robust ist es trotzdem).
5. **Knöpfe in der Wartezeit:** „Einstellungen jetzt vornehmen“ und „Öffnen“ (heute `<a target="_blank">`):
   - Sie werden als Knopf mit `aria-disabled="true"` dargestellt, bleiben fokussierbar und haben kein `href`. Ein Klick tut nichts.
   - `aria-describedby` zeigt auf den sichtbaren Text „Die Seite wird noch eingerichtet, das dauert bis zu 5 Minuten“.
   - Erst bei `ready` werden sie zum Link wie heute. Ohne `ready` öffnet nichts einen neuen Tab auf die Adresse.
   - „Später“ und „Jetzt nicht“ bleiben unverändert.
6. **i18n:** Neue Schlüssel unter `modules.wizard.addressWait.*` und `modules.finish.address.*` in `web/app/src/locales/de.json` und `en.json`.
7. **Hilfe:** Neuer Abschnitt `## Warum eine neue Modulseite erst nach einigen Minuten geht {#modulseite}` in `docs/hilfe/de/domain.md`, en entsprechend mit demselben Anker. Er enthält die Erklärung aus „Warum dauert das?“ und, was bei „pausiert“ zu tun ist (Verweis auf `#pausiert`). Dazu kommt eine Zeile zur neuen Lesestelle in `docs/tls.md` (Abschnitt „In der Oberfläche“, API-Tabelle).

## Nicht im Umfang
- Schnellere Bestellung (Sofort-Sync nach `ingress set`): kommt ins nächste Release.
- Kein Ladebalken, kein Countdown.
- „Erneut versuchen“ für pausierte Hosts in der Oberfläche.
- „Öffnen“ auf der Modulkarte (`module-card.tsx`) und in der Modulliste: Dort gibt es keine Wartezeit-Anzeige (siehe „Später“).

## Akzeptanzkriterien
1. Kern-Test (`core/internal/modules`, tabellengetrieben): `GET …/{id}/address` liefert:
   - `ready` bei `tls` = `off`;
   - `ready` bei einem Modul ohne Adresse;
   - `waiting` bei einem Host, der nicht in `tls_hosts` steht, und bei `pending`;
   - `ready` bei gültigem Zertifikat (auch zusammen mit `paused`);
   - `paused` bei `paused` ohne Zertifikat;
   - `404` bei einem unbekannten Modul.
2. Kern-Test Rechte: ohne Anmeldung `401`; ohne `core.modules.manage` `403` (auch mit `core.system.read`); ein Modul-Token bekommt keinen Zugriff. Die Antwort hat genau die Felder `tls` und `state`.
3. Kern-Test: `catalog` liefert `address_wait` = `true` nur bei `tls` = `acme`.
4. Dialog-Test (vitest), Hinweis vor dem Hinzufügen: Mit `address_wait` und `ingress` steht im Schritt „summary“ das Hinweisfeld mit Titel, „Warum dauert das?“ (aufklappbar) und dem Link `/hilfe/domain#modulseite`. Ohne `address_wait` oder ohne `ingress` fehlt es.
5. Dialog-Test, Wartezeit: Zustand `waiting` zeigt „<Modul> läuft“ und den Statussatz in `aria-live`. Beide Knöpfe haben `aria-disabled="true"`, kein `href` und `aria-describedby` auf den Erklärtext. Ein Klick öffnet kein Fenster (`window.open` und Ankerklick werden geprüft).
6. Dialog-Test, freigeschaltet: Auf `waiting` folgt `ready` (Fake-Timer, Abfrage alle 5 s). Die Überschrift wird „<Modul> ist bereit“, die Knöpfe werden Links wie bisher, die Live-Region meldet die Freigabe. Danach gibt es keine weitere Abfrage.
7. Dialog-Test, pausiert: `paused` zeigt den Text „konnte nicht eingerichtet werden“ und einen Link auf `/verwaltung/verein/domain`. Die Knöpfe bleiben gesperrt.
8. Dialog-Test, ohne acme: `tls` = `off` (sofort `ready`) zeigt den bisherigen Dialog unverändert mit freien Knöpfen und ohne Wartetext.
9. Dialog-Test, Zeitende: Nach 10 Minuten `waiting` hört die Abfrage auf, es erscheinen der Text „länger als erwartet“ und „Erneut prüfen“. Beim Schließen des Dialogs endet die Abfrage (kein Timer bleibt übrig).
10. `module-next-steps.test.ts`: Die Schritte kennen den Adresszustand. „Öffnen“ und „Einstellungen“ sind nur bei `ready` aktiv.
11. Alle neuen Texte gibt es in de und en (Prüfung auf Vollständigkeit der Locale-Dateien grün). Es gibt keine festen Farben, und `./scripts/check` ist grün.
12. Die Hilfe-Seiten de und en haben den Abschnitt mit Anker `modulseite`. Der Link-Test der Hilfe findet ihn.
13. Browsercheck: Der vorhandene Modul-Hinzufügen-Ablauf läuft mit dem Testkern (dort `tls` = `off`) unverändert grün. Ein zusätzlicher Fall mit `page.route` auf `…/address` (`waiting`, dann `ready`) prüft axe ohne Befund bei 360 px und am Desktop, hell und dunkel. Wo der Ablauf fehlt, reicht der vitest-Nachweis, und der Bericht nennt die Lücke.

## Sicherheit & Datenschutz
- Recht ist `core.modules.manage`, genau wie beim Hinzufügen. Module haben keinen Zugriff, denn der Pfad liegt unter `/api/v1/modules` mit Kontoanmeldung.
- Keine neuen Daten, keine Speicherung, keine Protokollzeile je Abfrage. Es gibt keine personenbezogenen Daten.
- Die Antwort verrät weder Host noch Grund noch Zeiten. Diese Angaben bleiben auf der Domain-Seite hinter `core.system.read`.
- Abfragelast: höchstens eine Anfrage alle 5 s je offenem Dialog, Ende nach 10 Minuten, nur ein Lesezugriff auf die SQLite-Datenbank.

## Bedienung
- Der Assistent behält „Später“ und „Jetzt nicht“. Der Hinweis steht im Schritt „summary“ vor „Hinzufügen“.
- Gesperrte Knöpfe bleiben per Tastatur erreichbar und werden vorgelesen (`aria-disabled` plus Erklärtext). Zustandswechsel werden über `aria-live="polite"` angesagt, der Fokus springt dabei nicht.
- Die Oberfläche enthält keine Serverbefehle, also auch kein `vos-core tls retry`. Bei „pausiert“ verweist sie auf die Domain-Seite, die das erklärt.
- Vokabular: „Administration“ und „Verwaltung → Verein“, keine Fachbegriffe außer „Zertifikat“ (wird im Info-Text erklärt).

## Vorbild
Home Assistant zeigt nach dem Einrichten einer Integration „wird eingerichtet“ und erst dann die Geräte. YunoHost meldet bei neuen Domains offen, dass das Zertifikat noch fehlt. Wir übernehmen den ehrlichen Zwischenzustand statt „fertig“.

## Später
- Sofort-Sync des Zertifikats-Managers nach `ingress set`. Dann sinkt die Wartezeit auf unter 1 Minute, und die Texte werden angepasst.
- Wartezustand auch auf der Modulkarte und an „Öffnen“ in der Modulliste.

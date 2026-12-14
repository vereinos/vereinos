# UX-Review Runde 2

## Befunde zu Runde 1

1. **UX 1 [mittel, aus Runde 1] – behoben.** `docs/hilfe/{de,en}/module.md`: Der Abschnitt „Anmeldung einrichten“ (`#anmeldung`) steht jetzt direkt hinter „Nach dem Installieren“ (`#nach-dem-installieren`), beide Anker bleiben erhalten. „Nach dem Installieren“ beschreibt zuerst den neuen, automatischen Weg korrekt: VereinOS richtet Adresse und Anmeldung selbst ein, die Karte zeigt „Öffnen“ ohne Neustart, und bei „Anmeldung nicht eingerichtet“ genügt der Knopf **Einrichten** (mit Passkey, kurzer Neustart nur des Moduls). „Anmeldung einrichten“ verweist jetzt zuerst auf genau diesen Knopf und grenzt den verbliebenen CLI-Weg klar auf die drei tatsächlichen Restfälle ein (Modul ohne eigene Oberfläche, `public_url` als IP-Adresse, Betrieb ohne Verwaltungsoberfläche) – deckungsgleich mit der Spec-Annahme „Automatisch eingerichtet werden nur Module mit `ingress`, und nur wenn `public_url` keine IP-Adresse ist“. Der zitierte Kartentext „Anmeldung nicht eingerichtet“ stimmt jetzt mit dem i18n-Wert (`modules.signInMissing`) überein, ebenso „Einrichten“ (`modules.setUp`). Beide Sprachfassungen sind parallel angepasst und bleiben bei 59 Zeilen (≤ 60). Ein Vorstand, der über Suche oder Lesezeichen landet, bekommt jetzt zuerst den einfachen, tatsächlich zutreffenden Weg genannt.

2. **UX 2 [niedrig, aus Runde 1] – behoben.** `core/internal/supervisor/supervisor.go`: Der Hinweis „vos-core oidc-client remove …“ (stdout und `log.Info`) steht jetzt ausschließlich im CLI-Befehl `remove`, nicht mehr in `removeModule`, das sich CLI und Job-Pfad teilen. `TestServeJobInstallAndRemove` und `jobs_test.go` (Zeile 180) prüfen explizit, dass die Zeile im Log eines über die Oberfläche ausgelösten Auftrags fehlt; `TestRemove` prüft weiterhin, dass die CLI sie zeigt. Damit sieht ein Admin im Log von `vos-supervisor serve` keinen überflüssigen, teils falschen Schritt mehr; beim direkten CLI-Aufruf (wo der Kern den Client nicht selbst aufräumt) bleibt der Hinweis sinnvoll erhalten.

Beide aus Runde 1 benannten Befunde sind damit sauber und ohne neue Nebenwirkungen behoben.

## Nebenbefund „Einrichten“-Knopf bei Modulen ohne `ingress`

Build-Bericht nennt dies explizit als „außerhalb des Umfangs“ und nur als Hinweis dokumentiert. Geprüft: Die Karte zeigt den Knopf **Einrichten** für jedes verwaltete Modul mit `sign_in: false` (`!m.signIn` in `admin-modules.tsx`), unabhängig davon, ob das Manifest `ingress` hat. Für ein Modul ohne `ingress` liefert `provisioner.Prepare` `nil, nil` (`core/cmd/vos-core/modules_wiring.go`), der Auftrag läuft als einfache Neuinstallation ohne jede Anmeldung-Einrichtung durch, endet erfolgreich (`202`), und die Karte zeigt nach dem Neuladen weiterhin „Anmeldung nicht eingerichtet“ mit demselben Knopf – ohne Fehlermeldung, ohne jede Erklärung, warum nichts passiert ist. Ein Vorstand könnte wiederholt klicken und dabei jedes Mal einen unnötigen, kurzen Neustart des Moduls auslösen.

Das ist real, aber die Einstufung „nur Hinweis, außerhalb des Umfangs“ ist für diese Runde vertretbar:
- Die Spec schließt „Module ohne `ingress`“ ausdrücklich aus dem Umfang dieses Jobs aus (Abschnitt „Nicht im Umfang“); ein Ausblenden des Knopfs wäre eine eigene, kleine Änderung an genau der Bedingung in `admin-modules.tsx`, die hier nicht angefasst wurde.
- Die Hilfe wurde in Runde 2 bereits so formuliert, dass sie diesen Fall korrekt auf den CLI-Weg verweist („Das Terminal brauchst du nur für ein Modul ohne eigene Oberfläche …“), ein Vorstand findet also bei Nachschlagen die richtige Erklärung.
- Kein Datenverlust, keine Sicherheitsfrage, nur ein wirkungsloser Klick mit kurzem Neustart.

Empfehlung für einen eigenen, kleinen Folge-Job: Knopf **Einrichten** nur zeigen, wenn das installierte Manifest `ingress` hat (sonst wie bisher nur den Hilfe-Link), damit ein Klick nie wirkungslos bleibt. Das ist aber kein Grund, Runde 2 zurückzuweisen.

## Weitere Prüfung der Runde-2-Änderungen (Commit 23af72d)
- Die neue Host-Prüfung (`fromCore`, `403 not_for_supervisor`) betrifft nur direkte Aufrufe des Supervisor-Sockets (z. B. von Hand mit `curl`) und ist kein von Endnutzern gesehener Text; betroffene Dokumentation (`docs/supervisor.md`, `docs/installation.md`) wurde auf `http://supervisor/…` umgestellt, konsistent mit dem Code.
- Keine neuen i18n-Texte, keine festen Farben, kein neuer Assistent – wie in Runde 1 festgestellt bleibt das so.

Urteil: OK

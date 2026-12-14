# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff Modul: `/vos/club-export/{kind}` hängt im `vos`-Mux, der als Ganzes hinter `s.Calls.Wrap` liegt (server.go:303), `vosMethod(GET)`; ohne Aufruf-Token kein Zugang (conformtest prüft das). Recht `imkerei.staende.lesen` und frische Bestätigung prüft der Kern (c-i).
- Sichtbarkeit: `HiveExport` nutzt `accessCTE` mit `Actor{Sub, Shares: fresh}` wie die Oberfläche (fail closed bei veraltetem Verzeichnis, Mitgliedschaften mit `missing_since` ausgeschlossen); `total`-Unterabfrage und Zählung nach der letzten Seite laufen über dieselbe CTE und dieselben Bedingungen (ARCHIVED ausgeschlossen). Store-Tests decken eigene/geteilte/fremde Stände und veraltetes Verzeichnis ab.
- Cursor: Den Cursor erzeugt das Modul, der Kern reicht nur `next` weiter (clubexport/modules.go `fetchPage`), der Nutzer setzt ihn nicht. Auch manipuliert: base64url+JSON, Länge ≤ 256, keine leeren Teile, Werte nur als benannte SQL-Parameter; 4-teiliger Schlüssel ist nur Vergleichswert, Ergebnis bleibt auf `access` beschränkt; 1-teilige Form (Volk-ID) wird nur unter sichtbaren Völkern nachgeschlagen, fremde IDs ergeben `400 invalid` wie gelöschte – kein Ausspähen fremder Daten, kein Unterschied zu nicht existierenden IDs.
- Injection: Spalten nur über feste Whitelist `hiveExportExprs` in den SELECT, unbekannte/doppelte ⇒ `ErrInvalidColumns` ⇒ 400; Subject mit Längenprüfung, nur als Parameter.
- Nur verlangte Spalten: SELECT enthält nur Sortschlüssel + verlangte Ausdrücke; `notes` nur bei Bedarf gelesen; Antwort enthält keine Sortschlüssel/IDs.
- Größen: 500 Zeilen, ≈3 MiB je Seite (mind. eine Zeile), Notizen auf 4096 Runen gekürzt; einzelne Zeile damit weit unter 4 MiB.
- Logs: Request-Log der Imkerei loggt nur Methode, Muster-Route, Status, Dauer; `vosFail` nur Pfad und Fehler (SQL-/Parse-Fehler ohne Subject, Cursor oder Zellwerte).
- Fehlermeldungen ohne Interna (`invalid`, `not_found`, `internal`); `Cache-Control: no-store` und `nosniff` für `/vos/*`.
- Kern `/kinds`: `module_name` stammt aus dem validierten Manifest, nur für Arten, die der Kern dem Konto ohnehin listet; kein neuer Datenpfad.
- Oberfläche: Modulnamen/Spaltennamen als React-Text gerendert (kein `innerHTML`), Pfad per `encodeURIComponent`; Zusatz „personenbezogen“ und Hinweis bei gewählter `notes`-Spalte vorhanden (de+en); `notes` nicht vorausgewählt.
- DSGVO: keine neue Speicherung, keine neue Datenart, `/vos/records`, `/vos/export`, `/vos/erase` unverändert.
- Lieferkette: keine neuen Abhängigkeiten (Go nur Standardbibliothek, keine neuen npm-Pakete).
- scripts/browsercheck: Volume-Name `vos-bc-<hash>-<pid>-data` je Lauf, Entfernung im `cleanup`-Trap (auch bei `setup_failed`/Signal), nur eigene Container/Netz/Volume betroffen. Kern und Einmal-Container weiter `--read-only --cap-drop ALL --security-opt no-new-privileges`, Einmal-Container mit `--network none`, Image `USER 65532`, `/data` 0700 mit Besitzer 65532. Erster Einmal-Code wird über `code=`-Muster in core.log geschwärzt und ist nach dem Neustart ungültig; Client-Secret geht nach /dev/null.
- Tests `go test ./modules/imkerei/... ./core/internal/clubexport/...` grün.

Urteil: OK

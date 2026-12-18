# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: `GET /api/v1/modules/{id}/address` hängt an `h.manage(false, …)` (`core/internal/modules/handler.go:271`), also an `access.ModulesManage` und der Kontoanmeldung. Der Wiring-Test (`core/cmd/vos-core/addresswait_wiring_test.go`) belegt mit echtem Handler: anonym 401, Modul-OIDC-Token 401, `core.system.read` allein 403. Ich habe ihn laufen lassen, er ist grün.
- IDOR und Pfad: `{id}` wird nur gegen die Liste der registrierten Module verglichen und sonst 404 beantwortet. Es entsteht kein Pfad-, Datei- oder SQL-Zugriff aus `id`. Der Host stammt aus `URLs()` des Kerns, nicht aus der Anfrage.
- SQL: `certs.HostState` (`core/internal/certs/store.go`) nutzt einen Platzhalter. `tls_certs.host` ist PRIMARY KEY, der LEFT JOIN liefert also höchstens eine Zeile. `key_enc` und `chain_pem` werden nicht gelesen.
- Datensparsamkeit der Antwort: `addressJSON` hat nur `tls` und `state`. Host, Grund und Zeiten bleiben im Kern, ein Test prüft genau zwei Felder. Der Katalog bekommt nur das boolesche `address_wait`. Ein Modul ohne Adresse kann man von `tls=off` nicht unterscheiden, beide liefern `ready`.
- Logs: Pro Abfrage gibt es keine Logzeile. Nur bei einem DB-Fehler wird die Modul-ID geloggt, die kein personenbezogenes Datum ist. Es werden kein Host und keine Kontodaten protokolliert.
- Grenzfälle: `Options.URLs` und `Now` haben in `NewHandler` Vorgaben. Fehlt `CertState` (nil), ist der Zustand `ready`, das Programm stürzt also nicht ab. Ist die URL nicht lesbar, ist der Zustand `ready`. Das ist kein Sicherheitsproblem, denn es wird nur ein Knopf freigegeben, der vorher immer frei war.
- Abfrageschleife (`useModuleAddress`): Sie stellt nur Anfragen an den eigenen Kern unter `/api/v1/modules/<encodeURIComponent(id)>/address` und packt keine weiteren Daten in die URL. Es läuft immer nur eine Anfrage gleichzeitig, die nächste wird erst nach der Antwort angesetzt. Abstand 5 s, harte Frist 10 min. Beim Schließen bricht `AbortController` die Anfrage ab und die Timer werden gelöscht. Die Oberfläche ruft keine fremde Adresse auf. Gesperrte Knöpfe sind `<button>` ohne `href`. Der Link auf `m.url` mit `rel="noopener noreferrer"` ist unverändert.
- 403/404 der Lesestelle geben die Knöpfe frei, wie es heute schon ist. Das ist reine UI-Bequemlichkeit, die Rechte prüft weiterhin der Server.
- Lieferkette: Es gibt keine neuen Abhängigkeiten in `go.mod` oder `package.json`.
- Härtung: Die Fehlerantworten sind nur Codes (`internal`, `not_found`) ohne Interna. An Containern und Headern ändert sich nichts.
- DSGVO: Es gibt keine neuen Daten und keine Speicherung. Export und Löschung sind daher nicht betroffen.

Urteil: OK

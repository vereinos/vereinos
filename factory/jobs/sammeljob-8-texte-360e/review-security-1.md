# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff: Der Link „Gäste zulassen“ in `my-helpers.tsx` ist nur Navigation. Ob er erscheint, hängt von `core.guests.invite` und `core.club.write` ab. `admin-club.tsx` rendert den Gäste-Bereich (`#gaeste`) weiter nur mit `core.club.write`, die Sperre „nur am Computer“ bleibt aktiv, und der Server prüft die Rechte wie bisher selbst. Keine API-Änderung.
- `admin-terminal.tsx`: Geändert ist nur, welcher Hinweis angezeigt wird (`desktop.blocked && !live`). Die Sperrlogik und die Terminal-Ausnahme bleiben unverändert, nichts wird zusätzlich freigegeben.
- `GuestPasskeyReminder`: gleiche Bedingung wie bisher (`later`, kein Passkey, `canAdd`). `addPasskey` läuft weiter über den Kern mit ReauthWindow. Im localStorage steht nur die Wahl je Konto-ID, keine personenbezogenen Daten.
- Teilen-Text: Er enthält nur den eigenen Anzeigenamen und den Vereinsnamen und geht nur an `navigator.share` des eigenen Geräts, wenn die Person selbst teilt. Kopieren gibt weiter nur den Link. Es gibt keine Gastnamen, keine Notizen und keine Logs. Die Werte stehen als Text-Payload in i18n, eine Injection in HTML ist dadurch nicht möglich.
- `scripts/browsercheck` (Erweiterung): Das Skript nimmt `guest_rights` nur aus einer Testkopie des Imkerei-Manifests in `$out` heraus. Die Pfade sind gequotet. Eine Prüfung bricht ab (Exit 2), wenn `guest_rights` stehen bleibt. Das JSON bleibt gültig, weil die Zeile in `modules/imkerei/module.json` nicht das letzte Element ist. Das Produkt und die Zustimmungslogik (`access.GuestRights`) bleiben unverändert. Gastrechte im Modul decken die Abläufe `core/gaeste-modul` und `core/modul-gaeste` weiter ab. Im Ausgabeordner landen keine Geheimnisse, der Einmalcode bleibt im temporären Verzeichnis.
- `catalog_test.go`: nur Test, `catalog.go` ist unverändert.
- Modulgrenzen, DSGVO (`/vos/export`, `/vos/erase`), neue Daten oder Löschfristen: nicht berührt.
- Lieferkette: keine neuen Abhängigkeiten. Die lucide-Icons stammen aus einem Paket, das schon eingebunden ist.
- Härtung: keine Änderung an Headern, Fehlermeldungen oder Containern.
Urteil: OK

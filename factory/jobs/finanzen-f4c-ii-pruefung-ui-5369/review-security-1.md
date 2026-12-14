# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Kein Server-Code geändert: Einzige Go-Datei im Diff ist `docs/hilfe/hilfe_test.go` (Liste der Hilfeseiten). Keine neue Route, kein neues Feld, keine Migration. `module.json` ändert nur die Version 2026.11.24, Rechte im Manifest bleiben unverändert.
- Rechte werden auf dem Server geprüft: `modules/finanzen/internal/api/server.go:300-305` – die Prüfseite, `drafts`, `sign`, `discard` und der Entwurfsdruck verlangen `RightAudit`, der Vermerkdruck verlangt `RightRead`. `audit_test.go:205-210` prüft die Routentabelle. Die Oberfläche blendet über `permissionsOf` (`audit: read && pruefen`) nur aus. `/audit` ohne Recht ruft `useAudit` nicht auf, weil `YearView` dann nicht gerendert wird.
- Teilkasse: Die Route liegt in `app.tsx` hinter `NotForSubCash`. Der Server lehnt Teilkassen-Sitzungen fail-closed ab (vorhandener Mechanismus, `api_test.go:62`). Der Test `sub-cash.test.tsx` deckt `/audit` ab.
- Befangenheit: `store/audits.go:660/874/965` setzt `ErrAuditorIsBookkeeper` beim Anlegen, Unterschreiben und Verwerfen serverseitig durch. Die Oberfläche blendet die Aktionen nur aus und zeigt den Fehlertext `auditor_is_bookkeeper`.
- IDOR: Die Entwurfs-ID kommt aus der Server-Antwort und läuft durch `id()`-Kodierung, `year` ist eine Zahl. Die Server-Routen prüfen Recht und Zustand selbst.
- URL-Eingabe `?year=`: nur `^\d{4}$`, danach nur übernommen, wenn das Jahr in `GET /api/years` steht, sonst Rückfall auf ein vorhandenes Jahr. Keine Injection in Pfade.
- Links aus der Stichprobe: `/?year=<number>&account=<encodeURIComponent(account_id)>` über den Router-`Link`, also intern. Kein offener Redirect, keine Fremd-URL.
- XSS: Kein `dangerouslySetInnerHTML` und kein `innerHTML`. Namen, Feststellungen und Gründe werden von React als Text ausgegeben. Unbekannte Aktions- und Detailschlüssel fallen über i18n-`defaultValue` auf den Klartext zurück, auch dieser wird von React escaped. Die Druckseiten (`openPrintout`) erzeugt der Server mit `html/template` (`printout/audit.go`), das Fenster öffnet sich wie beim Kassenbericht.
- Personenbezogene Daten: Name und Feststellungen bleiben nur im React-State. Das Namensfeld wird beim Öffnen und Schließen des Dialogs geleert. `autocomplete="off"` an Name und Feststellungen. `useAudit` mit `gcTime: 0` und `staleTime: 0`. Kein `localStorage`/`sessionStorage`, kein `console.*`; Tests prüfen das Fehlen im Browser-Speicher. Die Oberfläche zeigt kein `sub`, Unterschriften erscheinen nur mit `display_name`. Namenshinweis mit Aufbewahrungsfrist 31.12.{year+10} an beiden Freitextfeldern.
- Eingaben: Die Oberfläche prüft vorab Längen (Name 1–80, Feststellungen 1–2000), Datum und Prüferzahl 1–3. Maßgeblich ist der Server (`audit_test.go:80-81` u. a.). `findings` wird bei `CLEAN` nicht gesendet.
- Doppelte Aktionen: Eine Sende-Sperre (`sending` ref) und `ConfirmDialog` mit `hold` verhindern Mehrfach-POSTs. Bei veraltetem Stand lehnt der Server über `facts_sha256` ab (`facts_changed`).
- Lieferkette: keine neue Abhängigkeit (kein `package.json`, kein `go.mod`/`go.sum` im Diff).
- Fehlermeldungen: Die Fehler laufen über `ChangeError`/`errorKey` mit i18n-Texten und geben keine Interna aus.
- Tests: `vitest audit.test.tsx` und `sub-cash.test.tsx` sind grün (83/83).

Urteil: OK

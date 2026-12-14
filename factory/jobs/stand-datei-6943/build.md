## Runde 1
Status: FERTIG
Commits: 811a5f9 Add the stand of an installation and vos stand show/diff
Geändert:
- `core/internal/stand/stand.go` (neu): Typ `Stand`, `Encode` (sortiert, 2 Leerzeichen, `\n` am Ende, ohne HTML-Escaping, Eingabe bleibt unverändert, doppelte Rechte fallen weg), `Decode` (≤ 1 MiB, Format `vereinos-stand/1`, `DisallowUnknownFields`, keine Daten nach dem Objekt, IDs/Konfig-Schlüssel `^[a-z0-9][a-z0-9_-]{0,63}$` und eindeutig – hält Diff-Pfade eindeutig und frei von Steuerzeichen); nur Standardbibliothek, keine Kern-Importe.
- `core/internal/stand/diff.go` (neu): `Diff` mit flachen, sortierten Pfaden, Werte als JSON (Steuerzeichen escaped), Rechte einzeln ±, Modul/Rolle nur auf einer Seite als ein Eintrag; `modules: null` vs. Liste als `~ modules: [...] -> null`.
- `core/internal/stand/stand_test.go` (neu): AK 1–3 als Tabellentests.
- `core/internal/config/edit.go` (+Test): `Config.Value(key)` als exportierter Zugriff auf die vorhandenen Getter von `editKeys`.
- `core/internal/modules/client.go` (+Test): `Status.Digest`, gelesen aus `digest` und geprüft (`""` oder `sha256:` + 64 Hex), sonst fällt der Eintrag wie andere ungültige weg; Test-Fixture auf gültigen Digest umgestellt, zwei neue Ablehnungsfälle.
- `core/cmd/vos-core/stand_wiring.go` (neu): Positivliste `standConfigKeys` (alle 13 Schlüssel, je `true`), `buildStand`, Handler `GET /api/v1/stand` (401/403/500, 503 `supervisor_unavailable`, `Cache-Control: no-store`, kein Logging des Inhalts).
- `core/cmd/vos-core/stand_wiring_test.go` (neu): AK 4, 5 (Kern-Schlüssel hex/base64, OIDC-Client-Secret, KI-API-Schlüssel und -Host, Sitzungs-Cookies, Mitgliedsnamen und -IDs, Konto-IDs, Zuweisung) und AK 6.
- `core/cmd/vos-core/main.go`: Feld `cfg` im `core`, `wireStand` in `slices.Concat` – nur diese zwei Stellen.
- `core/cmd/vos/stand.go` (neu): `vos stand show [--out]` und `vos stand diff`; `diff` hat bewusst kein `--url` (offline).
- `core/cmd/vos/main.go`: Usage, `commands`/`withSubcommand`, Verteilung, `errDifferent` → Exit 1 ohne Meldung. `client.go` nicht angefasst.
- `core/cmd/vos/stand_test.go`, `core/cmd/vos/testdata/stand-{test,prod}.json`, `stand-diff.golden` (neu): AK 7 und 8 (Golden mit `-update` erzeugbar).
- `docs/stand.md` (neu), `docs/cli.md` (Befehle, Exit-Codes, Hinweis auf Paket `stand`), `docs/architektur.md` (Ist-Stand in Abschnitt 8), `docs/supervisor.md` (Digest-Prüfung).
Prüfungen: ./scripts/check – grün (gofmt, vet, Tests, release-sign, Manifeste, i18n, shellcheck, web)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Konfigurationswerte sind Zeichenketten wie bei `vos-core config get` (Zahlen als `"3"`, Listen mit Komma) – einheitlich und einfach zu vergleichen.
- `vos stand show` schreibt mit `0600` (wie `export`); die Antwort wird mit `stand.Decode` geprüft und neu kodiert, damit nie etwas anderes als ein gültiger Stand in der Datei landet.
- Bei identischen Ständen gibt `vos stand diff` Kopfzeile plus „no differences“ aus (Exit 0), statt wie `diff(1)` zu schweigen.
- `data_dir`, `supervisor_socket`, `addr` sind in der Positivliste (Spec: heute alle Schlüssel); es sind Pfade/Adressen, keine Geheimnisse.
- Der Supervisor-Client wird beim Bauen des Handlers angelegt (wie in `newModulesAPI`); Tests bauen den Handler nach Ändern von `supervisorSocket` neu.

## Runde 2
Status: FERTIG
Commits: 2d10913 Escape controls in stands and require roles.read for them
Geändert:
- `core/internal/stand/stand.go`: `escapeControls` schreibt jede Rune ab U+007F der Kategorien Cc/Cf (C1 wie U+009B, DEL, Bidi wie U+202E/U+2066–2069, Soft Hyphen, Tags über der BMP als Surrogatpaar) als `\uXXXX`; `Encode` nutzt es (gilt damit auch für `vos stand show` auf stdout); Decode-Fehler nennen Schlüssel/ID (`configuration key "Log Level" is not valid`, `role id "kas.se" is not valid`).
- `core/internal/stand/diff.go`: `js` nutzt `escapeControls`, falscher Kommentar entfernt; Rechtevergleich über `map[string]bool` statt `slices.Contains` (O(n+m)).
- `core/internal/stand/stand_test.go`: `TestEncodeEscapesControls` (U+009B, U+202E, U+007F, U+2069, U+0085, U+E0041; Rundlauf Decode/Encode bytegleich), Diff-Fall „control and format characters“, `TestDecodeNamesTheValue`.
- `core/cmd/vos-core/stand_wiring.go`: Handler verlangt `core.system.read` **und** `core.roles.read` (sonst 403); `standURL` entfernt Userinfo, Query und Fragment aus `public_url` und `acme_directory_url` unabhängig vom TLS-Modus, nicht parsebare Werte werden zu `"(not a valid URL)"`.
- `core/cmd/vos-core/stand_wiring_test.go`: Konto mit Rolle „technik“ (nur `core.system.read`) bekommt 403 ohne Rolleninhalte; `TestStandConfigURLs` (Tabelle + `tls: off` mit `user:pass@…?token=`).
- `core/cmd/vos/stand.go`, `stand_test.go`: Fehlermeldung ohne doppeltes „stand:“ (`vos: stand diff: a.json: not a vereinos-stand/1 file`), Test prüft den vollen Wortlaut.
- `core/cmd/vos/main.go`: Usage umgebrochen (Code-Review niedrig 1), nennt beide Rechte.
- `core/internal/access/access.go`, `docs/stand.md`, `docs/cli.md`, `docs/rollen.md`: beide Rechte, URL-Kürzung, Maskierung der Steuerzeichen, Fehlermeldungen mit Wert.
Prüfungen: ./scripts/check – grün (Protokoll `.cache/check-r2.log` im Worktree)
Review-Punkte:
- Security 1 (mittel, Cc/Cf): behoben durch Maskieren in `Encode` und `js` statt Ablehnen in `Decode` – Rollennamen aus der eigenen Installation dürfen solche Zeichen enthalten, `vos stand show` würde sonst an ihnen scheitern; Kommentar korrigiert, Tests ergänzt.
- Security 2 (mittel, Rechte): behoben, beide Rechte nötig, 403-Test, Doku angepasst.
- Security 3 (niedrig, URL): behoben in `standConfig` für beide URL-Schlüssel.
- Security 4 (niedrig, O(n·m)): behoben per Set; keine zusätzliche Begrenzung der Rechte je Rolle (1 MiB-Limit reicht bei linearem Vergleich).
- Code 1 (niedrig, Usage-Zeile): behoben.
- Code 2 (niedrig, Typ-Schalter in `js`): nur Hinweis, unverändert gelassen (zwei Fälle).
- UX 1 (niedrig, Wert in Fehlermeldung): behoben (Wert mit `%q`, also selbst maskiert).
- UX 2 (niedrig, doppeltes „stand“): behoben in `readStand`.
Hinweise für Reviewer:
- Rohe Zeichen < U+0020 in der Ausgabe von `encoding/json` sind immer Leerraum außerhalb von Zeichenketten; deshalb maskiert `escapeControls` erst ab U+007F und lässt Einrückung/Zeilenumbrüche stehen.
- Die Oberflächenbeschreibung von `core_system_read` in den Locales bleibt unverändert, da der Stand dort nicht erscheint und `system.read` allein ihn nicht mehr öffnet.

# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (web wie erwartet übersprungen, kein node_modules im Worktree)

## Befunde
Keine.

Stichproben, die ich zusätzlich gegen die Spec geprüft habe:
- `core/internal/modcall/verify.go` `Verify`: Reihenfolge und Grenzwerte entsprechen `sdk/pflicht-endpunkte.md` 1–5 exakt (Header-Prüfung inkl. `crit`, Schlüssel nur aus JWKS, Signatur/Claims mit Map-Dekodierung statt case-insensitiver Structs, Zeitgrenzen `exp−iat≤300s`, Uhrzeitversatz 30 s, Bindung an Methode/rohes Request-Target). Grenzfälle `exp+29s`/`iat=jetzt+29s` gültig, `+31s` ungültig – per Test nachvollzogen.
- `core/internal/modcall/verify_test.go`/`TestVectors`: alle in AC 1 geforderten Fälle sind als Tabellenfälle vorhanden (fehlender Header, `alg none`/`HS256`, `typ JWT`, echtes ID-Token, falsches `aud`/`iss`, fremder Schlüssel, unbekanntes `kid`, manipulierte Signatur, Zeit-/Methoden-/Pfad-Abweichungen inkl. nur anderer Query); `cases.json`/`jwks.json` enthalten nur den öffentlichen Schlüssel, `-update` erzeugt sie neu (AC 5 erfüllt, geprüft mit einem temporären Scratch-Test, danach wieder entfernt – Worktree ist sauber).
- `core/internal/oidc/calltoken.go`: Claims exakt wie in „Umfang“ (kein `sub`/`nonce`/`auth_time`), `exp−iat=60s`, `kid` erscheint im JWKS, zwei Tokens mit unterschiedlichem `jti` – durch `TestCallToken` abgedeckt (AC 2). `NewCallSigner` legt nie einen Schlüssel an (anders als `oidc.New`), das ist im Vertrag/Build-Notizen begründet und nicht im Widerspruch zur Spec.
- `core/internal/modcall/modcall.go` `Client`: TCP und Unix-Socket, kein Cookie am Modul, Weiterleitung nicht verfolgt, Zeitlimits 2/15/30 s, Antwortgrenze als Parameter, Fehler ohne URL/Token (AC 3, durch `TestClient`, `TestClientErrorsHideTarget`, `TestClientRefusesTargets` abgedeckt).
- `core/cmd/vos-core/modulehealth.go`: Exit-Codes passen zur Spec (0 bei 2xx, 1 bei 401/unerreichbar/fehlendem Signaturschlüssel, 2 bei unbekanntem Modul/fehlendem Upstream/fehlender `core.key` ohne dass eine angelegt wird) – durch `TestModuleHealth`/`TestModuleHealthRefuses` abgedeckt (AC 4).
- Logs/Prüfprotokoll: Tests mit Log-Puffer bestätigen, dass Token und `subject` nie erscheinen (AC 7); `module-health` schreibt nichts ins Prüfprotokoll.
- Ingress-Pfadsperre unverändert, keine neue Migration (0027 bleibt frei), keine Änderung an `docs/architektur.md`, `web/` oder `core/internal/supervisor` – wie im Umfang verlangt.
- Die in `build.md` genannten Verschärfungen (genau ein `Authorization`-Header, `Bearer` case-insensitiv nach RFC 7235, Token ≤ 4096 Zeichen, `crit` abgelehnt, alle Claims mit Typprüfung, `jti` nicht leer, `exp>iat`, exakte Claim-Namen, strikte base64url) sind über den Wortlaut der Spec hinausgehende, aber mit ihr verträgliche und in Vektoren abgedeckte Präzisierungen; keine davon schwächt eine Vorgabe ab.

Urteil: OK

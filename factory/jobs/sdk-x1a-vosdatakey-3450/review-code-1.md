# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (web übersprungen, node_modules fehlt; web/ nicht geändert)
## Befunde
1. [niedrig] modules/beitraege/internal/crypt/crypt.go (seal) – Der Zweig `panic(err)` ist toter Code, weil `Sub.Seal` immer nil liefert → vertretbar, da die Spec den Fehlerwert vorgibt und der Kommentar das Warum nennt; kein Handlungsbedarf.
2. [niedrig] sdk/vosdatakey/vosdatakey.go (HMAC) – leitet bei jedem Aufruf per HKDF neu ab → akzeptabel (nur bei IBAN-Eingabe und Start); falls spenden/ehrenamt es in Schleifen nutzen, den Schlüssel dort einmal ableiten oder cachen.
3. [niedrig] Fehlertexte von `crypt.ErrKey`/`ErrOpen` heißen jetzt "vosdatakey: …" statt "crypt: …" → keine Auswirkung gefunden (check grün, keine Treffer im Modul); nur zur Kenntnis.

Geprüft: API-Signaturen entsprechen exakt der Spec (KeySize, ErrKey, ErrOpen, Key, Load, New, Derive, Sub.Seal/Open/Bytes, Key.HMAC, Key.Check(info, text)); Logik 1:1 (HKDF Salt nil/32 Byte, AES-256-GCM, Nonce‖Chiffrat‖Tag, HMAC-SHA256); Open gibt bei jedem Fehler ErrOpen und nil; Load/New kopieren und leaken keinen Schlüsselinhalt; nur Standardbibliothek, go.mod unverändert; Import-Test wie vosauth. Testvektor in eigenem Commit 7e515773 vor dem Umbau, danach unverändert grün (AK 2/3). crypt-API unverändert, store/api/cmd unberührt (nur Import-Allowlist in main_test.go). Dockerfile, Dockerfile.inputs, Dockerfile.dockerignore enthalten sdk/vosdatakey. Doku ergänzt. Versionskonflikt 2026.11.16 laut Auftrag kein Befund.
Urteil: OK

# Installationsanleitung auf den kurzen Weg und 2026.12.5 stellen

Auftrag des Maintainers (2026-12-14), hier knapp festgehalten.

**Anlass:** 2026.12.5 wird das erste öffentliche Release. 2026.12.4 wurde nie veröffentlicht (Tags gelöscht, keine Nutzer). Die Doku auf main beschreibt deshalb nur noch den Zustand ab 2026.12.5, ohne die Zweiteilung „2026.12.4 / nächstes Release“.

**Umfang (nur Texte und Tests, die Texte prüfen):**

1. `docs/installation.md`
   - „Ablauf für Laien“: kurzer Weg mit `get.sh` als Hauptweg (ein Befehl, danach DNS-Einträge, danach Browser und Einmal-Code).
   - Absatz „Diese Anleitung gilt für Release 2026.12.4 …“ und alle Aussagen „kommt mit dem nächsten Release / noch nicht in 2026.12.4 / ab dem nächsten Release“ entfallen oder werden Gegenwart (Fragen im Terminal, DNS-Prüfung, Domain-Frage, Port, Docker).
   - „Schritt für Schritt“ (Blöcke 1, 2a, 2b) wird „Selbst prüfen (ausführlicher Weg)“: derselbe Ablauf wie `get.sh`, Beispiel `v=2026.12.5`, ohne Domain-Zeile (install.sh fragt selbst). Prüfungen (Signatur gegen `allowed_signers` vom Git-Tag, `SHA256SUMS` je Datei) bleiben gleich.
   - „Kurzer Weg“ steht vor dem ausführlichen Weg.
   - Tests, die den Block ausführen (`packaging/guide_test.go`), bleiben grün, ohne Prüfstärke zu verlieren.
2. `README.md`: Installation und Versionsangaben auf 2026.12.5 und den kurzen Weg.
3. Jede Fundstelle von `git grep -n '2026\.12\.4'` prüfen: Doku auf 2026.12.5, historische Angaben (Changelog, Stand, Fabrik-Unterlagen) lassen oder erklären. `get.sh` behält den Platzhalter (`scripts/release` setzt die Version). `dist/` und Release-Notizen nicht anfassen.
4. Keine privaten Daten; Adressen auf GitHub, Projektadresse [geschwärzt].
5. Für Vereinsleitung ohne IT-Kenntnisse: einfache Sätze, ein Befehl je Block, erwartete Ausgabe, VPS-Konsole als Ausgangspunkt.

**Fertig, wenn:** `./scripts/check` grün; `git grep -n '2026\.12\.4'` zeigt außerhalb von `factory/` nur bewusst historische Stellen; „nächste(s|n) Release“ kommt in `docs/installation.md` nicht mehr als Einschränkung vor.

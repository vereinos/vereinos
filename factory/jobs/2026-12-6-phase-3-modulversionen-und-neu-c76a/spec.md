# 2026.12.6 Phase 3: Modulversionen festlegen und Änderungsprotokolle abschließen

## Ziel
Vor dem Release 2026.12.6 stehen die fünf offiziellen Module noch als „Unveröffentlicht, kann noch steigen“ in ihren Protokollen, und das Kern-Protokoll hat keine fertige Versionsüberschrift. Danach liegt auf `main` ein Stand, aus dem `scripts/release 2026.12.6` ohne weitere Code-Änderung gebaut werden kann: Modulversionen endgültig, Protokolle mit Versionen, Hinweise für Vereine (Imkerei aktualisieren, 2026.12.5 überholt) und SDK-Doku auf den gesetzten Tag `sdk/v1.202612.0`.

## Umfang
Annahmen:
- Die Modulversion bleibt **2026.12.0** für alle fünf Module (beitraege, chat, finanzen, imkerei, spenden). Sie ist größer als die veröffentlichten 2026.11.x, entspricht der Regel „M = Monat des Erscheinens“ (`docs/versionen.md`, Module) und wurde nie veröffentlicht (kein Pin, kein `BUILDINFO` in `dist/` nennt `:2026.12.0@`). Ein weiteres Anheben ist unnötig, solange vor dem ersten Push kein Image mit dieser Version auf ghcr.io liegt.
- „Neu gebaut“ heißt: `scripts/release` baut alle Images aus dem Release-Commit; dieser Job ändert keinen Go- oder Oberflächen-Code. Der Bau selbst und alles danach steht in `ablauf.md`, nicht in diesem Job.

Änderungen:
1. `modules/<id>/CHANGELOG.md` (fünf Dateien): Überschrift `## Unveröffentlicht (2026.12.6)` wird `## 2026.12.0`; der Satz „Das Manifest nennt zurzeit … kann bis zum Release noch steigen“ wird zu „Erscheint mit dem Kern 2026.12.6.“ Beim Imkerei-Protokoll bleibt der fett gesetzte Hinweis oben im Abschnitt.
2. `CHANGELOG.md` (Kern):
   - `## Unveröffentlicht (2026.12.6)` wird `## 2026.12.6`.
   - Direkt darunter ein kurzer Abschnitt „Bitte beachten“ (vor „Kern und Paket“) mit drei Punkten: (a) „Bitte die Imkerei aktualisieren, sonst bleiben Karte und Adresssuche leer“ mit Verweis auf Verwaltung → Module und das Imkerei-Protokoll; (b) die Modulversionen dieses Releases: Beiträge, Chat, Finanzen (Vereinskasse), Imkerei, Spenden je 2026.12.0, mit Link auf `modules/<id>/CHANGELOG.md`; (c) 2026.12.5 ist überholt, Update empfohlen.
   - Unter `## 2026.12.5` nach „Erste veröffentlichte Version.“ der Satz: „Überholt durch 2026.12.6. Tag und Dateien bleiben unverändert.“
   - SDK-Abschnitt: „beziehen es mit `go get vereinos.org/vereinos/sdk@main`; eigene Tags … folgen“ ersetzen durch den ersten Tag `sdk/v1.202612.0` (`go get vereinos.org/vereinos/sdk@v1.202612.0`).
   - Die bestehende Sicherheitszeile zur Imkerei bleibt; keine Dopplung im Wortlaut, (a) verweist nur.
3. SDK-Doku auf den gesetzten Tag: `docs/module-anbieten.md` (Zeile „bis zum ersten SDK-Tag eine Pseudo-Version“), `sdk/pflicht-endpunkte.md` (Abschnitt Go-Modul), `templates/module/README.md` (Schritt 3) und der Kommentar in `templates/module/go.mod` nennen `@v1.202612.0` als Standard, `@main` nur noch für Unveröffentlichtes. Die `replace`-Zeile der Vorlage bleibt.
4. `factory/backlog.md`: Zeile „2026.12.6 Versionshinweise: Bitte die Imkerei aktualisieren …“ abhaken (erledigt durch 2.a); Zeile „Ende Phase 2: Tag `sdk/v1.202612.0`“ abhaken (Tag existiert auf `6409bbe99`).

## Nicht im Umfang
- `packaging/catalog-floor` anheben (erst nach Tag `v2026.12.6`, eigener Pull Request, siehe `ablauf.md` Schritt 16 und Backlog).
- `scripts/catalog-sign` auf Katalogformat 2 umstellen.
- Release bauen, Images veröffentlichen, Pins übernehmen, signieren, taggen, hochladen, GitHub-Release als „überholt“ kennzeichnen (alles in `ablauf.md`, meist nur Maintainer).
- `dist/RELEASE-NOTES-2026.12.6.md` (liegt außerhalb von Git; entwirft der Agent nach dem Merge, `ablauf.md` Schritt 3).
- Code-Änderungen an Modulen oder Kern; offene Folgen aus Phase 2 (get.sh-Meldung Ersatzschlüssel, Katalogkarte, HSTS bei 1xx).

## Akzeptanzkriterien
1. `grep -n "Unveröffentlicht" CHANGELOG.md modules/*/CHANGELOG.md` findet nichts; jedes Modulprotokoll hat als erste Versionsüberschrift `## 2026.12.0`, das Kern-Protokoll `## 2026.12.6`.
2. Die Version in jeder `modules/<id>/module.json` ist `2026.12.0` und stimmt mit der Überschrift ihres Protokolls überein (von Hand oder per Skriptzeile geprüft).
3. `CHANGELOG.md` enthält unter 2026.12.6 den Satz „Bitte die Imkerei aktualisieren, sonst bleiben Karte und Adresssuche leer“ (sinngemäß, ein Satz), die fünf Modulversionen mit Links, die funktionieren (relativ zum Repo), und unter 2026.12.5 „Überholt durch 2026.12.6“.
4. `grep -rn "bis zum ersten SDK-Tag\|Tags .*folgen" CHANGELOG.md docs sdk templates` findet nichts mehr; `@v1.202612.0` steht in den vier genannten Dateien.
5. `git diff main -- modules/*/module.json modules/*/web modules/*/internal modules/*/cmd go.mod go.sum sdk/go.mod packaging/` ist leer (keine Bau-Eingabe außer den Protokollen geändert, keine Pins, kein Floor).
6. `./scripts/check` ist grün (inkl. `fab scan`).

## Sicherheit & Datenschutz
Nur Dokumentation. Keine personenbezogenen Daten, keine Schlüssel, keine Pins. Das Imkerei-Protokoll und der Kern-Hinweis sagen ehrlich, dass Karte und Adresssuche bis zur Zustimmung zu den Browser-Zielen leer bleiben (Zustimmung bleibt Pflicht, kein stilles Update). Die Modul-Protokolle liegen im Modulordner und sind damit Bau-Eingabe: Ihr Commit ändert die Epoche und den Digest der Images. Unkritisch, weil 2026.12.0 nie veröffentlicht wurde; danach (nach dem ersten Push) darf in `modules/<id>/` bis zum Tag nichts mehr geändert werden, sonst bricht `scripts/release` ab und die Version muss steigen.

## Vorbild
Keep a Changelog (schon Konvention im Repo); Home Assistant „Breaking changes“-Abschnitt oben in den Release-Notizen für den Imkerei-Hinweis.

## Später
- Signierten Katalog auf Format 2 umstellen, sobald die Untergrenze 2026.12.6 ist.
- Prüfung in `./scripts/check`, dass Protokoll-Überschrift und `module.json`-Version übereinstimmen (passt zur Backlog-Zeile „merge-job prüft die Zeile im Änderungsprotokoll“).

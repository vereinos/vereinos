# Community Store Stufe 2: Filter nach Herkunft und Anleitung für Anbieter

## Ziel
Seit Stufe 1 stehen Module anderer Anbieter neben denen von VereinOS; bei mehreren Anbietern sieht ein Vorstand in den Reitern **Installiert** und **Hinzufügen** nicht mehr auf einen Blick, was von wem kommt. Wer selbst Module anbieten will, findet die nötigen Schritte nur verstreut in der Supervisor-Schnittstelle. Danach filtert die Modulseite mit einem Klick nach Herkunft, und Modul-Autoren haben eine zusammenhängende Anleitung vom Manifest bis zum signierten, veröffentlichten Katalog.

## Umfang
**Filter (web/app)**
- Neue Komponente `web/app/src/components/module-origin-filter.tsx`: eine Reihe Filter-Chips als Knöpfe mit `aria-pressed` (Muster wie `calendar.tsx`), in einer Gruppe mit Beschriftung; Material-3-Tokens aus `web/ui`, bricht bei 360 px um statt horizontal zu scrollen.
- Chips: „Alle“, „VereinOS“, dann je Anbieter sein Kurzname (alphabetisch). Angeboten wird nur eine Herkunft, die in der Liste des aktuellen Reiters vorkommt; gibt es nur eine Herkunft, erscheint die Reihe gar nicht.
- Herkunft im Reiter **Installiert**: `publisherOf(m)` (aus dem Katalogeintrag). Module ohne bekannte Herkunft (kein Katalogeintrag, nicht verwaltet, Katalog nicht geladen) stehen nur unter „Alle“. Im Reiter **Hinzufügen**: `entry.publisher` im `ModuleCatalog` (Filter als Prop, Komponente filtert ihre Einträge).
- URL: `?tab=installed|add&from=vereinos|<p>`. Neuer Hook neben `useModuleTab` (`useModuleOrigin`) in `admin-modules.tsx`; ein Chip-Wechsel ersetzt `from` und behält `tab` (Eintrag in der Browser-Historie wie beim Reiter). Ein Reiterwechsel setzt wie bisher nur `tab`, der Filter fällt also weg. `from` gilt nur, wenn `isPublisher(from)` und die Herkunft im Reiter vorkommt; sonst ist „Alle“ gewählt und die URL bleibt unverändert. In den Reitern **Updates** und **Anbieter** wird `from` ignoriert.
- Die Zahlen in den Reiter-Beschriftungen bleiben ungefiltert. Unter einem aktiven Filter steht über der Liste „<n> von <m> Modulen“ (Pluralformen über i18n).
- Texte in `web/app/src/locales/de.json` und `en.json` unter `modules.origin.*`, schlicht („Herkunft“, „Alle“, „VereinOS“).

**Anleitung (docs)**
- Neue Seite `docs/module-anbieten.md` (Deutsch, für Modul-Autoren). Abschnitte: Voraussetzungen (Pflicht-Endpunkte, Verweis `sdk/`); `module.json` schreiben und mit `vos module validate` prüfen; Image bauen (Multi-Arch, reproduzierbar, Lizenzdateien/SBOM wie in CONTRIBUTING „Neues Modul“) und veröffentlichen, Digest des Multi-Arch-Index ermitteln, Zusammenhang mit `image.json` (`version` + `digest`) und dem Katalogeintrag; Kurzname `<p>` wählen (Regel, kein `vereinos`-Präfix, IDs von VereinOS haben Vorrang, gleiche ID bei mehreren Dritten fällt weg); Ed25519-Schlüssel erzeugen und Fingerabdruck mit `ssh-keygen -lf` zeigen; `vereinos-catalog.json` schreiben (Format 1, `publisher`, `issued` RFC 3339 mit `Z`, je Eintrag `id`, `version`, `digest`, `manifest`; Grenzen 1 MiB, 200 Einträge; ein ungültiger Eintrag macht den ganzen Katalog ungültig); signieren mit `ssh-keygen -Y sign -n vereinos-catalog-<p>` und lokal gegenprüfen mit `ssh-keygen -Y verify` und einer eigenen `allowed_signers`-Zeile; hosten (öffentliche `https`-Adresse, `.sig` unter `<url>.sig`, keine privaten Netze, höchstens 3 Weiterleitungen, Abruf einmal täglich mit Kennung `VereinOS-Katalog/1`); was die Administration einträgt (Kurzname, Adresse, Schlüsselzeile, Fingerabdruck auf zweitem Weg nennen); Updates herausgeben (`issued` muss steigen, höchstens 24 h in der Zukunft; ältere Kernversionen der Vereine bedenken: unbekannte Manifest-Felder machen den Katalog dort ungültig); Rückbau-Erwartungen (7 Tage zurück auf die vorige Version: alte Image-Digests mindestens so lange abrufbar halten, nie Tags als Ersatz für Digests, Datenbank-Migrationen müssen einen Rückbau mit Schnappschuss vertragen); Schlüsselwechsel und Ende (kein Rotationsweg: Vereine beenden das Abo und tragen denselben Kurznamen mit neuem Schlüssel ein, installierte Module bleiben beim Kurznamen).
- Fakten nicht doppelt festschreiben, wo `docs/supervisor-schnittstelle.md#kataloge-dritter` maßgeblich ist: dorthin verlinken, Anleitung zeigt den Ablauf mit Beispielen (Herausgeber `acme`).
- Verlinkt aus `CONTRIBUTING.md` (Abschnitt „Neues Modul“, ein Satz), `sdk/pflicht-endpunkte.md` (Einleitung, ein Satz), `docs/supervisor-schnittstelle.md#kataloge-dritter` (ein Satz) und der Hilfeseite `docs/hilfe/{de,en}/module-anbieter.md`: neuer Abschnitt „Selbst Module anbieten“ `{#anbieten}` mit Link auf die Codeberg-Adresse der Anleitung (wie `backup.md`), plus ein Satz zum Filter im Einleitungsabsatz.

## Nicht im Umfang
- Kein Filter in den Reitern **Updates** und **Anbieter**, keine Suche, keine Kategorien.
- Kein neues Feld `publisher` in der Modul-Liste des Kerns (`GET /api/v1/modules`); Herkunft kommt weiter aus dem Katalog.
- Keine Änderungen an Kern, Supervisor, Katalogformat oder Abruf; kein Werkzeug zum Signieren für Dritte (`scripts/catalog-sign` bleibt VereinOS vorbehalten).
- Keine englische Fassung von `docs/module-anbieten.md` (docs/ ist deutsch; die Hilfeseite bleibt zweisprachig).

## Akzeptanzkriterien
1. Vitest: Bei installierten Modulen von `vereinos` und `acme` zeigt **Installiert** die Chips „Alle“, „VereinOS“, „acme“; Klick auf „acme“ zeigt nur dessen Module, setzt `?tab=installed&from=acme`, „<n> von <m> Modulen“ erscheint; „Alle“ entfernt `from`.
2. Vitest: Dasselbe im Reiter **Hinzufügen** für Katalogeinträge; die Zahl im Reiter-Label bleibt ungefiltert.
3. Vitest: Aufruf mit `?tab=add&from=acme` zeigt direkt gefiltert; `from=unbekannt`, `from=VEREINOS` oder ein Anbieter ohne Einträge im Reiter zeigt alles mit „Alle“ gewählt; im Reiter **Updates** hat `from` keine Wirkung.
4. Vitest: Gibt es nur eine Herkunft (nur VereinOS), erscheint keine Chip-Reihe; Module ohne bekannte Herkunft erscheinen nur unter „Alle“.
5. Vitest: Chips sind Knöpfe mit `aria-pressed` in einer beschrifteten Gruppe; Reiterwechsel setzt nur `tab`; Browser-Zurück stellt den vorigen Filter wieder her.
6. `./scripts/browsercheck --core` für Verwaltung → Module mit Filter: 360 px und Desktop, hell/dunkel, keine axe-Verstöße, kein horizontales Scrollen der Chip-Reihe.
7. `docs/module-anbieten.md` existiert mit allen unter „Umfang“ genannten Abschnitten; die Verweise aus CONTRIBUTING.md, `sdk/pflicht-endpunkte.md`, `supervisor-schnittstelle.md` und beiden Hilfeseiten führen dorthin; `hilfe_test.go`/`translations_test.go` bleiben grün (de und en mit gleichen Ankern).
8. `./scripts/check` grün; alle neuen Texte in `de.json` und `en.json`.

## Sicherheit & Datenschutz
- Nur Anzeige: keine neuen Endpunkte, Rechte oder gespeicherten Daten. `from` ist ein Kurzname eines Anbieters, kein personenbezogenes Datum; er wird nur gegen `isPublisher` und die vorhandenen Herkünfte geprüft und nie als HTML oder Pfad verwendet.
- Die Anleitung nennt ausdrücklich: privaten Schlüssel nie ins Repository oder auf den Katalog-Server, Fingerabdruck auf zweitem Weg weitergeben, Kataloge enthalten keine personenbezogenen Daten; der Anbieter sieht beim Abruf IP-Adresse und Uhrzeit des Vereinsservers (Hinweis für seine eigene Datenschutzerklärung).

## Bedienung
- Kein Assistent: die Filter-Reihe ist eine einfache Auswahl. Alle Texte über i18n (de + en), ohne Fachwörter („Herkunft“, nicht „Publisher“). Funktioniert am Handy (Anzeige ist überall erlaubt).

## Vorbild
- Home Assistant Add-on-Store: Gruppierung nach Repository. F-Droid: Filter nach Paketquelle. Übernommen: Herkunft als schlichte Auswahl über der Liste, nicht als eigene Seite. Anleitung angelehnt an die Repository-Doku von Home Assistant („Create an add-on repository“).

## Später
- Herkunft auch in **Updates**; Suche über alle Reiter.
- Feld `publisher` in der Modul-Liste des Kerns, damit installierte Module auch nach Abo-Ende ihre Herkunft zeigen.
- Prüfwerkzeug für Anbieter (`vos catalog check` gegen die Untergrenze), Schlüsselwechsel ohne neues Abo.

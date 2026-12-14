# Kritische Verwaltungsaktionen nur am Computer

## Ziel
Admins können heute am Handy Rollen löschen, Module entfernen oder einen Transport starten: ein Fehltipp auf kleinem Bildschirm kann den Verein lahmlegen. Danach zeigen diese Aktionen am Handy den Hinweis „Bitte am Computer erledigen“. Lesen bleibt möglich. Wer es in der Not doch braucht, öffnet bewusst „Trotzdem in der Desktop-Ansicht öffnen“, und das steht im Prüfprotokoll (Entscheidung Maintainer 2026-11-17).

## Umfang
- **Regel** (`web/app/src/lib/desktop-only.ts`): gesperrt ist ein Handy, also `(pointer: coarse)` UND kompakt in einer Richtung (`max-width: 599.98px` ODER `max-height: 599.98px`, Material-3-Fenstergröße „compact“). Begründung: Die Breite allein würde schmale Desktop-Fenster mit Maus sperren. `pointer: coarse` allein würde Tablets sperren. Die Höhe fängt Handys im Querformat ab (≈ 900 × 400). Ein Tablet quer (≥ 1024 × 768) ist in keiner Richtung kompakt, also nie gesperrt, auch hochkant (768 × 1024) nicht. Die Regel wird über `matchMedia` geprüft und bei Drehung neu ausgewertet (`change`-Listener). Wenn der Browser selbst „Desktop-Website“ anfordert, wird der Viewport breit und die Sperre fällt weg. Das ist gewollt, wird aber nicht protokolliert.
- **Ein Hook + eine Komponente** (`web/app/src/components/desktop-only.tsx`): `useDesktopOnly(area)` liefert `{ blocked, notice }`. `notice` ist der Hinweis mit Hilfe-Link und Knopf „Trotzdem in der Desktop-Ansicht öffnen“. `area` ist eine feste Liste: `roles`, `accounts`, `modules`, `transport`, `domain`, `club`, `terminal`, `members`. Ist `blocked`, rendern die Seiten statt der schreibenden Bedienelemente nichts und zeigen `notice` einmal oben. Seiten mit `EditorPage` geben `blocked={notice}`. Je Seite gibt es keine eigene Logik.
- **Ausnahme**: Der Knopf ruft `POST /api/v1/auth/desktop-view` mit `{"area":"…"}`. Erst nach 204 wird `sessionStorage["vos.desktopView.<area>"] = <Konto-ID>` gesetzt und die Seite entsperrt. Das gilt nur für diesen Tab, diesen Bereich und dieses Konto. Stimmt die Konto-ID nicht, ist der Eintrag ungültig. Beim Abmelden werden alle Einträge gelöscht. Schlägt der Aufruf fehl, bleibt die Seite gesperrt, und es gibt einen Fehlertext mit „Erneut versuchen“. Die Ausnahme schaltet nur die Bedienelemente frei. Das Layout bleibt responsiv.
- **Kern** (`core/internal/auth/http.go` + Test): Der neue Endpunkt steht nur angemeldeten Vollkonten offen (keine Gäste) und prüft `area` gegen dieselbe Liste (sonst 400 `invalid_body`). Er schreibt `auth.desktop_view` mit Actor = Target = Konto-ID und Details `{"area": …}`. Gegen Fluten: höchstens 30 Einträge je Konto und Stunde (im Speicher, begrenzte Map), darüber 429 `too_many`. Keine Migration nötig, `audit_log` existiert.
- **Gesperrt werden genau diese vorhandenen Aktionen:**
  - Rollen (`pages/roles.tsx`: Anlegen-Link, Umbenennen, Löschen; `pages/role-edit.tsx`: Editor über `EditorPage blocked`), Bereich `roles`.
  - Konten (`pages/accounts.tsx`: `AccountActionButtons` sperren/entsperren/löschen und `AccountRoles` vergeben/entziehen), Bereich `accounts`.
  - Module (`pages/admin-modules.tsx`: Hinzufügen, Aktualisieren, Entfernen, Starten/Anhalten, Sicherung, Rollen-Hinweise, Gäste-Rechte der Module), Bereich `modules`.
  - Transport und Kern-Update (`pages/admin-transport.tsx`: alle startenden/bestätigenden Knöpfe), Bereich `transport`.
  - Domain (`pages/domain.tsx`: `DomainSetup`), Bereich `domain`.
  - Gäste-Schalter (`pages/admin-club.tsx`: `GuestsSwitch`), Bereich `club`. Die übrigen Vereinsangaben bleiben frei.
  - Web-Terminal (`pages/admin-terminal.tsx`): Öffnen und Neu-Verbinden der Sitzung, Bereich `terminal`. Lesen ist dort nicht sinnvoll; eine laufende Sitzung wird nicht abgebrochen. (Erweiterung Maintainer 2026-11-17)
  - Mitglied löschen (`components/member-erase-section.tsx`), Bereich `members`. (Erweiterung Maintainer 2026-11-17)
- **Texte** unter `desktopOnly.*` in `locales/de.json` und `en.json`. Die neue Hilfeseite `docs/hilfe/{de,en}/am-computer.md` (in `HELP_PAGES`) erklärt, was gesperrt ist, warum und wie die Ausnahme protokolliert wird. Die Entwickler-Doku `docs/nur-am-computer.md` beschreibt Regel, Bereichsliste, Audit-Aktion und den Hook für neue Seiten.
- **Browserprüfung**: Neuer Ablauf `web/e2e/flows/core/am-computer.spec.ts`. Mobil wird der Hinweis auf der Rollen-Seite geprüft, dann die Ausnahme benutzt, dann die Freischaltung. Am Desktop gibt es keinen Hinweis. Die bestehenden mobilen Abläufe mit gesperrten Aktionen (`rollen`, `module-*`, `modul-*`, `transport`, `kern-update`, `gaeste*`, `terminal`, ggf. weitere) nutzen in den mobilen Projekten vorher die Ausnahme. Sie werden nicht übersprungen.

## Nicht im Umfang
- Keine Sperre im Kern nach Gerät oder User-Agent. Rechteprüfung, Re-Auth und CLI bleiben unverändert.
- Weitere kritische Aktionen: KI-/E-Mail-Einstellungen, Löschaufträge.
- Wiederherstellung aus Backup (gibt es in `web/app` nicht), Module mit eigener Oberfläche.

## Akzeptanzkriterien
1. Vitest der Regel (Matrix mit `matchMedia`-Mock): 360×780 coarse → gesperrt. 900×400 coarse → gesperrt. 1024×768 coarse → frei. 768×1024 coarse → frei. 500×800 fine → frei. Ein Wechsel von quer auf hoch löst neu aus.
2. Vitest je betroffener Seite: Gesperrt zeigt die Seite den Hinweis, die Liste/Daten bleiben sichtbar und kein schreibender Knopf ist da. `RoleEditPage` zeigt statt des Editors den Hinweis.
3. Vitest der Ausnahme: Der Klick ruft den Endpunkt mit dem Bereich. Erst nach Erfolg sind die Knöpfe da und `sessionStorage` ist gesetzt. Bei Fehler bleibt die Sperre und eine Meldung erscheint. Ein Eintrag mit fremder Konto-ID gilt nicht. Abmelden leert die Einträge.
4. Go-Test des Endpunkts (tabellengetrieben): Gültiger Bereich → 204 und genau ein Eintrag `auth.desktop_view` mit `area` und ohne weitere Daten. Unbekannter Bereich / unbekanntes Feld → 400. Ohne Sitzung → 401. Gast → 403. Der 31. Aufruf in einer Stunde → 429 ohne Eintrag.
5. Bestehende Vitest-Seitentests laufen unverändert grün (jsdom gilt als nicht gesperrt).
6. `./scripts/browsercheck --core` ist grün. Der neue Ablauf zeigt bei 360 px (mobil, hell/dunkel) den Hinweis ohne axe-/Überlauf-Befund, am Desktop nicht.
7. `./scripts/check` ist grün, inklusive i18n-Prüfung (de+en vollständig) und Hilfeseiten-Test.

## Sicherheit & Datenschutz
- Das ist **eine Bedien-Leitplanke, keine Sicherheitsgrenze**. Wer die Rechte hat, kann die Aktion per API, CLI oder Browser-Desktop-Modus weiterhin ausführen. So steht es in der Hilfe und in `docs/nur-am-computer.md`.
- Der Prüfprotokoll-Eintrag enthält nur die Konto-ID und den Bereich. Er enthält kein Gerät, keinen User-Agent und keine Bildschirmmaße. Die Löschfrist folgt dem Prüfprotokoll (Standard 1 Jahr).
- `sessionStorage` enthält nur die eigene Konto-ID und endet mit dem Tab. Der Endpunkt gewährt keine Rechte.

## Bedienung
Der Hinweis ist kein Assistent, sondern ein Zustand. Deshalb gibt es kein „Später“/„Jetzt nicht“. Inhalt: Überschrift „Bitte am Computer erledigen“, ein Satz Begründung, Link zur Hilfe, Knopf „Trotzdem in der Desktop-Ansicht öffnen“ (Variante outline, mindestens 48 px). Davor kommt eine Bestätigung im bestehenden `Dialog`: „Das wird im Prüfprotokoll vermerkt.“ mit „Öffnen“/„Abbrechen“. Farben kommen aus Material-3-Tokens, alle Texte über i18n.

## Vorbild
Kein direktes Vorbild in Abschnitt 11. Das Muster folgt dem bestehenden Kern: Wie Terminal und Re-Auth wird die bewusste Ausnahme im Prüfprotokoll vermerkt, statt sie hart zu verbieten.

## Später
- Ein Gerätehinweis für die Oberflächen der Module (über `web/ui`/topbar).

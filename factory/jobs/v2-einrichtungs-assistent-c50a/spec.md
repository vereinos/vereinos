# Module: Einrichtungs-Assistent (`provides.setup`, `GET /vos/setup`, `vos-setup.v1`)

## Ziel
Module mit Pflicht-Einstellungen (zuerst Beiträge: Gläubiger-ID, Vereinskonto, Sätze) haben heute keinen einheitlichen Weg, die Verwaltung zur Einrichtung zu führen; nach dem Hinzufügen weiß niemand, dass noch etwas fehlt. Danach meldet ein Modul seinen Einrichtungsstand über einen kleinen Vertrag, der Kern zeigt eine Karte unter „Offene Assistenten“ auf dem Schreibtisch, einen Knopf in der Modulübersicht und „Jetzt einrichten“ nach der Installation, und `web/ui` liefert die gemeinsame Assistenten-Hülle mit „Später“/„Jetzt nicht“. Voraussetzung für B4b.

## Umfang
- **Manifest** `sdk/module.schema.json`: optional `provides.setup {path, right}`. `path` `^/[A-Za-z0-9/_-]{0,127}$`, ohne `//` und `..`; `right` ein Recht aus `provides.rights` des Moduls. `core/internal/manifest`: `validateSetup` (Recht in `provides.rights`, `//`, `..`), `vos module validate` prüft mit; `ParseInstalled` lässt ungültiges `setup` weg und meldet `provides.setup` in `ignored`.
- **Vertrag** `sdk/contracts/vos-setup.v1.json`: Antwort auf `GET /vos/setup` (ohne `subject`, Aufruf-Token wie immer): `{contract:"vos-setup.v1", module, state, steps?}`; `state` ∈ `open` | `later` | `dismissed` | `done`; `steps {done,total}` optional, `1 ≤ total ≤ 20`, `0 ≤ done ≤ total`; `additionalProperties:false`, höchstens 4 KiB. **Keine Texte, keine URL** in der Antwort. Andere Methode `405`, Prüfung des Tokens zuerst (`401`).
- **Annahme Zustand:** Den Stand des Assistenten samt „Später“ (`later`) und „Jetzt nicht“ (`dismissed`) speichert **das Modul** in seiner Datenbank (vereinsweit, nicht je Person) und meldet ihn über `/vos/setup`; der Kern speichert nichts. Damit entfällt Kern-Migration 0052 (bleibt frei) und der Browser muss von der Modul-Oberfläche aus nicht den Kern aufrufen.
- **SDK-Prüfung** `sdk/vosconform`: `ValidateSetup(body, module)` (Größe, Schema, `module`, `done ≤ total`), Konstante `Setup`. `sdk/vosconform/conformtest.Setup(t, call, SetupOptions{ModuleID, Raw})`: gültige Antwort, `405` für `POST`, mit `Raw` `401` ohne und mit gefälschtem Token; ändert nichts. Referenz-Handler nur im Test.
- **Kern** neues Paket `core/internal/modsetup`: Cache je Modul (`state`, `steps`, Zeitpunkt). Abruf über `modcall` (Pfad `modcall.SetupPath`, Zeitlimit 8 s, 4 KiB), geprüft mit `vosconform.ValidateSetup`; Fehler/ungültig/`Disturbed(id)` → `unknown`, ohne Antwortinhalt im Log. Auffrischen: beim Start, nach erfolgreichem Install/Update-Job, und im Hintergrund, wenn ein Eintrag älter als 60 s gelesen wird (höchstens ein laufender Abruf je Modul). Entfernen eines Moduls löscht den Eintrag.
- **Schreibtisch:** Quelle `core.modsetup` (Abschnitt `wizards`) liefert nur aus dem Cache (wartet nie auf ein Modul): je installiertem Modul mit gültigem `setup`, `state` `open`/`later` und Konto mit `setup.right` eine Karte; `Title` ByLang aus Kern-i18n („{{module}} einrichten“, Modulname aus dem Manifest), `URL` = Modul-Adresse (`URLs()[id]`) + `path`, `Step` aus `steps`. Keine „Jetzt nicht“-Schaltfläche auf der Karte (das macht der Assistent im Modul).
- **Modulübersicht:** `GET /api/v1/modules` je installiertem Modul mit `setup`: `setup {state, url, allowed}` (`url` nur bei `allowed`, also Recht `setup.right`). `web/app/src/pages/admin-modules.tsx`: Knopf „Einrichten“ (`open`), „Einrichtung fortsetzen“ (`later`, `dismissed`), Hinweis „eingerichtet“ (`done`), nichts bei `unknown`. `module-dialogs.tsx`: nach `succeeded` bei Manifest mit `setup` und Recht ein Link „Jetzt einrichten“.
- **web/ui** neue Datei `web/ui/src/components/setup-wizard.tsx` (+ Test), keine Änderung bestehender Komponenten (wegen K5-ii-e): Hülle `SetupWizard` mit Titel, „Schritt n von m“, Inhalt (`children`), Zurück/Weiter/Fertig, „Später“, „Jetzt nicht“ und optionalem Hinweistext, wo der Assistent wiederzufinden ist. Texte kommen als Props (`labels`), weil `web/ui` kein i18n hat; Material-3-Tokens, vorhandener `Button`. Module sind noch unveröffentlicht (`packaging/module-images.json` `{}`, beitraege 2026.11.3, chat 2026.11.9, imkerei 2026.11.20): **kein Versionssprung**.
- **Doku/i18n:** `sdk/pflicht-endpunkte.md` Abschnitt „Einrichtungs-Assistent (optional)“ (Manifest, Vertrag, Zustände, Konformität, Muster der Hülle), Tabelle „Methoden, Subject und Fehler“ (kein `subject`); `docs/schreibtisch.md` (Quelle `core.modsetup`); `docs/architektur.md` Abschnitt 4 eine Zeile; `docs/hilfe/de|en/module.md`; i18n de + en (`modules.setup.*` in `web/app`, Kern-Locale für den Kartentitel).

## Nicht im Umfang
- Übernahme in einem Modul (Beiträge: B4b). Imkerei und Chat bieten keinen Assistenten an; ihre Manifeste bleiben unverändert.
- Kern-Migration, Zustand je Person, „Jetzt nicht“ direkt auf der Schreibtisch-Karte.
- Sperren von Modulfunktionen bis zur Einrichtung (Sache des Moduls).

## Akzeptanzkriterien
1. Tabellentests `core/internal/manifest`: `vos module validate` lehnt `setup.path` ohne führendes `/`, mit `//`, `..`, `?`, `#`, > 128 Zeichen sowie `setup.right` aus `core.*`, fremdem Modul oder nicht in `provides.rights` ab; nimmt ein gültiges `setup` und die unveränderten Manifeste von Imkerei, Chat, Beiträge an. `ParseInstalled` mit ungültigem `setup` liefert es nicht und meldet `provides.setup` in `ignored`.
2. `vosconform.ValidateSetup` (Tabellentest): nimmt alle vier `state` mit und ohne `steps` an; lehnt ab: unbekanntes Feld, falscher `contract`, fremdes `module`, `done > total`, `total` 0 oder 21, > 4 KiB. Fehler nennen Stelle und Regel, nie Werte.
3. `conformtest.Setup` besteht gegen den Referenz-Handler und schlägt fehl gegen Varianten, die `POST` mit 200 beantworten, ohne Token 200 liefern oder eine ungültige Antwort geben.
4. `modsetup`-Tests mit `httptest`-Modul: Abruf trägt ein gültiges Aufruf-Token für `/vos/setup`; ungültige Antwort, Zeitüberschreitung, 5xx und `Disturbed` → `unknown` (bei `Disturbed` kein Aufruf); zehn gleichzeitige Lesezugriffe auf einen veralteten Eintrag lösen genau einen Abruf aus; nach Install-/Update-Erfolg wird neu abgerufen, nach Entfernen ist der Eintrag weg.
5. Schreibtisch-Test: Karte nur bei `open`/`later` und Konto mit `setup.right`; keine bei `done`, `dismissed`, `unknown`, ohne Recht oder ohne gültiges `setup`. `URL` = Modul-Adresse + `path`; ein Modul, das zusätzlich `url` sendet, ist ungültig (`unknown`). Ein Modul, das 5 s schläft, verzögert `GET /api/v1/desk` nicht über `SourceTimeout`.
6. Handler-Test `GET /api/v1/modules`: `setup.state` wie im Cache, `url` nur mit Recht, `allowed=false` ohne Recht; Module ohne `setup` ohne Feld.
7. vitest `web/ui` `SetupWizard`: „Zurück“ fehlt bzw. ist deaktiviert im ersten Schritt, letzter Schritt zeigt „Fertig“; jeder Knopf ruft genau seinen Callback; „Schritt 2 von 5“ sichtbar; nach Schrittwechsel liegt der Fokus auf der Überschrift; `busy` deaktiviert alle Knöpfe; keine festen Farbklassen.
8. vitest `web/app`: Modulübersicht zeigt je Zustand den richtigen Knopf bzw. Hinweis und ohne `url` keinen Link; Hinzufügen-Dialog zeigt nach `succeeded` „Jetzt einrichten“ nur mit `setup` und Recht; Schreibtisch-Karte der Quelle `core.modsetup` hat „Weiter“ mit der Modul-URL und kein „Jetzt nicht“.
9. `./scripts/check` grün (gofmt, vet, Go- und Web-Tests, Manifeste, `i18ncheck` de + en); keine neue Migration; `packaging/module-images.json` und Modulversionen unverändert.

## Sicherheit & Datenschutz
- `/vos/setup` trägt kein Subject und keine personenbezogenen Daten; der Zustand ist vereinsweit. Keine neue Datenart, keine Löschfrist, kein Eintrag im Verarbeitungsverzeichnis.
- Das Modul liefert weder Text noch URL: Die Karte nutzt den Modulnamen aus dem installierten Manifest und eine vom Kern gebaute Adresse (geprüfter `path` unter der Modul-Adresse) – kein offener Redirect, keine eingeschleusten Texte.
- Sichtbarkeit nur mit `setup.right` (eigenes Modulrecht, vom Kern geprüft); das Recht des Moduls entscheidet auch im Modul selbst über die Einrichtungsseiten.
- Aufrufe nur mit Aufruf-Token, Zeitlimit, Größengrenze und Circuit-Breaker; der Ingress hält `/vos/*` von außen fern. Antworten und Ziele nie im Log.

## Bedienung
- `SetupWizard` hat immer „Später“ (Modul merkt sich den Stand → `later`, Karte bleibt auf dem Schreibtisch) und „Jetzt nicht“ (→ `dismissed`, keine Karte; über die Modulübersicht „Einrichtung fortsetzen“ jederzeit wieder startbar, Hinweistext sagt das).
- Alle Texte über i18n (de + en); die Hülle bekommt sie als Props. 360 px: Knöpfe umbrechen, Schrittanzeige als Text, nicht nur Farbe.

## Vorbild
- Home Assistant: Integration meldet „Einrichtung erforderlich“, das Frontend zeigt einen Hinweis und den Config-Flow; YunoHost: Fragen nach der Installation. Übernommen: das Modul meldet nur den Zustand, der Kern zeigt den Einstieg.

## Später
- Beiträge übernimmt `provides.setup` und `SetupWizard` (B4b).
- „Jetzt nicht“ direkt auf der Schreibtisch-Karte (bräuchte einen schreibenden Weg zum Modul, z. B. `POST /vos/setup`).
- Hinweis erneut zeigen, wenn ein Update neue Pflicht-Einstellungen bringt (`state` zurück auf `open` mit Grund).
- Browserprüfung `--core` mit einem Testmodul, das `provides.setup` anbietet (Karte, Modulübersicht).
- Push vom Modul („Stand geändert“) statt Abruf nach 60 s.

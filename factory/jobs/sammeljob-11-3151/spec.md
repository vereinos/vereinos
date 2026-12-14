# Sammeljob 11: Nacharbeiten Packaging-Prüfung, Gruppen-Assistent, Rollen über Gruppen

## Ziel
Nach Vereinsstruktur 3-ii und der Epoch-Prüfung bleiben kleine Lücken: die Dockerfile-Prüfung lässt Schreibvarianten durch, der Gruppen-Assistent schlägt einen veralteten Key vor, die Rollen-Herkunft rechnet quadratisch, Gast-Links bleiben nach Wegfall von `core.guests.invite` über Gruppen bis zum Einlösen offen, und die Oberfläche spiegelt die Liste sensibler Rechte von Hand. Danach sind Prüfung, Kern und Oberfläche an diesen Stellen dicht, und die Texte sind alltagsnäher.

## Umfang
1. **Packaging** (`packaging/epoch_test.go`): `checkRunMounts` vergleicht `type=` ohne Rücksicht auf Groß-/Kleinschreibung (`type=BIND`, `TYPE=bind` gilt als bind). `copySources` lehnt jede RUN-Zeile ab, die auf `\` endet (auch `cmd\` ohne Leerzeichen), wie bei COPY; die Prüfung `arg == "\\"` in `checkRunMounts` entfällt dafür. Eine Parser-Direktive `# escape=` (beliebige Schreibweise, mit/ohne Leerzeichen um `=`) am Dateianfang wird abgelehnt. Tabellengetriebene Testfälle für alle drei.
2. **Gruppen-Assistent** (`web/app/src/pages/admin-groups.tsx`, `groups-wizard.tsx`, `lib/groups.ts`): Router-State wird `start: { kind }` ohne `key`. Der Assistent schlägt den Key aus dem übergebenen Namen neu vor (`follow` startet `true`, wie ohne Start). `handedOverGroupName()` gibt den Namen einmal zurück und setzt `startName` danach auf `''`; Neuladen startet also ohne Namen.
3. **Kern Rollen** (`core/internal/roles/groups.go`): `rolesWithOrigins` baut eine Map id → Herkunft statt `slices.IndexFunc` je Rolle. Verhalten unverändert.
4. **Gast-Links vorzeitig widerrufen** (nur `core/cmd/vos-core/*_wiring.go`): Die Guards auf Gruppen-Schreibvorgänge (`groups.SetGroupGuard`), Abteilungs-Mitgliedschaften (`departments.SetMembershipGuard`, also auch Datenpflege) und Abteilungs-Struktur (`SetStructureGuard`) rufen nach der bestehenden rolereach-Prüfung in derselben Transaktion `guests.Service.RightsChangedTx` auf (Akteur = Konto `by`). Annahme: Das reicht als „einfach machbar“; die Reihenfolge des Aufbaus in `main` wird so angepasst, dass guests vor dem Setzen der Guards existiert. Die Prüfung beim Einlösen bleibt maßgeblich.
5. **Transport `confirmation_required`**: in 3-ii erledigt (Kern `transport.go` Refusal, `admin-transport.tsx`/`lib/transport.ts` behandeln den Code). Nur bestätigen, nichts ändern.
6. **Rollen-Oberfläche** (`web/app/src`):
   - `role-origins.tsx`: „über Gruppe X“ als ein i18n-Satz `roles.origins.viaGroup` mit Platzhalter, der Gruppenname als Link per `<Trans>`-Komponente; `viaGroupPrefix` entfällt.
   - Gruppenseite (`admin-group.tsx`, GroupRolesSection): Rolle ohne Namen in der Rollenliste erscheint als „Unbekannte Rolle“ (neuer i18n-Schlüssel), nicht als rohe ID. Retry-Knopf bekommt `type="button"`.
   - Sensible Rechte kommen vom Kern: `ConfirmationError` trägt die sensiblen Rechte, die die Bestätigung auslösen (sortiert, `roles.Sensitive`); die 409-Antwort ergänzt `"rights": [...]` (additiv). `reach-confirm-dialog.tsx` zeigt diese Rechte; `isSensitiveRight` in `lib/roles.ts` entfällt. `reachToConfirm` bleibt rückwärtskompatibel oder bekommt eine Schwester-Funktion für die Rechte.
   - `admin-group.tsx` lädt `listGroups` nicht mehr für `otherKeys`; Key-Kollisionen meldet der Kern (Feldfehler `key: exists`), der Dialog zeigt ihn am Feld.
   - Wörter: „Binden/Lösen“ → „verbinden/trennen“ (z. B. „Gruppe trennen?“, „Verbinden“) in `groups.roles.*` und `roles.groups.*` von `de.json`; `en.json` analog („Connect/Disconnect“). Bezeichner im Code bleiben.

## Nicht im Umfang
- `core/internal/transport`, `admin-transport.tsx`, `lib/transport.ts`, `vos stand` (paralleler Job vereinsstruktur-3b-transport).
- Kalender und Benachrichtigungen, die Rollen nur direkt lesen (siehe Später).
- Migrationen, neue Endpunkte, neue Abhängigkeiten.
- Widerruf von Gast-Links bei Wechseln, die ohne Schreibvorgang entstehen (Regelgruppe über Datum).

## Akzeptanzkriterien
1. `go test ./packaging/...` enthält Fälle, die `RUN --mount=type=BIND`, `RUN --mount=TYPE=bind,…`, `RUN echo a\` (ohne Leerzeichen), `RUN a \` und `# escape=\`` / `#ESCAPE = \`` ablehnen und `RUN --mount=type=cache,…` weiter erlauben; alle grün.
2. Vitest: „Neue Gruppe“ mit Name „Jugend Fußball“ öffnet den Assistenten mit Key `jugend-fussball`, Router-State enthält kein `key`; zweiter Aufruf von `handedOverGroupName()` liefert `''`; Ändern des Namens im Assistenten ändert den Key mit.
3. Bestehende Tests in `core/internal/roles` bleiben grün; `rolesWithOrigins` enthält keine Suche je Rolle mehr (Code-Review).
4. Go-Test (vos-core-Wiring oder guests): Mitglied mit offenem Gast-Link verliert `core.guests.invite`, weil es (a) aus einer manuellen Gruppe entfernt wird, (b) seine Abteilung verlässt, die eine Regelgruppe mit gebundener Rolle speist → der Link ist in derselben Transaktion widerrufen (`guest.link_revoke`, `reason=right_revoked`). Hat es das Recht weiter (direkt), bleibt der Link.
5. Abschlussbericht bestätigt mit Fundstellen, dass Transport `confirmation_required` behandelt; keine Datei des Transport-Jobs geändert (`git diff --stat`).
6. Vitest/Go: (a) Herkunft rendert „über Gruppe <Link>Vorstand</Link>“ aus einem Schlüssel in de und en; (b) Gruppenseite zeigt für unbekannte Rollen-ID den Text „Unbekannte Rolle“, nicht die ID; (c) Retry hat `type="button"`; (d) Go-HTTP-Test: 409 enthält `rights` mit genau den sensiblen Rechten, Dialog-Test zeigt sie, `isSensitiveRight` existiert nicht mehr; (e) Gruppenseite ruft `GET /api/v1/groups` nicht auf, Key-Konflikt beim Speichern erscheint am Feld; (f) `de.json` enthält in den Rollen-/Gruppen-Abschnitten kein „Binden“/„Lösen“ mehr.
7. `./scripts/check` grün; `./scripts/browsercheck` für Gruppen- und Rollenseite ohne neue Befunde.

## Sicherheit & Datenschutz
- Gruppennamen bleiben aus dem Router-State und damit aus der Session-History (Art. 9 DSGVO); jetzt auch der daraus abgeleitete Key.
- Früherer Widerruf von Gast-Links verringert Rechte nur; er läuft in der Transaktion der Änderung, ein Fehler rollt die Änderung zurück (wie bei Rollen). Prüfprotokoll ohne Namen, wie bisher.
- Die 409-Antwort nennt nur Rechte-IDs der eigenen Rolle, keine Personen; nur wer `core.roles.write` hat, bekommt sie.
- Keine personenbezogenen Daten in Logs; keine neuen Datenarten.

## Bedienung
Keine neuen Assistenten. Alle neuen und geänderten Texte über i18n in de und en; „verbinden/trennen“ einheitlich in Knöpfen, Dialogtiteln, Hinweisen und Fehlermeldungen der Rollen-Gruppen-Bindung.

## Später
- Kalender und Benachrichtigungen lesen Rollen nur direkt, nicht über Gruppen: gehört zu Vereinsstruktur Teil 5.
- Gast-Links bei zeitgesteuertem Wegfall einer Regelgruppe (ohne Schreibvorgang) vorzeitig widerrufen; bis dahin greift die Prüfung beim Einlösen.

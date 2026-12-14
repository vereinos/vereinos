# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (59/59 Tests im Skript selbst, vitest/i18ncheck/go test laut Lauf alle bestanden, Exit 0).

## Befunde
Keine.

Stichproben, die die Spec abdecken:
- `my-helpers.tsx`/`admin-club.tsx`/`lib/club.ts`: `guestsOffAdmin` + Link „Gäste zulassen“ nur mit Einladerecht **und** `core.club.write` (sonst weiter `helpers.noRight`, nachvollziehbare Abweichung von der wörtlichen Spec, im Bericht begründet); `GUESTS_ANCHOR` zentral in `lib/club.ts`, `#gaeste` liegt auch im gesperrten Zustand um den Sperrhinweis, Scroll per Hash-Effekt. Test prüft `href` und den Weg bis zum Schalter.
- `guest-passkey.tsx`: `GuestPasskeyReminder` korrekt aus `guest-start.tsx` herausgezogen, gleiche Bedingung (`later`, kein Passkey, `canAdd`), `hidden` hält den Assistenten während „opening“ gemountet; auf `guest-access.tsx` oben vor „Deine Apps“ eingehängt.
- `desktop-only.tsx`/`admin-terminal.tsx`: `textTerminal` nur für `area === 'terminal'`; der Handy-Text erscheint laut Test nie zusammen mit dem Sperrhinweis (genau ein Hinweis gesperrt, `data-terminal-mobile` erst nach der Ausnahme).
- `share-link.tsx`/`helper-invite-dialog.tsx`/`my-helpers.tsx`: `ShareNames` mit `host`/`club`, Fallback `textNoClub` ohne Vereinsnamen; Tests decken Einladung, neuen Anmeldelink und die vereinslose Variante ab.
- `roles.tsx`/`role-edit.tsx`: Umbenennen-Icon `PencilLine` statt `Type`, Test prüft ein anderes Icon als „Bearbeiten“; `FOLD_ALL_FROM = 4` mit Tests für 3 (kein Knopf) und 4+ Gruppen (Beschriftung wechselt, 48 px).
- `core/internal/roles/catalog_test.go`: Tabellenfall deckt `{"en": id}` (kein Name), `{"en": id, "de": "…"}` (Name bleibt) und einen echten Namen ab; `catalog.go` bewusst unverändert, wie von der Spec verlangt.
- `docs/nur-am-computer.md`, `docs/hilfe/{de,en}/gaeste.md`: Rückfrage-Überspringen bei „Erneut versuchen“ und die neuen Texte dokumentiert.
- Erweiterung `scripts/browsercheck`: entfernt `provides.guest_rights` aus einer Kopie des Imkerei-Manifests (`route-module.json`), bevor es als Route ohne Modul registriert wird; bricht mit `setup_failed` (Exit 2) ab, falls die Zeile nach dem `sed` noch vorhanden ist. Das behandelt nur Testdaten, keine Kern- oder SDK-Logik; die Begründung in `docs/browserpruefung.md` (unwirksames Gastrecht `imkerei.helfen` über den Admin als Gastgeber, Ingress-502, Warteseite nie erreicht) ist nachvollziehbar und mit Gegenprobe im Bericht belegt. `web/e2e/flows/core/gaeste.spec.ts` prüft zusätzlich die Erinnerungskarte auf „Mein Gastzugang“.
- Texte durchgängig de+en ergänzt (de.json/en.json), i18ncheck Teil von `./scripts/check` ist grün.

Keine toten Abstraktionen, keine neue Abhängigkeit, keine Endlos-Polling-Stellen gefunden. Die im Build-Bericht vermerkte Abweichung bei Spec Punkt 1 (Link nur mit beiden Rechten) ist sachlich richtig begründet und ändert kein Akzeptanzkriterium nachteilig.

Urteil: OK

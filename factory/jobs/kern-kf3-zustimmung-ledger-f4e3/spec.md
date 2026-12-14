# Kern K-F3: provides.ledger im Zustimmungsdialog, Kleinkram

## Ziel
Bietet ein Modul `provides.ledger` an (bald „Spenden“ mit vier Arten, alle `personal: true`), sieht die Verwaltung beim Installieren und Aktualisieren heute nicht, dass es Buchungsvorschläge für die Vereinskasse liefert und dass sich diese auf einzelne Personen beziehen können. Danach zeigt der Zustimmungsdialog die Arten mit Namen und Kennzeichen „personenbezogen“, beim Update die neuen und die neu personenbezogenen Arten. Nebenbei drei Kleinigkeiten aus K-F3.

## Umfang
- **Supervisor-Katalog** (`core/internal/supervisor/catalog.go`): `CatalogModule.Ledger` und `CatalogPrevious.Ledger` als `[]CatalogLedgerKind{kind, name{de,en}, personal bool}` aus `provides.ledger` der Katalogversion bzw. der gespeicherten `module.json`, ohne `[]` (nie `null`).
- **Kern** (`core/internal/modules/jobs.go`, `manage.go`): Felder `ledger` und `previous.ledger` lesen, prüfen und im Katalog `GET /api/v1/modules/catalog` weitergeben. Prüfung über neue Funktion `manifest.ValidLedgerKinds` mit denselben Regeln wie `validateLedger` (höchstens 10, Muster, jede Art einmal, Name de+en); ungültig → Eintrag weg mit `problem=ledger`; fehlendes Feld (älterer Supervisor) → `[]`.
- **Oberfläche**: `web/app/src/lib/modules.ts` (Typ, Parser, `ledgerChanges(e)` → neue Arten und Arten, die von nicht personenbezogen/neu auf `personal: true` gehen); neue Komponente `web/app/src/components/module-ledger.tsx` (`LedgerSection` im Hinzufügen-Dialog nach „Gäste“, `LedgerKindList`); in `module-update-dialog.tsx` unter `provides` wie die Gast-Rechte.
- Texte de+en in `web/app/src/locales/{de,en}.json`; `modules.update.provides` nennt zusätzlich „Buchungsvorschläge für die Kasse“.
- Hilfe `docs/hilfe/{de,en}/module.md`: je ein Satz in den bestehenden Absätzen zu Hinzufügen und Aktualisieren, **keine neue Zeile** (bleibt bei 60).
- Doku `docs/supervisor-schnittstelle.md` (Katalogfelder `ledger`, `previous.ledger`, Beispiel-JSON).
- Browserablauf `web/e2e/flows/core/modul-kasse.spec.ts` (Katalog, Übersicht und Aufträge per `page.route` wie `modul-gaeste.spec.ts`).
- Kleinkram: `scripts/check` ruft gofmt auch über `sdk` auf, `sdk/vosconform/conformtest/conformtest_test.go` wird formatiert; Testfall HEAD außerhalb des Rückwegs in `ledgerfwd_test.go`; Paketkommentar von `core/internal/ledgerfwd/ledgerfwd.go` neu umbrechen (Inhalt gleich).

## Nicht im Umfang
- Änderungen am Vertrag in `sdk/` (nur gofmt), an `ledgerfwd`-Verhalten, an `vos-ledger.v1`.
- Neue Zustimmungsart, eigenes Häkchen oder Tabelle (wie `module_address_consents`): keine Kern-Migration, 0054 bleibt frei.
- Zusätzliche Details im Prüfprotokoll; Anzeige in der CLI.

## Akzeptanzkriterien
1. `./scripts/check` prüft gofmt über `core packaging modules scripts sdk` und ist grün; `gofmt -l sdk` ist leer.
2. Test in `ledgerfwd`: HEAD auf Liste und Seite ohne Rückweg (kein `oidc.WithModule`) ergibt `404 not_found`, kein Modulaufruf, kein Prüfprotokoll-Eintrag. Paketkommentar hat keine Zeile über 80 Zeichen.
3. Supervisor-Test: `GET /v1/catalog` liefert für ein Manifest mit `provides.ledger` die Arten mit `kind`, `name`, `personal` in Manifest-Reihenfolge, ohne `[]`; `previous.ledger` aus der installierten Version, bei unlesbarer `module.json` `[]`.
4. Kern-Test (tabellengetrieben): gültige Arten gehen durch; zu viele, doppelte, falsches Muster, fehlender Name de/en führen zu `problem=ledger` und weggelassenem Eintrag; fehlendes Feld ergibt `[]`.
5. Ein Update, das eine Art hinzufügt oder `personal` von `false` auf `true` setzt, steht mit `consent: ["provides"]` im Katalog (bestehende Regel `sameProvides`, Test im Supervisor) und läuft ohne diese Zustimmung nicht.
6. Hinzufügen-Dialog (vitest): Bei `ledger` erscheint der Abschnitt „Buchungsvorschläge für die Kasse“ mit Name in UI-Sprache, Art-Kennung darunter und bei `personal: true` dem Hinweis „bezieht sich auf einzelne Personen“; ohne `ledger` kein Abschnitt.
7. Update-Dialog (vitest): Beim Eintrag `provides` stehen nur neue Arten und Arten, die personenbezogen werden; unveränderte Arten und entfallene nicht.
8. Alle neuen Texte existieren in de und en (`scripts/i18ncheck` grün); `docs/hilfe/{de,en}/module.md` haben je höchstens 60 Zeilen.
9. `./scripts/browsercheck --core --flow core/modul-kasse` zeigt beide Dialoge bei 360 px und Desktop, hell/dunkel, ohne CSP-/Konsolenfehler und ohne axe-Befund.

## Sicherheit & Datenschutz
- Nur Anzeige: Rechte, Rückweg und Feed bleiben unverändert. Die Zustimmung bindet wie bisher `version` + `manifest_sha256` in `module.install_requested`/`module.update_requested` (bei Update `consent=provides`); damit ist belegt, welchen Arten zugestimmt wurde.
- Keine personenbezogenen Daten im Katalog (nur Art-Kennungen und Namen). Logs nennen bei `problem=ledger` nur Modul-ID.
- Modulgrenze: der Dialog liest nur den Katalog des Kerns; kein Aufruf des Moduls.

## Bedienung
- Abschnitt im Hinzufügen-Dialog nach „Gäste“, gleiche Typografie (`text-label-large`, Liste wie `GuestRightList`), Material-3-Tokens, keine festen Farben. Kein eigenes Häkchen: „Installieren“ bzw. „Zustimmen und aktualisieren“ ist die Zustimmung; „Später“/„Jetzt nicht“ im Update-Dialog bleiben.
- Einleitungstext (de, sinngemäß): „Dieses Modul bietet der Vereinskasse Buchungsvorschläge an: Datum, Betrag und Art, ohne Namen und Kontodaten. Abholen kann sie nur ein Modul mit dem Recht ‚Buchungsvorschläge abholen‘; jeder Abruf steht im Prüfprotokoll.“ Hinweis bei `personal`: „Bezieht sich auf einzelne Personen: Aus den Einträgen lassen sich einzelne Beträge ablesen.“

## Festlegungen (nach Empfehlung)
- Keine Migration und keine neue Zustimmungsart: Jede Änderung an `provides` (auch Name einer Art) ist schon heute zustimmungspflichtig (`consentChanges`/`sameProvides` in `supervisor/update.go`); es fehlt nur die Anzeige.
- Kein Audit-Detail `ledger`: Der Eintrag wird vor dem Lesen des Manifests geschrieben; `manifest_sha256` genügt als Beleg, Umbau wäre unverhältnismäßig.
- Wegfallende Arten oder `personal` true→false werden im Update nicht eigens genannt (weniger Daten, Zustimmung trotzdem nötig).
- Ungültiges `ledger` lässt den Katalogeintrag weg (wie `guest_rights`), statt ihn ohne Angabe zu zeigen: lieber nicht installierbar als unvollständig angezeigt.

## Entscheidungen für den Maintainer
- **Bestehende Installationen, deren Modul per Update neu `provides.ledger` bekommt:** Der Code verlangt dafür bereits die Zustimmung `provides` (Supervisor verweigert das Update sonst mit `consent_required`); ohne Update gibt es keinen Feed. Heute hat kein Modul im Katalog `provides.ledger`, Altfälle gibt es also nicht. Lücke bleibt nur bei Installation über die CLI bzw. Umzug – wie bei allen anderen `provides`. **Empfehlung:** keine zusätzliche Feed-Sperre im Kern (bräuchte Tabelle wie bei Anschriften, Migration 0054). **Bau kann sofort beginnen.**

## Vorbild
YunoHost zeigt vor der Installation, was eine App bekommt; wir haben das Muster schon für Rechte und Gast-Rechte (`module-guest-rights.tsx`) und übernehmen es eins zu eins.

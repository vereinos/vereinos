# DSGVO-Hinweis beim Anbieter hinzufügen

## Ziel
Wer Module verwalten darf und über den Assistenten „Anbieter hinzufügen“ einen fremden Anbieter einträgt, erfährt bisher nur etwas über Technik und Vertrauen, aber nichts über den Datenschutz. Danach sagt der Assistent in einfachen Worten: Der Verein bleibt für die Daten seiner Mitglieder verantwortlich und braucht mit dem Anbieter meist einen Vertrag zur Auftragsverarbeitung. Die Hilfeseite „Module anderer Anbieter“ erklärt das ausführlicher.

## Umfang
Nur Texte und eine Zeile Oberfläche. Kein Go-Code, keine Migration, keine neue Abfrage oder Checkbox.

- `web/app/src/components/module-publishers.tsx`: im Schritt `explain` des Assistenten ein fünfter Listenpunkt `modules.publishers.wizard.explain.privacy`, direkt nach `rights` (vor `address`). Der vorhandene Hilfe-Link bleibt.
- `web/app/src/locales/de.json` und `en.json`: neuer Schlüssel `modules.publishers.wizard.explain.privacy`. Vorschlag:
  - de: „Für die Daten eurer Mitglieder bleibt euer Verein verantwortlich, auch in Modulen dieses Anbieters. Verarbeitet ein Modul solche Daten für euch, braucht ihr mit dem Anbieter meist einen Vertrag zur Auftragsverarbeitung (Art. 28 DSGVO).“
  - en: „Your club stays responsible for its members' data, also in this publisher's modules. If a module processes such data for you, you usually need a data processing agreement with the publisher (Art. 28 GDPR).“
- `docs/hilfe/de/module-anbieter.md` und `docs/hilfe/en/module-anbieter.md`: neuer Abschnitt „Datenschutz“ / „Data protection“ mit Anker `{#datenschutz}`, eingefügt nach „Was ‚nicht von VereinOS‘ heißt“ und vor „Anbieter hinzufügen“. Inhalt (3–5 Sätze): Verein bleibt Verantwortlicher; ein Modul, das Mitgliederdaten lesen oder speichern darf, verarbeitet sie im Auftrag des Vereins; dafür braucht es meist einen Vertrag nach Art. 28 DSGVO, den der Anbieter nennen oder anbieten kann; vor dem Hinzufügen klären. Formulierung im Stil von `docs/hilfe/de/ki.md` Abschnitt „Auftragsverarbeitung“ (gleiche Begriffe). Zusätzlich im Abschnitt „Anbieter hinzufügen“ ein Satz mit Verweis auf `#datenschutz`.
- Annahme: Der Hinweis gilt für jeden Anbieter, unabhängig davon, welche Rechte seine Module später verlangen (beim Hinzufügen sind die Module noch unbekannt). Deshalb „meist“.
- Annahme: Begriffe „Verein“, „Anbieter“, „Modul“; aus dem Rechte-Vokabular nur „Funktion“ und „Zugang“, keine Wörter aus `docs/hilfe/vocabulary_test.go`.

## Nicht im Umfang
- Kein Feld „Vertrag zur Auftragsverarbeitung liegt vor“ beim Anbieter, kein Eintrag im Verarbeitungsverzeichnis, keine Speicherung.
- Kein Hinweis im Installations-Assistenten einzelner Module.
- Keine Rechtsberatung: keine Aussage, wann genau ein Vertrag nötig ist oder nicht, keine Vorlagen, keine Links auf Gesetzestexte.
- Keine Änderung an `docs/module-anbieten.md` (Anleitung für Anbieter).

## Akzeptanzkriterien
1. Der Schritt `explain` des Assistenten zeigt den Text aus `modules.publishers.wizard.explain.privacy` als Listenpunkt nach `rights`; ein vitest in `web/app/src/pages/admin-modules-publishers.test.tsx` prüft, dass der deutsche Text im Schritt `[data-wizard-step="explain"]` steht.
2. `de.json` und `en.json` enthalten den Schlüssel; die bestehenden Übersetzungstests (`docs/hilfe/translations_test.go`, i18n-Vollständigkeit der Oberfläche) sind grün.
3. Beide Hilfeseiten haben den Abschnitt mit Anker `{#datenschutz}` an derselben Stelle; `docs/hilfe/hilfe_test.go` und `vocabulary_test.go` sind grün.
4. Der Text nennt „Art. 28 DSGVO“ (en: „Art. 28 GDPR“), „Vertrag zur Auftragsverarbeitung“ und dass der Verein verantwortlich bleibt; er enthält keine Zusage, dass ein Vertrag nicht nötig sei.
5. `./scripts/check` ist grün; `./scripts/browsercheck --core` zeigt den Assistenten bei 360 px ohne neue Befunde (Konsole, axe).

## Sicherheit & Datenschutz
Reine Hinweistexte. Keine neuen personenbezogenen Daten, keine Rechte- oder Modulgrenzen-Änderung. Der Assistent bleibt nur für Zugänge mit dem Recht „Module verwalten“ erreichbar.

## Bedienung
Kein neuer Schritt: Der Hinweis steht im bestehenden ersten Schritt, „Später“ und „Jetzt nicht“ bleiben unverändert. Alle Texte über i18n (de + en). Kurz, ohne Juristendeutsch, im Ton der übrigen Listenpunkte.

## Vorbild
Eigener Bestand: Hinweis zur Auftragsverarbeitung bei KI-Anbietern (`docs/hilfe/de/ki.md`, `processorContractHint` in `de.json`) und bei „Backup außer Haus“. Gleiche Begriffe übernehmen.

## Später
- Optional beim Anbieter vermerken „Vertrag zur Auftragsverarbeitung liegt vor“ und im Verarbeitungsverzeichnis zeigen (wie bei KI-Anbietern).
- Hinweis im Installationsdialog eines fremden Moduls, wenn es Mitgliederdaten lesen darf.

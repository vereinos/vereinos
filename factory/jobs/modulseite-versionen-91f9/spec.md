# Modulseite: Versionen zeigen, Updates sichtbar machen

## Ziel
Wer in der Verwaltung die Module betreut, sieht auf der Modulseite heute nicht, welche Version installiert ist. Ein verfügbares Update fällt kaum auf: Der Reiter heißt nur „Updates • 1“, und der Hinweis auf der Karte nennt nur die neue Version. Danach steht die installierte Version auf jeder Karte, ein Update ist auf der Karte und am Reiter deutlich zu sehen, und der Update-Dialog zeigt weiterhin „alt → neu“.

## Umfang
Nur Oberfläche (`web/app`), keine Änderung an Kern, API oder Migrationen.

- `web/app/src/components/module-card.tsx`
  - **Versionszeile:** In `ModuleCard` steht unter der Kurzbeschreibung (bzw. unter dem Kopf, wenn es keine gibt) dezent `modules.version` („Version 2026.12.1“), `text-body-small text-on-surface-variant`, `data-version=""`. Nur wenn `m.version` nicht leer ist.
  - **Update-Hinweis** (`case 'update'` in `HintLine`): Der Text wird zum neuen Schlüssel `modules.hint.update` („Update auf {{version}} verfügbar“ / „Update to {{version}} available“). Die Schaltfläche „Zum Update“ öffnet wie bisher den Update-Dialog, nimmt aber `variant="secondary"` (M3 tonal) statt `outline`, damit sie auffällt. Sperrgrund (`updateLock`) und Handy-Hinweis bleiben unverändert.
  - Vorrang der Hinweise (`cardHint`) und das Verhalten bei „Jetzt nicht“ (zurückgestellt → kein Hinweis auf der Karte) bleiben, wie sie sind.
- `web/app/src/pages/admin-modules.tsx` (nur die Reiterliste um Zeile 1045)
  - Mit fälligen Updates heißt der Reiter `Updates` plus **M3-Badge** mit der Anzahl: kleines rundes Element (`rounded-full bg-error text-on-error text-label-small`, mindestens 16 px hoch, `min-w-4 px-1`), `aria-hidden`, `data-updates-badge=""`. `ariaLabel` bleibt `modules.tabs.updatesCount` („Updates, 1 verfügbar“). Ohne fällige Updates nur „Updates“ wie bisher.
  - Der Schlüssel `modules.tabs.updatesDot` entfällt (de, en und alle Sprachdateien, in denen er steht).
- `web/app/src/locales/de.json`, `en.json`: neue/entfernte Schlüssel. Andere Sprachen fallen auf en zurück.
- Update-Dialog (`module-update-dialog.tsx`): zeigt „Version alt → neu“ bereits (`data-versions`, durch `admin-modules-update.test.tsx` abgedeckt). Keine Änderung; nur sicherstellen, dass er unverändert bleibt.
- Tests: `admin-modules-tabs.test.tsx` (Erwartung „Updates • 1“ anpassen), Kartentest in `admin-modules-update.test.tsx` oder `admin-modules.test.tsx` erweitern.
- Annahme: Die Badge-Farbe `error`/`on-error` gibt es als Token in `web/ui`; sonst `bg-primary text-on-primary`.

## Nicht im Umfang
- Hinweis auf Modul-Updates auf der Startseite der Verwaltung (`admin-home.tsx`): bräuchte dort den Katalogabruf, nicht klein.
- `web/app/src/components/module-publishers.tsx` und der Abruf der Kataloge (paralleler Job `store-abruf-und-liste-8918`).
- Änderungen an Reiter „Updates“ (`module-updates.tsx`), Detailseite, Kern-Update-Anzeige.
- Vorrang der Kartenhinweise ändern (etwa Update vor „Anmeldung fehlt“).

## Akzeptanzkriterien
1. Ein installiertes Modul mit `version: '2026.12.1'` zeigt auf seiner Karte unter „Installiert“ `[data-version]` mit „Version 2026.12.1“; mit leerer Version fehlt die Zeile (vitest).
2. Bietet der Katalog 2026.12.2 an und ist das Update nicht zurückgestellt, zeigt die Karte „Update auf 2026.12.2 verfügbar“ und eine Schaltfläche „Zum Update“, deren Klick den Update-Dialog mit `[data-versions]` = „Version 2026.12.1 → 2026.12.2“ öffnet (vitest).
3. Mit einem fälligen Update lauten die Reiter „Installiert (n)“, „Hinzufügen (n)“, „Updates“ mit `[data-updates-badge]` = „1“ und `aria-label` „Updates, 1 verfügbar“; nach „Jetzt nicht“ verschwindet der Badge; `updatesDot` kommt in keiner Sprachdatei mehr vor (vitest, grep).
4. `./scripts/check` grün; `./scripts/browsercheck` für die Modulseite ohne neue Befunde (360 px und Desktop, hell/dunkel, axe-Kontrast des Badges).

## Sicherheit & Datenschutz
Keine neuen Daten, keine personenbezogenen Daten. Versionen kommen aus den schon geladenen Daten (`ModuleInfo.version`, Katalogangebot). Update-Hinweis und Badge erscheinen wie bisher nur für Konten mit `core.modules.manage` (Angebote werden nur dann berechnet); die Versionszeile sieht jeder, der die Modulseite sehen darf – das ist schon heute auf der Detailseite so.

## Bedienung
Kein Assistent. Alle Texte über i18n (de + en). Material-3-Tokens, keine festen Farben. Auf 360 px darf der Reiter-Badge die Reiterzeile nicht umbrechen (die Zeile scrollt seitlich, `Tabs` bleibt unverändert); die Schaltfläche „Zum Update“ bricht wie bisher über `wrapButtonClass` um.

## Vorbild
Home Assistant: Add-on-Karte zeigt die installierte Version, ein Update erscheint als hervorgehobener Eintrag mit Zähler-Badge in der Seitenleiste „Einstellungen“. Wir übernehmen Version auf der Karte und Zähler-Badge am Reiter.

## Später
- Kleiner Hinweis „n Modul-Updates verfügbar“ auf der Startseite der Verwaltung bzw. Badge am Navigationspunkt „Module“.
- Update-Hinweis auf der Karte auch zeigen, wenn ein dringenderer Hinweis (Anmeldung fehlt, gestört) Vorrang hat.

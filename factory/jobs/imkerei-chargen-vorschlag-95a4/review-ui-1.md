# UI-Review Runde 1

## Befunde

Keine. Im Einzelnen geprüft:

- **Material 3 / Tokens:** `treatment-lot-field.tsx` und `stock-restore-dialog.tsx` nutzen durchweg bestehende Bausteine (`Field`, `selectClass()`, `Input`, `ConfirmDialog`, `Alert`, `Button`) statt Neubauten. Keine festen Farbwerte oder Inline-Styles in den geänderten Dateien (geprüft per Grep auf `#`-Hex, `rgb(`, `style=`); `no-fixed-colors.test.ts` laut `build.md` grün. `selectClass()` liefert `min-h-12` (48 px) für das native `<select>`.
- **`ConfirmDialog` `tone`:** Neue, optionale Eigenschaft `tone` (`'destructive'` Standard, `'default'` für „Zurückholen“) ändert nur die Button-Variante, keine neue Farbdefinition – bestehende `Button`-Varianten aus `web/ui` werden wiederverwendet. Sinnvoll, weil Zurückholen kein zerstörender Vorgang ist.
- **Topbar-Symbol `drop`:** Neuer SVG-Pfad in der festen Liste `NAV_ICONS`, gleiche Form wie die übrigen Einträge (kein externer Import, kein CDN), laut `build.md` durch `nav.test.ts` und `sdk/nav.md` abgedeckt.
- **Responsiv:** `<select>` in `treatment-lot-field.tsx` und `stock-restore-dialog.tsx` ist nativ (keine CDN-/Portal-Abhängigkeit), bricht bei langen Übersetzungen nicht das Layout, da native Dropdowns eigenständig umbrechen/scrollen. Der Browserbericht (`.cache/browsercheck/20261103T151013Z`, 60 Läufe über 15 Abläufe × 4 Projekte, u. a. `imkerei/lager`) ist für alle Projekte „passed“, 0 Befunde (`report.json`); für `imkerei/lager` gibt es nur bekannte, bestehende Hinweise (axe ungeprüft, einzelne Ziele < 48 px mobil auf der Stand-Übersicht), keine neuen Treffer in den neuen Komponenten.
- **Hell/Dunkel:** Alle vier Projekte (`desktop-hell`, `desktop-dunkel`, `mobile-hell`, `mobile-dunkel`) laufen für `imkerei/lager` grün durch den erweiterten Ablauf (Chargen-Vorschlag, Netz aus → Textfeld, Zurückholen-Dialog).
- **Barrierefreiheit:** Das Chargen-Feld läuft über `Field`, das Label, `aria-describedby` für Hinweis/Fehler und Fokus-Verwaltung übernimmt; der Wechsel zu „Andere Charge eingeben“ setzt den Fokus programmatisch auf das Freitextfeld (`focusInput`/`useEffect`), wie in der Spec verlangt. Die Restore-Schaltfläche hat ein eigenes `aria-label` mit Artikelname. Fehler im Dialog laufen über `role="alert"`. `ConfirmDialog` behält Fokus auf „Abbrechen“ (laut Spec unverändert aus dem bestehenden Baustein).
- **PWA/Datensparsamkeit:** Lagerabfragen laufen nur online und für `ownStock`; Chargen/Lieferanten bleiben laut `build.md` nur im React-Query-Cache, keine IndexedDB/Snapshots. Keine externen Schriften/CDNs in den neuen Dateien.
- **Sprachen:** `locales/de.json`/`en.json` enthalten alle neuen Schlüssel (`lotNone`, `lotOption(Until)`, `lotOther`, `inStock`, `noOpenLot`, `restore*`) parallel in de/en, keine hartkodierten Texte in den neuen Komponenten.

Urteil: OK

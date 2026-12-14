# UI-Review Runde 1

## Befunde
Keine Befunde.

Geprüft: `git diff main...HEAD` (hive-detail.tsx, apiary-detail.tsx, inspection-form.tsx, offline.ts, hooks.ts, locales) sowie Screenshots aus `.cache/browsercheck/full1/screenshots/imkerei/volk-offline/` in allen vier Kombinationen (mobile/desktop × hell/dunkel): Volk-Seite ohne Netz, Formular „Durchsicht erfassen“, Ansage nach dem Speichern, „2 warten auf Übertragung“, Stand-Seite mit Völkerliste, Rückkehr mit Netz.

- Material 3: Neue Stellen nutzen ausschließlich vorhandene Komponenten (`Button`, `PageHeader`, `HiveStatusBadge`, `SnapshotHint`, `Card`) und Tokens (`text-body-large`, `text-on-surface-variant`, `text-primary`, `bg-surface-container-low`, `divide-outline-variant`, `rounded-large`). Keine Inline-Styles oder feste Farbwerte im Diff; `no-fixed-colors` laut `build.md` grün.
- Responsiv: Auf Mobile (360–393 px in den Screenshots) stehen die Knöpfe „Durchsicht erfassen“/„Schnellkontrolle“ untereinander, auf Desktop nebeneinander; keine horizontale Rollbalken sichtbar. Der Link-Eintrag der Völkerliste trägt `min-h-12`, der Warte-Link ebenso – beide erfüllen die 48-px-Zielgröße unabhängig von Zeilenumbrüchen.
- Hell/Dunkel: Beide Themen in den Screenshots zeigen durchgängig ausreichenden Kontrast (dunkler Text auf hellem Grund, heller Text auf dunklem Grund), Primärfarbe/Badges bleiben in beiden Themen lesbar.
- Barrierefreiheit: Ansagen laufen über `<p role="status">` (Durchsicht- und Schnellkontroll-Meldung), die Völkerliste ist eine `<section aria-labelledby>` mit `<h2>`, Status wird zusätzlich als Badge (nicht nur Farbe) angezeigt, Icons sind `aria-hidden`. Router-State wird nach der Ansage mit `replace` gelöscht, damit Zurück/Neuladen sie nicht wiederholt.
- PWA/Offline: Die neue schlanke Volk-Ansicht liest bewusst nur aus dem lokalen Schnappschuss (`offlineHiveById`/`useFormHive`), keine externen Schriften oder CDNs im Diff.
- Sprachen: Neue Texte liegen in `de.json` und `en.json` (i18n-Test laut `build.md` grün); die längeren deutschen Sätze („1 Eintrag dieses Volks wartet auf Übertragung“, Durchsicht-/Schnellkontroll-Ansagen) brechen das Layout in den Mobile-Screenshots nicht, Umbrüche wirken normal.

Urteil: OK

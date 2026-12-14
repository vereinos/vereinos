# UI-Review Runde 2
Geprüft: Commit 3ee41f7f (setup.tsx, year-card.tsx, account-list.tsx, categories.tsx) und die Screenshots 09, 10 und 11 bei 360 px (hell und dunkel) aus `.cache/browsercheck/20261126T100948Z`. Der Lauf ist grün (20/20).

## Befunde
1. [niedrig] web/finanzen/src/pages/setup.tsx (CategoriesStep, `<summary>`) – Der Chevron ist da (Screenshot 11: aufgeklappt zeigt er nach oben). Der Zustand „zugeklappt“ ist im Screenshot nicht zu sehen; die Drehung `group-open:rotate-180` und der Test belegen ihn nur im Code. In Safari kann das Standard-Dreieck zusätzlich erscheinen, weil `list-item` bei `flex` dort nicht immer entfällt. → Optional `[&::-webkit-details-marker]:hidden` an die `summary` setzen und einen Screenshot des zugeklappten Zustands ergänzen.
2. [niedrig] setup.tsx (Intro, `-mb-2` am Hilfelink) – Der Leerraum zwischen „Hilfe“ und Inhalt ist deutlich kleiner (Screenshot 09: etwa 50 statt 80 px) und gleichmäßig. Der negative Rand kann den Fokusring des Links am unteren Rand mit dem folgenden Inhalt überlappen lassen, aber der Ring wird nicht abgeschnitten (kein `overflow-hidden` darum). Kein Handlungsbedarf.

## Behoben aus Runde 1
- Befund 1 (Chevron): behoben. Der Chevron ist `aria-hidden`, nutzt Token-Farbe `text-on-surface-variant`, hat `shrink-0` und `motion-reduce:transition-none`; die Zusammenfassung ist jetzt als aufklappbar erkennbar. Der Fokusring bleibt.
- Befund 2 (Hilfelink-Einrückung): `-ms-3` nur ohne Überschrift; die Ausrichtung ist an der Textkante (Screenshot 11).
- Befund 3 (Leerraum): behoben, siehe oben. Zielgröße des Links bleibt 48 px.
- Befund 4 (Screenreader): behoben. Der `sr-only`-Satz mit Kürzel und Jahr ist für sich verständlich; der sichtbare Text ist `aria-hidden`, also keine doppelte Ansage.

## Neu geprüft
- Schritt 1: Die Überschrift der YearCard ist `sr-only`, bleibt Fokusziel und Regionsname. Keine doppelte sichtbare Überschrift, keine zweite Hilfe (Screenshot 09, hell und dunkel in Ordnung).
- Der längere Intro-Text in Schritt 2 bricht bei 360 px sauber um, ohne horizontale Rolle (Screenshot 10). Er ist lang, aber lesbar. Finnisch, Chinesisch, Griechisch und Bulgarisch sind nicht eigens gerendert; die Umbruchklassen bleiben.
- „Zurück zum Assistenten“ (categories.tsx): `Button asChild variant="outline"` mit `Link` und aria-hidden-Symbol, nur Token-Klassen, wiederverwendet. In Ordnung.
- Keine festen Farben, keine Inline-Styles, `web/ui` unverändert, keine externen Quellen. axe (Kontrast) im Browsercheck grün.

Urteil: OK

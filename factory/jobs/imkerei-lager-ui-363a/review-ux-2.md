# UX-Review Runde 2

## Befunde
1. [niedrig] `stock-item-dialog.tsx` (`MinimumFields`, Anlegen „Vorhandenes Mittel“) – Auf dem Formular stehen zwei sichtbare Beschriftungen „Einheit“: einmal beim Feld für die Einheit des Postens, einmal beim Auswahlfeld direkt neben „Mindestbestand (optional)“. Die zugänglichen Namen (`aria-label`) unterscheiden sich zwar korrekt für Screenreader-Nutzer, aber sehende Nutzerinnen sehen zweimal denselben Text auf einem Bildschirm. Durch die Nähe zum Feld „Mindestbestand“ und die Gruppierung in einer Zeile ist die Zuordnung in der Praxis noch nachvollziehbar, bei flüchtigem Lesen am Handy (kleine Schrift, selten im System) ist eine Verwechslung aber nicht ausgeschlossen (z. B. Einheit des Postens aus Versehen als Einheit des Mindestbestands gelesen). → Für das zweite Feld eine eigene, kurze sichtbare Beschriftung verwenden (z. B. „Einheit“ nur beim Postenfeld lassen, beim Mindestbestand-Feld z. B. nur das Einheiten-Symbol/die Auswahl ohne wiederholtes Label, oder „für Mindestbestand“ ergänzen), damit auch ohne Screenreader kein doppelter Text entsteht.

## Prüfung der Vorrunde
- review-ux-1 #1 (Mindestbestand nur in Grundeinheit, Kopfrechnen nötig): behoben. `MinimumFields` bietet jetzt dieselbe Einheiten-Auswahl (kg/g, l/ml, Stk.) wie der Buchungsdialog; beim Anlegen startet sie in der Grundeinheit des gewählten Mittels, beim Bearbeiten in der Einheit der Karte, ungerundet vorbelegt („2“ l statt „2000“ ml). Löst das gemeldete Problem vollständig.
- review-ux-1 #2 (festes „€“ bei Gesamtpreis): behoben durch neutrale Beschriftung „Gesamtpreis (optional)“ / „Total price (optional)“ in `de.json`/`en.json`. Die im Build dokumentierte Begründung (Server speichert nur eine Zahl ohne Währung, keine Vereinswährung im Kern, Preis wird nirgends angezeigt) ist nachvollziehbar und vermeidet eine geratene, möglicherweise falsche Währungsanzeige.
- Neu durch Runde 2 (Nachkommastellen-Grenze, `tooPrecise`/`validation.stockPrecision`): Die Fehlermeldung „Zu viele Nachkommastellen: in g, ml und Stück höchstens 6, in kg und l höchstens 9.“ ist klar, nennt die Grenze konkret und erscheint sowohl im Buchungsdialog als auch beim Mindestbestand. Kein stilles Runden – entspricht dem Grundsatz „exakte Mengen“.

## Prüfung im Detail (ohne weiteren Befund)
- Zustände (leer, lädt, Fehler, ohne Rechte, ohne Netz) unverändert zu Runde 1 und weiterhin bedacht.
- Kein Assistent vorgesehen (laut Spezifikation); „Später“/„Jetzt nicht“ entfällt zu Recht.
- Alle neuen und geänderten Texte (`inventory.field.minUnit`, `validation.stockPrecision`, `inventory.movement.price`) liegen in de und en vor.
- CLI/Backend nicht betroffen, nur Oberfläche.

Urteil: OK

# UI-Review Runde 1

Geändert ist nur Text (i18n-Sätze, Auswahl der Variante in `approval-notice.ts`). Keine neuen Farben, Inline-Styles oder Komponenten. Die Fotos wurden angesehen:

- `mobile-hell` und `mobile-dunkel`, `03-storno-dialog-mit-vier-augen.png` (360 px): Der Satz „Wer die Rolle für Benachrichtigungen hat, bekommt eine Nachricht.“ umbricht sauber auf 6 Zeilen. Der Knopf „Storno beantragen“ ist ganz sichtbar, ebenso „Abbrechen“. Der Dialog hat keine Seitenrolle, der Kontrast stimmt in beiden Themen.
- `mobile-hell`, `05-freigaben-eigener-antrag-offen.png`: Die Karte „Von dir beantragt“ zeigt den Satz. Der Foto-Ausschnitt endet am Satz, weil die Seite weiter unten liegt. Das ist kein Layoutfehler.
- `desktop-hell`, `05-freigaben-eigener-antrag-offen.png`: Der Satz steht auf 2 Zeilen, „Zurückziehen“ steht darunter, nichts wird abgeschnitten.
- `mobile-dunkel`, `10-einrichten-ausschalten-beantragt.png`: Die Vier-Augen-Karte nimmt den Satz auf 5 Zeilen auf, „Zu den Freigaben“ und die Warnbox folgen ohne Überlappung.
- `mobile-hell`, `abschluss-mit-freigabe/01-jahr-2025-abschluss-beantragt.png`: Die Meldung nach dem Abschluss-Antrag wird 8 Zeilen lang. Der Knopf „Zu den Freigaben“ bleibt in der Box, nichts bricht.

Die Variante „Sag ihr Bescheid – sie bekommt keine Nachricht.“ ist kürzer als der Satz davor und daher unkritisch. Lange Übersetzungen (Finnisch) und andere Schriften sind nicht fotografiert. Die Sätze stehen im normalen Fließtext, der umbricht. Das Risiko ist niedrig.

## Befunde
1. [niedrig] web/finanzen/src/locales – Finnisch, Chinesisch, Griechisch und Bulgarisch sind nicht fotografiert → bei Gelegenheit prüfen. Der Fließtext umbricht, daher kein Blocker.

Urteil: OK

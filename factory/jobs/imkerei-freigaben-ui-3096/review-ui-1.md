# UI-Review Runde 1

## Befunde
Keine Befunde mit Schwere „hoch“ oder „mittel“. Komponente nutzt durchgehend Design-Tokens (`text-title-large`, `text-body-*`, `bg-surface-container-low`, `text-on-surface-variant`, `text-error`, `accent-primary` usw.), wiederverwendete Bausteine (`Button`, `Input`, `Alert`, `Modal`, `ConfirmDialog`, `Field`/`selectClass`), keine festen Farbwerte oder Inline-Styles gefunden (`apiary-sharing.tsx`). Texte durchgehend über i18n (de/en vollständig, Platzhalter konsistent). Fokus/Escape, `aria-live`-Status, `aria-describedby` bei Offline-Begründung, Radiogruppen mit `<legend>`/`<label>` korrekt umgesetzt. Browserbericht (`WT/.cache/browsercheck/20261103T154526Z`) zeigt für `imkerei/freigaben` in allen vier Projekten (360 px/Desktop, hell/dunkel) Status „passed“, 0 Befunde; verbleibende Einträge sind nur „hints“ (ungeprüfter axe-Kontrast im `ConfirmDialog`-Overlay, Radioknöpfe 20×20 px mit `min-h-12`-Label als Zielfläche, alte <48px-Elemente „Zum Inhalt springen“/Stand-Kacheln) – diese sind im Build-Bericht plausibel als bekanntes, bestehendes Muster erklärt (gleich wie Lager-Dialoge) und nicht neu durch diese Änderung verursacht.

Geprüfte Screenshots (mobil 360 px hell, Dialog „Helfer hinzufügen“; Stand ohne Helfer; Stand mit Helfer/Rollen-Select+Entfernen; Desktop dunkel nach Entfernen) zeigen sauberes, vertikal gestapeltes Layout ohne horizontales Scrollen, lesbaren Kontrast in beiden Themen, und Status-Meldung „Freigabe für … entfernt.“ sichtbar per `aria-live`.

1. [niedrig] `web/imkerei/src/components/apiary-sharing.tsx:188` – Natives `<select>` für die Rollenwahl statt einer M3-Select-Komponente aus `web/ui`; folgt aber demselben Muster wie andere Stellen im Modul (`field.tsx`/`selectClass`) und ist laut Spec ausdrücklich vorgegeben ( „natives `<select>`“) – kein Änderungsbedarf.
2. [niedrig] `web/imkerei/src/components/apiary-sharing.tsx:321` – Radio-Eingaben sind mit `size-5` (20×20 px) kleiner als die 48-px-Zielgröße; die klickbare Fläche ist durch `min-h-12` auf dem umschließenden `<label>` dennoch ausreichend groß (bereits im Build-Bericht als Hinweis benannt, bestätigt durch Browserbericht ohne echten Treffer bei „findings“).

Lange Übersetzungen (de) und Platzhaltertexte (z. B. „Es passen mehr als {{count}} Personen – bitte Suche eingrenzen.“, Leave-Text) brechen laut Screenshots das 360-px-Layout nicht (Zeilenumbruch über mehrere Zeilen, `break-words` bei Namen). Kein Hinweis auf externe Schriften/CDNs; CSP im Bericht unverändert (`default-src 'self' …`).

Urteil: OK

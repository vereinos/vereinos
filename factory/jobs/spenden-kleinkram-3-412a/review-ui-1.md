# UI-Review Runde 1

Geprüft: Diff `web/`, Fotos des Browserlaufs 20261129T202920Z (Meine Spenden leer: mobile hell/dunkel, Desktop hell angesehen).

## Befunde
1. [niedrig] web/spenden/src/components/page.tsx:92-97 – `loadKey` ist Modulzustand und wird vom ersten gerenderten `PageHeader` gesetzt. Zurück auf den Ladeeintrag setzt keinen Fokus mehr (bekannte Nebenwirkung). Rendert die erste Seite keinen `PageHeader` (z. B. Sperr- oder Ladeansicht ohne Kopf) und der Nutzer wechselt dann die Seite, wird der Schlüssel der Zielseite als `loadKey` gemerkt und der erste Wechsel setzt keinen Fokus → Der Fall ist selten und kein WCAG-Verstoß (2.4.3 verlangt hier keinen Fokussprung, die Dokumenttitel-Änderung per `useTitle` bleibt). Vertretbar; Vorschlag: `loadKey` in `app.tsx` einmal beim Start aus `history.state?.key` lesen statt im ersten Header.
2. [niedrig] web/spenden/src/components/field.tsx:41 – Live-Region ist ab dem ersten Rendern da, höflich, leer `sr-only` (kein Gap im Flex-Layout). Gut. `id`/`aria-describedby` erscheinen erst mit dem Hinweis; das ist unkritisch, der Hinweis wird per Live-Region angesagt und danach beim Fokus auf das Feld vorgelesen. Kein Handlungsbedarf.
3. [niedrig] Fotos mobile-hell/-dunkel, desktop-hell: Leerzustand „Meine Spenden“ ist sauber. Überschrift, Karte mit Titel und Text, kein Überlauf bei 360 px, Kontrast in beiden Themen gut lesbar (Text auf Karte, Rahmen sichtbar), Tokens statt fester Farben. Die Hilfe-Schaltfläche steht auf Mobil mit Einzug unter dem Untertitel (vorbestehend, nicht Teil dieser Änderung). Der Leerzustand nennt den Normalfall und den nächsten Schritt (Kasse fragen); er hat keinen Link, daher keine Bedienelementprobleme.
4. [niedrig] `break-words` an beiden Hinweisvarianten in field.tsx, `min-w-0` am Feldcontainer vorhanden → lange deutsche/finnische Wörter und CJK brechen das Layout nicht. In Ordnung.
5. [niedrig] locales/de.json, en.json – Linktexte am Mail-Schalter jetzt unterscheidbar („Hilfe zu dieser Einstellung“ / „E-Mail-Versand einrichten (Administration)“), beide Sprachen vorhanden, Schlüssel paarweise geändert. Der zweite Link nennt Zielgruppe und Ziel, damit für Screenreader-Linklisten eindeutig. Gut. Texte länger geworden (coreNameDiffers, prefilled, emptyNext); durch `break-words` unkritisch.

Keine festen Farben, keine Inline-Styles, keine neuen Komponenten, keine externen Ressourcen im Diff; Offline-Verhalten unberührt.

Urteil: OK

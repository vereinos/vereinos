# UI-Review Runde 1

## Befunde
Die Änderung fügt nur eine neue i18n-Zeichenkette (`queue.wrongAccount`, de/en) und eine bedingte Textauswahl in `src/pages/queue.tsx` hinzu (`t(wrongAccount ? 'queue.wrongAccount' : 'queue.paused')`). Kein neues Markup, keine neue Komponente, keine CSS-/Inline-Styles. Der neue Absatz nutzt dieselben bestehenden Klassen (`text-body-medium text-on-surface-variant`) wie der bisherige `queue.paused`-Hinweis und denselben `<p>`-Rahmen ohne feste Breite – Umbruch, Theming und Kontrast sind damit identisch zum bereits geprüften Bestandscode.

Keine Befunde mit Einstufung „hoch“ oder „mittel“.

1. [niedrig] `web/imkerei/src/pages/queue.tsx:82` – Der neue Text ist mit ca. 150 Zeichen deutlich länger als `queue.paused`; bei 360 px Breite bricht er zwar um (kein horizontales Scrollen, da `<p>` ohne `nowrap`/feste Breite), nimmt aber mehrere Zeilen ein. Unkritisch, da reiner Fließtext ohne Bedienelemente daneben – kein Änderungsbedarf, nur zur Kenntnis für künftige Übersetzungen (fi/weitere Sprachen könnten noch länger werden).

## Prüfung gegen die Kriterien
- Material 3: keine neuen Farbwerte/Inline-Styles, bestehende Typo-Klasse wiederverwendet. OK.
- Responsiv: reiner Textknoten in bestehendem Flow-Container, kein neues Bedienelement, daher keine 48-px-Anforderung einschlägig; kein horizontales Scrollen zu erwarten. OK.
- Hell/Dunkel: `text-on-surface-variant` ist ein Theme-Token, deckt beide Modi ab wie beim bisherigen `paused`-Text. OK.
- Barrierefreiheit: reiner Text, keine Information nur über Farbe, kein Fokus-relevantes Element neu hinzugekommen. OK.
- PWA: keine externen Ressourcen, keine CDN-Schriften. OK.
- Sprachen: de/en wie in der Spec gefordert vorhanden; Umbruchverhalten unverändert zum bestehenden Muster, kein Layoutbruch erkennbar.

Urteil: OK

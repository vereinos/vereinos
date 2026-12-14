# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (alle Prüfungen bestanden). Keine Browserchecks gelaufen. Der rote `backup`-Lauf am Handy stammt von main und wird nicht bewertet.

## Befunde
1. [niedrig] web/ui/src/components/tooltip.tsx:~140 – Die Rückgabe `children` bei leerem Text und das Fragment `[Knopf, Tooltip]` bei vorhandenem Text bewahren den Knopf nur, weil React ein unverschlüsseltes Top-Level-Fragment als Array behandelt und Index 0 wiederverwendet. Das ist React-Verhalten, das man kaum vermutet. → Der Test `blocked-hint.test.tsx` sichert es ab (gleicher Knopf, Fokus bleibt). Ein Kommentar an der Stelle `if (!shown) return children;` würde helfen, ist aber kein Muss.
2. [niedrig] web/app/src/components/hint.tsx:~114 – `BlockedHint` rendert den Tooltip jetzt auch ohne Grund, bei leerem Text kommt nur der Knopf zurück. Das ist richtig und einfach. Der Kommentar nennt das Warum, also den Verlust des Fokus beim Neuaufbau. → Kein Handlungsbedarf.

Geprüft:
- `isOpen`-Ref beim Esc: Der Listener hängt zwischen Blur und dem nächsten Render noch am Dokument und schluckte vorher ein Esc, das der fokussierten Stelle gehört. Die Prüfung `!isOpen.current` behebt das. `hide()` setzt den Ref synchron, `show()` ebenfalls. Der neue Test deckt genau diese Lücke ab, mit Fokuswechsel und Esc in einem `act`.
- Das Aufräumen der Listener bleibt unverändert, es gibt keinen neuen Zustand und kein neues Leck.
- Sicherheit, CSP und Stabilität sind unverändert. Es gibt nur Darstellung, keine neue Abhängigkeit und kein `style`-Attribut.
- Spec-Abdeckung Etappe c: Alle 11 Texte sind drin. Die Abweichungen von der Spec sind in `build.md` mit Beleg im Code begründet. Der Code hat Vorrang, wie die Spec es verlangt. Die Seitentests und der E2E-Ablauf decken die Beschreibung über `aria-describedby` bzw. das Label des Grunds ab.
- `ai.removeKey` als sichtbarer Hinweis statt Kurzhilfe, weil dort ein Kästchen steht und kein Knopf. Das ist nachvollziehbar und in `docs/architektur.md` §7 Regel 4 dokumentiert.

Urteil: OK

# UX-Review Runde 1

## Befunde

1. [niedrig] `docs/hilfe/de/ki-anwendungen.md`, `docs/hilfe/en/ki-anwendungen.md` – Die beiden Beispielfragen stehen als normaler Fließtext-Absatz zwischen den Aufzählungen, nicht als eigene Liste oder hervorgehobener Block. Für ältere/seltene Nutzer wäre eine kleine visuelle Abhebung (z. B. eigene Zwischenüberschrift „Das kannst du fragen“ mit Liste) leichter überfliegbar. Kein Blocker, rein kosmetisch für die Doku-Seite.

2. [niedrig] `web/app/src/pages/connect.tsx` – Der Personen-Hinweis bei Kern-Werkzeugen (`mcp.connect.personal`) erscheint jetzt möglicherweise mehrfach auf der Seite (bei `my_events` und ggf. bei einem Modulwerkzeug). Das ist laut Spec gewollt und konsistent mit dem bestehenden Muster bei Modulwerkzeugen, aber für eine Vorständin, die die Seite zum ersten Mal sieht, lohnt sich ein Blick, ob der wiederholte Satz noch klar genug ist oder ob am Seitenende ein zusammenfassender Satz („Einige der oben genannten Werkzeuge geben personenbezogene Daten weiter“) die Seite entlasten würde. Nur eine Anregung, kein Mangel.

## Würdigung
- Texte für `my_events`/`my_unread` in de/en sind klar, ohne Fachjargon, nennen konkrete Grenzen (höchstens 31 Tage, nur Zahlen) und sind über i18n vollständig gepflegt (keine fehlenden Schlüssel).
- Der Personen-Hinweis bei `my_events` nutzt exakt das etablierte Muster der Modulwerkzeuge – keine Inkonsistenz, kein neuer Begriff.
- Fehlendes `personal_tools` (älterer Kern) wird in `mcp.ts` robust als leere Liste behandelt – kein Absturz, keine verwirrende Anzeige.
- Die Hilfeseite „ki-anwendungen“ bekommt zwei konkrete, alltagsnahe Beispielfragen – genau das, was ehrenamtliche, seltene Nutzer brauchen, um zu verstehen, wozu die Funktion gut ist.
- Datenschutztexte (`docs/datenschutz/mcp.md`, `docs/datenschutz/kalender.md`) benennen Betroffene, Empfänger und Grenzen der Werkzeuge verständlich und ergänzen die bestehenden Abschnitte stimmig, ohne den Ton zu wechseln.
- Kein Assistent nötig (Spec sieht explizit „kein Assistent, nur die bestehende Seite /verbinden“ vor) – „Später“/„Jetzt nicht“ sind hier nicht einschlägig.
- CLI ist nicht betroffen (keine CLI-Texte geändert).
- Zustände: leer (keine Kern-Werkzeuge ohne Calendar/Unread-Option → Zeilen fehlen einfach, kein Fehlerzustand nötig), Fehler (ungültige Eingabe → Fehlerergebnis ohne Daten, englische technische Meldung geht an die KI-Anwendung, nicht an den Menschen direkt – konsistent mit bestehenden Kern-Werkzeugen wie `club_info`), ohne Rechte (Werkzeug fehlt in Liste bzw. `denied`), ohne KI (Seite funktioniert unverändert ohne verbundene Anwendung) – alle sind bedacht.

Urteil: OK

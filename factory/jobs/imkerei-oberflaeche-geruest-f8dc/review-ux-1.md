# UX-Review Runde 1

## Befunde
1. [niedrig] `web/imkerei/src/components/home.tsx`, `lib/session.tsx` (`logout()`) – Klick auf „Abmelden“ zeigt keine sofortige Rückmeldung; der Zustand wechselt erst nach Abschluss von `POST /logout` auf „Abgemeldet“, vorher bleibt die Seite unverändert sichtbar (Knopf bleibt klickbar) → Knopf während des Wartens deaktivieren oder kurz einen Ladehinweis zeigen, damit es bei langsamer Verbindung nicht wie ein Hänger wirkt.
2. [niedrig] `lib/session.tsx` (`run()`) – Jeder Fehler außer 401 (z. B. künftige 403 bei Fachseiten) landet im selben Zustand „failed“ mit Text „… ist gerade nicht erreichbar“ und Knopf „Erneut versuchen“. Für 2a passt das (noch keine rechtegeschützten Aufrufe), ab 2b sollte ein Rechte-Fehler einen eigenen, passenden Text bekommen statt „erneut versuchen“, sonst klicken Mitglieder sinnlos.
3. [niedrig] Terminologie zwischen Modulen – Beim Chat zeigt der Zustand „abgemeldet“ den spezifischeren Knopftext „Wieder anmelden“ (`signInAgain`), die Imkerei nutzt überall „Anmelden“. Keine Verwechslungsgefahr, aber für ein einheitliches Vokabular über Module hinweg wäre ein gemeinsamer Begriff sauberer (evtl. Thema für die geplante SDK-Zusammenführung).

## Würdigung
- Alle Texte (Startseite, Zustände „lädt/abgelaufen/abgemeldet/Fehler“, „nicht gefunden“) sind klar, ohne Fachjargon, konsistent in Duzform und decken sich sprachlich mit dem Chat-Modul; de/en vollständig und per i18n-Test auf gleiche Schlüssel geprüft.
- Zustände „lädt“, „bereit“, „Sitzung abgelaufen“, „abgemeldet“, „Fehler“ sind alle mit eigener Anzeige behandelt; „abgemeldet“ erklärt verständlich, dass die Vereins-Anmeldung weiter besteht.
- Stille Erneuerung mit Schleifenschutz (2 Minuten je Tab), Rücksprung auf die ursprüngliche Route nur per Allowlist und über den Router, kein Open-Redirect-Risiko.
- Barrierefreiheit: Überschrift der Zustandsseite erhält Fokus, Ladezustand hat `role="status"`, Fehlfall `role="alert"`.
- Handy-Tauglichkeit durch `viewport-fit=cover` und schlichtes, einspaltiges Layout gegeben.
- Kein Assistent vorgesehen (laut Spezifikation „entfällt Später/Jetzt nicht“) – korrekt so umgesetzt, keine Lücke.
- CLI nicht betroffen (nur Weboberfläche und interne Go-Server-Routen in diesem Gerüst).

Urteil: OK

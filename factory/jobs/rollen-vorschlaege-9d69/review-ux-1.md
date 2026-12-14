# UX-Review Runde 1

## Befunde
1. [niedrig] `module-role-hints.tsx` `RoleHintRow` – bei `allowed=false` wird zusätzlich zum ausgegrauten Kästchen nur `opacity-38` auf dem `<label>` gesetzt; der Grund-Text direkt darunter ist aber nicht reduziert (volle Deckkraft), was im hellen Theme etwas unruhig wirken kann → optional den Grund-Absatz visuell dem Rest der Zeile unterordnen (z. B. etwas kleinere/gedämpfte Darstellung), rein kosmetisch, keine Blockade.
2. [niedrig] Reihenfolge der Vorschlagszeilen – Code iteriert einfach über `openRoleHints(hints)` in Manifest-Reihenfolge; `create`- und `extend`-Zeilen können gemischt erscheinen. Für ehrenamtliche Nutzer wäre eine feste Reihenfolge (z. B. neue Rollen zuerst, hervorgehobene „erweitert“-Zeilen danach) etwas vorhersehbarer → kein Muss, da bei max. 10 Vorschlägen übersichtlich.

## Würdigung
- Kein eigener Assistent nötig und auch keiner eingeführt: Der Abschnitt „Vorgeschlagene Rollen“ hängt sich sauber in den bestehenden Zustimmungsdialog (Hinzufügen/Aktualisieren); „Später“/„Jetzt nicht“ des Update-Dialogs bleiben unverändert erhalten und wirken weiter auf die ganze Aktualisierung einschließlich der Rollen.
- Ablauf: sinnvolle Standardwerte – neue Rolle vorausgewählt, Erweitern bewusst **nicht** vorausgewählt (Eskalationsrisiko), nichts wird doppelt eingegeben. Abwählen aller Kästchen = „Ohne Rollen fortfahren“, genau wie in der Spec gefordert. Scheitert die Übernahme, bleibt die Installation/das Update bestehen (kein Rückfrage-Dialog nötig, da die Rollen jederzeit nachträglich im Rollen-Editor angelegt werden können – Rückgängig-Prinzip eingehalten). Bei veralteter Zielrolle (`changed`) zeigt die Seite denselben Abschnitt mit frischem Stand erneut, statt nur eine Fehlermeldung zu werfen – gute Wiederverwendung statt Rückfrage.
- Texte (de/en, `modules.roleHints.*`): klar, ohne Fachjargon, mit Pluralformen (`_one`/`_other`), „wirkt für N Personen“ exakt wie gefordert; Fehlertext „failed“ sagt, dass das Modul trotzdem installiert ist und die Rollen selbst angelegt werden können – inklusive Link „Zu den Rollen“. Begründungstexte für `allowed=false` (`builtin`, `escalation`) sind verständlich und nennen die Regel ohne Fachbegriffe wie „RBAC“.
- Zustände: leer (kein Abschnitt, wenn alle Vorschläge `present` sind oder keine existieren), lädt/Fehler des Katalogs unverändert vom bestehenden Dialog übernommen, ohne Rechte (`allowed=false` deaktiviert mit Begründung statt nur grau ohne Erklärung), `reauth_required` löst die übliche Bestätigung aus und versucht danach erneut. „Ohne KI“ ist hier nicht einschlägig, da die Funktion keine KI-Aufrufe enthält.
- CLI: nicht betroffen (nur `vos module validate` geprüft, keine neuen Nutzer-Befehle/Hilfetexte in der CLI).
- Hilfe-Seiten (`docs/hilfe/de|en/module.md`, `rollen.md`) erklären den Ablauf in Alltagssprache, inklusive Verweis auf die Eskalationsregel und Prüfprotokoll-Vermerk.
- Rollennamen/Rechtenamen aus dem Manifest werden als reiner Text gerendert (kein `dangerouslySetInnerHTML`), mit der Kennung als `<code>` darunter – entspricht der Vorgabe „Text, nie HTML, Kennung darunter“.

Urteil: OK

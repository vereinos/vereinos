# UX-Review Runde 1
## Befunde
1. [niedrig] `docs/cli.md` Tabellenzeile `vos stand show` – Der Satz „Bei `403` nennt die Meldung beide Rechte, denn der Kern sagt nicht, welches fehlt“ ist technisch korrekt, aber für einen Vorstand ohne Kontext etwas abstrakt („der Kern sagt nicht, welches fehlt“ klingt nach Kern-Fehler statt nach normalem Rechte-Fehlen). Wäre an sich nur eine Stilfrage, kein Blocker.
2. [niedrig] Fehlermeldung `errStandForbidden` – Text ist klar und nennt beide Rechte sowie den nächsten Schritt („ask an administrator“), das ist genau das, was ehrenamtliche Nutzer brauchen. Einzige kleine Unschärfe: „ask an administrator for the missing one“ setzt voraus, dass der Leser weiß, dass er nur eines der beiden Rechte braucht, nicht beide – das steht aber auch so in der Spec und in `docs/stand.md`, also konsistent.
3. [niedrig] Hilfetext `vos members add` – Die neue Fortsetzungszeile `        --joined-on YYYY-MM-DD` folgt exakt dem bereits etablierten Muster von `vos export …` und `vos import members …` (8 Leerzeichen Einzug für reine Fortsetzung des Befehls ohne Beschreibung). Einheitlich, keine Verwirrung zu erwarten.

Die drei genannten Punkte sind Stilfragen ohne Auswirkung auf Verständlichkeit oder Nutzbarkeit. Kein i18n betroffen (CLI-Hilfetexte und -Fehlermeldungen von `vos` sind laut bestehender Praxis nur englisch, wie der restliche Datei-Bestand zeigt). Fehlermeldung sagt klar, was zu tun ist (Administrator fragen, welches der beiden Rechte fehlt). Die Doku (`docs/cli.md`, `docs/stand.md`) ist entsprechend knapp und konsistent ergänzt. Abgrenzung zu `reauth_required`/`forbidden_origin`/anderen Befehlen bleibt wie gefordert unverändert und ist getestet.

Urteil: OK

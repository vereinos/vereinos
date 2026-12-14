# UX-Review Runde 1
## Befunde
1. [niedrig] README.md Kopf – `<picture>` ist sauber (zentrierter Block, `<source>` für dunkel, `<img>` mit 120 px und sprechendem alt-Text, beide SVGs vorhanden). Wirkt einladend, kein Handlungsbedarf.
2. [niedrig] web/app/src/components/auth-layout.tsx – Logo (32 px, `alt=""`) steht direkt vor dem Namen „VereinOS“, dekorativ und damit für Screenreader korrekt, keine feste Farbe, kein neuer Text. Der Schlüssel `app.logoAlt` ist (de/en) angelegt, aber noch ungenutzt; laut Spec gewollt. → Nichts zu tun.
3. [niedrig] docs/marke/README.md – Verständlich, deutsch, Dateiliste und Neuerzeugung klar beschrieben. Der Satz „Entwurf von Claude, entschieden vom Maintainer“ ist für Vereinsleitungen irrelevant, aber harmlos (Entwicklerdoku). → Optional belassen.
4. [niedrig] docs/benachrichtigungen.md – Geänderter Satz ist sachlich richtig und passt zur Marken-Doku (`icon-192.png`, PNG wegen Android, Verweis auf `docs/marke/README.md`). Technische Entwicklerdoku, kein Jargonproblem für Endnutzer.
Zustände (leer, Fehler, Rechte, ohne KI): nicht betroffen, es kommen keine neuen Abläufe oder Texte für Menschen hinzu außer dem Logo.
Urteil: OK

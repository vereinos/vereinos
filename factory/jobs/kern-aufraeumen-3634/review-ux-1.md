# UX-Review Runde 1

## Einordnung
Die Änderung ist überwiegend Backend (Rate-Limit-Ausnahme fürs Abmelden, Cache-Header für `index.html`, ein Paketkommentar, eine Testrace-Behebung). Es gibt keine neuen Texte, keine neue Oberflächen-Logik und keinen neuen CLI-Befehl:

- Die Fehlercodes `invalid_code` und `setup_done` existieren bereits; der Kern liefert nach dieser Änderung in einem zusätzlichen Fall (gleichzeitige Einrichtung) `setup_done` statt `invalid_code`. Die Oberfläche (`web/app/src/lib/auth.ts`) kennt `setup_done` schon und übersetzt ihn bereits über i18n (`setupDone`) – laut Spec unverändert, das bestätigt der Diff (keine Änderung an `web/`).
- Die Cache-Kopfzeile für `index.html` wechselt von `no-cache` auf `no-store`. Das ist für Menschen nicht sichtbar (kein Text, keine Oberfläche), wirkt sich aber genau auf das im Auftrag genannte Thema „Zurück“-Taste nach dem Abmelden aus: siehe Befund 1.
- Die Rate-Limit-Ausnahme für `/logout` und `/logout-all` hat keine eigene Oberfläche; sie verhindert, dass ein Nutzer, der sich zu oft vertan hat und ausgesperrt ist (429), sich nicht einmal mehr abmelden kann. Das ist direkt im Sinne der ehrenamtlichen Nutzer: Abmelden funktioniert immer, auch am Handy nach mehreren Fehlversuchen.
- Keine neuen Assistenten-Schritte, keine neuen „Später“/„Jetzt nicht“-Zustände betroffen.
- Dokumentation (`docs/konfiguration.md`) wurde an die neue Ausnahme angepasst und ist auf Deutsch, siehe Befund 2 (Kleinigkeit).

## Befunde
1. [niedrig] `core/internal/webui/webui.go`, `docs/konfiguration.md` – Die Spec/Sicherheitsabschnitt verspricht: „Nach dem Abmelden zeigt 'Zurück' keine alte angemeldete Seite aus dem Cache.“ Das stimmt für die HTML-Shell (jetzt `no-store`), aber die eigentliche Absicherung gegen bfcache (Browser zeigt bei „Zurück“ oft eine aus dem Speicher wiederhergestellte, bereits gerenderte Seite, ganz ohne Netzwerk-Request und damit ohne jede Cache-Headerprüfung) ist laut `Später`-Abschnitt der Spec bewusst noch offen (`pageshow`-Handler). Das ist in Ordnung, weil es explizit als Folgeschritt vermerkt ist – kein Grund für „ÄNDERUNGEN“, aber ein Hinweis für die Doku: In `docs/architektur.md` oder einer Sicherheitsnotiz könnte kurz stehen, dass `no-store` die Server-Form der Abhilfe ist und der clientseitige bfcache-Schutz noch aussteht, damit niemand bei einem Sicherheitsaudit von vollständigem Schutz ausgeht. → Vorschlag: einen Satz in `docs/sicherheit.md` (falls vorhanden) oder in der `Später`-Liste des nächsten Jobs ergänzen, kein Blocker hier.
2. [niedrig] `docs/konfiguration.md` – Der neue Satz „Abmelden bleibt immer möglich“ ist klar und freundlich, aber steht im selben Absatz wie die Rate-Limit-Warnung und könnte von eher technisch ungeübten Vereins-Admins, die diese Doku lesen, leicht überlesen werden, da der Absatz schon lang ist. Keine funktionale Auswirkung, nur Lesbarkeit. → Vorschlag (optional, nicht blockierend): eigener kurzer Satz oder Hervorhebung, falls die Doku beim nächsten Durchgang ohnehin überarbeitet wird.

Beide Befunde sind „niedrig“; sie betreffen keine Texte für Endnutzer der Oberfläche, keine neuen Zustände und keine Hilfetexte der CLI. Assistent, Ablaufschritte, Fehlermeldungstexte (i18n) und CLI-Hilfe sind von diesem Job nicht berührt – bestätigt durch den Diff (nur `core/internal/{auth,webui,access}` und `docs/konfiguration.md`).

Urteil: OK

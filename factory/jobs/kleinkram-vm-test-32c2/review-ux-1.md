# UX-Review Runde 1

## Befunde

1. [niedrig] `web/app/src/locales/de.json` `notifications.push.blocked` – Die Kombination aus `blocked` + `blockedBrave` wird im Dialog ohne Trennzeichen mit Leerzeichen aneinandergehängt (`${blocked} ${blockedBrave}`). Beide Sätze enden selbst mit Punkt, das liest sich noch flüssig, aber eine Leerzeile oder ein eigener Absatz zwischen „… bekommt dieses Gerät keine Mitteilungen.“ und „In Brave: …“ wäre für ältere Nutzer am Handy leichter zu scannen. Kein Blocker.

2. [niedrig] `web/app/src/components/push.tsx` – Bei `unsupported` verschwindet der Button „Erlauben/Noch einmal versuchen“ komplett, es bleibt nur „Jetzt nicht“ (als „Abbrechen“-Pendant). Das ist inhaltlich richtig (ein nicht unterstützter Browser kann nicht erneut gefragt werden), aber der Dialogtitel/-aktion könnte dann verwirrend wirken, weil der Haupt-Button fehlt und nur noch ein Rand-Button übrig ist. Für die Zielgruppe (wenig geübte Nutzer) wäre ein kurzer Zusatztext à la „Schließen“ statt „Jetzt nicht“ in diesem Zustand klarer – reine Anregung, kein Muss.

3. [niedrig] `packaging/install.sh` – Im Zweig ohne `--domain` wird jetzt konsequent auf „Administration → Club → Domain und certificates“ verwiesen (Admin-UI-Pfad), und der SSH-Tunnel-Hinweis bleibt als Alternative. Das deckt sich mit der Oberflächen-Navigation (Verein-Kachel). Gut gelöst, keine Änderung nötig.

Weitere Prüfpunkte, unauffällig:
- Brave-Fehlertext (`notifications.push.blocked*`, `docs/hilfe/de/mitteilungen.md#blockiert`/`#brave`): klar, ohne Fachjargon, nennt konkrete Schritte (`brave://settings/privacy`, Einstellung, Neustart) und den Grund (Google als Zustelldienst), passend zur Einwilligung. Hilfeseiten de/en mit identischen Abschnitts-IDs vorhanden (`einschalten`, `verweigert`, `blockiert`, `iphone`, `brave`).
- Postfach-Navigation: Reihenfolge Übersicht/Mitglieder/Postfach/Konten/Verein/Rollen wie in der Spec, Rail zeigt bis zu 6, Bar blendet ab dem sechsten aus und holt ein aktives verstecktes Ziel nach vorn (`hiddenInBar`). Unterseiten (`/zustellen`, `/druckliste`, `/<id>`) bleiben über `startsWith` als „Postfach“ aktiv markiert.
- Assistentenschritt „Du im Verein“: Schalter standardmäßig aus, Vor-/Nachname aus dem Anzeigenamen vorbelegt (an der letzten Leerstelle geteilt), Eintrittsdatum Pflicht und leer. „Weiter“ legt erst mit explizitem Klick an; „Später“/„Jetzt nicht“ legen bewusst kein Mitglied an. Ist das Konto schon gebunden, erscheint nur der Hinweistext „Dein Konto gehört zu einem Mitglied“. Ohne `members.write` wird der Schritt automatisch übersprungen (auch beim Zurückgehen). Texte verständlich, nennen Konsequenzen (Austrittssperre, Kennzeichnung bei Löschung) in einfacher Sprache.
- install.sh/postinst: Keine doppelte Ausgabe mehr (`VOS_INSTALL_SH` unterdrückt den postinst-Block), die DNS-Tabelle mit `<your domain>` erscheint nur noch mit `--domain`, sonst ein klarer Alternativhinweis. `systemctl restart vereinos` → `vos-core` korrigiert (vorher falscher Dienstname).
- Alle neuen Texte sind über i18n (de/en) geführt, keine fest codierten Strings gefunden.

Keine der Befunde ist „hoch“ oder „mittel“; es handelt sich um kleine, optionale Verfeinerungen.

Urteil: OK

# UI-Review Runde 1

## Befunde
Keine. Die Oberflächenänderung beschränkt sich auf eine zusätzliche Fehlermeldung im bestehenden Austritts-Dialog (`web/app/src/pages/member-edit.tsx`): bei HTTP 409 `last_admin` wird jetzt `t('members.leave.lastAdmin')` in die bereits vorhandene `aria-live`-Fehlermeldungszeile geschrieben, nach demselben Muster wie der bestehende `forbidden`-Fall. Es wurden keine neuen Komponenten, Farben, Inline-Styles oder Layout-Elemente eingeführt, nur eine zusätzliche Bedingung im bestehenden Error-Mapping.

- Material 3 / Tokens: keine neuen Klassen oder Stile, nur Text in einer vorhandenen `text-error`/`aria-live`-Zeile. Unauffällig.
- Responsiv: keine Layout-Änderung, Text erscheint in derselben Zeile wie die bestehende `forbidden`-Meldung.
- Hell/Dunkel: keine neuen Farbwerte, nutzt bestehende Fehlertext-Klasse.
- Barrierefreiheit: Meldung läuft über dieselbe `aria-live`-Region wie die bestehende `forbidden`-Meldung, also für Screenreader hörbar; kein Information-nur-über-Farbe-Problem, da Text vorhanden.
- PWA: keine externen Ressourcen, keine CDN-Abhängigkeit.
- Sprachen: Texte in de und en vollständig vorhanden (`members.leave.lastAdmin`), übrige Sprachdateien fallen laut Build-Notiz auf en zurück (bestehendes Verhalten, nicht neu). Der deutsche Text ist mit zwei Sätzen deutlich länger als der englische; da er in derselben Fehlermeldungs-Zeile wie der vorhandene, ähnlich lange `forbidden`-Text erscheint, ist kein neues Umbruchrisiko zu erwarten. Vitest-Test prüft beide Sprachen und dass das Austrittsdatum im Formular erhalten bleibt.
- Browserprüfung (`WT/.cache/browsercheck/20261109T114913Z/report.md`): grün, 40/40. Die beiden gemeldeten Hinweise (axe „color-contrast ungeprüft“ bei der Benachrichtigungs-Glocke, Zielgröße des „Zum Inhalt springen“-Links < 48 px mobil) sind vorbestehend, betreffen andere Seiten/Elemente (Anmeldung, Mitgliederliste) und stehen in keinem Zusammenhang mit der hier geänderten Fehlermeldung im Austritts-Dialog.

Urteil: OK

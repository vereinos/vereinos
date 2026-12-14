# UX-Review Runde 2

## Befunde

1. [niedrig] `web/app/src/locales/de.json`, `en.json` (`home.notice.memberLeft`) – Der Text ist jetzt zeitformneutral („…gehört zu einem Mitglied, das ausgetreten ist oder austreten wird… Ab dem Austritt wird dieses Konto dann gesperrt.“ / „…who has left or is leaving… This account will then be locked from the leaving date.“). Das behebt genau den Befund aus Runde 1 (UX 1, mittel): Bei einem künftigen Austrittsdatum klingt der Hinweis nicht mehr nach einem bereits eingetretenen Problem, sondern beschreibt korrekt, dass das Konto erst zum Austrittstag gesperrt wird. Klar, handlungsorientiert, ohne Fachjargon.

2. [niedrig] Dieselben Texte, Formulierung „einem anderen Konto“ statt „einem zweiten Konto“ (beide Gründe, de/en) – passender, weil die Regel nicht an genau zwei Konten hängt, sondern an mindestens einem weiteren wirksamen Admin. Gute Nebenverbesserung.

3. [niedrig] `home.notice.memberErased` – „Danach wird dieses Konto gesperrt und gelöscht“ statt nur „gesperrt“. Laut `docs/datenschutz/anmeldung.md` sperrt und löscht der tägliche Lauf das Konto tatsächlich im selben Lauf, der Text ist also jetzt zutreffender als vorher. Keine neue Fehlinformation.

4. [niedrig] Tests (`home.test.tsx`, `i18n.test.tsx`) wurden konsistent zu den neuen Texten angepasst, de und en abgedeckt. Die übrigen Sprachdateien bleiben wie in Runde 1 begründet unverändert (Fallback auf en).

Reine i18n-Textänderung ohne Logikänderung in `home.tsx` oder im Kern; kein Assistent nötig, passt zur Spec (nur Fehlermeldung/Hinweis, kein Assistent im Umfang). Kein Oberflächen- oder CLI-Verhalten sonst betroffen.

Urteil: OK

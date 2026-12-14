# UX-Review Runde 2

Geprüft wurde Commit 11e7b83f in README.md („Für Vereine“, Einleitung) und SECURITY.md („Lücken melden“) gegen die Befunde aus Runde 1. Alle acht Befunde sind behoben oder mit nachvollziehbarer Begründung belassen:

- **1 (Ehrenamt):** Es gibt jetzt einen eigenen Absatz. Er erklärt das Ehrenamt und den Maintainer und sagt, wohin Fragen, Fehler und Sicherheitslücken gehen. Behoben.
- **2 (Aufwand Installation):** Der Aufwand steht jetzt ehrlich da: eine Person mit etwas Technikerfahrung, Server mieten, zwei Domain-Einträge, SSH mit Erklärung, ein Befehlsblock, Anleitung verlinkt. Danach kommt „Den Alltag erledigt ihr danach im Browser“. Das ist ehrlich und ermutigend zugleich. Zum Backup-Schlüssel: Laut docs/backup.md („Einrichten in der Verwaltung“) richtet ihn ein Assistent unter Verwaltung → Backup im Browser ein. Mein Einwand aus Runde 1 ist damit hinfällig, und die README-Aussage stimmt. Das Wiederherstellen per Befehl steht ehrlich unter „Als Nächstes“. Behoben.
- **3 (Jargon „Transport“):** gestrichen. Behoben.
- **4 (Einladung):** „Ihr möchtet zu den ersten gehören?“ mit Link auf die Issues. Behoben.
- **5 (Fachbegriffe):** Debian 13, signiert, WebDAV, Claude Code und SSH sind erklärt. „Test-VM“ heißt jetzt „Testrechner“, „Commit“ und „Repository“ sind entfernt. „Tracker“ bleibt, das ist vertretbar.
- **6 (Hardware-Satz):** geteilt. Behoben.
- **7 (Einleitung):** „als App auf dem Handy (PWA)“. Behoben.
- **8 (SECURITY.md):** „Dazu kommt: …“, kein Rechtfertigungston mehr. „wir“ ist als Projektstimme in Ordnung.

Zum Maßstab: Der Text ist offen und ermutigend. Er zeigt einfach, sehr sicher und kostengünstig, jeweils belegt, und die Schlüsselverwahrung wird klar und ohne Panik erklärt. Gegenüber Runde 1 ist nur der kurze Ehrenamt-Absatz dazugekommen, der Abschnitt ist also nicht deutlich länger geworden.

## Befunde
1. [niedrig] README.md, „Einfach“ – „Ihr bedient alles im Browser oder als App auf dem Handy. Assistenten führen … durch … Backup“: Laut docs/backup.md ist der Backup-Assistent auf dem Handy gesperrt (siehe nur-am-computer.md). Wer es am Handy versucht, stößt auf eine Sperre. → Beim Backup-Schlüssel im ersten Absatz „im Browser am Computer“ schreiben, z. B. „Sobald ihr einmal im Browser am Computer den Backup-Schlüssel eingerichtet habt …“.
2. [niedrig] README.md, „Was ihr braucht“, erster Punkt – Die Liste beginnt klein und endet mit „;“, der erste Punkt enthält aber inzwischen drei ganze Sätze („… günstig an;“). Das liest sich holprig. → Die Punkte als ganze Sätze schreiben (groß beginnen, mit Punkt enden) oder den Satz über den Mietserver hinter die Liste stellen.

Urteil: OK

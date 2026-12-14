# UX-Review Runde 1
## Befunde
1. [niedrig] locales de/en `address_refused` (Status) – Der Text sagt, was nicht geht und was stattdessen zu nehmen ist, nennt aber nicht den Knopf. Im Test-Text steht der Satz ohne Rest, im Status mit „richte die Kopie damit neu ein“ → optional „mit Ziel ändern“ ergänzen, wie in der Hilfe.
2. [niedrig] locales/Hilfe – „Tunnel“ und „127.0.0.1“ sind für Vorstände Fachjargon. Die Alternative (NAS/VPN) steht gleich dabei und der Satz ist nur für die wenigen, die einen Tunnel nutzen → so lassen. Die Hilfe hat die genaue Erklärung.
3. [niedrig] `offsite.go` CLI-Hinweis – Der Satz ist lang, aber verständlich, ohne „link-local/multicast“, Begriff „storage“ passt zur Oberfläche → keine Änderung nötig.
4. [niedrig] `ropa/markdown.go` – Die Aufzählung steht als Tabellenzeilen mit leerer Beschriftung und „•“. Das ist in Markdown und PDF lesbar → ok.
5. [niedrig] `admin-records.tsx` – `ul` mit `list-disc`, Tokens, `wrap-anywhere` und Einzug `ps-6`: auf 360 px lesbar. Ein leeres Array würde eine leere `ul` zeigen; `omitzero` verhindert das im Normalfall → optional `length > 0` prüfen.
6. [niedrig] `vos` Kurzhilfe – „with --yes read the text from a file, not -“ steht an der richtigen Stelle, durch Test gesichert → ok.
7. [niedrig] `docs/backup.md`, `docs/benachrichtigungen.md` – Der Punkt ist geteilt, der SSH-Tunnel-Hinweis steht bei der Netzsperre. Die Regeln für Namen sind klar und nennen die Rückwärtsverträglichkeit → ok.

Zustände: Die Änderung führt keinen neuen Dialog ein. Alle neuen Texte stehen in de und en, die Einrückung von `next` ist angeglichen. Der Assistent ist nicht betroffen.
Urteil: OK

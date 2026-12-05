# Take over old records from Excel

If you kept the cash book in Excel so far, you take over one year of it into the treasury without typing every line. You find the wizard in the **Cash book** under **Take over old records from Excel**. It leads you in seven steps from the file to the takeover. Nothing is booked until the very end, and then all or nothing.

## Who may import {#rechte}

You need the rights **See cash book, accounts and reports** and **Book**. A sub cash box is not enough, not even together with the right to read: the import books on every account of the treasury. Rights are given by whoever may manage roles in the club.

The year must be open, and every account of the file needs an opening balance for this year. You enter it under **Setup** → **Accounts**.

## Prepare it in Excel {#vorbereiten}

1. Open your cash book in Excel and choose the sheet with the year.
2. **File** → **Save as** → **CSV (comma delimited)**. Excel saves only the active sheet.
3. Save values, not formulas. The treasury does not take a cell that begins with `=`.

The file may be at most 1 MB. It stays on the page of the wizard only and is stored nowhere. Lines of sums and notes may stay: you skip them in the preview.

## How it works {#ablauf}

1. **File:** choose the year and the CSV file. Earlier imports of the year are listed below.
2. **Columns:** which column holds date, text and amount? Common headers are suggested.
3. **Accounts:** which account of the treasury do the lines belong to?
4. **Categories and text patterns:** where does each line go?
5. **Preview:** what would be booked and which lines have errors.
6. **Closing balances:** the closing balance of the Excel must match exactly.
7. **Take over:** summary, notice and the button that books.

How to map columns, accounts and categories is explained under [Mapping](/hilfe/finanzen-import-zuordnen).

**Later** keeps your mapping while the browser tab stays open. The browser does not keep the file: choose it again and you continue at the step you were at. Choose a different file and only the targets of single marked lines are gone. **Not now** discards the mapping.

If another import is running, the preview waits a few seconds and tries again; after the third try you tap **Try again** yourself. When taking over, the wizard never tries by itself: nothing is booked, and after the wait you tap **Try again**.

## Closing balance {#endbestand}

For every account of the file you enter the closing balance of your Excel. The treasury works out: opening balance, entries of the year booked already, income and expenses of the import, giving the balance after. If it does not match to the cent, nothing is booked and the difference stands at the account.

Meant is the balance in your Excel after the last line of the file. The treasury, however, counts every entry of the year it already holds (under “Booked already”). If some of them are missing from your Excel, for example because they were booked directly after switching or came through the ledger inbox, add them: plus income, minus expenses. If they are in the Excel too, skip these lines in the preview, or they count twice.

Example: your Excel ends at €1,000.00. The treasury already holds an income of €50.00 and an expense of €20.00 that are not in the Excel. Then you enter €1,030.00.

If you skip a line that is in your Excel closing balance and not booked yet, take its amount out: subtract income, add expenses.

The difference says whether the treasury would come to more or less. Then check: does the opening balance match the Excel? Did you add what is booked already but not in the Excel? Were lines skipped that count? Are income and expense the wrong way round?

If an account only appears as the counter account of a transfer, its closing balance is optional. If you enter it, the treasury checks this account too.

## Copy and keeping {#aufbewahren}

The import is a copy. For this year your Excel cash book stays the original record, the one that counts. Keep the file unchanged with the paper receipts for 10 years; the audit of the year checks against the original.

The notice in the last step is provisional and no legal advice. If in doubt, ask your tax adviser what applies to your club.

The same file can be taken over into a year only once. The preview says beforehand when it was taken over.

## Correcting {#korrigieren}

Entries taken over are entries like all others: with a receipt number, in the cash book and not changeable. If one is wrong, you reverse it in the cash book and book it again ([Reversal](/hilfe/finanzen#storno)). Taking back a whole import at once is not possible.

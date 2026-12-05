# Import: mapping

In the wizard [Take over old records from Excel](/hilfe/finanzen-import) you tell the treasury how to read your Excel cash book. After every change a new preview shows after a moment. Nothing is booked by that.

## Columns {#spalten}

Enter the number of the line with the column headers. If a title stands above the table, it is usually line 2. Then you choose a column for each field. Common headers such as date, text, amount, income, expense, account, category and receipt are suggested.

- **Required** are date, text and the amount.
- **One amount with a sign:** expenses stand with a minus, e.g. -240.00.
- **Income and expense apart:** two columns, both without a minus.
- **Decimal sign:** comma (1.234,56) or point (1,234.56), as in your file.
- **Receipt** is optional. The old number goes into the text of the entry, e.g. “Hall rent (Beleg alt 2025-002)”.

## Accounts {#konten}

Without a column for the account all lines go to one account you choose. With a column the wizard shows every value of that column with the number of its lines, e.g. “Bank” and “Kasse”. Choose an active account of the treasury for every value.

## Categories {#kategorien}

For every old category you choose a target:

- **A category of the treasury.** The treasury takes the area from the category; you can change it. A cost centre is optional.
- **Transfer between two accounts,** e.g. for cash paid into the bank.
- **Skip:** the lines are not booked.

A category fits only income or only expenses if it was set up that way. If, say, a returned debit stands as a minus under “membership fees”, the preview reports an error. Solve it with a text pattern or a marked line.

## Text patterns {#textmuster}

A text pattern says: “text contains … → target”. Upper and lower case do not matter. It applies before the category. There are at most 100 patterns of 60 characters each. The first match counts; with **up** and **down** you change the order.

## Marked lines {#markieren}

In the preview you mark single lines and choose **Target for marked lines**. It applies before text patterns and categories. That way you skip the line of sums at the end, for example. With **Undo mapping** you take it back.

If you choose a different file later, these targets are gone, because the line numbers no longer fit.

## Transfers {#umbuchungen}

A transfer usually stands twice in the Excel: as an expense on one account and as income on the other, on the same day with the same amount. The treasury finds these pairs itself and books one transfer from them.

If only one half is in the file, choose a counter account at the target. If several accounts fit, the preview reports “not clear”. The counter account helps then too.

## Common errors {#fehler}

The preview names every error with line and field, e.g. “Line 27 · Target: …”. With **Show only lines with errors** you see only those. The line number is the row in your Excel (the number on the left edge): look there at what it holds before you skip a line. If a cell above has a line break, the row is a little higher up in Excel.

- **Date missing:** usually a line of sums or a note. Mark it and choose **Skip**.
- **Date not in the chosen year:** the file holds another year. Split it in Excel.
- **Amount not readable:** check the decimal sign.
- **No target:** map the category, add a text pattern or mark the line.
- **Category only for income or expenses:** for example a returned direct debit under “Membership fees”. Give the line another target with a text pattern or by marking it.
- **Formula:** save the values instead of the formulas in Excel.
- **Cash box below 0:** check the opening balance and the order of the cash entries.

Only when no line has an error left do you go on to the closing balances.

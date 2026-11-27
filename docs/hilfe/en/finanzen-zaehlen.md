# Counting the cash

After a shift you count a cash box in the [club treasury](/hilfe/finanzen): notes and coins by denomination, and the cash book sets its balance against them. You need the right **Book**. Only cash boxes are counted; you set up a **bar** under [Set up](/hilfe/finanzen-einrichten#konten) as a cash box with “Open till”.

## Counting {#zaehlen}

How to get there: open the **cash book**, choose the cash box at the top, tap **Count the cash**. At the top you choose the box and the **day of the count**: today is preselected, you can choose the days from the last count up to today. Below it says how the box is kept – sales not booked one by one (open till) or every entry booked singly – and when it was last counted.

Then you enter the **number of pieces** for each note and coin, from €500 to 1 cent. Empty fields count as 0, whole numbers up to 1,000,000 are allowed. If the box is empty, enter 0 in one row, otherwise **Save** stays locked. On a phone the number pad opens, “Next” jumps to the next row. Each row shows its sum.

The bar at the bottom always shows:

- **Counted** – what is in the box,
- **Cash book** – the balance at the end of the day after all entries up to then,
- **Difference** – with sign and word: surplus, shortfall or “it fits”.

Under “How does the cash book get there?” you fold out the sum: opening balance, income, daily takings, expenses and transfers. The pieces stay as long as you do not reload the page, even if you book something in between. It is only saved with **Save** and with a connection – and then **for good**.

## Daily takings {#tageslosung}

With an **open till** (bar, cake sale) the single sales are not booked. If the count finds more in the box than the cash book says, the surplus is the **daily takings**. On saving, the treasury books them as one line “Tageslosung DD.MM.YYYY”. The category “Bar, food, drinks” is suggested; without it you choose an income category. The area is preset as when booking.

If the box fits exactly, only the count is saved. If there is **less** in the box, saving is not possible: usually an expense or withdrawal is missing, such as the shopping for the bar. Tap **To booking**, book it and come back via **Cash book** → **Count the cash**: your pieces are still there as long as you have not reloaded the page.

After a count everything before it is closed: nothing is booked or reversed on this box for days **before** the counted day any more; on the counted day itself it still is. If daily takings are wrong, reverse them dated on the day of the count and count the day again.

## Difference {#differenz}

A box where every income and expense is booked singly should fit exactly. If it does not, the treasury books the difference as income (surplus) or expense (shortfall) “Kassendifferenz Zählung DD.MM.YYYY”. Required are:

- a **reason** on one line (up to 140 characters) of what probably happened – **name no one**,
- a **category** of the matching direction, “Cash difference” is suggested,
- the **area**.

If someone booked on the box in the meantime, the treasury says so on saving and names the new balance. Your pieces stay; check the difference and save again. If the box still holds the same money, that is fine.

## Daily report and count record {#bericht}

After saving you see Counted, Cash book, Difference and – if something was booked – the **document number**. **Print the daily report** (open till) or **Print the count record** (box with single entries) opens the page to print in a new window: with the denominations, the sum, a control number to compare with the saved state and a line for the signature. If the browser blocks the window, the treasury says so; allow pop-ups for this page then.

Under **Counts** you find all counts of the year, newest first, each with day, counted, difference, document and a button to print again. **Done** leads to the cash book, where the daily takings show the mark “Count”.

## Event cash box {#festkasse}

For a club event you open an **event cash box** in one step: **Set up** → **Accounts** → **Open event cash box**. You enter a name (e.g. “Summer fete 2026” – cash box names without names of persons), the suggested **code** (`F1`, `F2`, …), the area (suggested: commercial operation), where the **change money** comes from, the amount and the day. The treasury creates a cash box with an open till and books the change money as a transfer, both together or neither: if the source lacks the money or the year is closed, no account is created either. Without an amount only the box is created. Then **Assign a sub cash box** sets who keeps the event cash box; those persons book on it and count it, but do not open or close it.

After the event the box is **counted**. Right after that the page shows **Close cash box**. You choose where the balance goes back to (suggested is the box or account the change money came from) and confirm: the treasury books the whole counted balance back on the day of the count and deactivates the event cash box. It closes only if the last count lies on the day of closing and nothing was booked on the box since – otherwise count again. Opening and closing need the rights **Set up** and **Book**. Closing works for any other cash box too, e.g. that of a dissolved department. You can reactivate a closed box under Set up → Accounts.

## Reminder {#erinnerung}

The treasury reminds of due counts with a notification “Count cash box” in the bell:

- for a box with single entries 31 days after the last count and every 31 days after that,
- for a bar or event cash box on the day after a day with entries but no count,
- from December 27th once for every box with a balance, so that it is counted for December 31st.

The reminder goes to the notification role of the settings and to the roles that keep the box as a sub cash box. It names code and name of the box, no amounts and no persons. Who does not want it turns “Count cash box” off in their own VereinOS settings. Days with a bar open but no entry at all are not noticed.

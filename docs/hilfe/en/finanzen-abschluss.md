# Year-end closing

After 31 December you close the fiscal year in the [club treasury](/hilfe/finanzen). Afterwards the year is fixed, and the closing balances become the opening balances of the new year. Whoever has the right **Close** may close; anyone with the right **Read** can see the page. A sub cash box does not see it. If [four eyes](/hilfe/finanzen-freigaben) is on, the button in the dialog reads **Request closing …**: the year is closed only once a second person with **Close** or **Confirm** agrees under **Approvals**.

## Closing {#abschluss}

How to get there: open **Overview**, choose the year, tap **Year-end closing**. Under **Set up** the link is also next to every fiscal year. At the top you choose the year; without a choice the page shows the oldest open year that is already over – the one to close next. If none is over yet, it shows the latest open year.

For an open year you see three parts: the **checklist**, **What the closing does** (the locks and, per account, the opening balance of the following year so far and the new one, with a possible conflict), and the **bank balances**. Only when every point of the checklist is met and every amount of a bank statement is entered can you tap **Close year …**. As long as that is not possible, the reason stands next to the button. If an amount of a bank statement differs from the books, that is said next to the button too.

Before closing, the treasury asks once more and says what applies afterwards:

- Nothing more is booked, reversed or counted in the year, no drafts with a day in the year are saved and no opening balances are changed.
- The closing balances of all accounts become the opening balances on 1 January of the following year and can no longer be changed by hand. If the following year does not exist yet, it is opened as well.
- If a mistake turns up later, you book a **correction in the open year**.
- Reopening needs a **second person** and is no longer possible after the audit.

Only **Close year …** in the dialog closes the year. If something changed since the page was opened, such as a new entry, the page reloads the checklist and says so; check it and close again.

## Checklist {#pruefliste}

Every point shows **met** or **not met**, with a symbol and a word. For a point not met, the accounts concerned and what to do are shown:

- **The year is over** – closing is possible from 1 January of the following year.
- **The previous year is closed** – years are closed in order. The link leads to the closing of the previous year.
- **No restore is waiting** – after a restore you first confirm the next document numbers (see [Restore](/hilfe/finanzen#wiederherstellung)).
- **The chain of entries is complete** and **The counts are unchanged** – if not, the stored data of the treasury no longer match their control numbers, for example after a failed restore or damage to the storage. This cannot be fixed in the treasury itself. You can keep booking and counting; only closing has to wait until this is cleared up. Contact the person who looks after VereinOS in your club (administration) and pass on the details from the box below the check: the year, the check and the time. They do not need names or the contents of entries.
- **Every cash box was counted on 31 December** – every cash box with a balance needs a count on 31 December, and the last count of that day must give the balance of the books. The link leads to counting; choose 31 December there (see [Counting the cash](/hilfe/finanzen-zaehlen#zaehlen)). An empty cash box needs no count.
- **No open drafts from the year** – book or discard the drafts; the link leads to the cash book of the account.
- **No open entries in the ledger inbox from the year** – a suggestion or a conflict with a day in the year is still waiting in the ledger inbox. Otherwise the amount is missing from the closing balance and could only be corrected in the following year. The links lead to exactly these suggestions and conflicts. Book a suggestion or link it; if it can neither be booked nor judged, you may ignore it with a reason. Decide an open conflict first. The point only checks what has been fetched already; if a source is disturbed, the point says so. More under [Before closing the year](/hilfe/finanzen-eingangskorb-entscheiden#jahresabschluss).
- **The opening balances can be carried over** – not met if the opening balance of an account in the following year differs from the closing balance and the account was counted in the following year already or the cash box would go below zero with the new value. For a cash box you usually note a [carry correction](/hilfe/finanzen-uebertragskorrektur) for it; the point stays red, but closing then works and books the correction. If no correction is possible, the page says why and what to do under “Carry correction”; until then the year stays open, and you can keep booking. To keep it from happening, set the opening balance of a new year only after the count on 31 December (see [Opening balance](/hilfe/finanzen-einrichten#anfangsbestand)).

## Bank balances {#bankbestand}

For every current account with a balance or entries in the year you enter the balance of the **bank statement on 31 December**. The treasury compares it with the books at once: if it differs, the field says “Differs from the books” with the difference. Usually an entry is missing or has a wrong amount – clear that up first. The year can only be closed when every amount matches the books; the treasury decides that when closing. If an amount differs, the note next to the button says so too. A current account may be below zero (`-12.50`).

## Closing record {#nachweis}

For a closed year the page shows the **closing record**: the time, the chain head (a check number over all entries), the number of entries and counts, the check value of the counts (a control number over all counts) and, per account, the closing balance, for a current account also the confirmed bank statement. If the year was reopened and closed again, all closings are shown; the last one applies.

**Print** prints the record without menu, buttons and links, with the name of the club at the top and the date of the printout ("Printed on …"), for example for the files or the general meeting. At the bottom the printout has room for the place, date and signature of the person who made the closing; the auditors sign their audit report (see [Cash audit](/hilfe/finanzen-pruefung)). The cash report of the year is under **To the cash report** in the overview (see [Cash report](/hilfe/finanzen-auswertung#bericht)). After the closing the auditors look at the year: with the right **Audit the books** the section **Cash audit** below links to the audit page. If the name is missing on a printout of the treasury, none has been entered under **Administration → Club → Set up the club** in the step **Your club** (field **Name of the club**) or VereinOS has not been updated on the server yet – ask the administration to check.

## Reopening {#wiederoeffnen}

If a mistake in the closed year turns up **before the audit**, the year can be reopened. That always takes two people:

1. Whoever has the right **Close** taps **Request reopening** and gives a **reason** (up to 140 characters). Name **no persons** in it: the reason is kept for 10 years if the year is reopened, otherwise for 1 year.
2. **Another person** with the right **Close** or **Confirm** opens the page and taps **Confirm** or **Decline**. Your own request you can only **withdraw**.
3. Without a decision the request expires after **7 days**. There is at most one open request per year.

After the confirmation the year is open again: booking, reversing, counting and drafts work again. The earlier closing record stays, the carried opening balances of the following year stay until the new closing, and an open audit draft is discarded. Once corrected, you close the year again.

Reopening is not possible if the year has been **audited** already (then you correct in the open year) or if the **following year is closed** (then reopen the following year first; the link leads there). Below, earlier requests are listed with their state.

## Carried opening balance {#uebernommen}

When closing, the closing balance of every account becomes the **opening balance of the following year**, even if it is 0. The accounts page then says “carried over from the closing” with the year, and the opening balance can no longer be changed by hand – not even when the previous year is reopened. If it is wrong, balance the difference with a correcting entry, or reopen the previous year, correct it there and close again.

An account created only after 31 December without entries in the year does not belong to the closing; its opening balance stays free. The same holds for a deactivated account without an opening balance and without entries in the year.

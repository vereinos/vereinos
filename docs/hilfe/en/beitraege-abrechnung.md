# Fees: account by department

For a fee period, the account shows per department and fee type what members should pay (charged), what of it is paid (paid) and what is still missing (open). It holds sums and counts only, no names. Everyone who may view fees may see it. The page [Membership fees](/hilfe/beitraege) explains charges and payments.

## Opening the account {#abrechnung}

The button **Account by department** is on the page **Charges** and on the page **Audit** (in the menu **Collection**, there the button **Audit**). On a wide screen each department is a table with one row per fee type and a total row, otherwise and on a phone a card; the card leaves out amounts of 0.00, only charged, paid and open are always there. Below is the **grand total** of all departments.

**Download CSV** gives the same figures as a file for the bookkeeping (in German with semicolon and decimal comma, in English with comma and decimal point). **Print** opens a page to print with the name of the club, the period and the date of the figures; allow pop-ups for the page. Choose the language of file and printout above them.

## Period {#zeitraum}

You choose a year, a half, a quarter or a month; the current year comes first. The account counts the charges of that period and of every shorter period within it: the year 2027 also holds quarterly and monthly fees of 2027.

Paid holds **every payment recorded up to today** on these charges, later ones too. So the account always matches the page Charges with "Open charges". When money reached the account is shown by the cash book of the club treasury.

**Bank fees for returned debits** belong to the whole year. They therefore appear only in the account of a year, as a row of their own in the department of the charge.

## What the columns mean {#spalten}

- **Members:** how many different members have charges. A member of two departments counts in both, but only once in the grand total.
- **Charged:** the fees after cancellations and corrections.
- **Received:** direct debits, transfers, cash and other payments.
- **Returned debits:** direct debits the bank booked back, their number in brackets.
- **Refunds:** credit paid back.
- **Offsets:** credit moved to another charge. Between two departments it is a minus in one and a plus in the other.
- **Paid:** received minus returned debits minus refunds plus offsets.
- **Open** and **Credit:** per charge, what is still missing or was paid too much. Always: charged − paid = open − credit.

Every amount counts in exactly one department, that of its charge. If a department no longer exists in the club administration, it is called "Unknown department" with the start of its ID; its amounts stay in the sums.

## Before passing it on {#weitergabe}

Check the column **Members** before passing it on: where a department or a row shows 1 or 2, the sums may point to individual people, such as who has not paid yet. Page and printout mark such departments and rows with “Few members”. Pass the file or printout only to people who need the figures, such as the head of the department or the cash auditors, and combine small departments if needed. The account stores nothing new and is not logged.

## Cash book {#vereinskasse}

When the club's cash book (Finances) is connected, the treasurer finds booking suggestions from the fees in its **inbox**, as the bank statement shows them. Nothing needs to be set up in the fees module; the source "Membership fees" and the cut-off day are chosen in the cash book.

- **Fee collection:** one suggestion per booked collection with its total and the number of debits, such as "Beitragseinzug vom 15.03.2027, 182 Lastschriften" (the texts of the suggestions are German). It is made when you mark the collection as booked.
- **Returned debit:** one suggestion per returned item as an expense, and with a bank fee entered a second one for the fee. Fees you do not enter in the fees module (such as with `MD01` or when the club does not pass them on) are booked in the cash book from the bank statement. Cancelling or correcting the fee charge only changes what the member owes, not the suggestion.
- **Payments and refunds:** transfers, cash and other payments as a total per day and method, recovered return fees separately, refunds per day. When a payment is added, a new state of the total replaces the old one. Offsets move no money and do not appear.

Departments, fee types and periods do not go to the cash book; the [account](#abrechnung) shows the split. Names, IBANs and return reasons stay here too. The suggestions are still personal data: a returned debit carries the end-to-end ID, which the bank statement ties to the person; consecutive states of a day total show every payment entered one by one; a collection with few debits, such as a recollection, shows single amounts. Whoever may see the cash book sees that too.

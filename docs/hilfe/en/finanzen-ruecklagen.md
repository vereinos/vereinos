# Reserves

In the list **Reserves** the club records which reserves under § 62 (1) nos. 1–3 AO it has formed and released by decision – per fiscal year of the [club treasury](/hilfe/finanzen). Reserves are **decisions, not entries**: they change no balance, no surplus and no closing and are not part of the cash audit. Whoever has the right **Close** may create them and enter decisions; anyone with the right **Read** can see and print them. A sub cash box does not see them.

How to get there: open **Overview**, choose the year, tap **Reserves …**. At the top you choose the year; without a choice the page shows the current year if it is opened, else the youngest.

## Creating {#anlegen}

With **Create reserve** you enter:
- the **kind** – earmarked reserve for a project (no. 1), replacement reserve for an item (no. 2) or free reserve (no. 3),
- the **name** (up to 80 characters), for example “New club house”,
- the **purpose** (optional, up to 500 characters): project or item. Put **no names** of persons in it,
- the **planned year of use** (optional, 2000 to 2100).

A reserve does not change afterwards. As long as it has no move you can fix a typo: **Delete** (after a question) and create it anew. From the first move on it stays.

## Entering a decision {#beschluss}

The state of a reserve follows from its moves. At each reserve you tap **Enter allocation** or **Enter release** (only while the state on 31 December is above 0). The dialog holds:
- the **year** – always the year of the page,
- the **amount** in euros, from 0.01 to 1,000,000,000.00,
- the **day of the decision** – from 1 January of the year to today,
- the **body** – members’ meeting, board or another body,
- the **reference** (optional, up to 200 characters), for example “Minutes GM 12 March, item 5”. Put **no names** in it.

With the box you confirm that the decision exists and the entry is final; only then can it be entered. An allocation is often decided only at the members’ meeting of the following year: so this works for a closed or audited year too. Choose the year the move belongs to at the top.

The state must be at least 0 at the end of **every** year, later years included. If it would fall below, the treasury saves nothing, reloads the list and says so.

## Reversal {#gegeneintrag}

A move cannot be changed. If one is wrong, tap **Reversal** at it: it has the same amount and counts negative, like a cancellation. You give a **reason** (up to 200 characters, no names) and confirm with the box; it cannot be undone. Afterwards the move shows as **corrected** in the list, the reversal with its reason and the reference to the corrected move below it. Each move has at most one reversal, a reversal none. Then enter the correct move anew.

## Hints {#hinweise}

Above the list, at a reserve or at a move a **hint** may show. Hints lock nothing, and the treasury gives no tax advice; whether a reserve is allowed and how high is for your tax adviser to clarify.
- **Income below the limit:** the income of the year is below the limit of the light “Timely use of funds”. Then there is no duty to use funds in a timely manner; reserves are the club’s planning here.
- **Free reserve:** the year has an allocation to a free reserve. The treasury does not compute its upper limit or catching up in the two following years.
- **Replacement reserve:** the year has an allocation; the amount follows the depreciation of the item.
- **Higher than the balances:** the reserves on 31 December are higher than the closing balances of all accounts together; the hint names both sums.
- **No year of use:** an earmarked reserve lacks the planned year.
- **Decided late:** an allocation was decided after 31 December of the second following year (§ 62 (2) AO).

An allocation corrected by a reversal does not trigger the hints on the free reserve and the replacement reserve.

## List and printing {#drucken}

The page shows the reserves by kind, for each its name, purpose, planned year, **state on 1 January**, **allocations**, **releases** (reversals subtracted) and **state on 31 December**, below them the moves of the year with day, kind, body, reference and amount. On a phone each reserve is a card, on a wide screen the moves form a table. At the bottom are the totals and the **closing balances of all accounts**.

**Print** prints the list without menu, buttons and links: at the top the name of the club and the year, below the fixed sentence, the hints, every reserve with purpose, reference and reason, the totals and the date of printing – a working list for the board and the auditors.

The **overview** and the list also offer, to anyone with the right **Read**:
- **Cash report** and **printed annual overview:** each reserve with a move with name, kind, state on 1 January, allocations, releases and state on 31 December, and the total.
- **Reserves as CSV** (only when a reserve of the year has a move): the file `ruecklagen-YEAR.csv` with kind, name, planned year and the four figures of each reserve, at the end the total. The file is always in German.
- Its column “Bewegungen nach Prüfvermerk” says “ja” when a move of the year was [recorded after the audit note](/hilfe/finanzen-ruecklagen-verlauf#nach-pruefung); in the row “Summe” it stays empty.
- Purpose, reference, reason and single moves are neither in the report nor in the CSV, because both are passed on.

The **history** of a reserve over every year and the mark **recorded after the audit note** are explained in [History of a reserve](/hilfe/finanzen-ruecklagen-verlauf).

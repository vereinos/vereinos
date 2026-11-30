# Budget

In the **budget** the club records what it plans to take in and spend in the fiscal year – by category and area of the [club treasury](/hilfe/finanzen). The budget changes no entry, no closing and no cash audit. Whoever has the right **Close** may draw it up, adopt and amend it; anyone with the right **Read** can see and print it. A sub cash box does not see it.

## Drawing it up {#aufstellen}

To get there: open **Overview**, choose the year, tap **Budget …**. At the top you choose the year; without a choice the page shows the current year if it is opened, else the youngest. You can draw up and adopt the budget of the year after the last opened one before it is opened: it appears as “… (not opened yet)” in the list.

If the year has no budget yet, tap **Draw up budget**. This creates **version 1** as a **draft**, empty at first. With **Add line** you enter per line:
- the **category** – every active category, plus deactivated ones already in the plan,
- the **area** – preset with the area of the category, can be changed,
- the **direction** – income or expense; it follows from the category, you only choose it for a category for both,
- the **amount** in euros, above 0, for example `1,234.50`.

**Copying the year before.** If the year before has an adopted budget, the page first offers **Copy from budget …**, with what it copies below: version, day of the decision, number of lines and the sums. One tap creates version 1 as a draft with every line of the valid version of the year before and the same amounts. **Then check the amounts** and change what changes. Only category, area, direction and amount are copied, not the day, body and reference of the decision. The plan of the year before stays as it is. To begin empty, tap **Start empty**.
- **Deactivated categories.** Lines whose category has been deactivated since are copied too and marked **deactivated** in every version. So the sums match the year before; if you no longer need the line, take it out with **Remove**.
- **When copying does not work.** The copy is offered only while the year has no version yet, and only from an adopted plan: if the year before has only a draft, you begin empty. If the plan of the year before has changed in the meantime, say by an amendment, or the year has a plan by now, the page loads anew and says so.

Each category is in the plan only once per area and direction; to change an amount, tap **Edit** at the line. **Remove** takes it out after asking. Every confirmation in a dialog saves at once; there is no unsaved state.

The page shows the lines by area, within it income and expenses with key and name of the category, below the sums of each area and of the whole plan with the balance. **Discard draft** deletes the draft after asking; adopted versions stay. A budget can also be drawn up and adopted for a **closed** year, say to record a forgotten decision. It does not touch entries or the closing.

## Decision {#beschluss}

Once the plan is adopted, tap **Enter decision** (only with at least one line). The dialog asks for:
- the **day of the decision** – from 1 January of the year before to today,
- the **body** – general meeting, board or another body,
- the **reference** (optional, up to 200 characters), for example “Minutes GM 12 March, item 5”. Do **not name anyone** in it.

With the tick you confirm that exactly this version with the sums shown was adopted; only then can the decision be entered. After that the version is **adopted** and cannot change any more. The most recent adopted version is **valid**.

If the plan has changed since the page was opened, say in another window, the treasury does not enter the decision: the page loads anew and says so. Check the lines and enter the decision again.

## Amendment {#nachtrag}

If the club changes the adopted plan during the year, tap **Create amendment**. This creates the next version as a draft with the lines of the valid version. You change it as above and enter the decision; then the amendment is valid. Earlier versions stay unchanged and can still be viewed and printed: tap the version you want in the list **Versions**. While a draft exists, there is no further amendment. A year has at most 20 versions.

## Printing {#drucken}

**Print** prints the version shown without menu, buttons and links: at the top the name of the club, “Budget … – version …”, the state and for an adopted version day, body and reference, below every line with the sums and the date of printing. Every version can be printed, a draft too, for example as a basis for the general meeting.

## Planned and actual {#soll-ist}

In the **Overview**, below “Income and expenses by area”, there is the section **Planned and actual**. It compares the **most recently adopted version** of the budget with the entries of the year. When an amendment is adopted, it replaces the earlier version; from then on only the amendment is compared. Drafts and earlier versions do not count. At the top it says that planned is for the whole year, below that version, day and body of the decision and the link to the budget.

Each area has a card with its categories. For each category there are three lines below each other for income and for expenses:
- **Planned** – the amount from the budget, always for the **whole year**, even while the year is still running,
- **Actual** – the sum of the entries up to today, including the counted takings of a cash box (such as the bar) and reversals,
- **Actual − planned** – the difference with its sign and in words that name the direction: for income “more received than planned” or “less received than planned”, for expenses “more spent than planned” or “less spent than planned”, otherwise “as planned”.

As planned is for the whole year, actual is usually below it during the year; the comparison is only complete at the end of the year.

Whether a difference is good or bad depends on the direction: more income than planned is welcome, more expenses are not. That is why the page shows no colours as a judgement. If entries were made in a category that is not in the budget, planned shows “€0.00, not planned”. For expenses without a plan, the difference then reads “… more spent than planned”, because all of the actual figure is unplanned. Below each card are the totals of the area, at the very bottom those of the year – income, expenses and surplus, each with planned, actual and actual − planned. **Surplus** means income less expenses. If it is negative, more was spent than received. The difference then says “surplus higher than planned” or “surplus lower than planned” – a higher surplus can also be a smaller minus.

If no budget has been adopted for the year yet, the section only says “No budget has been adopted for ….” with the reason, the link to the budget and the link to this help. Figures are only compared after the decision; even a finished draft does not count before. A sub cash box does not see the section.

**On paper and as a spreadsheet.** Once a budget is adopted, the comparison is also in the cash report and in the working state. Both name version, day and body and say “Das Soll ist nicht Gegenstand der Kassenprüfung.” (planned figures are not part of the audit): the auditors check the entries, not the budget. If an amendment is adopted after the audit, the report compares with the amendment and adds “Version … wurde nach der Kassenprüfung beschlossen.” (adopted after the audit). Without an adopted budget the report has no such section at all. Like the rest of the cash report, the printout is in German. On a phone, planned, actual and actual − planned of each row stand below each other; printed it is a table.
- **Cash report:** after “Gesamt”, a table per area with the categories, below them the totals, last a table “Gesamt Soll und Ist” (total planned and actual); an area without budget line and entry only says so.
- **Working state:** the totals of each area and of the year only; it says that the items per category are in the cash report.
- **Planned and actual as CSV** (below “Download CSV”, only with an adopted budget) saves the comparison as the file `finanzen-soll-ist-<year>.csv` for a spreadsheet: first the version, then planned, actual and difference of income, expenses and surplus per category, per area and in total. There the difference is a number with a minus instead of words; its column head names the direction of the calculation, for example “Abweichung Einnahmen (Ist − Soll)” (difference income, actual − planned); the column **Hinweis** (note) says when income or expenses of a category were not planned.

# Groups

**Groups** bring members together, across the departments. There are two kinds, and one cannot turn into the other:

- **By hand:** you add members one by one and remove them again, such as the coaches or the board.
- **By rule:** who belongs follows from the [departments](/hilfe/abteilungen) and their fee types, such as “Youth football”. When a membership changes, the group changes with it.

You find them under **Administration → Structure → Groups**. To look at them you need the right “View groups” (`core.groups.read`), to change them “Manage groups” (`core.groups.write`).

## Setting up {#einrichten}

While the club has no groups, the page **Groups** offers the assistant **Set up groups**. It asks what you need the group for (by hand or by rule), for the name, then for the members or the rule, and creates the group. “Later” asks again on your next visit, “Not now” asks no more in this browser. You start the assistant again from the menu (three dots) of the page. A group by rule needs departments first.

VereinOS suggests the **key** from the name, such as `youth-football`. You rarely need it; change it under **More**.

## Groups by hand {#von-hand}

On the page of a group, **Add member** adds an active member; the search finds it by given or family name. **Remove** takes it out again, without a history. On the page of a member, the section **Groups** does the same with **Add to group**. A member who leaves the club no longer counts.

## Groups by rule {#regel}

A rule has up to 20 lines. Each line names a department, if you like **with sub-departments** or with exactly one **fee type** (not both). A member belongs when one of the lines applies today. Below the rule you see how many members it applies to today, before you save it. Nobody can be added to a group by rule by hand; on the page of a member it shows “by rule”.

A department or fee type that a rule names cannot be deleted. Change the rule first.

## Member list {#filter}

The number next to a group opens the member list with the filter **Group**. It combines with the status (active, left, all), but not with the department filter: choosing one drops the other.

## Data protection {#datenschutz}

Being in a group is personal data. Some names hint at health, such as “Heart sports”; choose names and rights with care. Addresses only hold the id of a group, never its name. The audit log names ids only. The preview of a rule gives a number only and needs the right “Manage groups”. More is in the [record of processing activities](/hilfe/verarbeitungsverzeichnis).

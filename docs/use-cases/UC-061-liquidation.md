[Documentation](../README.md) › [Use cases](../README.md) › UC-061

# UC-061: Liquidate and close a project

**Retired on 8 Nov 2026:** the owner removed liquidation and closing (التصفية والإغلاق), and with them FR-26 and AC-26.1, a partner's balance carried to another project. Its routes, its movement type and the report's التصفية line are gone; a project closes from Close project ([UC-006](UC-006-projects.md)), which no longer waits for a liquidation. The page stays as the record of what was built.

**Purpose:** end a project by sharing its final surplus among the partners by their shares, each part paid out or carried to a later project, or a deficit paid in, and then close it (FR-51, BR-27).

**Who uses it:** whoever holds `MoveMoney`, the financial supervisor.

| Route | What it does |
| --- | --- |
| `GET /projects/{id}/liquidation` | The surplus left to share, each partner's share and part, the entries waiting for approval, and what was shared out |
| `POST /projects/{id}/liquidation` | Shares it out on a day, each partner's part as their line says, and closes the project |

A part is a capital movement of type `Liquidation`: out of the account here, or carried to the partner's line in a later project with `CapitalEndpoints.AddCarry`, the same pair a carry makes. For a deficit the movement runs the other way. It is not capital: `ProjectFigures.Capital`, the partners' balances and shares, and their movements leave it out, and `ProjectFigures.Liquidation` adds it up. So after closing, the capital and shares stand as they were, and the surplus is revenue less expenses and liquidation, nothing.

Each part is the share times the surplus to two decimals, and the last partner takes what rounding left, so the parts make the surplus exactly. The periodic report's liquidation is `ProjectFigures.Liquidation`.

**After closing.** A plain close is refused while there is a surplus or deficit to share (`liquidateFirst`): liquidating is the only way to close it. A late expense or revenue (`POST /projects/{id}/liquidation/late`) names one item: an expense item that takes purchases, or a revenue item, whose side says which it is (UC-068). It is approved at once, and each partner pays in their share of an expense, or takes their share of revenue, by their shares at closing, so the surplus stays nothing. Each part shared out takes its bank receipt afterwards, once (`POST /projects/{id}/liquidation/{entryId}/receipt`, BR-23).

Its rules were proved by tests of the .NET API, deleted with it (redix-api #178).

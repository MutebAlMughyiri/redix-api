[Documentation](../README.md) › UC-016

# UC-016: Manage partners

**Retired on 3 December 2026** (redix-api #193 "Templates and columns: their logic reviewed against what the owner needs, then refactored", R33 to R35): «رأس المال» is a sheet of its own, built into every project on the partners' equity side beside «توزيعات الأرباح» since 26 December 2026 (redix-api #226 "Partners' equity: capital and profit distributions built into every project, with each partner's share"), and each partner is one of its tables, with the id they had ([UC-012](UC-012-categories-and-items.md)). Money put in and taken out is an entry of that table ([UC-040](UC-040-money-movements.md)), and each one's share is its table's percentage ([UC-049](UC-049-summary-and-reports.md)). The routes `/partners…` and `/capital`, a partner's login, the Partners page and its history are gone; a partner's History lines from before read as a table's (D33), and those of a login are not shown ([UC-069](UC-069-history.md)).

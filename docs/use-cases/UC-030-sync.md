[Documentation](../README.md) › [Use cases](../README.md) › UC-030

# UC-030: Send changes since the last sync

**Purpose:** a phone keeps what it needs to enter an entry with no network, and learns what changed.

**Who uses it:** the app, for anyone who reads the project.

| Route | What it answers |
| --- | --- |
| `GET /projects/{id}/sync?since={stamp}` | A stamp, and every list by the address the app reads it at. The current stamp answers no lists |


| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A first sync answers every list | `sync.read`, `accounts.Lists` | `SendChangesSinceTheLastSyncTest.aFirstSyncAnswersEveryListAtTheAddressTheAppReadsItAt`, `SendChangesSinceTheLastSyncTest.eachListHoldsWhatItsOwnReadAnswers` |
| A kept list is what its own read answers | `sync.read`; the accounts' three lists `accounts.Lists`, cut from one read of their balances (redix-api #240) | `SendChangesSinceTheLastSyncTest.aFirstSyncAnswersEveryListAtTheAddressTheAppReadsItAt`, `SendChangesSinceTheLastSyncTest.eachListHoldsWhatItsOwnReadAnswers` |
| Nothing changed answers nothing | `sync.Map` | `SendChangesSinceTheLastSyncTest.nothingChangedAnswersNoLists` |
| AC-05.1: an item Finance added reaches the field at the next sync, in its offered lists and in Add entry's table list (`entry-tables`), with no online visit to Add entry first | `sync.read` | `SendChangesSinceTheLastSyncTest.anItemFinanceAddedReachesTheFieldAtTheNextSync` |
| A row leaving a list changes the stamp too | `sync.Map` | `SendChangesSinceTheLastSyncTest.aRowThatLeftAListChangesTheStampToo` |
| The field keeps only the accounts they may charge | `accounts.Lists` | `SendChangesSinceTheLastSyncTest.theFieldKeepsOnlyTheAccountsTheyMayCharge` |
| Each person keeps only their own entries' status. **Retired 11 Dec 2026:** the sync carries no entries, a list that grows with them (the owner, redix-api #212 R3, D6); the app reads the caller's own through the entries list with `mine=true` (UC-028) | - | - |
| The sync carries no entries, and `GET /projects/{id}/entries/mine` is gone (redix-api #212 R3, R9) | `sync.Map` | `SendChangesSinceTheLastSyncTest.theSyncCarriesNoEntries` |
| Someone outside the project gets nothing | The `ReadProject` policy | `SendChangesSinceTheLastSyncTest.someoneOutsideTheProjectGetsNothing` |
| redix-api #208 D18: a list the person may not read is left out, and the rest answered | `sync.Map`, each list through its own route; `accounts.Lists` leaves out every account as its route does (`SeeAccounts`) | `SendChangesSinceTheLastSyncTest.theSyncLeavesOutAListThePersonMayNotReadAndAnswersTheRest` |

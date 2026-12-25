# ADR 004: Use one default currency per user in v1

## Status

Accepted

## Context

Users choose a default currency during account creation and can change that setting later. Currency conversion is not yet in scope.

## Decision

Each user has one default currency. A new browser draft captures that default when the form opens. The form submits the captured code, so a later default change affects new drafts but does not change an open draft. The browser expense form uses the captured code without a currency picker.

The create API accepts an explicit supported currency code and falls back to the account's current default when no code is supplied. Each saved expense keeps its recorded currency. Edits use that currency to interpret the amount.

## Consequences

- Dashboard totals sum exact amounts separately for each recorded currency.
- The currency is stored on each expense to preserve historical accuracy.
- Exchange rates, conversion, and converted reporting require a future design.

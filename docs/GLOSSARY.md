# Glossary

## User

An authenticated person with an account on a deployment. A user owns their personal financial data.

## Deployment

One self-hosted installation of the application. A deployment can have multiple users.

## Expense

A recorded monetary outflow owned by one user, with a title, exact amount, category, date, recorded currency, and optional note.

## Minor unit

The smallest standard unit of a currency. Expenses store their amount as a whole number of minor units so arithmetic is exact: `USD 12.34` is 1,234 cents, `JPY 500` is 500 yen, and `BHD 1.234` is 1,234 fils. The interface converts this representation to normal currency notation for people.

## Expense date

The calendar date a user attributes to an expense. It represents when the outflow occurred, not when the application received the record.

## Expense history

The personal, date-ordered list of a user's expenses. It can be narrowed by title or note text, category, recorded currency, and an inclusive expense-date range.

## Dashboard

The signed-in landing page. It summarizes current-month spending and gives direct access to recording an expense and viewing expense history.

## Category breakdown

A current-month dashboard summary of spending by category in the selected dashboard currency. Each category shows its amount and its share of that currency's total.

## Dashboard currency selection

The recorded currency selected for dashboard summaries. The dashboard selects the default currency first when it has current-month expenses; otherwise it selects the first available currency. It shows a currency switch only when current-month expenses use more than one currency; otherwise it shows the sole current-month currency without a switch.

## Category drill-down

Opening expense history from a dashboard category with that category, the current month, and the selected dashboard currency already selected as filters.

## Recent expenses

Up to five most recent expenses shown on the dashboard, ordered by expense date and then record ID. They can be from an earlier month. View history opens the full expense history.

## Recorded currency

The ISO currency captured with an expense when it is created. The browser draft captures the default currency when the form opens and submits that code even if the default changes before save. An expense keeps its recorded currency when the default changes or when the expense is edited.

## Permanent deletion

The irreversible removal of an expense. A deleted expense no longer appears in expense history or spending totals and cannot be restored in v1.

## Category

A fixed backend label used to organize expenses. Users cannot create, rename, or delete categories.

## Group

A future collection of users that may participate in shared expenses. Membership alone does not reveal all group expenses.

## Participant

A member of a group explicitly included in one group expense. Participants may view that expense.

## Default currency

The currency selected by a user for new browser drafts. The create API also uses it when the request does not specify a currency. Changing it does not alter open drafts or existing expense records.

## Profile menu

The action menu opened from the signed-in header profile button. It contains Account settings and sign out.

## Account settings

The signed-in page for viewing account information and changing the default currency or password. The Profile menu opens this page.

## Account creation time

The immutable time when an account was created. The Account page shows this value as an account creation date.

## Password change

A security action that replaces the password used for email/password sign-in. The user provides the current password, new password, and matching confirmation. It ends every active session and sends the user to sign in.

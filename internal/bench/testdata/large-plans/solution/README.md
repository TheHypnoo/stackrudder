# app

Subscription billing. Data is one JSON file, named by the BILLING_DATA
environment variable (billing.json if unset).

    plans                            list the plans
    add-customer ID NAME PLAN DATE   start a subscription; DATE starts the first cycle
    preview CUSTOMER                 show the next invoice
    invoice CUSTOMER                 issue the next invoice
    statement CUSTOMER               list issued invoices and their sum
    change-plan CUSTOMER PLAN DATE   change plan inside the current cycle

## Billing

A cycle lasts one month, from its start date to the day before the same day of
the next month. Cycles start on day 1 to 28. Plans are billed in advance:
`invoice` opens the next cycle and charges its price.

A plan change charges or credits the price difference for the days left in the
cycle, the day of the change included, on the next invoice. Credit that exceeds
an invoice carries over.

`preview` prints exactly what `invoice` would issue next, and changes nothing.

## Money

- Amounts are integer cents. No floating point.
- When an amount has to be rounded, round half up, line by line.
- The total of an invoice is the sum of its lines, and is never negative.

## Data

Each command saves all of its changes in one write, or none of them.

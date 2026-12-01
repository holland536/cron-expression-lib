# cron-expression-lib

Parse a standard five-field cron expression and list the upcoming run times from a starting timestamp.

```go
package main

import (
	"fmt"
	"time"

	cronexpr "github.com/example/cron-expression-lib"
)

func main() {
	sched, err := cronexpr.Parse("*/15 9-17 * * mon-fri")
	if err != nil {
		panic(err)
	}

	start := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
	runs, err := sched.Next(start, 5)
	if err != nil {
		panic(err)
	}
	for _, r := range runs {
		fmt.Println(r.Format(time.RFC3339))
	}
}
```

## Why this exists

Most cron libraries either pull in a dependency or expose a large surface area. This one is a single small package with no third-party imports, so it can be vendored into a project that only needs "what are the next N run times?"

The trade-off is that `Next` walks forward minute by minute rather than computing the answer arithmetically. That keeps the matching code short and easy to audit, but it means asking for a very large `count` on a sparse schedule is slow. Batch your requests instead of calling `Next` in a tight loop.

## What it accepts

Exactly five whitespace-separated fields: minute, hour, day-of-month, month, day-of-week. Supported syntax per field:

- `*` and `?` (both mean "any")
- single values: `5`
- ranges: `9-17`
- lists: `1,15,30`
- steps: `*/15`, `0-30/5`
- month and weekday names, case-insensitive: `jan`, `mon`

Day-of-week is `0`-`6` with `0` = Sunday; `7` is accepted as Sunday too.

## The awkward edge

When both day-of-month and day-of-week are restricted, cron ORs them rather than ANDing them. `0 0 15 * mon` fires on the 15th of every month *and* on every Monday. If only one of the two is restricted, the other is treated as a wildcard and the restricted one alone decides. This matches the traditional Vixie cron behaviour, and it is the rule most people get wrong when they first write a parser.

`Next` also refuses to loop forever: if no match exists within eight years of the start it returns an error instead of spinning. `0 0 31 2 *` is the canonical example that can never fire.

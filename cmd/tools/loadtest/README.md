# heyo load test

Hammers a heyo with the four actions the services do all day, at a set rate
and for a set time, and stops at the first sign that heyo breaks.

## Run it

```sh
make loadtest                                        # 2000 actions/s for 30s
make loadtest ARGS="-rate 10000 -duration 10m"       # harder and longer
HEYO_BIN=/path/to/heyo make loadtest                 # load another heyo build
```

`make loadtest` builds heyo from this checkout, starts it on its usual ports
(8022 and 19393, which must be free), runs the load, and stops both. If heyo
dies, the runner stops the load at once and prints heyo's panic.

To load a heyo that is already running, run the program directly. Start that
heyo with `HEYO_STATS=1` for the growth checks (`make loadtest` does it for you):

```sh
HEYO_STATS=1 ./heyo                    # on the heyo machine, not in production
go run ./cmd/tools/loadtest -addr host:8022 -http http://host:19393 -rate 3000
```

Never point it at the production heyo: every service goes through it.

## What it does

The rate is shared evenly between four actions:

| action        | what it does                                                       |
|---------------|--------------------------------------------------------------------|
| subscribe     | opens a subscription to a busy topic and reads it                  |
| unsubscribe   | closes the oldest subscription, or the next one to open if none is |
| publish       | sends a numbered message to a busy topic                           |
| publish-empty | sends to a topic nobody ever subscribed to (heyo refuses it, #9)   |

A subscribe that fails cancels one unsubscribe, so about `-subscribers`
subscriptions stay alive for the whole run.

On top of that, each busy topic has a **witness**: a subscriber that stays
for the whole run and records every numbered message it receives. A message
heyo acked must reach every witness of its topic, exactly once.

## Report

One line per second:

- `actions`: actions that ran (`sub`, `unsub`, `pub`, `empty` per kind);
- `errors`: actions that failed;
- `missed`: slots no worker was free to take: heyo, or this machine, is too slow;
- `dropped`: subscriptions heyo ended without being asked;
- `subs`: churning subscriptions alive;
- `lost`, `dup`: messages witnesses missed or got twice;
- `goroutines`, `heap`, `cpu`: heyo's own figures from `GET /heyo/stats`, on only with `HEYO_STATS=1`
  (`cpu` is 100% for one full core).

## When a run fails

The run stops and exits with code 1 when:

1. **heyo down**: the healthcheck fails 3 times in a row, or heyo dies;
2. **delivery**: a witness misses an acked message (after `-loss-grace`) or gets one twice;
3. **rate not held**: under 90% of `-rate` for 3 seconds in a row (`-min-rate`, `-slow-seconds`);
   only actions that succeeded count, so a heyo that fails fast does not hold the rate;
4. **growth**: heyo passes `-max-goroutines` or `-max-heap`, or still has more
   than `-leak-margin` goroutines above its starting level once every client has left;
5. **errors**: more than 1% of one second's actions fail (`-max-errors`, `0` fails on
   any error), or heyo ends a single subscriber stream without being asked.

Exit code 2 means the run could not be done: bad flags, or no heyo to load.
A heyo without `/heyo/stats` (started without `HEYO_STATS=1`, or an older build)
is still loaded, without the growth checks.

Run `go run ./cmd/tools/loadtest -h` for every flag.

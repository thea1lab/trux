---
title: "The $12 Server Challenge"
description: "A Trux feed API sustained 71,000 virtual users for five minutes on 1 vCPU and 2 GB of RAM."
icon: "dns"
weight: 5
---

On December 10, 2026, the $12 Server Challenge organizer [merged the Trux submission](https://github.com/arjaythedev/twelve-dollar-server-challenge/pull/145)
after it passed **42 of 42 API checks**. During the scored run, the server handled **6,552 requests per second**.
You can [read the organizer's report](https://github.com/arjaythedev/twelve-dollar-server-challenge/pull/145#issuecomment-7573924157)
or [find the Trux entry in the published results](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/792e3dd997a5e5169289678822872b95aba1a522/LEADERBOARD.md#L299).

## What 71,000 virtual users means

Each virtual user opened a feed, paused to read it, then opened a post. On each visit, the user had a
15% chance of liking a post and a 2% chance of writing one. The [k6 workload](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/cc74e59181488f24e5755561cb139fc0807ee1b5/bench/load.js)
includes those pauses, so the user count and the request rate measure different things.

The organizer generated traffic from separate machines. The server ran on a Synteq VPS with one virtual
CPU, 2 GB of RAM and Ubuntu 24.04. To earn a score, the server had to stay within all three limits
during a five-minute run.

| Measure | Trux at 71,000 users | Challenge limit |
| --- | ---: | ---: |
| 95th percentile request time | 2.5 ms | Under 500 ms |
| 99th percentile request time | 231.7 ms | Under 1,000 ms |
| Failed requests | 0.93% | Under 1% |

The organizer measured 54% CPU usage and 1,041 MB of peak memory. At **75,000 virtual users**,
the error rate reached **1.59%**, so that run failed. The organizer traced the failures to connection
timeouts on `GET /feed` as the process reached its limit of 65,535 open file descriptors.
The [scoring method and machine details](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/792e3dd997a5e5169289678822872b95aba1a522/LEADERBOARD.md#L6-L14)
matter when comparing this result with another server.

## Read the application

The [submitted Trux code](https://github.com/arjaythedev/twelve-dollar-server-challenge/tree/cc74e59181488f24e5755561cb139fc0807ee1b5/submissions/trux-http-claudioscheer)
builds one native executable. A single worker handles HTTP/1.1 connections directly with Linux
`io_uring`. SQLite runs in the same process. The server uses the CPU only.

Start with [server.tx](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/cc74e59181488f24e5755561cb139fc0807ee1b5/submissions/trux-http-claudioscheer/server.tx)
to see how the five routes connect to their handlers.

| Request | What the code does |
| --- | --- |
| `GET /health` | [Check the database and report uptime](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/cc74e59181488f24e5755561cb139fc0807ee1b5/submissions/trux-http-claudioscheer/handlers/health.tx) |
| `GET /feed` | [Read the latest 20 posts with authors and like counts, then build a JSON response](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/cc74e59181488f24e5755561cb139fc0807ee1b5/submissions/trux-http-claudioscheer/handlers/feed.tx) |
| `GET /posts/:id` | [Look up a post by ID](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/cc74e59181488f24e5755561cb139fc0807ee1b5/submissions/trux-http-claudioscheer/handlers/post.tx) |
| `POST /posts` | [Verify the caller](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/cc74e59181488f24e5755561cb139fc0807ee1b5/submissions/trux-http-claudioscheer/handlers/auth.tx) and [save a new post](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/cc74e59181488f24e5755561cb139fc0807ee1b5/submissions/trux-http-claudioscheer/handlers/post.tx) |
| `POST /posts/:id/like` | [Record a like and handle a repeat without counting it twice](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/cc74e59181488f24e5755561cb139fc0807ee1b5/submissions/trux-http-claudioscheer/handlers/like.tx) |

For a smaller starting point, [run the three-route HTTP example](/docs/examples/http-server/).
Then look up the [SQLite](/docs/stdlib/sqlite/), [JSON](/docs/stdlib/json/) and [JWT](/docs/stdlib/jwt/) functions used in the challenge.

## Verify the result

The [challenge CI job](https://github.com/arjaythedev/twelve-dollar-server-challenge/actions/runs/48459303426/job/148858486769)
tested submission `cc74e59`. Its installer pins [Trux 653ea86](https://github.com/thea1lab/trux/commit/653ea863797985a76056dfe4edd40ae4c0129777).
On December 18, 2026, we rebuilt that submission locally with two compiler versions.
Each run used a fresh copy of the seed database.

| Compiler | Local API checks | Test output |
| --- | --- | --- |
| Original compiler `653ea86` | 42 passed, 0 failed | [Original compiler log](https://thea1lab.github.io/trux/benchmarks/server-challenge/653ea86.txt) |
| [Trux `2e7394d`](https://github.com/thea1lab/trux/commit/2e7394df5aaeb62364f13bccd0748534e8afed36) | 42 passed, 0 failed | [Newer compiler log](https://thea1lab.github.io/trux/benchmarks/server-challenge/2e7394d.txt) |

These checks cover API behavior. The 71,000-user score applies only to the organizer's run with the original compiler.

### Run the API checks yourself

Use a fresh Ubuntu 24.04 environment with Git, Node.js 18 or later, the SQLite CLI, curl, jq and OpenSSL.
Check out the exact submission and test suite.

```bash
git clone https://github.com/claudioscheer/twelve-dollar-server-challenge.git
cd twelve-dollar-server-challenge
git checkout --detach cc74e59181488f24e5755561cb139fc0807ee1b5
```

Follow the [submission setup instructions](https://github.com/arjaythedev/twelve-dollar-server-challenge/tree/cc74e59181488f24e5755561cb139fc0807ee1b5/submissions/trux-http-claudioscheer#run)
to install the pinned compiler and libraries. Review `install.sh` first. It installs system packages and can
replace the Go installation in `/usr/local/go`. From the challenge repository root, run the following commands.

```bash
bash seed/make-seed.sh
bash test/run.sh submissions/trux-http-claudioscheer
```

The test runner builds the server, starts it on loopback, compares the responses with the
[API specification](https://github.com/arjaythedev/twelve-dollar-server-challenge/blob/cc74e59181488f24e5755561cb139fc0807ee1b5/SPEC.md)
and shuts it down. Look for `passed=42 failed=0`.

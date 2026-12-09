# Pruning Expired Tokens

- [Introduction](#introduction)
- [Running the command](#running-the-command)
- [Scheduling it](#scheduling-it)

<a name="introduction"></a>
## Introduction

An expired token stops authenticating the moment its `expires_at` passes, but its row stays in the `personal_access_tokens` table, so the user can still see it on their settings page. Nothing deletes it on its own. The `apitokens:prune-expired` command deletes the tokens that expired a while ago, and you schedule it to keep the table small.

Revoked tokens need no pruning: revoking deletes the row right away. Tokens that never expire are never pruned.

<a name="running-the-command"></a>
## Running the command

The package registers the command. It deletes every token whose `expires_at` is more than 24 hours in the past:

```shell
laravel apitokens:prune-expired
```

`--hours` changes the 24 hours. `--hours=0` deletes every token that has expired:

```shell
laravel apitokens:prune-expired --hours=72
```

The command deletes tokens of every user type at once, and prints `Tokens expired for more than 72 hours pruned successfully.` when it's done. A negative `--hours`, or more hours than the clock can go back (about 2.5 million), exits with status 2 and the command's usage.

<a name="scheduling-it"></a>
## Scheduling it

Schedule the command in the `Schedule` function in `commands/schedule.go`, as the framework's `scheduling.md` guide describes:

```go
func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("apitokens:prune-expired --hours=24").Daily()
}
```

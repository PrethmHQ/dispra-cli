---
name: logs
description: Read a Dispra Cloud service's recent logs with dcloud and explain what they show.
argument-hint: "[service] [search text]"
disable-model-invocation: true
---

Read the recent logs of the Dispra Cloud service named first in `$ARGUMENTS` (if none is named and the environment has more than
one service, ask which). Never follow the live log: it doesn't return.

- Recent lines: `dcloud logs <service> --no-follow -n 200 --json`
- If search text follows the service name: `dcloud logs <service> --page --search "<text>" --json`
- If the latest deployment failed (`dcloud status --json`), its build log: `dcloud logs <service> --build <dep_...> --json`

Summarize what the logs show: errors and their likely cause, with the lines that matter quoted. Don't repeat secret values that
appear in the logs.

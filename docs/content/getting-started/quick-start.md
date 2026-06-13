---
title: "Quick start"
description: "Run your first xsh command."
weight: 30
---

Once `xsh` is on your `PATH`:

```bash
xsh --help       # see the command tree
xsh version      # build info
```

This is a fresh scaffold, so the command tree is just `version` for now. Add
your first real command in `cli/`, build on the `explainshell` library package,
and document it here.

A good first command usually fetches one thing and prints it as JSON, so the
output pipes straight into `jq` and the rest of your tools.

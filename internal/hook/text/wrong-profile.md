# Brain: wrong profile

This session is in a folder of the '{{.Name}}' compartment, but it runs with
{{.Profile}}, which is not that compartment: its brain, skills and rules are not loaded.

- Tell the user this in your first reply, and suggest restarting the session with
  `brain run {{.Name}}` (or `claude` from a terminal in this folder).
- Until then, do not read or write any brain vault, and do not save memories about this work
  in this profile.

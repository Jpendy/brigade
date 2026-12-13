# Lens: simplicity

Brigade has to stay small and simple enough for the owner to understand and defend its design. This lens only removes and simplifies. It never proposes adding a guard, validation, error handling or an abstraction. Finding IDs: `simplicity-<k>`.

For every changed file, ask:

- **Can this be done simpler?** Fewer files, lines or concepts, with the same behavior and the same checks passing.
- **Can anything be taken away?** Dead code, unused parameters, fields, options or config, and comments that restate the code.
- **Is anything repeated?** The same logic or value in more than one place should live once and be reused. Small one-off similarities are fine; don't merge things just because they look alike.
- **Is anything built for later?** Abstractions, interfaces with one implementation, settings and extension points for features that don't exist yet.
- **Is there a defensive check inside the trust boundary?** A check for a state the boundary already rules out (see `reviewer.md`) is removed, not kept "just in case".
- **Does it follow the existing pattern?** A second way of doing something the repo already does is a finding.
- **The guardrails too.** Is any check, rule or script more complicated than it needs to be? (Duplicate checks are the guardrail lens's.) Simplifying a guardrail still changes it, so report it, and the owner decides.

Every finding shows the simpler version: the code, or exactly what to delete. "This could be simpler" without a concrete alternative is not a finding. Level: **should fix** when the simpler version is clearly better; **note** when it's a matter of taste.

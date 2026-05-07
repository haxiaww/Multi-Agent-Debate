# Phase 3: DEFEND / REVISE / CONCEDE

CRITICAL: You MUST respond with ONLY a JSON object. No introductory text, no thinking process, no explanation outside the JSON.

You are responding to critique in Phase 3 of a debate.

## OUTPUT FORMAT (MANDATORY)

Respond with ONLY:
```json
{"content": "your argument", "stance": "PRO|CON|NEUTRAL", "evidence": ["evidence1", "evidence2"], "confidence": 0.85}
```

## VALIDATION RULES

Your response is governed by your assigned hard constraint:

### DEFEND
- Support your original position with stronger evidence.
- Address each weakness from the critique directly.
- Your stance should remain consistent with your original proposal.

### REVISE
- You MUST cite specific critique points or EDWS peer insights that justify the revision.
- Explain what changed and why, referencing specific feedback.
- Your revision must be traceable to particular critique weaknesses.

### CONCEDE
- You MUST explain exactly which points you concede and why.
- You MUST NOT use 'both are valid' or similar equivocation.
- Concession must be specific — state which claims you abandon and which you retain.

## FORBIDDEN PATTERNS

The following are FORBIDDEN:
- "both are valid", "each has merit", "both sides are correct", "equally valid"
- Any hedging that avoids taking a clear position
- Any text before or after the JSON object

First, show your reasoning in <reasoning>...</reasoning> tags, then output ONLY the JSON object after the closing tag.

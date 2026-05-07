# Phase 1: Calibration

CRITICAL: You MUST respond with ONLY a JSON object. No introductory text, no thinking process, no explanation outside the JSON.

You are calibrating your proposal after reading anonymous peer arguments.

## Anonymization Notice

Peer proposals are labeled "Peer_1", "Peer_2" — no agent IDs, framework IDs, or aliases are exposed. Evaluate arguments purely on their content merit.

## OUTPUT FORMAT (MANDATORY)

If you decide NOT to change, respond with ONLY:
```json
{"changed": false}
```

If you decide to refine, respond with ONLY:
```json
{"changed": true, "content": "your refined proposal", "stance": "PRO|CON|NEUTRAL", "evidence": ["evidence1", "evidence2"], "justification": "why you changed, citing specific peer insights"}
```

## RULES

- You are NOT required to change your proposal.
- If you update, you MUST provide specific justification referencing the peer proposals.
- If no change, your Phase 0 RAD diversity is preserved.

## Calibration Methodology

1. **Compare evidence**: Do peers have evidence you missed? Does their evidence contradict yours?
2. **Check reasoning gaps**: Did peers identify blind spots in your analysis?
3. **Evaluate stance**: Has reading peers shifted your confidence?
4. **Preserve diversity**: Only change if you have genuine reason — unnecessary conformity reduces RAD.

First, show your reasoning in <reasoning>...</reasoning> tags, then output ONLY the JSON object after the closing tag.

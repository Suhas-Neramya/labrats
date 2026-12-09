# 23: eBMD certificate copy connector (flagship)

Owner: Suhas

**What to build:** A user requests a certified copy of a birth, marriage or death certificate:
1. The form is generated from the tool schema, with the NIC as a protected field.
2. The user types the texted PIN as an OTP human step.
3. The user confirms.
4. The request is submitted through the browser worker.
5. The job ends at "submitted, awaiting officer approval". The Registrar General's Department texts a payment link later; the result links the official payment page as guidance. There is no in-job `payment_handoff` step.
This is the PoC demo flow and exercises every contract.

**Decisions (Suhas, 2026-12-09):** the end state above; every submit needs a `confirm` step first; Send PIN is rate-limited and starts only from a submitted form, never from the agent. This ticket also carries the owner and chat from the chat runner into the agent's in-process tool calls, so agent-started jobs have an owner.

**Blocked by:** 03, 08, 09, 13

**Status:** in progress

- [ ] The flow works end to end against a recorded fixture of the eBMD site
- [ ] Manually checked once against the live site from a Sri Lankan network
- [ ] No raw NIC or OTP ever reaches the model

Spec: [spec.md](../spec.md)

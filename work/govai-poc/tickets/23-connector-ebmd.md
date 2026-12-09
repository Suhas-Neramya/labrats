# 23: eBMD certificate copy connector (flagship)

Owner: Suhas

**What to build:** A user requests a certified copy of a birth, marriage or death certificate:
1. The form is generated from the tool schema, with the NIC as a protected field.
2. The user types the texted PIN as an OTP human step.
3. The user confirms.
4. The request is submitted through the browser worker.
5. The user is handed off to the payment link.
This is the PoC demo flow and exercises every contract.

**Blocked by:** 03, 08, 09, 13

**Status:** in progress

- [ ] The flow works end to end against a recorded fixture of the eBMD site
- [ ] Manually checked once against the live site from a Sri Lankan network
- [ ] No raw NIC or OTP ever reaches the model

Spec: [spec.md](../spec.md)

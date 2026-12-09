# 10: Unmasking in GOVAIMCP and showing values to the user

Owner: Akindu

**What to build:** The GOVAIMCP dispatcher unmasks placeholders in tool arguments before any connector runs. `show_sensitive_value` returns an A2UI surface whose value the frontend fetches from the backend for its owner, so it never passes through the model. The prompt tells the agent to pass placeholders through as they are.

**Blocked by:** 02, 04, 05

**Status:** in progress

- [ ] An exam lookup with a masked index number works end to end
- [ ] "What is my student ID?" shows the value, and the fake model's requests never contain it
- [ ] The value endpoint refuses other owners

Spec: [spec.md](../spec.md)

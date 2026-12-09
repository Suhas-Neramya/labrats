# 05: Masking layer 1: rules, placeholders, fail closed

Owner: Akindu

**What to build:** Contract 3, part one. Every user message passes through Go rules for NIC (old and new, linked), phone, passport, exam index, vehicle number, TIN and bank account before the agent sees it. Values become random per-chat placeholders `⟦pii:<kind>:<id>⟧`, stored encrypted. Saved chats hold only placeholders. If masking errors, the message is refused.

**Blocked by:** None (can start immediately)

**Status:** done

- [x] Chat-seam test: a message with an NIC reaches the fake model only as a placeholder
- [x] The same value in one chat reuses its placeholder, and old and new NIC forms share one
- [x] Table tests cover valid and invalid formats in English, Sinhala and Tamil sentences
- [x] A masking error refuses the message, and nothing reaches the model

Spec: [spec.md](../spec.md)

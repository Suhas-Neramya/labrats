# 13: Protected fields in generated forms

Owner: Suhas

**What to build:** A schema field marked `x-govai-protected` renders as a ProtectedField. Secret values (passwords) post straight to the vault; sensitive values post to the placeholder store. Only a handle goes into the form's data model and the tool call.

**Blocked by:** 09, 10

**Status:** in progress

- [ ] A password or NIC typed into a generated form never appears in any model request (test)
- [ ] The connector receives the real value through unmasking

Spec: [spec.md](../spec.md)

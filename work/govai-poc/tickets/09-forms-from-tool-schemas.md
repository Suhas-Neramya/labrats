# 09: Forms built from tool schemas, submitted without the model

Owner: Suhas

**What to build:** Contract 4. `get_service_form` builds an A2UI v1.0 form from any tool's input schema, pre-filled with the masked values the agent passed, with checks from the schema. A form-action endpoint calls the tool directly and returns the job or result surface. A short masked note goes into the chat. Multi-step tools get one surface per step.

**Blocked by:** 02, 04

**Status:** in progress

- [ ] The DoENETS lookup form is generated from its schema, not hand-built
- [ ] Submitting the form runs the tool with no model call (HTTP-seam test)
- [ ] Schema checks (required, pattern, enum) show as field errors

Spec: [spec.md](../spec.md)

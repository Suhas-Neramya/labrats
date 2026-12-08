# Legal and compliance constraints

Type: research
Status: resolved

## Question

Under Sri Lanka's Personal Data Protection Act (No. 9 of 2022 and its amendments), what obligations apply to a service that processes citizens' NIC numbers, credentials and documents and sends text to a foreign AI provider? Cover data residency, consent, DPO and breach notice. Is it legal to automate access to gov.lk portals, and to store users' gov portal passwords? Note which items need ICTA or agency agreements.

## Answer

Findings: [research/11-legal-and-compliance.md](../research/11-legal-and-compliance.md). Not legal advice.
- **PDPA:** the duties, DPO, breach-notice and cross-border parts start on 1 Jan 2027.
- **Hosting:** no residency rule, but sending masked text to Gemini is a cross-border transfer and needs an instrument or explicit consent. No hyperscaler has a Sri Lanka region, so host in Singapore or Mumbai. Use paid-tier Gemini only.
- **Age:** Gemini API terms ban apps likely used by under-18s, and PDPA makes under-16 data a special category.
- **Consent:** separate, unticked, logged consents, each with a withdraw button.
- **Never store:** raw IDs in logs or prompts, captcha or OTP values, or (v1) gov passwords.
- **Gov access:** no public citizen API, and GovPay goes through ICTA and LankaPay. Under Computer Crime Act s.3, captcha bypass and credential use are risky. Only do lookups the user starts, and get written agency permission before launch.

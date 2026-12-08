# 11 - Legal and compliance for GOVAI (Sri Lanka)

Date: 2026-12-08. Engineering summary, **not legal advice**. Primary sources were read where marked "(primary)"; everything else is press or law-firm commentary. Have a Sri Lankan lawyer confirm the "must" items before public launch.

## TL;DR

- **PDPA is about to bite.** Gazette 2498/16 (22 Jul 2026) brings **ss. 2-3, Part I (processing duties) and Part III (controllers, processors, DPO, breach notice, DPIA, cross-border) into force on 1 Jan 2027** (primary). Part II (data subject rights) and Part VII (fines) are **not yet** in force. From 1 Jan 2027 the DPA can investigate, issue directives and order compensation.
- **No data-residency rule for us.** The 2025 amendment replaced s. 26. A private controller may send data abroad if it keeps PDPA-level protection through an instrument the DPA specifies, **or** with the user's **explicit consent after being told the risks** (primary). Only *public authorities* can be barred from transfers, and only for categories the Minister prescribes. There is **no cloud region in Sri Lanka** from Google, AWS or Azure anyway.
- **Masked chat text sent to Gemini is still a cross-border transfer of personal data** (pseudonymised data is still personal data if we can re-identify it). Plan for: Google paid tier + Google's data processing terms + our own cross-border impact assessment + explicit transfer consent in onboarding.
- **Gemini API terms ban apps "likely to be accessed by" under-18s** and ban personal data on the free tier (primary, terms effective 23 Mar 2026). An exam-results assistant is likely to be used by O/L students. This is a hard constraint: 18+ gate, or move to Vertex AI under Google Cloud terms after checking its age rules.
- **Child data (<16) is a "special category"** under PDPA and needs **parental consent** (primary). Grade 5 scholarship results are child data.
- **Automated access to gov.lk portals is not expressly permitted anywhere.** The Computer Crime Act s. 3 makes it an offence to access a computer "knowing or having reason to believe" you have no lawful authority (primary). Bypassing CAPTCHAs, rate limits or terms, or bulk enumeration, creates that "reason to believe". There is **no public citizen-facing API program**: Lanka Gate and the planned National Data Exchange are government-to-government; GovPay onboarding goes through ICTA/LankaPay; SL-UDI is not live and has no published relying-party API.
- **Do not store gov-portal passwords in v1.** Portal terms make the user keep the password confidential; a third party logging in with it has no authority from the system owner; and a leak is a high-risk breach with a 72-hour notice (draft rules). Use user-present, per-session login instead.

## 1. Personal Data Protection Act No. 9 of 2022 (as amended by Act No. 22 of 2025)

### 1.1 Status and regulator

| Item | Status | Source |
|---|---|---|
| Principal Act | Certified 19 Mar 2022 | Act text (primary) |
| Data Protection Authority (DPA) | Part V in force 17 Jul 2023 (Gazette 2341/59); Board appointed Aug 2023. Chairman: Rajeeva Bandaranaike (signed Circular 01/2026). | DPA Circular 01/2026 (primary) |
| Original enforcement date 18 Mar 2025 | Cancelled. Gazette 2427/34 (14 Mar 2025) postponed it, then Amendment Act No. 22 of 2025 (certified 30 Oct 2025) removed the fixed dates; Minister now sets dates by gazette order. | Amendment s. 2 (primary) |
| **Commencement order** | **Gazette Extraordinary 2498/16, 22 Jul 2026: ss. 2, 3, Part I and Part III in force 1 Jan 2027.** | Gazette (primary) |
| Not yet in force | Part II (rights: access, withdraw consent, correct, erase, automated decisions), Part IV (marketing messages), Part VII (administrative fines up to LKR 10 m per non-compliance with a directive, doubled for repeats). | Gazette; Daily Mirror 27 Jul 2026 |
| Enforcement from 1 Jan 2027 | DPA can investigate, issue directives (s. 35) and order compensation; no fines until Part VII is commenced. | Daily Mirror; Neelakandan |
| Rules and directives | **All still drafts** (public consultation Oct 2024): breach notification rules, DPIA regulations, cross-border instruments directive, DPO regulations, rights/appeals, fees. Ministry said final regulations expected around Oct 2026; none listed as final on dpa.gov.lk on 2026-12-08. | dpa.gov.lk downloads page (primary); The Morning 24 May 2026 |

Applicability (s. 2, primary): applies when processing happens wholly or partly in Sri Lanka, or the controller is resident or incorporated in Sri Lanka, or offers services to people in Sri Lanka. GOVAI is caught on every limb. The "household" exemption does not apply to a service.

### 1.2 Obligations in force from 1 Jan 2027 (Part I and Part III)

| Section | Duty | What it means for GOVAI |
|---|---|---|
| s. 5 + Sch. I | Lawful basis: consent, contract, legal obligation, emergency, public task, legitimate interest | Core service (look up my result, fill my form): **contract necessity (Sch. I(b))**. Optional features (stored documents, stored passwords, analytics, model improvement): **consent (Sch. I(a))**. |
| Sch. III | Consent must be provable, separate from other terms, plain language, not bundled where not needed for the service, user told they can withdraw at any time | Separate tick boxes per purpose; log consent version + timestamp; withdraw button. |
| Sch. II | Special categories (biometrics, health, religion, ethnicity, criminal records, **data relating to a child under 16**) need a Sch. II condition; for a child, consent means **parent or guardian** consent | Grade 5 results and any under-16 record = special category. Uploaded medical or police documents = special category. |
| s. 6 | Specified, explicit, legitimate purpose; no incompatible reuse | No training on user chats; no reuse of looked-up records for other features without notice. |
| s. 7 | Minimisation | Fetch only the record the user asked for; do not keep full portal pages. |
| s. 8 | Accuracy | Show source and fetch time on every gov result. |
| s. 9 | Retention only as long as needed | Define per-data-type TTLs (see section 5). |
| s. 10 | Security: encryption, pseudonymisation, access control | The masking pipeline and vault are the evidence here. |
| s. 11 + Sch. V | Privacy notice at collection: controller identity, DPO contact, purposes and legal basis, categories, recipients, **cross-border transfers**, retention, rights, complaint to DPA, automated decision-making | One privacy notice page plus short inline notices at upload and at portal login. |
| s. 12 | "Data Protection Management Programme": records of processing, complaint handling, breach detection, periodic review | A records-of-processing table, a breach runbook, an internal owner. |
| s. 20 (amended) | DPO required for ministries/departments, or where core activities are large-scale monitoring, large-scale special-category processing, or **risk-of-harm processing the DPA lists in guidelines**. DPO may now be an **outsourced third party**. Publish DPO contact and send it to the DPA. | Draft DPO regulation scale test: 25,000+ data subjects in 12 months, or 20+ staff processing. Below that, likely not mandatory at launch, but child data and gov credentials push toward "risk of harm". Recommend naming a DPO (can be a founder at first, outsourced later). |
| s. 21 / s. 22 | Controller must use only processors with adequate safeguards and a **written contract** (subject, duration, purpose, data types). Processors act only on written instructions. | Written DPA (data processing agreement) with Google, hosting, storage, email/SMS providers. |
| s. 23 + draft rules | Notify DPA of a breach; draft rules: **within 72 hours** unless low risk; notify users when high risk; keep a breach log | Encrypted, un-compromised-key data counts as low risk in the draft rules, which is a reason to encrypt everything with keys held apart. |
| s. 24 (amended) | DPIA before systematic/extensive evaluation, profiling, or activities listed in rules; redo when technology changes; give to DPA on request | Write a DPIA before launch (AI over gov records + credentials + child data). |
| s. 26 (replaced 2025) | Cross-border flows: see 1.3 | Gemini, foreign cloud hosting. |

Part II rights are not yet in force, but **s. 26(1) requires Part II compliance for any cross-border flow**, and Part II will commence later. Build them now: access/export, correction, deletion, consent withdrawal, review of automated decisions; answer within **one month**, extendable by two months with notice (amended s. 17, primary); free of charge.

### 1.3 Cross-border transfer and residency (amended s. 26, primary)

- **s. 26(1)**: a controller or processor may engage in cross-border data flows only where it ensures compliance with Part I, Part II and ss. 20-25.
- **s. 26(2)**: to do so it adopts the instruments a **DPA directive** specifies, giving binding and enforceable commitments by the foreign recipient.
- **s. 26(3)** alternatives, any one is enough: (a) **explicit consent after being informed of the risks**; (b) necessary for a contract with the data subject; (c) legal claims; (d) public interest; (e) emergency; (f) transit only; (g) other prescribed conditions.
- **s. 26(4)-(5)**: only **public authorities** (now defined as ministries, departments, provincial councils, local authorities; public corporations and state companies excluded) can be barred from transfers, for categories the Minister prescribes. The old rule that public authorities must process "only in Sri Lanka" and the adequacy-decision mechanism are gone. DPA Circular 01/2026 says the amendment was made to allow "Cloud first".
- **Draft directive** (Oct 2024, not final; still written against the old s. 26(4)): accepted instruments are binding corporate rules, an **agreement** with binding processor obligations that **expressly confers enforceable rights on data subjects**, a code of conduct, a certification (APEC CBPR, Europrivacy, an accredited GDPR certification), or a **cross-border processing impact assessment** of the destination law plus the recipient's commitments. Copies go to the DPA on request.

**For GOVAI:** no law forces Sri Lankan hosting. Hosting in Singapore or Mumbai and calling Gemini is lawful if we (1) sign Google's paid-tier data processing terms, (2) write a cross-border processing impact assessment per destination, and (3) collect explicit transfer consent at onboarding as a fallback that also satisfies s. 26(3)(a). Masking reduces risk but does not take chat text out of scope.

**Region facts:** no AWS, Azure or Google Cloud region exists in Sri Lanka (GovCloud 3.0 RFI and an Oracle sovereign-region pledge are not built yet). On Vertex AI, "global" endpoints give **no residency guarantee**; Asia regional ML processing for Gemini (asia-south1 Mumbai, asia-southeast1 Singapore) is per-model and, outside US/EU, **requires Provisioned Throughput** (Google docs, primary). For a small team that cost likely rules out guaranteed in-region inference, which is acceptable under s. 26 if the instrument and consent are in place.

### 1.4 Google Gemini terms (primary, effective 23 Mar 2026)

- **Unpaid tier**: prompts used to improve Google products; human reviewers may read them; "Do not submit sensitive, confidential, or personal information." **Never use the free tier for GOVAI user traffic.**
- **Paid tier**: not used for training; logged "for a limited period" for abuse detection and legal disclosure.
- "You must be 18 years of age or older to use the APIs", and the APIs may not be used in clients "directed at, or likely to be accessed by" people under 18. Exam-results features invite O/L students (about 16-17). Options: 18+ age gate with parent-led flows for minors, or use Vertex AI under Google Cloud terms (check its age and child-safety terms before choosing).

## 2. Automated access to gov.lk portals

### 2.1 Computer Crime Act No. 24 of 2007 (primary)

| Section | Offence | Max penalty | Relevance |
|---|---|---|---|
| s. 3 | Intentionally securing access to a computer or its information "knowing or having reason to believe that he has no lawful authority" | LKR 100,000 fine and/or 5 years | Core risk. Public pages a citizen can open are low risk. Defeating a CAPTCHA, IP block or rate limit, ignoring a terms prohibition, or logging in with someone else's password are facts that give "reason to believe". |
| s. 4 | s. 3 plus intent to commit another offence | LKR 200,000 and/or 5 years | Avoid anything that looks like fraud or personation. |
| s. 5 | Without lawful authority, causing a computer function that results in impairment or "use of a computer service involving computer time" | LKR 300,000 and/or 5 years | Heavy automated load on fragile portals (results day) could be argued as impairment. |
| s. 6 | Causing a function that endangers national security, the economy or public order | 5 years | Government systems; Defence or Finance Secretary certificate is prima facie evidence. |
| s. 7 | Dealing in information obtained from a computer without lawful authority | | Caching or reselling scraped records. |

The Act does not define "lawful authority". Authority comes from the **system owner** (the agency), not from the user. No Sri Lankan case law was found on scraping or user-authorised agents. Treat this as an unresolved risk, not a prohibition.

### 2.2 Site terms

No gov.lk portal terms found that expressly allow or forbid bots. Samples: the Ministry of Education EMIS terms say you may not use the site "for any purpose other than that for which we make the Site available" and "keep your password confidential"; RDA expressway terms forbid copying content without written permission and say "keep your login credentials secure and confidential". Most portals (Department of Examinations, Registration of Persons, Motor Traffic, Immigration) need to be checked one by one before integration.

Copyright: official texts of a legislative or administrative nature are generally excluded from copyright under the Intellectual Property Act No. 36 of 2003 (verify the exact section); page layouts and databases may still be protected.

### 2.3 Official channels (none is open to us today)

| Program | Status (Dec 2026) | Usable by GOVAI? |
|---|---|---|
| **Lanka Gate / LGII** | ICTA subsidiary LGII runs the Lanka Government Network and Government Cloud; Lanka Gate is a G2G API gateway / service bus | G2G only. Access would need an ICTA partnership. |
| **National Data Exchange (NDX)** | Cabinet paper planned May 2026; legal framework pending; citizen consent mandatory; government institutions only | Not yet. Watch for a private-sector or consent-based citizen-agent model. |
| **GovPay** | Live since 7 Feb 2025 (ICTA + LankaPay); 16 institutions at launch; banks and fintechs (HelaPay, iPay) integrated | No public developer portal. Integration via ICTA / LankaPay and an acquirer. Safest v1: **deep-link the user to GovPay**, never collect payments ourselves (that would raise Payment and Settlement Systems Act / CBSL licensing questions). |
| **SL-UDI digital ID** | MOSIP-based; procurement delays; first IDs expected around Q4 2026 / early 2027; consent-based sharing promised | No relying-party API published. Future best path for login and consented data pulls. |
| **data.gov.lk** | ICTA open data portal (TLS certificate was expired when checked) | Open datasets only (no personal data). Fine to use under its licence. |

### 2.4 Engineering rules that follow

1. Only **user-initiated, one-record** lookups for the requesting user. Never enumerate index numbers or NICs.
2. Never bypass CAPTCHA, OTP, rate limits or blocks. If a portal shows a CAPTCHA, hand it to the user.
3. Per-portal rate limits and a kill switch; back off on results days.
4. Honest User-Agent with a contact URL; respect robots.txt.
5. Do not cache or resell fetched records beyond the user's session (s. 7 and PDPA s. 9).
6. Do not use government logos or wording that implies GOVAI is official.
7. Before public launch, get **written permission** from each agency whose portal we automate (section 4).

## 3. Storing a user's gov-portal password

**Allowed?** No law forbids it outright. But:

- **Terms**: sampled gov portals require the user to keep the password confidential. Storing it for a third-party agent breaks that.
- **Computer Crime Act s. 3**: our worker logging in is access by *us*. The user's consent is not the system owner's authority. Untested in court; plausible exposure.
- **PDPA**: credentials are personal data. s. 10 demands strong security; a vault breach is a high-risk breach (draft rules: 72-hour notice to DPA and notice to every affected user). Credential reuse means the harm reaches bank and email accounts.
- **Liability**: a form submitted in the user's name from our infrastructure (wrong data, duplicate application) is hard to attribute.
- **Precedent**: open banking moved away from screen-scraping with stored passwords (for example the EU's PSD2 banned it in favour of APIs). Sri Lanka will likely follow the same path through SL-UDI and NDX.

**Recommendation**

- **v1: do not store passwords.** User-present login: the user enters the password into our login form (never into chat) for one session; hold it in worker memory only; discard after login; never log it; never send it to the LLM. Or let the user log in inside a remote browser view themselves.
- **Store session cookies, not passwords**, only for the task's duration, encrypted, with a short TTL.
- **If stored later (opt-in only):** separate explicit consent per portal; envelope encryption (per-user data key wrapped by a KMS/HSM key, not one app-wide AES key); decrypt only inside the isolated automation worker; re-confirm with the user before each use; auto-expire (30-90 days); one-click delete; audit log of every decrypt; agency permission first.

## 4. Formal agreements needed

| With whom | For what | When |
|---|---|---|
| Each agency whose portal we automate (Department of Examinations, Registration of Persons, Motor Traffic, Immigration and Emigration, etc.) | Written permission or MoU for user-initiated automated access, rate limits, branding | Before public launch; pilots on our own accounts only until then |
| **ICTA / LGII** | Lanka Gate or NDX API access as a citizen-authorised agent; listing as an approved intermediary | When we want API access instead of scraping |
| ICTA / LankaPay + an acquiring bank | GovPay integration if we ever take payments | Only if we move beyond deep links |
| ICTA (SL-UDI programme) | Relying-party agreement for digital-ID login and consented data | When SL-UDI opens to relying parties |
| **Google** | Paid Gemini / Vertex terms + Cloud Data Processing Addendum (s. 21 processor contract and s. 26 instrument) | Before any real user data |
| Hosting, storage, email/SMS vendors | Written data processing agreements (s. 21) | Before launch |
| Data Protection Authority | No registration scheme exists. Send DPO contact (s. 20(4)) if a DPO is appointed; DPIA and transfer instruments on request; breach notices | Ongoing |

## 5. Hard constraints for the architecture

1. **Residency**: no legal requirement to keep data in Sri Lanka; no hyperscaler region there anyway. Host in one Asian region (Singapore or Mumbai), document a cross-border impact assessment, show the transfer in the privacy notice.
2. **LLM**: Gemini **paid tier only**, Google data processing terms signed, raw identifiers masked before the call, no training on user data. Do not use Gemini's global endpoint if regional processing is promised to users.
3. **Age**: 18+ gate for direct use (Gemini terms); parent-led flows for under-18 results; parental consent for under-16 data (PDPA special category).
4. **Consent UX**: separate, unticked, logged consents for (a) the core service and its cross-border AI processing with risks explained, (b) document storage, (c) any credential or session storage per portal, (d) parental consent for a child's data. Withdraw buttons for each.
5. **Must not store**: raw NIC or exam index in chat logs or LLM prompts; gov-portal passwords (v1); portal pages beyond the session; CAPTCHA or OTP values; any data from the Gemini free tier.
6. **Retention**: chat logs short TTL (e.g. 30 days, masked); uploaded documents deleted when the task ends unless the user opts in; session cookies minutes to hours; consent and breach logs kept as evidence.
7. **Rights and breach**: export, delete, correct, withdraw; answer in one month; 72-hour breach runbook; DPO contact published.

## Sources

Primary:
- Personal Data Protection Act No. 9 of 2022, English text: https://www.dpa.gov.lk/acts/Data%20Protection%20Act%20SL%20-%20English%20(2).pdf
- Personal Data Protection (Amendment) Act No. 22 of 2025: https://www.dpa.gov.lk/acts/22-2025_E_251104_201549%20(1).pdf
- Gazette Extraordinary 2498/16 (22 Jul 2026): https://www.dpa.gov.lk/Gazet/2498-16_E.pdf
- DPA downloads (drafts, gazettes, circulars): https://www.dpa.gov.lk/guidelines.php
- DPA Circular 01/2026, Application of PDPA in the Public Sector: https://www.dpa.gov.lk/media/DPA_Circular_012026_E.pdf
- Draft Personal Data Breach Notification Rules (Oct 2024): https://www.dpa.gov.lk/guid/DPA%20-%20%20PC%20Draft_Data%20Breach%20Notification%20Rules%20-%20V%201.0.pdf
- Draft Directive on Instruments for Processing Outside Sri Lanka (Oct 2024): https://www.dpa.gov.lk/guid/DPA%20-%20Instruments%20for%20Processing%20Data%20Outside%20SL-%20Draft%20Directive%20V%201.0.pdf
- Draft DPO Regulations (Oct 2024): https://www.dpa.gov.lk/guid/DPA%20PC_Regulations%20on%20DPO%20V%201.0.pdf
- Computer Crime Act No. 24 of 2007 (copy): https://database.cyberpolicyportal.org/api/files/1669375213215ij0rtp8mwrm.pdf (official: https://documents.gov.lk/view/acts/2007/7/24-2007_E.pdf)
- Gemini API Additional Terms: https://aistudio.google.com/docs/terms
- Vertex AI generative AI data residency: https://docs.cloud.google.com/vertex-ai/generative-ai/docs/learn/data-residency
- MoE EMIS terms of use: https://hrm.emis.moe.gov.lk/terms-of-use
- RDA expressway ETC terms: https://www.exway.rda.gov.lk/etconline/en/terms-of-use

Secondary:
- The Morning, 24 May 2026, PDPA enforcement plan: https://www.themorning.lk/articles/XtVIvMptofpV7PQKjTkc
- Daily Mirror, 27 Jul 2026, staggered rollout: https://www.dailymirror.lk/breaking-news/Legal-experts-flag-unique-compliance-landscape-in-staggered-PDPA-rollout/108-346685
- Neelakandan, Data Protection in Transition: https://neelakandan.lk/insights/data-protection-in-transition-understanding-sri-lankas-new-legal-framework
- readme.lk on Amendment Act No. 22 of 2025: https://readme.lk/digital-policy-watch/personal-data-protection-amendment-act-no-22-of-2025/
- GovPay: https://en.wikipedia.org/wiki/GovPay ; https://readme.lk/icta-govpay-launch/
- SL-UDI: https://www.icta.lk/projects/digitalizing-government/sludi ; https://www.biometricupdate.com/202604/sri-lanka-defines-trust-boundaries-ahead-of-digital-id-rollout ; https://www.biometricupdate.com/202608/sri-lanka-digital-id-rollout-advances-as-procurement-nears-completion
- National Data Exchange: https://newsfirst.lk/2026/05/20/sri-lanka-moves-to-streamline-data-sharing-across-government-institutions ; https://www.biometricupdate.com/202506/sri-lankas-icta-sets-the-stage-for-a-seamless-national-data-exchange
- Lanka Gate / LGII: https://www.icta.lk/icta-assets/uploads/2023/05/Connected-Government-for-Sri-Lanka_V-1.0.pdf ; https://icta.lk/projects/digital-government/lanka-government-network-lgn
- GovCloud 3.0 RFI: https://www.worldbank.org/en/events/2026/05/08/sri-lanka-rfi-sovereign-hyperscaler-and-ai-cloud-platform

## Open questions for a lawyer

1. Does a user-authorised agent logging into a portal have "lawful authority" under CCA s. 3 without agency consent?
2. Is Google's standard Cloud Data Processing Addendum enough as an "agreement" under the final transfer directive (does it confer enforceable rights on Sri Lankan data subjects)?
3. Does GOVAI's processing fall into a DPA "risk of harm" category that makes a DPO mandatory from 1 Jan 2027?
4. Exact IP Act section excluding official texts from copyright, and whether portal databases are protected.

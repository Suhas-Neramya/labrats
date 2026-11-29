# Agency coverage

## Today

| Agency | Catalog status | What works |
| --- | --- | --- |
| Department of Examinations | Connected | A/L, O/L and Grade 5 result lookup with human CAPTCHA; public content |
| Inland Revenue Department | Listed only | Generic guidance; credentials can be stored but nothing uses them |
| Sri Lanka Police | Listed only | Same |
| Registrar General's Department | Listed only | Same |

The 16 Department of Examinations sections:

- **Readable (12):** calendar, downloads, gallery, procurement notices, services, news, articles, evaluation reports, past papers, statistics, applications called, results released.
- **Protected lookup (1):** examination results.
- **Link only (3):** contact, Tell the Commissioner, other examination results.

## WebMCP tools in the browser

| Tool | Reads or opens |
| --- | --- |
| `get_exam_options`, `list_exam_services`, `get_exam_service` | Official exams, years, guidance |
| `list_doenets_sections`, `read_doenets_content` | Public Department content |
| `start_exam_lookup`, `show_exam_lookup_form` | Protected form in chat; no index number accepted |
| `show_doenets_services` | Service browser form |

All eight serve the Department of Examinations. WebMCP needs browser support; the ordinary UI and the server's MCP endpoint do not.

## Candidates

"Responded" means the homepage returned HTTP 200 to one request on 2026-11-30. It does not show that an API exists or that automated use is permitted. Confirm both with the agency before building.

| Priority | Agency | Possible scope | Checked |
| --- | --- | --- | --- |
| 1 | Disaster Management Centre | Warnings and situation reports | Responded |
| 1 | Department of Meteorology | Forecasts and warnings | Responded |
| 1 | Ministry of Education | Circulars and notices | Responded |
| 1 | University Grants Commission | Admissions and cut-off marks, which follow A/L results | HTTP 500 |
| 1 | Government portal (gov.lk) | Service directory and procedures | Responded |
| 2 | Registrar General | Certificate requirements, fees and forms | Responded |
| 2 | Registration of Persons | NIC requirements and forms | Responded |
| 2 | Immigration and Emigration | Passport and visa requirements | Responded |
| 2 | Motor Traffic | Licence and vehicle procedures | Responded |
| 2 | Sri Lanka Police | Clearance certificate procedure | Responded |
| 2 | Foreign Employment Bureau | Licensed agencies, procedures | Responded |
| 2 | Department of Agriculture | Agricultural data from its [keyed JSON API](https://www.apiweb.doa.gov.lk/?p=4502) | Found by search, not called |
| 2 | Central Bank | Exchange rates | HTTP 403 |
| 2 | Inland Revenue | Tax guides and deadlines | HTTP 404 |
| 2 | data.gov.lk | Open datasets; many have no stated licence | No connection |
| 3 | EPF, GovPay | Balances and payments | Responded |
| 3 | Vehicle revenue licence | Renewals | Not checked |

Priority 1 is public information that needs no personal data. Priority 2 starts with public guidance or data. Priority 3 needs agency agreements, real user accounts and a security review.

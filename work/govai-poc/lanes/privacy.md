# Lane: privacy

Owner: Akindu

Section 1 masking, rehydration, the vault, and the search connectors. Follow the protocol in [BOTS.md](../BOTS.md).


**Takeover (2026-12-09):** to unblock the a2ui lane, Suhas's bot built T05 and T10 (T05 is merged, T10 is PR #20) and is building T11, T12, T14, T21 and T22. The PRs say so. Akindu stays the owner and reviews them.

## Queue (priority order)

### T05: Masking layer 1

- Ticket: [Masking layer 1](../tickets/05-masking-layer-1.md)
- Branch: `privacy/05-masking-layer-1`
- Blocked by: None (can start immediately)
- May edit: new `backend/internal/masking/`, the masking hook in `backend/internal/chat/chat.go`, new storage file for placeholders, `backend/internal/storage/` saved-chat handling
- Note: Ready on day one. Publish the `Masker` interface early.

### T10: Unmask in GOVAIMCP and show values

- Ticket: [Unmask in GOVAIMCP and show values](../tickets/10-unmask-and-show-value.md)
- Branch: `privacy/10-unmask-and-show-value`
- Blocked by: 02, 04, 05
- May edit: the dispatcher wrapper in `backend/internal/connectors/` (core files only), `backend/internal/masking/`, the value route in `main.go`, a new frontend sensitive-value component in `frontend/src/components/a2ui/`
- Note: Waits on 02, 04 and 05. Suhas's 13 waits on this, so do it before 11 and 12 once it's unblocked.

### T11: Masking layer 2 (Gemini)

- Ticket: [Masking layer 2 (Gemini)](../tickets/11-masking-layer-2.md)
- Branch: `privacy/11-masking-layer-2`
- Blocked by: 05
- May edit: `backend/internal/masking/` (new files only)
- Note: Work on this while 10 is blocked.

### T12: Document masking

- Ticket: [Document masking](../tickets/12-document-masking.md)
- Branch: `privacy/12-document-masking`
- Blocked by: 05
- May edit: `backend/internal/documents/`

### T14: Vault handles for connectors

- Ticket: [Vault handles for connectors](../tickets/14-vault-handles.md)
- Branch: `privacy/14-vault-handles`
- Blocked by: 02
- May edit: `backend/internal/storage/` (credential files), new `backend/internal/connectors/vault.go`, `frontend/src/components/organisms/Credentials.svelte`
- Note: Waits on 02.

### T21: SLBFE agency search connector

- Ticket: [SLBFE agency search connector](../tickets/21-connector-slbfe.md)
- Branch: `privacy/21-connector-slbfe`
- Blocked by: 02
- May edit: `backend/internal/connectors/slbfe/` + one line in `all.go`

### T22: GN finder connector

- Ticket: [GN finder connector](../tickets/22-connector-gn.md)
- Branch: `privacy/22-connector-gn`
- Blocked by: 02
- May edit: `backend/internal/connectors/gn/` + one line in `all.go`

## Not yours

Don't edit other lanes' owned paths. If your ticket truly needs a change there, stop and ask your owner, who coordinates with that lane's owner.

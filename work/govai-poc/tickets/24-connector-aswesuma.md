# 24: Aswesuma status connector

Owner: Suhas

**What to build:** Users check their Aswesuma status with a household number and NIC over direct HTTP, and get the update and appeal steps.

**Blocked by:** 02

**Status:** done

- [x] Fixture test (hand-written fixtures; the portal markup is not yet recorded)
- [x] The NIC reaches the connector only through unmasking

Spec: [spec.md](../spec.md)
- [x] Registered in `connectors.All`; the registry unmasks the NIC and reference and supplies the owner from the placeholder (`Connected` stays false until real portal markup is recorded from a Sri Lankan network)

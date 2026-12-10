# 02: Connector contract, registry, and DoENETS as the reference connector

Owner: Ashen

**What to build:** GOVAIMCP (renamed from the exam-only server) builds its tools from a registry of connectors that follow Contract 1 in the spec. DoENETS moves onto it as the reference connector, with tools named `doenets_*`. `discover_government_services` and `plan_service_task` read real metadata from the registry, and list unconnected inventory services as guidance plus an official link. A short how-to explains adding a connector.

**Blocked by:** 01

**Status:** done

- [x] An MCP client sees `doenets_*` tools plus the 4 core tools
- [x] Discovery filters by need and category, and returns connected and guidance-only services
- [x] Every existing exam behaviour still passes its tests
- [x] The add-a-connector how-to exists and DoENETS follows it

Spec: [spec.md](../spec.md)

# custom_registry

Named settings per environment. The gateway reads three entries: `gateway`, `urac` and `oauth`. All other entries belong to services and are passed on to them untouched.

- **Database:** provision. **Schema:** [custom_registry.schema.json](custom_registry.schema.json).
- **Read by the gateway** at each registry load: `find({$or: [{created: <ENV>, plugged: true}, {plugged: true, shared: true}]})`. An entry is kept when `created` is the environment or `sharedEnvs[<ENV>]` is `true`. The result is keyed `custom[name]` (Node.js modules/registry/mongo.js:48-57, 178).
- **Written by** the console (model/mongo/customRegistry.js).
- **Indexes:** none that the gateway relies on.

## Fields of every entry

| Path | Type | Required | Values | Meaning |
|---|---|---|---|---|
| `_id` | ObjectId | yes | | |
| `name` | string | yes | | Entry name. |
| `created` | string | yes | uppercase env code | Owning environment. |
| `plugged` | boolean | | | Only plugged entries are loaded. |
| `shared` | boolean | | | |
| `sharedEnvs.<ENV>` | boolean | | | |
| `value` | object (or string for other entries) | yes | | The settings. |
| `author`, `locked`, `settings` | | | | Not used by the gateway. |
| `createdBy`, `modifiedBy` | object | | `credential`, `requestId`, `at` | Who created and who last changed the record, written by the service that writes it. Not used by the gateway; any value is accepted. |

## `gateway`: `value`

Every block is optional.

| Path | Type | Required in its block | Values / default | Meaning |
|---|---|---|---|---|
| `traffic.model` | string | yes | `memory` \| `mongo` | Throttling store. |
| `traffic.ip2ban` | string[] | | exact IPs | Refused with 403 `banned`. |
| `traffic.throttling.<service>` | object or array | | | Per-service strategy, overriding the environment's. An array lists several entries shaped like the object: for a call, the first entry with the call's strategy key and no `apis`, or `apis` that include the API, gives the strategy; with none, the environment's applies. Each strategy counts on its own (see gateway-stores `throttling_monitor`). |
| `traffic.throttling.<service>.publicAPIStrategy`, `privateAPIStrategy` | string | | strategy name | |
| `traffic.throttling.<service>.apis` | string[] | | relative API paths | Limits the override to these APIs. |
| `idempotency.model` | string | yes | `memory` \| `mongo` | Idempotency store. |
| `idempotency.enforce` | boolean | | default `false` | `Idempotency-Key` required for every enabled API. |
| `idempotency.services.<service>.enabled` | boolean | yes | | |
| `idempotency.services.<service>.enforce` | boolean | | | Overrides the global `enforce` (428 when the key is missing). |
| `idempotency.services.<service>.ttl` | integer (ms) | | default 60000 | Lock and replay lifetime. |
| `idempotency.services.<service>.apis` | string[] | | `"METHOD /path/:param"`; all APIs when absent | |
| `cache.model` | string | yes | `memory` \| `mongo`; invalidation needs `mongo` | Response cache store. |
| `cache.defaultTTL` | integer (ms) | | default 300000 | |
| `cache.services.<service>.enabled` | boolean | yes | | |
| `cache.services.<service>.apis.<"GET /path">` | object | | | A cached API. |
| `….enabled` | boolean | yes | | |
| `….scope` | string | | `tenant` \| `tenant_user`; default `tenant` for public APIs, `tenant_user` for private | Cache key scope. |
| `….ttl` | integer (ms) | | default `defaultTTL` | |
| `events.enabled` | boolean | yes | | Turns call events on ([call_events.md](call_events.md)). Off, nothing changes. |
| `events.sink` | string | when enabled | `mongo` \| `log` | Where events are written. `log` is for debugging: it writes at info level. |
| `events.mongo.db`, `events.mongo.collection` | string | with `mongo` | a core database of the environment | The time-series collection. |
| `events.mongo.retentionDays` | integer | | default 30; a positive number | The retention for call events: the gateway creates the collection with `expireAfterSeconds` set to it. A collection that already exists keeps its own retention (changing it needs `collMod`); one with none is reported once in the gateway log. |
| `events.queueSize` | integer | | default 10000 | Events waiting to be written; when full, events are dropped and counted. Read when the first event is queued. |
| `events.ip` | string | | `full` \| `truncate` \| `none`; default `full` | The `ip` of an event. `truncate`: an IPv4 address keeps its first 24 bits (`203.0.113.77` → `203.0.113.0`), an IPv6 address its first 48 bits in RFC 5952 form (`2001:db8:1:2::5` → `2001:db8:1::`), an IPv4-mapped IPv6 address is written as truncated IPv4, and a value that is not an IP address is left out. `none`: no `ip`. Any other value is read as `full` and reported once at error; the schema accepts any value, so call events stay on. |
| `events.subjects` | array of strings | | `agent` \| `user` \| `tenant`; default every subject | The subject types recorded, as the policy check's `subject.type`. A call by another type writes no event. Together with `services`, both must match. A call refused before a user is known (an unknown key, for one) is of type `tenant`, so `["agent"]` records none of them. Missing, `null` or `[]`: every subject. An unknown value is ignored and reported once at error; a list with no known type, or a value that is not a list, records no events (recording people is the unsafe direction) and is reported once at error. The schema accepts any value. |
| `events.services.<service>.enabled` | boolean | yes | | With `services`, only the services enabled emit; without it, every service does. |
| `lastSeen.active` | boolean | yes | | Reports user activity to urac. |
| `lastSeen.include.<service>.apis.<path>` | string[] | yes | HTTP methods; the path is relative, `"*"` matches all | APIs that count as activity. |
| `lastSeen.serviceName`, `serviceVersion`, `api` | string | | default `urac`, `"3"`, `/user/last/seen` | Where activity is reported. |
| `lastSeen.network` | string | | | Sent with the report; also the key of the network package override. |
| `lastSeen.targets[]` | object | | | Extra report targets. |
| `lastSeen.targets[].serviceName`, `api` | string | yes | | |
| `lastSeen.targets[].serviceVersion`, `method` | string | | method default `POST` | |
| `membership.active` | boolean | yes | | |
| `membership.<MAIN PRODUCT>` | string[] | | product codes | Products whose users' membership is that of the main product. |
| `mcp.enabled` | boolean | yes | | Turns `/soajs/mcp` on. |
| `mcp.ttl`, `errorTtl`, `timeout`, `maxTools` | integer | | 300000, 30000, 10000, 300 | |
| `mcp.products` | string[] | | product codes | Products whose keys may use `/soajs/mcp`; absent: every product. `[]` or another value: none. |
| `mcp.auth.scheme` | string | | `http` \| `https` | Scheme of the addresses the gateway gives out. |
| `mcp.auth.default`, `byProduct.<product>`, `byHost.<host>` | object | | | Authorization-server endpoints. |
| `policyCheck` | object | | | The external policy check (OpenID AuthZEN access evaluation) before the marked APIs: `enabled`, `url`, `secretHeader`, `timeoutMs` (800), `onError` (`deny` \| `allow`), `maxBodyBytes` (1048576), `subjects` (the subject types to ask for: `agent`, `user`, `tenant`; missing or empty: every subject; unknown types ignored, a list with none known counts as empty and is reported once at error), `services.<service>` with `apis` (`"METHOD /route"`), `onError`, `subjects` (replaces the global one) and `redact`. The gateway reads each field as soajs.controller mw/policyCheck does; the schema checks only that it is an object, so a `subjects` of any shape never leaves the policy check out. The secret comes from `SOAJS_GATEWAY_POLICY_SECRET` or the file in `SOAJS_GATEWAY_POLICY_SECRET_FILE`, never from the registry. The question's `context` carries `idempotencyKey` and `idempotencyTtlMs` (the service's `idempotency` ttl) when the `idempotency` step, after the check, handles the call, else `null` (see soajs.controller docs/middleware/policyCheck.md). |
| `….authorization_endpoint`, `token_endpoint` | string | yes | | |
| `….registration_endpoint` | string | | | |
| `maintenanceMode.on` | boolean | yes | | Answers every request with the status below. |
| `maintenanceMode.status`, `message`, `retryAfter` | integer, string, integer | | 503, `Maintenance mode is on, come back soon` | |
| `gotoService.renewReqMonitorOff` | boolean | | | Turns off the request-timeout renewal. |
| `gotoService.monitor.blacklist`, `whitelist` | string[] | | service names; whitelist wins | Requests reported to soamonitor. |
| `gotoService.monitor.req_info`, `req_header`, `req_query`, `req_body`, `req_response` | boolean | | | What a record adds. With `monitor` set, every request to a monitored service sends a record (service, version, route, method, `status` the client got, `ip` the client IP as the gateway resolves it, `time.req_start` and `time.res_end`; without `req_header`, `headers` holds only `soajsinjectobj`, from which soamonitor reads the tenant, application and user); `req_response` only adds the answer and `time.res_start`. Until 4.4.42 a record was sent only with `req_response`, so environments with `monitor` set and `req_response` off start sending records. |
| `gotoService.monitor.buffer.time`, `limit` | integer | | ms, count | Batch reports. |
| `mt.whitelist.ips` | array | yes | CIDR blocks or addresses, entries read as the Node.js gateway reads them (netmask): IPv4 blocks with a prefix or a dotted mask, IPv4 parts in decimal, octal or hexadecimal, IPv6 blocks; an entry of the client address's other family never matches | IP whitelist. |
| `mt.whitelist.acl`, `oauth` | boolean | | | Skip the ACL or oauth check for whitelisted IPs. |
| `oauth.deviceIdCheck` | boolean | | default on; `false` turns it off | Token `deviceId` check. |

## `urac`: `value`

| Path | Type | Required | Meaning |
|---|---|---|---|
| `masterDB` | string | **yes** | The core DB holding users and groups: `coreDB[masterDB]`. It must be a `tenantSpecific:false` database of the environment. |
| `tenantAccessResolvers.<name>` | object | | Cross-tenant access resolver: `service`, `api` (required), `version`, `method` (default `post`), `timeout` (default 2000 ms). |
| `autoRoaming.<tenant id>.<home tenant id>.groups` | string[] | | Groups given to a roaming user. |

Refused: `masterCode` and `dbCodes`, which belong to the per-tenant urac database (see [urac](urac.md)).

## `oauth`: `value`

| Path | Type | Meaning |
|---|---|---|
| `roaming.services.<service>.whitelistips` | string[] | IPs allowed to use `soajsroaming`. |

Other settings, such as `pinWrapper` and `pinWhitelist` (PIN login, removed), are accepted and not used.

How an entry that does not match is read, feature by feature: [imperfect-data.md](imperfect-data.md).

## Not part of this spec

- An entry without the `value` wrapper.
- `lastSeen` without `include`, which Node.js applies to every request (lastSeen/index.js:61-63).
- `include` API keys given as full paths `/service/api` (lastSeen/index.js:84-87).

## Example

```json
{
  "_id": {"$oid": "<id>"},
  "name": "gateway",
  "created": "DEV",
  "plugged": true,
  "shared": false,
  "sharedEnvs": {},
  "value": {
    "traffic": {"model": "mongo", "ip2ban": [], "throttling": {"orders": {"publicAPIStrategy": "strict", "apis": ["/checkout"]}}},
    "idempotency": {"model": "mongo", "services": {"orders": {"enabled": true, "ttl": 86400000, "apis": ["POST /checkout"]}}},
    "lastSeen": {"active": true, "include": {"orders": {"apis": {"/checkout": ["post"]}}}},
    "mcp": {"enabled": true, "maxTools": 300, "auth": {"scheme": "https", "default": {"authorization_endpoint": "https://portal.example.com/authorize", "token_endpoint": "https://api.example.com/token"}}}
  }
}
```

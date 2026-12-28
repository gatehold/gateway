# marketplace

The catalog: one item per service, endpoint, daemon, resource, static or custom item, with its versions. The gateway reads `service`, `endpoint` and `mdaemon` items.

- **Database:** provision. **Schema:** [marketplace.schema.json](marketplace.schema.json).
- **Read by the gateway** at each registry load: `find({$or: [{type: "service"}, {type: "endpoint"}]})` and `find({type: "mdaemon"})` (Node.js modules/registry/mongo.js:189, 200). The item named `controller`, and the gateway's own name, are skipped (modules/registry/index.js:184).
- **Written by:**
  - the marketplace service: catalog upsert by `{name, type}`, branch and version updates (soajs.marketplace model/mongo/marketplace.js). The repositories service syncs catalogs from git through it.
  - the gateway, on `POST /register` with `mw` and at its own startup (modules/registry/mongo.js:305-368).
- **Indexes:** none that the gateway relies on.

## Fields of a `service` item

| Path | Type | Required | Values / default | Meaning |
|---|---|---|---|---|
| `_id` | ObjectId | yes | | |
| `name` | string | yes | | Service name, the first segment of the URL. |
| `type` | string | yes | `service` | |
| `description` | string | | | Not used by the gateway. |
| `configuration.group` | string | | `service` | |
| `configuration.port` | integer | yes | | Service port. Unique per type. |
| `configuration.requestTimeout` | integer (s) | | `30` | Time before a request is timed out. |
| `configuration.requestTimeoutRenewal` | integer | | `0` | Times the timeout is renewed. |
| `configuration.subType` | string | | | Not used by the gateway. |
| `versions[]` | object | yes, at least one | | |
| `versions[].version` | string | yes | integer string, e.g. `"1"` | |
| `versions[].extKeyRequired` | boolean | | `false` | A key is required; runs the multi-tenant checks. |
| `versions[].oauth` | boolean | | `false` | Private APIs need a token. |
| `versions[].urac` | boolean | | `false` | Injects the user. |
| `versions[].urac_Profile`, `urac_ACL`, `urac_Config`, `urac_GroupConfig` | boolean | | `false` | Injects these parts of the user. |
| `versions[].tenant_Profile` | boolean | | `false` | Injects the tenant profile. |
| `versions[].provision_ACL` | boolean | | `false` | Injects the package ACL. |
| `versions[].interConnect` | array \| null | | missing or `null`: no peers | Peers the service calls directly. |
| `versions[].interConnect[].name` | string | yes | | Peer service. |
| `versions[].interConnect[].version` | string | | integer string; absent means the peer's latest | |
| `versions[].maintenance.readiness` | string | yes | e.g. `/heartbeat` | Health-check path. |
| `versions[].maintenance.port.type` | string | yes | `maintenance` (service port + maintenanceInc) \| `inherit` (service port) | |
| `versions[].maintenance.commands[]` | object | | `label`, `path`, `icon` | Not used by the gateway. |
| `versions[].apis[]` | object | | | The service's APIs. |
| `versions[].apis[].v` | string | yes | | API path, `:param` segments allowed. |
| `versions[].apis[].m` | string | yes | `get`, `post`, `put`, `delete`, `patch`, `head`, `options` | Method. |
| `versions[].apis[].l` | string | yes | | Label. |
| `versions[].apis[].group`, `groupMain` | string, boolean | | | |
| `versions[].soa`, `lastSync`, `branches`, `tags`, `documentation`, `swagger`, `profile`, `customByEnv` | | | | Not used by the gateway. Node.js reads `customByEnv` but never applies it (modules/registry/index.js:202-214). |
| `src` | object | | | Not used by the gateway, except `src.provider` `apibuilder`: the item's `type`, `configuration.subType` and `src` are then in its registry entry (modules/registry/index.js:193-197), `src` without its secret headers. For an endpoint, see below. |
| `metadata`, `settings`, `ui`, `deploy` | | | | Not used by the gateway. |
| `createdBy`, `modifiedBy` | object | | `credential`, `requestId`, `at` | Who created and who last changed the record, written by the service that writes it. Not used by the gateway; any value is accepted. |

## Fields of an `endpoint` item

An endpoint is an API outside the cluster: the gateway forwards its calls to the item's URL rather than to a host it discovers. Its fields are those of a `service` item, `type` `endpoint`, except that `configuration.port` is optional and `versions[].maintenance` is optional and not used (a version may have none), and:

| Path | Type | Required | Values / default | Meaning |
|---|---|---|---|---|
| `configuration.port` | integer | | | Not used to call the endpoint, but without it (or 0) the endpoint has no route (130), as in Node.js (mw/gotoService/lib/extractBuildParameters.js:45). |
| `src.provider` | string | yes | `apibuilder` | Any other value: the item is read as a service, which needs hosts. |
| `src.url` | string | yes | `http://` or `https://` URL | Where the calls go: the URL followed by the path and query after `/<name>` (`https://api.example.com/base` + `/orders?x=1`). |
| `src.urls[]` | object | | `version`, `url` | The URL of one version, in place of `src.url`. The last entry of a version wins. |
| `src.secretHeader` | object | | `name`, `value` | Gatehold addition, not in Node.js: a header the gateway adds to each call it forwards, e.g. an API key. It replaces a header of the same name the caller sent. Never logged, never in call events, monitor records or the registry dump. `name` is a header token, not `Host`, `Content-Length`, `Transfer-Encoding`, `Connection`, `Keep-Alive`, `Proxy-Connection`, `Upgrade`, `TE`, `Trailer` or `soajsinjectobj`; `value` is not empty and has no line break. |
| `src.urls[].secretHeader` | object | | `name`, `value` | The secret header of that version, in place of `src.secretHeader`. |

A version is chosen as for a service, except that a call with none goes to the latest of the environment's `endpoints.deployed.<name>` ([environment](environment.md)), else to the item's latest version (extractBuildParameters.js:74-89).

A key's `config.<env>.<name>.url`, or its `config.<env>.<name>.urls[]` entry of the version, takes the place of the item's URL (mw/gotoService/lib/preRedirect.js:138-147). The item's secret header is **not** sent to a URL the key's config gives: whoever can write a key's config could otherwise have the secret sent to a host of their choosing.

Before it connects, after DNS, the gateway refuses an endpoint whose host is or resolves to a loopback, unspecified (`0.0.0.0/8`, `::`) or link-local address (`169.254.0.0/16`, `fe80::/10`, the cloud metadata service among them), or `fd00:ec2::254`, also IPv4-mapped or NAT64: the call answers 133, as a service without a healthy host, and the refusal is logged at error with the address, never the URL. Private ranges are allowed. Differences from Node.js: [differences.md](../differences.md).

An `src` that does not match (a URL that is not http or https, a reserved header name) is left out on its own: the item is then read as a service, and has no route without hosts.

## Fields of an `mdaemon` item

| Path | Type | Required | Meaning |
|---|---|---|---|
| `configuration.group`, `port` | string, integer | yes | |
| `versions[].version` | string | yes | Integer string. |
| `versions[].maintenance.readiness`, `port.type` | string | yes | As for services. |
| `versions[].jobs` | object | | Not used by the gateway. |

Other item types (`static`, `resource`, `custom`, `daemon`, `config`) are not read by the gateway, and the schema only checks `_id`, `name`, `type`, `configuration` and `versions`.

How a service that does not match is read, piece by piece (an unreadable latest version skips the service): [imperfect-data.md](imperfect-data.md).

## Not part of this spec

- Root-level `version`, `extKeyRequired` and `oauth` (modules/registry/index.js:224-234).
- `versions` as an object.
- Dotted versions such as `"1.0"`.
- `interConnect: null`. No interConnect is an empty array.
- A service's or mdaemon's version without `maintenance` (an endpoint's may have none).
- Daemon `configuration.maintenance` (the old place).
- `apis` entries without `m`.

## Example

```json
{
  "_id": {"$oid": "<id>"},
  "type": "service",
  "name": "orders",
  "description": "Orders",
  "configuration": {"group": "Commerce", "port": 4100, "requestTimeout": 30, "requestTimeoutRenewal": 5, "subType": "soajs"},
  "src": {"provider": "github", "owner": "<owner>", "repo": "<repo>"},
  "versions": [{
    "version": "1",
    "extKeyRequired": true, "oauth": true,
    "urac": true, "urac_Profile": false, "urac_ACL": false, "urac_Config": false, "urac_GroupConfig": false,
    "tenant_Profile": false, "provision_ACL": false,
    "interConnect": [{"name": "payments", "version": "1"}],
    "maintenance": {"readiness": "/heartbeat", "port": {"type": "maintenance"}, "commands": []},
    "apis": [{"l": "Checkout", "v": "/checkout", "m": "post", "group": "Orders"}]
  }]
}
```

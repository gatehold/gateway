# Differences from the Node.js gateway

The Go gateway answers as soajs.controller 4.3.30 does, and the [conformance harness](../test/conformance/README.md) checks it. This page lists where it deliberately does not, each one reviewed in the pull request given.

## Not ported

| | |
|---|---|
| oauth type 0 (JWT access tokens) | #10 |
| `/proxy/redirect`, the old name of `/soajs/proxy`; `/proxySocket/*` on the maintenance port | #7, #17 |
| `/register` by GET, and `?name=` on `/getRegistry` (`?serviceName=`) | #16 |
| Older data shapes: flat `apis`/`apisRegExp`, ACLs without a version, `access` as a list of groups (157, 160), `dbs.clusters`, `custom` inside the environment, the old deployer, hosts without `version`, per-tenant urac databases (`masterDB` only), `maintenance.port.value` | #5-#8, #11, #20 |

Go reads only the latest data schema ([data-schema](data-schema/README.md)). A document that does not match it is read as Node.js reads it where Node.js gives the value a meaning; otherwise the smallest broken piece is left out, toward refusal, and old shapes are left out, never converted ([imperfect-data](data-schema/imperfect-data.md)). Node.js reads whatever is there.

## Registry and maintenance port

- **Version:** the maintenance answers and MCP's `serverInfo.version` give the Go gateway's own version.
- **Pool options:** registry dumps never include `maxPoolSize`, `wtimeoutMS`, `slaveOk`, `auto_reconnect` or `extraParam`.
- **Throttling model:** throttling does not record its model on the registry, so `/getRegistry` does not show it.
- **`/register` with `mw`:** a field the registration did not give is not written to the marketplace (Node.js writes `null`).
- **`/register` timeouts:** a new service without `requestTimeout`/`requestTimeoutRenewal` gets 0.
- **Invalid input:** an unparsable maintenance URL or `/register` body is answered: false, or the heartbeat.
- **mdaemon `/getRegistry`:** `?type=mdaemon` answers the daemon.
- **Key order:** JSON key order in registry dumps can differ.
- **`/schemaProblems`:** Go only. Lists the problems found in the data the gateway read ([imperfect-data](data-schema/imperfect-data.md#schemaproblems)); Node.js answers it as an unknown path, the heartbeat.
- **CORS origin that is not a string:** Go sends no `Access-Control-Allow-Origin`; Node.js sends the value as it is, which browsers refuse ([imperfect-data](data-schema/imperfect-data.md)).

## Awareness

- **HA account:** a `container.kubernetes` deployer without an infra `id` uses the gateway pod's own ServiceAccount (client-go in-cluster config: the API from `KUBERNETES_SERVICE_HOST`, the pod's token file, re-read as the kubelet rotates it, and the cluster CA, verified). Node.js needs an infra account with a token. The ServiceAccount needs `get` and `list` on Services in the namespace.
- **HA namespace:** a deployer without a namespace gives no host; Node.js gives the host name without a namespace. (Go reads only the current deployer shape; see Not ported.)
- **Stopping `controllers` document:** written with `daemons: {}`; Node.js leaves `daemons` out.

## Proxy and interConnect

- **Request timeout renewals:** each renewal counts once.
- **interConnect:** when awareness has no gateway host, the awareness block and the interConnect peers are left out.

## Endpoint items

Endpoint items (`type: "endpoint"`, `src.provider: "apibuilder"`) are forwarded to their URL as Node.js forwards them ([marketplace](data-schema/marketplace.md)), with these differences:

- **Host:** the call carries the upstream's own `Host`, not the one the caller sent (Node.js sends the caller's, which an API behind virtual hosting refuses).
- **Request timeout renewals:** a slow endpoint call is renewed up to `requestTimeoutRenewal` times without a health check, then answers 134. Node.js checks `http://<url>:<port + maintenanceInc>/heartbeat`, an invalid URI for an endpoint, so its renewal check fails (133).
- **Address guard:** an endpoint whose host is or resolves to a loopback, unspecified or link-local address, or the cloud metadata service, answers 133 and is logged at error. Node.js calls any address.
- **Secret header:** `src.secretHeader` (and per version `src.urls[].secretHeader`) is a Gatehold addition: the gateway adds it to each forwarded call, except to a URL a key's config gives. Node.js has no such field.
- **Scheme:** a URL that is not `http` or `https` answers 133. A proxy from the environment (`HTTP_PROXY`) is not used for endpoints.

## urac

- **Resolver timeout:** the access resolver call has a total timeout.
- **Membership ties:** a tie between two main products is broken by name.
- **User ACL version:** a requested version absent from the user's ACL answers 154.

## Gateway routes

- **`/soajs/acl`:** the same content as Node.js, with object keys and the finalACL route lists sorted; Node.js keeps the stored order.
- **`/soajs/mcp`:**
  - a tool call that fails on the network returns Go's error text;
  - an `operationId` that is not a string is not used in the tool name.

## Call events

- **`keyRef`** (temporary): Go writes the extKey's `ref` in call events ([call_events](data-schema/call_events.md)); soajs.controller writes it from its next release, and this line goes then. The conformance harness leaves the field out of the comparison until then ([temporary exceptions](../test/conformance/README.md#temporary-exceptions)).

## Idempotency and cache

- **Mongo idempotency lock:** taken in one atomic operation, so two requests cannot both lock a key.
- **Client gone mid-answer:** the service's full answer is still recorded for idempotency, and stored in the cache.
- **Replay:** a recorded or cached answer is replayed without its hop-by-hop headers.
- **Cache API match:** when several `:param` entries match a path, the first in sorted order wins. An exact entry always wins.

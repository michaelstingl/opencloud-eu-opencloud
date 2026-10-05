# Webhooks

The `webhooks` service sends successful new file uploads from one configured Project Space to one HTTPS endpoint. This is an experimental service for instance administrators; its configuration and payload are not a stable public API. Run exactly one sender instance.

## Configuration

The service is disabled by default. Add `webhooks` to `OC_ADD_RUN_SERVICES` or run `opencloud webhooks server` separately.

The following settings in `webhooks.yaml` are required and have no default:

| YAML Setting | Environment Variable | Description |
|---|---|---|
| `endpoint` | `WEBHOOKS_ENDPOINT` | Absolute HTTPS URL. URL user information and fragments are rejected. |
| `space_id` | `WEBHOOKS_SPACE_ID` | ID of an existing Project Space, including its storage provider: `provider-id$space-id`. |
| `token` | `WEBHOOKS_TOKEN` | Bearer token expected by the receiver; printable ASCII without whitespace. |

Drain pending deliveries before stopping the sender and changing the endpoint, token or Space. Changing configuration while events are pending is outside the supported procedure.

## Selecting Events

The service selects successful new uploads (`UploadReady` with `Failed=false` and `IsVersion=false`) in the configured Space. Other event types, failed uploads, file versions, other Spaces and the reserved root `.space` directory and its descendants are acknowledged without HTTP delivery.

## Receiving Events

Each request uses `POST` with these headers:

```http
Content-Type: application/json
Authorization: Bearer <WEBHOOKS_TOKEN>
```

Example payload:

```json
{
  "id": "original-event-id",
  "type": "file.uploaded",
  "space_id": "provider-id$space-id",
  "path": "./example.txt",
  "time": "2026-10-04T12:00:00Z"
}
```

The body contains only these fields and is identical on every retry. `id` is the original event ID. `time` is the original upload timestamp in UTC RFC 3339 format, including available fractional precision. `path` preserves the Space-relative path at event creation; it is not a stable file ID and can become stale after a move.

The receiver must return **204 No Content** after completing a short idempotent action. All other statuses, including 200, leave delivery pending. Connection errors, TLS failures and timeouts also remain pending. Requests have a ten-second timeout, redirects are not followed, and receiver certificate and hostname verification are always enabled, independently of broker TLS settings.

Deduplicate effects using the event ID and return 204 for an already completed ID. A lost response or failed broker acknowledgment can cause the same request to arrive again after the receiver has completed its action.

## Retrying and Restarting

The service uses the durable `webhooks` consumer on `main-queue`, with explicit acknowledgment, a 30-second acknowledgment wait and at most one pending message. The broker controls redelivery without a finite attempt limit.

First creation starts with new events. Restart resumes the existing consumer and its pending state. Shutdown cancels an active request and leaves incomplete delivery unacknowledged.

One failed or malformed event can block later events. Missing IDs, unusable references/paths and invalid timestamps are logged and remain pending. This experiment provides no skip or replay command.

Delivery is limited by the actual JetStream retention, capacity and storage configuration. The proof of concept does not establish capture of every successful file operation or durability after host or storage loss.

## Diagnosing Delivery

Set `WEBHOOKS_LOG_LEVEL=info` to see delivery progress. Successful deliveries use `info`; non-204 responses use `warn` and include the HTTP status. Transport failures, invalid events and acknowledgment failures use `error`. The default level is `error`, which suppresses HTTP rejection warnings and success messages. Entries identify the event and stream sequence where available.

The readiness probe reports broker connectivity. Inspect the durable consumer's pending messages and sender logs for delivery progress.

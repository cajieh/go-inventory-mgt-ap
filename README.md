# Inventory Management API

This Go service uses Gin to serve JSON and GORM to store inventory items in PostgreSQL.

## Run locally

You need Go 1.23.2 or later, PostgreSQL, and `curl`. Run the commands from the project root, where `go.mod` is located.

### 1. Install and start the PostgreSQL server

Choose the commands for your operating system. If PostgreSQL is already running, skip to the readiness check below.

**macOS with [Homebrew](https://brew.sh/)**

```sh
brew install postgresql@19
brew services start postgresql@19
export PATH="$(brew --prefix postgresql@19)/bin:$PATH"
```

If you already use another Homebrew version, substitute its formula name in the commands above. The `PATH` setting applies to the current terminal.

**Ubuntu or Debian with systemd**

```sh
sudo apt update
sudo apt install -y postgresql postgresql-client
sudo systemctl start postgresql
```

**Check that PostgreSQL is ready** on either platform.

```sh
pg_isready -h 127.0.0.1 -p 5432
```

Wait for `127.0.0.1:5432 - accepting connections` before continuing. If you see `no response`, check the service with `brew services list` on macOS or `sudo systemctl status postgresql` on Linux.

### 2. Create the database and verify the login

For a fresh installation, run the block for your platform once. If `inventory_db` already exists, skip creation and set `PGUSER` to a role that can create and migrate tables in it.

**macOS** — Homebrew normally creates a PostgreSQL role matching your macOS username.

```sh
export PGUSER="$(whoami)"
createdb -h 127.0.0.1 -p 5432 inventory_db
```

**Ubuntu or Debian** — Create a login role and make it the database owner. Enter a new password when prompted and use it again in step 3.

```sh
sudo -u postgres createuser --pwprompt inventory_app
sudo -u postgres createdb --owner=inventory_app inventory_db
export PGUSER=inventory_app
```

In the same terminal, verify the login over TCP using the local API's SSL setting.

```sh
PGSSLMODE=disable psql -h 127.0.0.1 -p 5432 -U "$PGUSER" -d inventory_db -c 'SELECT current_user, current_database();'
```

Confirm that the output shows your PostgreSQL role and `inventory_db`. If authentication fails, check the role and its PostgreSQL password before starting the API.

### 3. Configure the API

Download the dependencies and copy the configuration template. The copy command leaves any existing `.env` in place.

```sh
go mod download
cp -n .env.example .env
```

In `.env`, set `DB_USER` to the `current_user` value from step 2. Set `DB_PASSWORD` to the role's password if required. For example, the Linux setup above uses these settings. Replace the password placeholder before starting the API.

```dotenv
DB_HOST=127.0.0.1
DB_PORT=5432
DB_NAME=inventory_db
DB_USER=inventory_app
DB_PASSWORD='YOUR_POSTGRES_PASSWORD'
DB_SSLMODE=disable
```

Leave `DB_PASSWORD` blank for passwordless local access. If `DATABASE_URL` is set, it overrides the settings above.

### 4. Start the API and verify the setup

```sh
go run main.go
```

The API migrates the `items` table and adds 20 sample items only if the table is empty. Leave it running and open a second terminal.

```sh
curl -i 'http://localhost:8080/api/v1/inventory?limit=1'
```

Expect `HTTP/1.1 200 OK` and a JSON array containing one item on a fresh database. Press Ctrl+C in the first terminal to stop the API. PostgreSQL continues running independently.

### Configuration reference

The application reads `.env` from the working directory at startup. You can also export the variables directly and omit the file. Exported values take precedence over file entries with the same name. Git ignores `.env`, so keep real credentials there and leave `.env.example` free of secrets.

| Variable | Default | Purpose |
| --- | --- | --- |
| `ENV` | `development` | Set to `production` to enforce Gin release mode and stricter SSL defaults. |
| `GIN_MODE` | `release` | Set to `debug` outside production to see Gin's route registrations and debug messages. |
| `PORT` | `8080` | HTTP server port |
| `DB_HOST`, `DB_PORT` | `localhost`, `5432` | PostgreSQL host and port |
| `DB_NAME` | `inventory_db` | Database name |
| `DB_USER`, `DB_PASSWORD` | PostgreSQL driver defaults | Set the login role if it differs from your local account. Supply `DB_USER` when setting a password. |
| `DB_SSLMODE` | `verify-full` in production, otherwise `disable` | PostgreSQL SSL mode |
| `DATABASE_URL` | Unset | Optional complete PostgreSQL connection string. When set, it overrides all `DB_*` settings, including SSL mode. |

Leave `DB_PASSWORD` blank to let PostgreSQL use its usual password sources, including `PGPASSWORD` and `.pgpass`. Enter database credentials as plain values. The application URL-encodes them when building a connection from `DB_*` variables. In `.env`, use single quotes around passwords containing characters such as `$` or `#`. Restart the server after changing settings.

The API has no authentication, so use it on a trusted network. The examples below use the default HTTP port.

## Swagger UI

Open [Swagger UI](http://localhost:8080/swagger/index.html) to explore the five endpoints, parameters, request bodies, and responses. Expand **GET /inventory**, select **Try it out**, set `limit` to 5, and select **Execute**. Requests run against the live API, so POST, PUT, and DELETE change the connected database.

The server includes the [Swagger 2.0 JSON specification](http://localhost:8080/swagger/doc.json) and the UI assets. Loading the documentation does not consume the API rate limit. Requests sent through **Try it out** do.

Swaggo generates `docs/docs.go` from annotations in `main.go` and the `inventory` package. The generated file ships with the project. After editing annotations, regenerate it from the project root and restart the server.

```sh
go generate .
go run main.go
```

## Endpoints

All five operations work at both `/inventory` and `/api/v1/inventory`. For individual items, append the UUID to either path. Both versions share the same cache and rate limit. Swagger UI uses `/api/v1`.

| Method | Path | Success | JSON response |
| --- | --- | --- | --- |
| GET | `/api/v1/inventory` | 200 OK | Array of items, or `[]` when empty |
| GET | `/api/v1/inventory/:id` | 200 OK | One item |
| POST | `/api/v1/inventory` | 201 Created | Created item with a generated UUID and `"status":"CREATED"` |
| PUT | `/api/v1/inventory/:id` | 200 OK | Updated item with the same UUID |
| DELETE | `/api/v1/inventory/:id` | 200 OK | `{"message":"Item deleted"}` |

POST and PUT require all three fields. The server trims whitespace from `name` and rejects blank names. Item names and name filters cannot contain null characters. Supply `stock` as a nonnegative integer and `price` as a number from 0 through 9999999999.99. PostgreSQL stores prices with two decimal places. PUT replaces all three values, including explicit zeroes.

## In-memory caching

The API caches successful item and list reads for 30 seconds. Each list query has its own entry, so filters, sort order, and pagination stay separate. Each process stores up to 128 entries in a Go map and skips entries larger than 256 KiB. Successful POST, PUT, and DELETE requests clear the local cache immediately. Changes made directly in PostgreSQL or through another process can take up to 30 seconds to appear.

Run the following request twice to see the `X-Cache` response header. A cold read returns `MISS`. A cached read returns `HIT` and skips the database query. Both count toward the rate limit.

```sh
curl -i 'http://localhost:8080/api/v1/inventory?limit=3'
```

## Rate limiting

Each client IP can send a burst of five requests across all endpoints. The server restores one request per second, up to five. A request that exceeds the limit returns `429 Too Many Requests` before reaching the inventory handler. Wait at least one second before retrying.

```http
HTTP/1.1 429 Too Many Requests
Retry-After: 1
Content-Type: application/json; charset=utf-8

{"code":429,"error":"Too many requests"}
```

After five idle seconds, try six quick requests to see the limit in action.

```sh
for i in 1 2 3 4 5 6; do
  curl -sS -o /dev/null -w '%{http_code}\n' 'http://localhost:8080/api/v1/inventory?limit=1'
done
```

The server uses the direct connection's IP address and ignores forwarding headers. Clients sharing an IP address or reverse proxy share a limit. Each server process tracks its own limits in memory and resets them on restart.

## Filtering and sorting

Use these optional query parameters on `GET /api/v1/inventory`. When both filters are present, items must match both. The API filters and sorts the results before applying pagination.

| Parameter | Behavior |
| --- | --- |
| `name` | Matches part of the item name, ignoring case. For example, `phone` matches both Smartphone and Headphones. |
| `min_stock` | Includes items with at least this many units in stock. Accepts nonnegative integers. |
| `sort_by` | Sorts by `name`, `stock`, `price`, or `id` (default). |
| `order` | Uses `asc` (default) for ascending or `desc` for descending. |

Items with equal sort values appear in ascending UUID order. If no items match, the API returns an empty array. Invalid stock thresholds, sort fields, and directions return `400 Bad Request`.

Find items whose names contain “phone” and have at least 10 units in stock, starting with the most expensive.

```sh
curl -i 'http://localhost:8080/api/v1/inventory?name=phone&min_stock=10&sort_by=price&order=desc'
```

Get the five items with the lowest stock.

```sh
curl -i 'http://localhost:8080/api/v1/inventory?sort_by=stock&order=asc&limit=5'
```

## Pagination

Use `limit` to set the maximum number of items and `offset` to skip items from the start. Both parameters are optional. Without a limit, the server returns all remaining items. The default offset is zero.

Request the first five items, then the next five.

```sh
curl -i 'http://localhost:8080/api/v1/inventory?limit=5&offset=0'
curl -i 'http://localhost:8080/api/v1/inventory?limit=5&offset=5'
```

Each page is a JSON array. An offset beyond the last item returns `200 OK` with `[]`. Supply a positive integer for `limit` and a nonnegative integer for `offset`. Invalid values return `400 Bad Request`.

## Try the API

Run these requests in a second terminal. Use `curl -i` to see the HTTP status and headers alongside the JSON body.

```sh
url=http://localhost:8080/api/v1/inventory
curl -i "$url"
curl -i -H 'Content-Type: application/json' \
  -d '{"name":"Laptop","stock":10,"price":999.99}' "$url"
```

A successful POST returns `201 Created`. The `Location` header gives the path to the new item. The `status` field appears only in the creation response.

```http
HTTP/1.1 201 Created
Content-Type: application/json; charset=utf-8
Location: /api/v1/inventory/550e8400-e29b-41d4-a716-446655440000

{"status":"CREATED","id":"550e8400-e29b-41d4-a716-446655440000","name":"Laptop","stock":10,"price":999.99}
```

Replace the example UUID with the `id` from your POST response.

```sh
id=550e8400-e29b-41d4-a716-446655440000
curl -i "$url/$id"
curl -i -X PUT -H 'Content-Type: application/json' \
  -d '{"name":"Demo laptop","stock":0,"price":0}' "$url/$id"
curl -i -X DELETE "$url/$id"
```

Fetching the deleted item again returns HTTP 404 with this JSON body.

```json
{"code":404,"error":"Item not found"}
```

Every error includes the HTTP status in `code` and a description in `error`. Invalid UUIDs, malformed JSON, and invalid field values return 400. Missing items and unknown routes return 404, unsupported methods return 405, and internal failures return 500.

## Test

The HTTP tests use Go's `httptest` and a mocked PostgreSQL connection. They run without a database server.

```sh
go test ./...
go vet ./...
```

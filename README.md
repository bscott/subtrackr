# SubTrackr

A self-hosted subscription management application built with Go and HTMX. Track your subscriptions, visualize spending, and get renewal reminders.

![Version](https://img.shields.io/github/v/release/bscott/subtrackr?logo=github&label=version)
![Go Version](https://img.shields.io/badge/go-%3E%3D1.26-00ADD8)
![License](https://img.shields.io/badge/license-AGPL--3.0-green)

## 🚀 Features

- 📊 **Dashboard Overview**: Real-time stats showing monthly/annual spending
- 💰 **Subscription Management**: Track all your subscriptions in one place with logos
- 📅 **Calendar View**: Visual calendar showing all subscription renewal dates with iCal export and subscription URL
- 📈 **Analytics**: Visualize spending by category and track savings
- 🔔 **Email Notifications**: Get reminders before subscriptions renew
- 📱 **Pushover Notifications**: Receive push notifications on your mobile device
- 🔔 **ntfy and Gotify Notifications**: Push to ntfy.sh or your own ntfy or Gotify server, including over HTTP on your LAN
- ⏰ **To Cancel Reminders**: Get reminded before the last day you can cancel a subscription you no longer want
- 📤 **Data Export**: Export your data as CSV, JSON, or iCal format
- 🎨 **Beautiful Themes**: 5 stunning themes including a festive Christmas theme with snowfall animation
- 🌍 **Multi-Currency Support**: 37 built-in currencies, including USD, EUR, GBP, JPY, INR, BRL and VND (with optional real-time conversion)
- 🔌 **REST API**: API keys and a public OpenAPI spec at `/api/v1/openapi.json` for scripts and AI agents
- 🤖 **MCP Server**: AI integration via Model Context Protocol for Claude and other AI assistants
- 🐳 **Docker Ready**: Easy deployment with Docker
- 🔒 **Self-Hosted**: Your data stays on your server
- 🔐 **Login**: Optional username and password, or single sign-on through OpenID Connect (Pocket ID, Authentik, Keycloak and others). Off on a fresh install, and the dashboard and Settings warn until you turn it on
- 📱 **Mobile Responsive**: Optimized mobile experience with hamburger menu navigation
- ⌨️ **Keyboard Friendly**: The add/edit form and mobile menu keep keyboard focus inside, close with Escape and return focus where you left off
- 📆 **Date Formats**: `MM/DD/YYYY`, `DD/MM/YYYY`, `YYYY-MM-DD` or `DD.MM.YYYY`

## 🚀 Quick Start

SubTrackr is available as a multi-platform Docker image supporting AMD64, ARM64 (including Apple Silicon), and ARMv7 architectures.

**Note:** SubTrackr works fully out-of-the-box with no external dependencies. The Fixer.io API key is completely optional for currency conversion features.

### Option 1: Docker Compose (Recommended)

1. **Create docker-compose.yml**:

```yaml
version: '3.8'

services:
  subtrackr:
    image: ghcr.io/bscott/subtrackr:latest
    container_name: subtrackr
    ports:
      - "8080:8080"
    volumes:
      - ./data:/app/data
    environment:
      - GIN_MODE=release
      - DATABASE_PATH=/app/data/subtrackr.db
      # Optional: Enable automatic currency conversion (requires Fixer.io API key)
      # - FIXER_API_KEY=your_fixer_api_key_here
    restart: unless-stopped
```

2. **Start the container**:

```bash
docker-compose up -d
```

3. **Access SubTrackr**: Open http://localhost:8080

4. **Turn on login**: A fresh install has **no login**, and the dashboard and Settings show a warning until you set one up or turn the warning off. Anyone who can reach the port can see and change your data, so turn on login in **Settings → Security** before SubTrackr is reachable from anywhere but your own machine. See [Login and authentication](#-login-and-authentication).

### Option 2: Docker Run

```bash
docker run -d \
  --name subtrackr \
  -p 8080:8080 \
  -v $(pwd)/data:/app/data \
  -e GIN_MODE=release \
  ghcr.io/bscott/subtrackr:latest

# Optional: With currency conversion enabled
docker run -d \
  --name subtrackr \
  -p 8080:8080 \
  -v $(pwd)/data:/app/data \
  -e GIN_MODE=release \
  -e FIXER_API_KEY=your_fixer_api_key_here \
  ghcr.io/bscott/subtrackr:latest
```

### Option 3: Build from Source

1. **Clone the repository**:
```bash
git clone https://github.com/bscott/subtrackr.git
cd subtrackr
```

2. **Build and run with Docker Compose**:
```bash
docker-compose up -d --build
```

## 📸 Screenshots

![SubTrackr Dashboard](dashboard-screenshot.png)

![SubTrackr Calendar View](calendar-screenshot.png)

<img src="mobile-screenshot.png" alt="SubTrackr Mobile View" width="320"/>

## 🎨 Themes

Personalize your SubTrackr experience with 5 beautiful themes:

<table>
  <tr>
    <td align="center">
      <img src="screenshots/christmas.png" alt="Christmas Theme" width="600"/><br/>
      <b>Christmas 🎄</b><br/>
      Festive and jolly! (with snowfall animation)
    </td>
  </tr>
  <tr>
    <td align="center">
      <img src="screenshots/ocean.png" alt="Ocean Theme" width="600"/><br/>
      <b>Ocean</b><br/>
      Cool and refreshing
    </td>
  </tr>
  <tr>
    <td align="center">
      <img src="screenshots/login.png" alt="Login Page" width="600"/><br/>
      <b>Optional Authentication</b><br/>
      Secure your data with optional login support
    </td>
  </tr>
</table>

**Available themes:** Default (Light), Dark, Christmas 🎄, Midnight (Purple), Ocean (Cyan)

Themes persist across all pages and are saved per user. Change themes anytime from Settings → Appearance.

## ✨ What's New

### v0.9.0
- **MCP over HTTP**: `subtrackr-mcp --transport http` lets AI agents on other machines connect to SubTrackr with an API key. stdio stays the default. Thanks to @thibmaek. See [Remote (Streamable HTTP)](#remote-streamable-http).

### v0.8.2
- **Subscription list buttons stay in view**: the edit, duplicate and delete buttons no longer slide off screen when long names or translated headers make the list wider than the page (#176).
- **Arabic**: choose العربية in **Settings → Appearance → Language**. Thanks to @A-AL-ANAZI. The layout is still left to right; right-to-left layout is planned.

### v0.8.1
- **Styling works without internet access**: the stylesheet is now built into SubTrackr instead of loaded from the Tailwind CDN, so pages no longer show up unstyled when that CDN is slow, down or blocked by an ad blocker, DNS filter or firewall.
- **Quieter login warning**: it now shows only on the dashboard and Settings, not on every page. Choose "Don't show again" on the warning, or use the switch in **Settings → Security**, to turn it off. See [Login and authentication](#-login-and-authentication).

### v0.8.0
- **OpenAPI spec**: the API is described at `/api/v1/openapi.json`, served without an API key, so scripts, API clients and AI agents can discover the endpoints and schemas. See [OpenAPI Specification](#openapi-specification).
- **Customer and contract numbers**: keep the provider's customer number and contract or policy number with each subscription. Both show in the list and can be searched.
- **Minimum term end**: for contracts that only extend after a fixed term, the cancel-by date counts back from the end of the term instead of the next renewal.
- **Login warning**: every page warns while no login is set up. See [Login and authentication](#-login-and-authentication).
- **Stricter API input**: creating or updating a subscription now rejects an empty name, a negative cost and unknown schedule, status or usage values.

### v0.7.1
- **JSON API bodies**: create and update accept JSON as well as form data, and a subscription fetched with GET can be sent back with PUT unchanged.
- **Choose your exchange-rate source**: point `FIXER_API_URL` at any Fixer-compatible endpoint. See [Using another rate source](#using-another-rate-source).
- Restoring a backup on another instance keeps each subscription's tags.

### v0.7.0
- **To Cancel reminders**: mark a subscription you plan to cancel and get a reminder 3, 5 or 14 days before the last day you can cancel. See [To Cancel reminders](#to-cancel-reminders).
- **ntfy and Gotify notifications**: send reminders and alerts to ntfy.sh or your own ntfy or Gotify server. See [ntfy and Gotify Notifications](#ntfy-and-gotify-notifications).
- **European date format**: `DD.MM.YYYY` joins the existing date preferences.
- **HTMX 4**: the interface runs on HTMX 4, served from SubTrackr itself rather than a CDN. Errors show beside the form that caused them, an expired session sends you to the login page, and the add/edit form works fully from the keyboard.
- **Safer database**: SQLite now runs in WAL mode, which fixes "database is locked" errors. Back up before upgrading; see [Upgrading and backing up existing installations](#upgrading-and-backing-up-existing-installations).
- Saved notification tokens are no longer shown in Settings.

![Subscriptions marked To cancel, with cancel-by deadlines](screenshots/v0.7.0-to-cancel.png)

### v0.6.11
- Security fixes for password reset links and email headers. Password reset emails now build their link only from **Settings → Base URL**, so set it if SubTrackr runs behind a reverse proxy.

See the [releases page](https://github.com/bscott/subtrackr/releases) for full notes.

## 🐳 Deployment Guides

### Portainer

1. **Stack Deployment**:
   - Go to Stacks → Add Stack
   - Name: `subtrackr`
   - Paste the docker-compose.yml content
   - Deploy the stack

2. **Environment Variables** (optional):
   ```
   PORT=8080
   DATABASE_PATH=/app/data/subtrackr.db
   GIN_MODE=release
   ```

3. **Volumes**:
   - Create a volume named `subtrackr-data`
   - Mount to `/app/data` in the container

### Proxmox LXC Container

1. **Create LXC Container**:
   ```bash
   # Create container (Ubuntu 22.04)
   pct create 200 local:vztmpl/ubuntu-22.04-standard_22.04-1_amd64.tar.gz \
     --hostname subtrackr \
     --memory 512 \
     --cores 1 \
     --net0 name=eth0,bridge=vmbr0,ip=dhcp \
     --storage local-lvm \
     --rootfs local-lvm:8
   ```

2. **Install Docker in LXC**:
   ```bash
   pct start 200
   pct enter 200
   
   # Update and install Docker
   apt update && apt upgrade -y
   curl -fsSL https://get.docker.com | sh
   ```

3. **Deploy SubTrackr**:
   ```bash
   mkdir -p /opt/subtrackr
   cd /opt/subtrackr
   
   # Create docker-compose.yml
   nano docker-compose.yml
   # Paste the docker-compose content
   
   docker-compose up -d
   ```

### Unraid

1. **Community Applications**:
   - Search for "SubTrackr" in CA
   - Configure paths and ports
   - Apply

2. **Manual Docker Template**:
   - Repository: `ghcr.io/bscott/subtrackr:latest`
   - Port: `8080:8080`
   - Path: `/app/data` → `/mnt/user/appdata/subtrackr`

### Synology NAS

1. **Using Docker Package**:
   - Open Docker package
   - Registry → Search "subtrackr"
   - Download latest image
   - Create container with port 8080 and volume mapping

2. **Using Container Manager** (DSM 7.2+):
   - Project → Create
   - Upload docker-compose.yml
   - Build and run

## 🔧 Configuration

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `PORT` | Server port | `8080` |
| `DATABASE_PATH` | SQLite database file path | `./data/subtrackr.db` |
| `GIN_MODE` | Gin framework mode (debug/release) | `debug` |
| `FIXER_API_KEY` | Fixer.io API key for currency conversion (optional) | None |
| `FIXER_API_URL` | Alternative exchange-rate endpoint in Fixer's `latest` format (optional, see [Using another rate source](#using-another-rate-source)) | `https://data.fixer.io/api/latest` |

### Currency Conversion (Optional)

SubTrackr supports automatic currency conversion using Fixer.io exchange rates by default, or [another rate source](#using-another-rate-source) you configure:

**Without a rate source:** (Fully functional)
- Basic multi-currency support with display symbols
- Manual currency selection per subscription
- Subscriptions displayed in their original currency
- No automatic conversion between currencies

**With a Fixer.io API key or another rate source:**
- Exchange rates cached and refreshed about once a day (after a failed refresh, one retry is allowed an hour later)
- Automatic conversion between any supported currencies
- Display original amount + converted amount in your preferred currency

**Setup:**
1. Sign up for free at [Fixer.io](https://fixer.io/) (1000 requests/month)
2. Get your API key from the dashboard
3. Add `FIXER_API_KEY=your_key_here` to your environment variables
4. Restart SubTrackr - currency conversion will be automatically enabled

**Note:** The free Fixer.io plan only allows EUR as the base currency. SubTrackr automatically handles cross-rate calculations (e.g., USD→INR goes through EUR) so all currency conversions work correctly regardless of this limitation.

#### Using another rate source

Fixer.io is the default, but the rate source is configurable. Set `FIXER_API_URL` to any endpoint that answers in Fixer's `latest` format (`success`, `base`, `rates`, and `timestamp` in Unix seconds or `date` as `YYYY-MM-DD`), for example a self-hosted proxy or a Fixer-compatible mirror:

```bash
# A source that needs no key: FIXER_API_URL alone enables conversion
FIXER_API_URL=https://rates.example.com/api/latest

# A source that needs a key: set both, and the key is sent as access_key
FIXER_API_URL=https://rates.example.com/api/latest
FIXER_API_KEY=your_key_here
```

- SubTrackr calls the URL with `base=EUR` and `symbols=...`, and adds `access_key` when `FIXER_API_KEY` is set. Any query parameters already in the URL, such as a key the source expects under its own name, are kept as they are.
- The URL must be absolute `http` or `https`. If it is not, currency conversion stays off and the server log says why. SubTrackr does not fall back to Fixer.io, so a key meant for your own source is never sent to a third party. Use `https` whenever credentials are involved: over `http`, a key, a query string or a `user:password@` part travels unencrypted, and SubTrackr logs a warning. A URL on `data.fixer.io` is treated as Fixer.io and still needs `FIXER_API_KEY`.
- Redirects are not followed, because they would pass the key to another address. If the source answers with a redirect, the refresh fails with its status code; set `FIXER_API_URL` to the final URL.
- A response is rejected, and the cached rates kept, unless its `base` is `EUR`, and unless it carries a `timestamp` or `date` that is not in the future. Responses over 1 MB are rejected too, and individual rates outside a plausible range (1e-6 to 1e9 per euro) are skipped.
- A currency the source does not return is not converted, unless a rate for it was cached earlier from the same source. Then the cached rate is used and marked as out of date once it ages.
- Many free sources publish central-bank reference rates once per business day, so a rate is only shown as out of date after 120 hours with a custom source (24 hours with Fixer.io). This keeps Friday's rates from being flagged all weekend. SubTrackr still tries to refresh about once a day.
- When you change the source, SubTrackr fetches from the new one on the next conversion, because each source has its own daily limit, and replaces the old source's cached rates once that succeeds. Until then, converted amounts keep using, and naming, the old source.
- Give the web server and the MCP server (`cmd/mcp`) the same `FIXER_API_URL` and `FIXER_API_KEY` when they share a database. Otherwise each one keeps replacing the other's rates, up to once a day per source.
- Outbound requests honour the standard `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` variables.

The active source is shown under **Settings → Currency**, and the tooltip on each converted amount names it and links to it. Only the source's host is shown, never its path or query string.

**Supported currencies:** USD, EUR, GBP, AUD, CAD, NZD, JPY, CHF, CNY, SEK, NOK, DKK, INR, RUB, BRL, PLN, KRW, SGD, HKD, MXN, ZAR, TRY, THB, COP, BDT, IDR, PHP, TWD, MYR, AED, SAR, ILS, CZK, HUF, RON, UAH, VND

### Email Notifications (SMTP)

Configure SMTP settings in the web interface:

1. Navigate to Settings → Email Notifications
2. Enter your SMTP details:
   - **Gmail**: smtp.gmail.com:587
   - **Outlook**: smtp-mail.outlook.com:587
   - **Custom**: Your SMTP server details
3. Test connection
4. Enable renewal reminders

### Pushover Notifications

Receive push notifications on your mobile device via Pushover:

1. **Get your Pushover credentials**:
   - Sign up at [pushover.net](https://pushover.net/) (free account)
   - Get your User Key from the dashboard
   - Create an application at [pushover.net/apps/build](https://pushover.net/apps/build) to get an Application Token

2. **Configure in SubTrackr**:
   - Navigate to Settings → Pushover Notifications
   - Enter your User Key and Application Token
   - Click "Test Connection" to verify configuration
   - Save settings

3. **Notification Types**:
   - **Renewal Reminders**: Get notified before subscriptions renew (uses the same reminder days setting as email)
   - **High Cost Alerts**: Receive alerts when adding expensive subscriptions (uses the same threshold as email alerts)

**Note**: Pushover notifications work alongside email notifications. Both will be sent when enabled, giving you multiple ways to stay informed about your subscriptions.

### ntfy and Gotify Notifications

<img src="screenshots/v0.7.0-ntfy-gotify.png" alt="ntfy and Gotify settings" width="700"/>

Send the same renewal, cancellation and high-cost notifications to a self-hostable push server. Both work over HTTPS and over plain HTTP on your LAN.

**ntfy** (Settings → ntfy Notifications):

- **Server URL**: defaults to `https://ntfy.sh`; enter your own server if you host one
- **Topic**: letters, digits, `-` and `_`. On a public server anyone who knows the topic can read it, so pick one that is hard to guess
- **Access Token**: optional, for protected topics
- **Priority**: 1 (min) to 5 (max)

**Gotify** (Settings → Gotify Notifications):

- **Server URL**: the address of your Gotify server
- **Application Token**: create an application under Apps in Gotify
- **Priority**: 0 to 10

**Test Connection** sends a message using what is currently in the form without saving it. Saved tokens are never shown again: leave the field blank to keep a token. If you change the server URL you must enter the token again, so a saved token is never sent to a server it was not entered for.

### To Cancel reminders

Mark a subscription **To cancel** and choose a reminder 3, 5 or 14 days before its deadline. The deadline is the renewal date minus any cancellation notice period; while a minimum term is running, it counts back from the end of the term instead. Active and Trial subscriptions are eligible; Paused subscriptions retain the choice but do not send. Marking a subscription Cancelled clears it.

This choice works independently of regular renewal reminders and suppresses the regular renewal message for that subscription. A reminder is recorded only when at least one configured channel accepts it. Failed delivery is retried on the next daily check while the deadline is still upcoming. After partial delivery, channels that failed are not retried separately.

Missed deadlines are shown in the app and do not generate late reminders. If the notice period is as long as the billing cycle, the current deadline may already be missed. Active renewals roll forward automatically (on the renewal day); Trial dates remain fixed until edited. Choose a lead time that leaves time to act, rather than relying on a notification on the final day. The intent and delivery history survive backup/restore; duplicating a subscription starts a new reminder history.

Date preferences include `MM/DD/YYYY`, `DD/MM/YYYY`, `YYYY-MM-DD` and `DD.MM.YYYY`. CSV and calendar exports keep their machine-readable date formats.

### Data Persistence

**Important**: Always mount a volume to `/app/data` to persist your database!

```yaml
volumes:
  - ./data:/app/data  # Local directory
  # OR
  - subtrackr-data:/app/data  # Named volume
```

## Upgrading and backing up existing installations

Before upgrading to v0.7.0, stop every SubTrackr process that uses the database, including the web server and MCP server. Make a backup of the entire data directory while they are stopped, and keep the previous image/version and configuration with that backup. Start only one process for the first upgrade so migrations can finish before other clients open the database.

v0.7.0 uses SQLite WAL mode. The database can have `-wal` and `-shm` companion files beside it; copying only the `.db` file while the app is running can omit recent writes. Use a stopped backup of the complete directory, or a SQLite-aware online backup tool. Copying individual live files separately is not a consistent backup. Store the database on local storage; SQLite WAL is not suitable for NFS/SMB network filesystems.

After upgrading, verify subscriptions, categories/tags, settings, reminders and exports before resuming normal use. To roll back, stop all processes and restore the pre-upgrade data directory with the previous application version. Do not point an older version at the upgraded database: its migrations can rebuild tables, reuse deleted IDs and discard custom indexes. A rollback from backup also discards changes made after that backup.

Committed upgrade tests cover a captured v0.6.10 fresh-install schema, a v0.3.0 schema upgraded through v0.6.10, and two older schema shapes with synthetic data, including repeated migrations and failure recovery. Direct upgrades from v0.1.0/v0.2.0 are not validated for application use; those schemas have a pre-existing missing-category-column issue. Custom single-column UNIQUE indexes can make GORM rebuild the affected table on each startup; the migration preserves their data and metadata, but this increases startup work. These tests do not guarantee compatibility with every customized or long-lived database, so retain and verify your backup.

## 🔐 Login and authentication

Login is **off** on a fresh install, so SubTrackr works as soon as it starts on a private machine. While no login is set up, the dashboard and Settings show a warning banner with a link to turn it on, and **Settings → Security** always notes that login is off. You can hide it for 30 days in one browser, or choose **Don't show again** to turn it off for every browser, for example when SubTrackr is only reachable on your own network or a reverse proxy already asks for a login. **Settings → Security → Warn while login is off** turns it back on. Turning login off again after it was on also brings the warning back.

Turn login on in **Settings → Security**. There are two ways to sign in, and you can use either or both:

- **Username and password**: Turn on **Require login** and choose a username and a password of at least 8 characters. If an SMTP server is configured, **Forgot password** emails a reset link to the configured address.
- **Single sign-on (OpenID Connect)**: Works with any provider that supports OIDC discovery, such as Pocket ID, Authentik, Keycloak, Authelia or Zitadel.
  1. Set **Settings → Base URL** to the address you use to reach SubTrackr.
  2. Register SubTrackr with your provider, using the callback URL shown in Settings (`<Base URL>/auth/oidc/callback`).
  3. Enter the provider's issuer URL, client ID and client secret, and enable OIDC. The login page then offers a button for your provider.

  SubTrackr lets in anyone your provider signs in for this client. Limit who can use the client in your provider, for example with a group or an access policy.

Once login is on, every page and the web API need a session. Three things work without one: `/healthz`, the iCal subscription link (it carries its own secret token) and the `/api/v1` API, which uses API keys that only a signed-in user can create. SubTrackr keeps one set of data, so give access only to people who should see all of it.

## 🔐 Security Recommendations

1. **Reverse Proxy**: Use Nginx/Traefik for HTTPS
2. **Authentication**: Turn on login before exposing SubTrackr (see [Login and authentication](#-login-and-authentication)). A proxy-level login such as an OAuth2 proxy can be added in front as well
3. **Network**: Don't expose port 8080 directly to internet
4. **Backups**: Regular backups of the data directory (see [Upgrading and backing up existing installations](#upgrading-and-backing-up-existing-installations))
5. **Base URL**: Behind a reverse proxy, set **Settings → Base URL** to your public address. Password reset emails and iCal subscription links use it.

To report a vulnerability, follow the [security policy](SECURITY.md) rather than opening a public issue.

### Nginx Reverse Proxy Example

```nginx
server {
    server_name subtrackr.yourdomain.com;
    
    location / {
        proxy_pass http://localhost:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

### Traefik Labels

```yaml
labels:
  - "traefik.enable=true"
  - "traefik.http.routers.subtrackr.rule=Host(`subtrackr.yourdomain.com`)"
  - "traefik.http.routers.subtrackr.entrypoints=websecure"
  - "traefik.http.routers.subtrackr.tls.certresolver=letsencrypt"
```

## 📊 API Documentation

SubTrackr provides a RESTful API for external integrations. All API endpoints require authentication using an API key.

### Authentication

Create an API key from the Settings page in the web interface. Include the API key in your requests using one of these methods:

```bash
# Authorization header (recommended)
curl -H "Authorization: Bearer sk_your_api_key_here" https://your-domain.com/api/v1/subscriptions

# X-API-Key header
curl -H "X-API-Key: sk_your_api_key_here" https://your-domain.com/api/v1/subscriptions
```

### API Endpoints

#### Subscriptions

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/subscriptions` | List all subscriptions |
| POST | `/api/v1/subscriptions` | Create a new subscription |
| GET | `/api/v1/subscriptions/:id` | Get subscription details |
| PUT | `/api/v1/subscriptions/:id` | Update subscription |
| DELETE | `/api/v1/subscriptions/:id` | Delete subscription |
| POST | `/api/v1/subscriptions/:id/duplicate` | Duplicate a subscription (the copy's name gets " (Copy)" appended) |

Create and update accept either a JSON object (`Content-Type: application/json`) or a form-encoded body, with the same field names. Set the category with `category_id`. Send `tags` as a comma-separated string such as `"streaming,family"`, or in JSON as a list of names (`["streaming", "family"]`) or the list of tag objects a GET returns. Tags are matched by name and any tag `id` is ignored. An empty value or list removes all tags, and leaving `tags` out (or `null`) keeps them. Dates take `YYYY-MM-DD` or the timestamp a GET returns. A subscription fetched with GET can therefore be sent back with PUT unchanged. JSON bodies are limited to 1 MB.

The `autopay` field is nullable: `true` means payments are automatic, `false` means manual payment is required, and `null` means the payment mode has not been recorded.

The `cancellation_notice_days` field holds the notice period (in days, 0-365) the provider requires before renewal; `0` means none. When set, renewal reminders count down to the cancel-by deadline (`renewal_date` minus the notice period) instead of the renewal date; once the deadline has passed, reminders fall back to the renewal date. Webhook reminders keep the `renewal_reminder` event name and carry `cancel_by_date` and `cancellation_notice_days` in the subscription payload.

The `minimum_term_end` field holds the first date a contract with a minimum term (for example 24 months for a mobile plan or gym membership) can end; it is `null` when there is none, and an empty string clears it (in JSON, `null` leaves it unchanged like any other field). Until that day the cancel-by deadline is `minimum_term_end` minus the notice period, not the next renewal minus it, and from that day on the renewal date applies again. With a 30-day notice period, a monthly contract started on 2026-01-01 with a 24-month term (`minimum_term_end` = `2028-01-01`) must be cancelled by 2027-12-02.

The optional `customer_number` and `contract_number` fields hold the provider's numbers that a call or a cancellation letter has to quote (up to 100 characters each). Both are searchable in the subscription list and included in the CSV and JSON exports and in backups.

The optional `price_components` list holds what a metered price is made of, for example the base fee and the unit price of an electricity contract. Each entry has a `label`, an `amount` in the subscription's currency, the `unit` it is charged for (such as `kWh`, `m³`, `month` or `year`) and optionally `valid_from` (`YYYY-MM-DD`). It is information only: `cost` stays the amount that is paid and the only value used in totals. Sending the field replaces the whole list (at most 20 entries), an empty list clears it, and leaving it out (or `null`) keeps it. In a form-encoded body, send the list as a JSON string:

```json
{"price_components": [
  {"label": "Base fee", "amount": 101.28, "unit": "year"},
  {"label": "Unit price", "amount": 0.243, "unit": "kWh", "valid_from": "2027-01-01"}
]}
```

#### OpenAPI Specification

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/openapi.json` | OpenAPI 3 description of the API (no API key required) |

The spec is served without authentication, so you can point a script, an API client or an AI agent at `https://your-domain.com/api/v1/openapi.json` to learn the endpoints and schemas. It describes the API only: every other endpoint still needs an API key, and keys can only be created by a signed-in user.

#### Statistics & Export

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/v1/stats` | Get subscription statistics |
| GET | `/api/v1/export/csv` | Export subscriptions as CSV |
| GET | `/api/v1/export/json` | Export subscriptions as JSON |

### Example Requests

#### List Subscriptions
```bash
curl -H "Authorization: Bearer sk_your_api_key_here" \
  https://your-domain.com/api/v1/subscriptions
```

#### Create Subscription
```bash
curl -X POST \
  -H "Authorization: Bearer sk_your_api_key_here" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Netflix",
    "cost": 15.99,
    "schedule": "Monthly",
    "status": "Active",
    "category_id": 1
  }' \
  https://your-domain.com/api/v1/subscriptions
```

#### Update Subscription
```bash
curl -X PUT \
  -H "Authorization: Bearer sk_your_api_key_here" \
  -H "Content-Type: application/json" \
  -d '{
    "cost": 17.99,
    "status": "Active"
  }' \
  https://your-domain.com/api/v1/subscriptions/123
```

#### Get Statistics
```bash
curl -H "Authorization: Bearer sk_your_api_key_here" \
  https://your-domain.com/api/v1/stats
```

Response:
```json
{
  "total_monthly_spend": 164.98,
  "total_annual_spend": 1979.76,
  "active_subscriptions": 12,
  "cancelled_subscriptions": 3,
  "total_saved": 239.88,
  "monthly_saved": 19.99,
  "upcoming_renewals": 2,
  "category_spending": {
    "Entertainment": 45.99,
    "Productivity": 89.00,
    "Storage": 29.99
  }
}
```

The response also carries currency conversion details (`conversion_complete`, `conversion_rate_stale`, `conversion_rate_date`, `totals_by_currency`, `category_spending_by_currency`); see the OpenAPI spec for the full schema.

## 🤖 MCP Server (AI Integration)

SubTrackr includes a [Model Context Protocol](https://modelcontextprotocol.io/) (MCP) server that allows AI assistants like Claude to read and manage your subscriptions via natural language.

### Available Tools

| Tool | Description |
|------|-------------|
| `list_subscriptions` | List all subscriptions |
| `get_subscription` | Get a subscription by ID |
| `create_subscription` | Create a new subscription |
| `update_subscription` | Update an existing subscription |
| `delete_subscription` | Delete a subscription |
| `get_stats` | Get subscription statistics |

### Setup

#### Local Install

Build the MCP server binary:

```bash
go build -o subtrackr-mcp ./cmd/mcp
```

Add to your Claude Desktop (`claude_desktop_config.json`) or Claude Code (`.claude/settings.json`):

```json
{
  "mcpServers": {
    "subtrackr": {
      "command": "/path/to/subtrackr-mcp",
      "env": {
        "DATABASE_PATH": "/path/to/subtrackr.db"
      }
    }
  }
}
```

#### Remote (Streamable HTTP)

The same binary can also serve the streamable HTTP transport, so AI agents on other machines can reach it over a URL instead of a local binary:

```bash
DATABASE_PATH=/path/to/subtrackr.db ./subtrackr-mcp --transport http --port 8081
```

The endpoint is `http://<host>:8081/mcp`. Every request must authenticate with an API key — the same keys the REST API uses, created in the web UI under Settings → API Keys — sent as `Authorization: Bearer <key>`, the header MCP clients use for HTTP transports.

The key gives full access to your subscriptions and is sent with every request, so over plain `http` anyone on the path can read it. Use plain `http` only on a private network or VPN; anywhere else, put the endpoint behind a reverse proxy with HTTPS and use its `https://` URL below.

Add it to Claude Code:

```bash
claude mcp add --transport http subtrackr http://your-server:8081/mcp --header "Authorization: Bearer sk_your_api_key_here"
```

Or any MCP client that takes a JSON configuration:

```json
{
  "mcpServers": {
    "subtrackr": {
      "type": "http",
      "url": "http://your-server:8081/mcp",
      "headers": {
        "Authorization": "Bearer sk_your_api_key_here"
      }
    }
  }
}
```

The tools are identical to the stdio server's, only the transport differs.

In Docker, run a second container from the same image alongside the web server. Mount the **same data directory or volume** the web server uses (`./data` in the [Quick Start](#-quick-start)); with any other one the server starts on an empty database and rejects every API key. The health check option replaces the image's own, which checks the web server's port:

```bash
docker run -d --name subtrackr-mcp -p 8081:8081 \
  -v $(pwd)/data:/app/data \
  --health-cmd 'curl -s -o /dev/null http://localhost:8081/mcp' \
  ghcr.io/bscott/subtrackr:latest \
  /app/subtrackr-mcp --transport http --port 8081
```

#### Docker

The MCP binary is included in the Docker image. Configure your MCP client to exec into the container:

```json
{
  "mcpServers": {
    "subtrackr": {
      "command": "docker",
      "args": ["exec", "-i", "subtrackr", "/app/subtrackr-mcp"]
    }
  }
}
```

The MCP server shares the same SQLite database as the web server, so changes made through either interface are immediately visible in the other.

## 🏗️ Tech Stack

- **Backend**: Go with Gin framework
- **Database**: SQLite (no external database needed!)
- **Frontend**: HTMX 4 and Tailwind CSS, both served by SubTrackr (no CDN)
- **Deployment**: Docker & Docker Compose

## 🛠️ Development

### Prerequisites

- Go 1.26+
- Docker (optional)

### Local Development

```bash
# Install dependencies
go mod download

# Run development server
go run cmd/server/main.go

# Build binary
go build -o subtrackr cmd/server/main.go
```

The stylesheet `web/static/css/tailwind.css` is built from the templates and committed. After adding or changing Tailwind classes in `templates/` or `web/static/js/`, rebuild it and commit the result (CI fails if it is out of date):

```bash
npm ci
npm run build:css
```

### Building Docker Image

```bash
# Build for current platform
docker build -t subtrackr:latest .

# Build multi-platform
docker buildx build --platform linux/amd64,linux/arm64 \
  -t subtrackr:latest --push .
```

## 🤝 Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/AmazingFeature`)
3. Commit your changes (`git commit -m 'Add some AmazingFeature'`)
4. Push to the branch (`git push origin feature/AmazingFeature`)
5. Open a Pull Request

## 📝 License

This project is licensed under the GNU Affero General Public License v3.0 (AGPL-3.0) - see the [LICENSE](LICENSE) file for details.

## 🙏 Acknowledgments

- Built with [Gin](https://gin-gonic.com/) web framework
- UI powered by [HTMX](https://htmx.org/) and [Tailwind CSS](https://tailwindcss.com/)
- Icons from [Heroicons](https://heroicons.com/)

## ⚠️ Known Limitations

- **Price History**: SubTrackr currently tracks only the current price per subscription. If a subscription changes price over time, annual spend calculations will be based on the current price multiplied by the billing cycle, which may not reflect actual historical spending. For accurate historical tracking, consider manually updating subscription costs when prices change or keeping external records.

## 📞 Support

- 🐛 Issues: [GitHub Issues](https://github.com/bscott/subtrackr/issues)
- 💬 Discussions: [GitHub Discussions](https://github.com/bscott/subtrackr/discussions)

---

Made with ❤️ by me and Vibing

# Deploying ARTEX Global with HTTPS

This guide deploys the existing Go server and PostgreSQL database on a Linux host you control. The Android app is a client; it does not contain the server or database.

## Before deploying

You need:

- A Linux VPS or other Docker host that stays online.
- Docker Engine with the Docker Compose v2 plugin.
- A DNS name whose A/AAAA records point to that host.
- Ports 80 and 443 available to Caddy for automatic HTTPS certificates.

**Vercel is not the server deployment for this repository.** The `NEXT_PUBLIC_MOCK=1` mode in `web/next.config.mjs` is a simulated frontend demo. It does not provide the Go service, PostgreSQL, or persistent ARTEX data.

## 1. Publish the server image

The Compose file uses `ghcr.io/niyy7/artex-global`. The release workflow publishes that image only when a `v*` tag is pushed. The repository must first contain a merged, tested commit on `main`, then a release tag must be created from that commit. Do not start the server before the image for the selected `ARTEX_TAG` exists in GHCR.

For example, after the reviewed PR has been merged and the release version has been chosen, create a tag such as `v0.3.16` on `main`. GitHub Actions then builds the binaries, publishes the GitHub Release, and pushes the multi-architecture container image. Use the actual published tag as `ARTEX_TAG`.

## 2. Configure secrets and DNS

On the Docker host, clone your fork and enter the project directory:

```bash
git clone https://github.com/niyy7/artex-global.git
cd artex-global
cp .env.example .env
```

Edit `.env` on the host. Set at least:

- `POSTGRES_PASSWORD`: a unique 32-byte random hexadecimal password (the Compose DSN embeds this value in a URL).
- `ARTEX_ADMIN_PASSWORD`: a private administrator password of at least 8 characters.
- `ARTEX_DOMAIN`: the DNS name pointing to this host.
- `ARTEX_TAG`: a tag that has already been published to GHCR.

An LLM provider key can be configured in the private ARTEX settings after login, or supplied through the relevant environment variable. Provider rate limits, account quotas, and usage costs still apply; this deployment does not make model usage unlimited.

Never commit `.env`, database passwords, administrator passwords, setup tokens, or provider API keys to Git.

## 3. Start with the HTTPS reverse proxy

Confirm that the DNS record points to the host and that inbound TCP ports 80 and 443 are allowed by the host firewall. Then run:

```bash
docker compose -f docker-compose.yml -f docker-compose.proxy.yml config
docker compose -f docker-compose.yml -f docker-compose.proxy.yml pull
docker compose -f docker-compose.yml -f docker-compose.proxy.yml up -d
docker compose -f docker-compose.yml -f docker-compose.proxy.yml ps
```

Caddy obtains and renews the TLS certificate automatically. It forwards HTTPS traffic to the `artex` service over the private Docker network. The base Compose file binds the ARTEX ports to host loopback; do not change `ARTEX_BIND` to `0.0.0.0` or expose ports 8787/8788 directly to the internet.

Use `docker compose -f docker-compose.yml -f docker-compose.proxy.yml logs -f artex caddy` to inspect startup. Open `https://ARTEX_DOMAIN` in a browser only after the containers are healthy.

## 4. Connect the Android app

Install the `app-debug.apk` from a successful `Android APK` GitHub Actions run. On first launch, enter the full HTTPS address, for example `https://artex.example.com`. The Android client rejects plain HTTP and invalid TLS certificates.

The server currently has one administrator account named `ARTEX`, initialized once through `ARTEX_ADMIN_PASSWORD` or the protected first-run `/setup` flow. It is not public multi-user registration. Do not share the administrator password or setup token.

## 5. Keep it private and backed up

For a personal instance, prefer a private VPN or firewall allowlist so only your own devices can reach the service. Keep the database and `data/` directory backed up, store backups encrypted, and test restoring them. The PostgreSQL data lives in the Compose `pgdata` volume; ARTEX runtime data is in the host `data/` directory.

Only use the testing features against systems you own or have explicit written authorization to assess. Keep target scope narrow and review actions before running them.

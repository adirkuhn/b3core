# Deployment

A version tag deploys b3core to one server that runs Docker Compose behind Traefik.

```
git tag v1.2.3 && git push origin v1.2.3
```

`.github/workflows/deploy.yml` then:

1. runs the checks of CI; when one fails, nothing is published;
2. builds `ghcr.io/adirkuhn/b3core` (every Go program and goose) and `ghcr.io/adirkuhn/b3core-web` (the web application in Caddy), both tagged with the version, for arm64 and amd64;
3. waits for the `production` environment, which can ask for an approval;
4. connects to the server over SSH. The key may only run `deploy.sh`, and the version is its only input.

`deploy.sh` takes `compose.yaml` and `initdb.sh` of that version from GitHub, pulls the images, applies the migrations, lets the database roles log in and restarts the stack. It then checks `/readyz` of the API and the admin API and the web page. If a check fails, it starts the previous version again and the workflow fails.

| Service | Image | Role |
|---|---|---|
| `web` | b3core-web | The only service on the Traefik network. Serves the application and sends `/api/v1/admin` and `/api/v1/setup` to `admin`, and the rest of `/api` to `api`. |
| `api`, `admin`, `ingest`, `relay`, `worker` | b3core | One program each, read-only file system, no capabilities. |
| `migrate` | b3core | Runs once in each deploy. |
| `postgres`, `nats` | upstream | Data on the volumes `b3core_postgres` and `b3core_nats`. |

## Server setup, once

1. Install Docker Engine with the Compose plugin, `curl` and `flock`. Traefik must already watch Docker with a TLS certificate resolver.
2. Create the user that deploys, and the folder:
   ```sh
   sudo useradd --create-home --shell /bin/sh deploy
   sudo usermod -aG docker deploy
   sudo install -d -o deploy -g deploy -m 700 /opt/b3core
   ```
3. Copy `deploy/deploy.sh` of the repository to `/opt/b3core/deploy.sh`, mode 755. It does not update itself: copy it again when it changes.
4. Write `/opt/b3core/.env`, owned by `deploy`, mode 600:
   ```sh
   # openssl rand -hex 32 for each password
   POSTGRES_PASSWORD=
   MIGRATOR_PASSWORD=
   APP_DB_PASSWORD=
   ADMIN_DB_PASSWORD=
   INGEST_DB_PASSWORD=
   RELAY_DB_PASSWORD=
   # openssl rand -base64 32. Keep a copy offline: without it the stored secrets cannot be read.
   MASTER_KEY=
   B3CORE_DOMAIN=b3core.example.com
   # The network Traefik watches and the names of its entry point and certificate resolver.
   TRAEFIK_NETWORK=traefik
   TRAEFIK_ENTRYPOINT=websecure
   TRAEFIK_CERTRESOLVER=letsencrypt
   # The internal network of the stack. Change it only if it overlaps another one.
   B3CORE_SUBNET=172.31.53.0/24
   ```
   The database takes `POSTGRES_PASSWORD` and `MIGRATOR_PASSWORD` only when its volume is new. Change them later in PostgreSQL as well.
5. Make a key for GitHub on your own computer, not on the server:
   ```sh
   ssh-keygen -t ed25519 -N '' -C b3core-deploy -f b3core-deploy
   ```
   Add one line to `/home/deploy/.ssh/authorized_keys` (folder 700, file 600):
   ```
   restrict,command="/opt/b3core/deploy.sh" ssh-ed25519 AAAA... b3core-deploy
   ```
6. In GitHub, Settings → Environments, create `production` and add the secrets:
   | Secret | Value |
   |---|---|
   | `DEPLOY_HOST` | address of the server |
   | `DEPLOY_PORT` | SSH port, when it is not 22 |
   | `DEPLOY_USER` | `deploy` |
   | `DEPLOY_SSH_KEY` | the private key `b3core-deploy`; then delete the file |
   | `DEPLOY_KNOWN_HOSTS` | the output of `ssh-keyscan -p PORT HOST`, checked against the server's own `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` |

   Add yourself as a required reviewer to approve each deploy.
7. Push the first tag. GitHub publishes new packages as private: make `b3core` and `b3core-web` public once, in the packages of your profile, then run the failed job again.
8. Open the setup wizard with the one-time token from the log:
   ```sh
   cd /opt/b3core/releases/v1.2.3
   docker compose -p b3core logs admin | grep setup_token
   ```

## Operations

- **Roll back:** run `/opt/b3core/deploy.sh v1.2.2` as `deploy`, or push nothing and re-run an older Deploy workflow. Migrations only go forward: a version older than the schema must still work with it.
- **Logs:** `docker compose -p b3core logs -f api`, from the folder of the running version (`cat /opt/b3core/.deployed`).
- **Backups:** not automatic yet. `docker compose -p b3core exec -T postgres pg_dump -U postgres -Fc b3core > b3core.dump`.

## Testing on one machine

Build the two images with a version tag, write a `.env` beside a copy of `deploy.sh`, create the network named in it, and run:

```sh
B3CORE_SOURCE=/path/to/repo/deploy B3CORE_PULL=0 ./deploy.sh v0.0.1
```

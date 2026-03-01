# Deployment with Kustomize

## Required files before running kustomize

Kustomize generates Kubernetes Secrets from local files. These files are **not committed to git** (covered by `.gitignore`). Create them once before deploying.

### 1. CA private key

Generate or copy your existing CA key into the secrets directory:

```bash
# Generate a new CA key
ssh-keygen -t ed25519 -f deploy/secrets/ca_key -C "ssh-ca@example.com" -N ""

# Or copy an existing one
cp /path/to/ca_key deploy/secrets/ca_key
```

### 2. OIDC credentials

```bash
cp deploy/secrets/oidc.env.example deploy/secrets/oidc.env
# Edit oidc.env and fill in your actual client secret
```

`deploy/secrets/oidc.env`:
```
OIDC_CLIENT_ID=ssh-ca
OIDC_CLIENT_SECRET=<plaintext secret from Authelia>
```

### 3. Session secret

```bash
cp deploy/secrets/session.env.example deploy/secrets/session.env
# Replace the value with the output of the command below
openssl rand -hex 32
```

`deploy/secrets/session.env`:
```
SESSION_SECRET=<64 character hex string>
```

---

## Customize before deploying

Edit `deploy/configmap.yaml` to match your environment:

| Key | Description |
|-----|-------------|
| `OIDC_ISSUER` | Your Authelia base URL |
| `EXTERNAL_HOST` | Hostname for the redirect URL and ingress |
| `REQUIRED_GROUP` | OIDC group that grants access |

Edit `deploy/ingress.yaml` to match your ingress setup.

Edit `deploy/deployment.yaml` to set the correct `image:`.

---

## Deploy

```bash
# Preview what will be applied
kubectl kustomize deploy/

# Apply
kubectl apply -k deploy/
```

---

## Update secrets

After changing any file in `deploy/secrets/`, re-apply and restart:

```bash
kubectl apply -k deploy/
kubectl rollout restart deployment/ssh-ca -n ssh-ca
```

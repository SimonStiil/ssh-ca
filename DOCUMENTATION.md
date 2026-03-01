# SSH Certificate Authority - Documentation

## Overview

This service acts as a short-lived SSH certificate authority. Users authenticate via OIDC (Authelia), and if they belong to the required group, receive a zip containing:
- An ephemeral ECDSA P-256 private key (`id_ecdsa`)
- An SSH user certificate signed by the CA, valid for 48 hours (`id_ecdsa-cert.pub`)
- A README with usage instructions

---

## Project Structure

```
ssh-ca/
├── cmd/server/         # Application entrypoint
├── internal/           # Go packages
├── deploy/             # Kustomize deployment
│   ├── kustomization.yaml
│   ├── namespace.yaml
│   ├── configmap.yaml
│   ├── deployment.yaml
│   ├── service.yaml
│   ├── ingress.yaml
│   ├── secrets/        # Created locally, never committed
│   │   ├── .gitignore
│   │   ├── oidc.env.example
│   │   └── session.env.example
│   └── README.md       # Deployment instructions
├── Dockerfile
└── DOCUMENTATION.md    # This file
```

---

## 1. Generate the CA Key

The CA key signs all user certificates. **Back this up and keep it secret.**

```bash
ssh-keygen -t ed25519 -f deploy/secrets/ca_key -C "ssh-ca@example.com" -N ""
# Produces: ca_key (secret, loaded into k8s) and ca_key.pub (distributed to servers)
```

No passphrase — the key runs unattended in the container. Protect it at the Kubernetes Secret / KMS level.

---

## 2. Configure Target Servers

Each server that should accept certificates from this CA needs to trust the CA public key.

Add to `/etc/ssh/sshd_config`:

```
TrustedUserCAKeys /etc/ssh/ca_key.pub
```

Copy the public key to the server:

```bash
sudo cp deploy/secrets/ca_key.pub /etc/ssh/ca_key.pub
sudo chmod 644 /etc/ssh/ca_key.pub
sudo systemctl reload sshd
```

The certificate principal is the user's OIDC `preferred_username`. The SSH server will accept the certificate if that username matches the local account being logged into — no `authorized_keys` entry needed.

---

## 3. Configure Authelia

Add to your Authelia `configuration.yml`:

```yaml
identity_providers:
  oidc:
    clients:
      - client_id: ssh-ca
        client_name: SSH Certificate Authority
        client_secret: "$pbkdf2-sha512$..."   # hashed secret
        redirect_uris:
          - https://ssh-key.example.com/callback
        scopes:
          - openid
          - profile
          - email
          - groups
        response_types:
          - code
        grant_types:
          - authorization_code
        userinfo_signed_response_alg: none
```

Generate the hashed secret:
```bash
authelia crypto hash generate pbkdf2 --variant sha512 --random --random.length 72
```

Use the plaintext value as `OIDC_CLIENT_SECRET` in `deploy/secrets/oidc.env`.

> **Note:** The application fetches user info from the UserInfo endpoint rather than the ID token, as Authelia does not embed groups/username in the ID token JWT by default.

---

## 4. Build and Push

```bash
docker build -t your-registry/ssh-ca:latest .
docker push your-registry/ssh-ca:latest
```

Update the `image:` field in `deploy/deployment.yaml`.

---

## 5. Deploy

See [`deploy/README.md`](deploy/README.md) for full instructions on creating the required secret files and running kustomize.

```bash
kubectl apply -k deploy/
```

---

## 6. User Workflow

1. Navigate to `https://ssh-key.example.com`
2. Click **Login with SSO** → redirected to Authelia
3. Authenticate; Authelia confirms group membership
4. Browser downloads `ssh-cert-<username>.zip`
5. Extract and install:

```bash
unzip ssh-cert-simon.zip -d ~/.ssh/
chmod 600 ~/.ssh/id_ecdsa
ssh -i ~/.ssh/id_ecdsa server.example.com
```

SSH automatically uses `id_ecdsa-cert.pub` when `id_ecdsa` is specified and the cert file is present alongside it with the correct `-cert.pub` suffix.

The certificate is valid for 48 hours. After expiry, return to the portal for a new one.

---

## 7. Verify Certificate Details

```bash
ssh-keygen -L -f ~/.ssh/id_ecdsa-cert.pub
```

Shows validity window, bound principals (username), signing CA fingerprint, and permitted extensions.

Confirm the CA on the server matches:
```bash
# Local
ssh-keygen -lf deploy/secrets/ca_key.pub

# Server
ssh-keygen -lf /etc/ssh/ca_key.pub
```

---

## 8. Rotate the CA Key

1. Generate a new `deploy/secrets/ca_key`
2. Distribute the new `ca_key.pub` to all servers — add it to `TrustedUserCAKeys` alongside the old one first
3. `kubectl apply -k deploy/ && kubectl rollout restart deployment/ssh-ca -n ssh-ca`
4. Once all outstanding certificates have expired (48h), remove the old CA public key from servers

---

## Security Notes

- The CA private key is mounted read-only and never leaves the pod
- Issued keys are ephemeral: generated in memory, never written to disk, streamed directly to the user
- State cookies are HMAC-signed to prevent CSRF on the OAuth callback
- Distroless container, no shell, runs as UID 65534, read-only filesystem

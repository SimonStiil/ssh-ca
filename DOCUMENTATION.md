# SSH Certificate Authority - Setup Documentation

## Overview

This service acts as a short-lived SSH certificate authority. Users authenticate via OIDC (Authelia), and if they belong to the required group, receive a zip containing:
- An ephemeral ECDSA P-256 private key
- An SSH user certificate signed by the CA, valid for 48 hours
- Usage instructions

---

## 1. Generate the CA Key

The CA key is an OpenSSH private key. This is the key that signs user certificates. **Keep this secret and back it up.**

```bash
# Generate an Ed25519 CA key (recommended)
ssh-keygen -t ed25519 -f ca_key -C "ssh-ca@example.com" -N ""

# This produces:
#   ca_key        (private key - loaded into Kubernetes secret)
#   ca_key.pub    (public key - distributed to servers)
```

> **Note:** The CA key has no passphrase because it runs unattended in the container.  
> Protect it at the Kubernetes secret / KMS level instead.

---

## 2. Load the CA Key into Kubernetes

```bash
kubectl create namespace ssh-ca

kubectl create secret generic ssh-ca-key \
  --from-file=ca_key=./ca_key \
  -n ssh-ca
```

The `ca_key` filename must match the filename used in the Secret's `data` key, which maps to `/secrets/ca/ca_key` in the container.

---

## 3. What to Add to Target Servers

Each server that should accept certificates from this CA needs to trust the CA's **public key**.

Add to `/etc/ssh/sshd_config` on each server:

```
TrustedUserCAKeys /etc/ssh/ca_key.pub
```

Copy `ca_key.pub` to the server:

```bash
sudo cp ca_key.pub /etc/ssh/ca_key.pub
sudo chmod 644 /etc/ssh/ca_key.pub
sudo systemctl reload sshd
```

### Restricting principals (optional but recommended)

By default, the certificate's principal is the OIDC `preferred_username`. The user must have a matching local account **or** you use `AuthorizedPrincipalsFile`:

```
# /etc/ssh/sshd_config
AuthorizedPrincipalsFile /etc/ssh/auth_principals/%u
```

Create `/etc/ssh/auth_principals/root` containing `alice` to allow alice's certificate to log in as root, etc.

---

## 4. Configure Authelia (OIDC Client)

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

Generate the hashed secret for Authelia:
```bash
authelia crypto hash generate pbkdf2 --variant sha512 --random --random.length 72
```

Use the plaintext value as `OIDC_CLIENT_SECRET` in the Kubernetes secret.

---

## 5. Kubernetes Secrets Setup

```bash
# OIDC credentials
kubectl create secret generic ssh-ca-oidc \
  --from-literal=OIDC_CLIENT_ID=ssh-ca \
  --from-literal=OIDC_CLIENT_SECRET=<plaintext-secret> \
  -n ssh-ca

# Session HMAC secret (used to sign OAuth state cookies)
kubectl create secret generic ssh-ca-session \
  --from-literal=SESSION_SECRET=$(openssl rand -hex 32) \
  -n ssh-ca
```

---

## 6. Build and Push the Container

```bash
docker build -t your-registry/ssh-ca:latest .
docker push your-registry/ssh-ca:latest
```

Update the `image:` field in `kubernetes/manifests.yaml` accordingly.

---

## 7. Deploy

```bash
kubectl apply -f kubernetes/manifests.yaml
```

---

## 8. User Workflow

1. User navigates to `https://ssh-key.example.com`
2. Clicks **Login with SSO** → redirected to Authelia
3. Authenticates; Authelia confirms group membership
4. Browser downloads `ssh-cert-<username>.zip`
5. User extracts and installs:

```bash
unzip ssh-cert-alice.zip -d ~/.ssh/
chmod 600 ~/.ssh/id_ecdsa
ssh -i ~/.ssh/id_ecdsa server.example.com
```

The certificate is valid for 48 hours from issuance. After expiry, the user must return to the portal for a new certificate.

---

## 9. Verify Certificate Details

```bash
ssh-keygen -L -f ~/.ssh/id_ecdsa-cert.pub
```

Output will show:
- `Valid:` — validity window
- `Principals:` — bound username
- `Signing CA:` — fingerprint of your CA key
- `Extensions:` — permitted SSH features

---

## Security Notes

- The CA private key never leaves the pod; the container mounts it read-only.
- Issued keys are ephemeral: generated in-memory, never written to disk, streamed directly to the user.
- State cookies are HMAC-signed to prevent CSRF on the OAuth callback.
- The distroless container has no shell and runs as UID 65534 (nobody) with a read-only filesystem.
- Rotate the CA key by regenerating and reloading the secret + rolling the deployment. Update `TrustedUserCAKeys` on servers before removing the old key.

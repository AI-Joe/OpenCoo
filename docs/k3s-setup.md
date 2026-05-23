# Local k3s setup

These manifests target local OrbStack/k3s development only. They keep services as `ClusterIP` and expose the API through a macOS-local `kubectl port-forward`; Tailscale Serve then publishes that local port to the tailnet only.

## Files

- `infra/k8s/namespace.yaml`: creates the `baby-agent` namespace.
- `infra/k8s/configmap.yaml`: non-secret `BIMP_*` application settings.
- `infra/k8s/secrets-template.yaml`: placeholder secret values only. Copy it before filling in real values.
- `infra/k8s/backend-deployment.yaml`: API deployment and `bimp-api` service on port `8080`.
- `infra/k8s/postgres-deployment.yaml`: `postgres:16`, hostPath-backed PV/PVC, and `bimp-postgres` service.
- `infra/k8s/minio-deployment.yaml`: `minio/minio`, hostPath-backed PV/PVC, and `bimp-minio` service.

## Prepare local values

1. Replace the hostPath placeholders in the Postgres and MinIO manifests:

   ```yaml
   /Users/REPLACE_ME/.local/share/bimp/postgres
   /Users/REPLACE_ME/.local/share/bimp/minio
   ```

2. Copy the secret template and edit only the copy:

   ```sh
   cp infra/k8s/secrets-template.yaml infra/k8s/secrets.local.yaml
   ```

   Fill in every `replace-with-*` value in `infra/k8s/secrets.local.yaml`. Do not commit that file.

3. Update `BIMP_PUBLIC_BASE_URL` and `BIMP_TAILSCALE_HOSTNAME` in `infra/k8s/configmap.yaml` for your tailnet name and host.

## Deploy to OrbStack/k3s

Apply the namespace first, then config, secrets, and workloads:

```sh
kubectl apply -f infra/k8s/namespace.yaml
kubectl apply -f infra/k8s/configmap.yaml
kubectl apply -f infra/k8s/secrets.local.yaml
kubectl apply -f infra/k8s/postgres-deployment.yaml
kubectl apply -f infra/k8s/minio-deployment.yaml
kubectl apply -f infra/k8s/backend-deployment.yaml
```

Check rollout state:

```sh
kubectl -n baby-agent get pods,svc,pvc
kubectl -n baby-agent rollout status deployment/bimp-postgres
kubectl -n baby-agent rollout status deployment/bimp-minio
kubectl -n baby-agent rollout status deployment/bimp-api
```

## macOS host port-forward

Run the port-forward on the macOS host where OrbStack/k3s is running. If your current context namespace is `baby-agent`:

```sh
kubectl port-forward svc/bimp-api 18080:8080
```

Or specify the namespace explicitly:

```sh
kubectl -n baby-agent port-forward svc/bimp-api 18080:8080
```

The API is then available locally at `http://127.0.0.1:18080`.

## Tailscale Serve, tailnet only

Do not create a public Kubernetes ingress or load balancer for this local setup. Use Tailscale Serve from the macOS host to make the forwarded service available only inside your tailnet:

```sh
tailscale serve --bg --https=443 http://127.0.0.1:18080
```

Confirm the serve config:

```sh
tailscale serve status
```

Use the resulting `https://<host>.<tailnet>.ts.net` URL as `BIMP_PUBLIC_BASE_URL`. Keep the `kubectl port-forward` process running while Tailscale Serve is active.

To stop access:

```sh
tailscale serve reset
```

This setup intentionally does not install the Tailscale Kubernetes operator and does not expose the service outside the tailnet.

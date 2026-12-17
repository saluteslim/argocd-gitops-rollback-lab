# Argo CD GitOps rollback lab

Break a Kubernetes readiness probe in Git, watch Argo CD sync the change while the rollout stalls, then recover with a Git revert. The baseline on `main` is healthy. This lab deliberately introduces a bad configuration, so use a disposable cluster only.

Tested from Cloud Shell on GKE Standard with Kubernetes `v1.36.6-gke.1146000` and Argo CD `v3.2.1`. A local cluster with Argo CD works for the walkthrough; no cloud account is required.

## Run it

1. Fork and clone this repository. Set `spec.source.repoURL` in your local copy of `application.yaml` to your fork. Argo CD must be able to read it.
2. Confirm `kubectl config current-context` points at your disposable cluster. With Argo CD installed in `argocd`, run:

   ```sh
   kubectl create namespace rollout-lab
   kubectl apply -f application.yaml
   kubectl -n argocd get application rollout-demo
   kubectl -n rollout-lab rollout status deployment/rollout-demo --timeout=90s
   kubectl -n rollout-lab run smoke --image=busybox:1.37.0 --restart=Never --command -- sleep 3600
   kubectl -n rollout-lab wait --for=condition=Ready pod/smoke --timeout=90s
   kubectl -n rollout-lab get endpointslice -l kubernetes.io/service-name=rollout-demo
   kubectl -n rollout-lab exec smoke -- wget -qO- http://rollout-demo
   ```

   Wait for both ready endpoints and a response of `baseline`. If the first Service request is refused just after the rollout, check the endpoints and retry.

3. Change only `readinessProbe.httpGet.path` in `manifests/demo.yaml` from `/` to `/readyz`. Keep the modified `application.yaml` out of this commit:

   ```sh
   git add manifests/demo.yaml
   git commit -m "Break readiness"
   BAD_SHA=$(git rev-parse HEAD)
   git push origin main
   kubectl -n argocd annotate application rollout-demo argocd.argoproj.io/refresh=hard --overwrite
   kubectl -n argocd get application rollout-demo
   kubectl -n rollout-lab get pods -l app=rollout-demo
   kubectl -n rollout-lab get events --sort-by=.lastTimestamp
   kubectl -n rollout-lab exec smoke -- wget -qO- http://rollout-demo
   ```

   At the bad revision, Argo CD can show `Synced` and `Progressing` together. The replacement Pod gets HTTP 404 on readiness, both old Pods stay ready, and the Service still returns `baseline`. Those requests are checks, not a guarantee of zero downtime.

4. Revert the bad commit in Git and let Argo CD apply the revert:

   ```sh
   git revert --no-edit "$BAD_SHA"
   git push origin main
   kubectl -n argocd annotate application rollout-demo argocd.argoproj.io/refresh=hard --overwrite
   kubectl -n argocd get application rollout-demo
   kubectl -n rollout-lab rollout status deployment/rollout-demo --timeout=90s
   kubectl -n rollout-lab get deployment rollout-demo -o jsonpath='{.spec.template.spec.containers[0].readinessProbe.httpGet.path}{"\n"}'
   kubectl -n rollout-lab exec smoke -- wget -qO- http://rollout-demo
   ```

   Wait for the revert revision to show `Synced` and `Healthy`, then confirm the probe is `/` and the response is `baseline`.

5. Remove the demo:

   ```sh
   kubectl -n argocd delete application rollout-demo
   kubectl delete namespace rollout-lab
   ```

   If you provisioned a cloud cluster just for the lab, delete it and confirm that its compute resources are gone.

## Optional: the Git transport used in the GKE test

The original test used an internal smart-HTTP endpoint rather than GitHub. [The small Go helper](tools/git-smart/main.go) delegates reads to Git's `git-http-backend`. It serves only `repo.git`, does not accept pushes, and needs no GitHub token. You don't need it when using your fork.

Build it with `go build -o git-smart tools/git-smart/main.go`. Point it at a directory containing an exported bare `repo.git`. Bind it to localhost for a preflight, for example `./git-smart 127.0.0.1:8080 /path/to/repos`. Keep it off the public internet.

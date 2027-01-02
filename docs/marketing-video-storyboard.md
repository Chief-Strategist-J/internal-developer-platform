# Marketing video storyboard (draft, 2027-01-02)

One scene per feature. Show a scene only after it has worked on screen with real data. A caption must not claim more than the recording shows.

Each scene: the screen, one real action, one caption.

| # | Feature | Action to record | Caption | Before recording |
|---|---|---|---|---|
| 0 | Opening | Sign in, cluster overview | One place to build, ship and run your services | not verified |
| **Build** |||||
| 1 | Source control | Connect GitHub, pick a repository | Your repository, connected | token must be entered again |
| 2 | Service templates | Create a service from a template | New services start from your standards | policy settings untested |
| 3 | Service catalog | Open a service, owners and dependencies | Know what runs and who owns it | not verified |
| 4 | Image security | Scan result for an image | See what is inside before it ships | not verified |
| **Ship** |||||
| 5 | Quick deploy and deployments | Deploy an image | From image to running service | worked through the API only |
| 6 | Deployment strategies | Canary or blue-green rollout | Release a little at a time | never succeeded through the portal |
| 7 | Automated rollback | Rollback a bad release | Back to the last good version | API only; may open a real revert PR (owner decision) |
| 8 | GitOps reconciliation | Drift and sync of an Argo CD app | Git says what runs | no Argo CD application chosen |
| 9 | Environments | Create a preview environment | An environment per change | not verified |
| **Infrastructure** |||||
| 10 | Kubernetes workloads | Workloads, pods, logs | Your clusters, readable | not verified |
| 11 | Server deployment | Connect a server, view logs | Plain servers too | not verified |
| 12 | Infrastructure as code | Terraform programs and a plan. No apply | Infrastructure changes, reviewed | needs a runner; apply cannot be confirmed |
| 13 | Self-service provisioning | Provision a cluster or cloud resource, voting round | Clusters and cloud resources from one place | needs a GCP connection; no request/approve screen exists |
| 14 | Autoscaling | Evaluate a scaling plan | Check a scaling plan before you rely on it | evaluates only; nothing is saved or applied |
| 15 | Routing | Routes to a service | Traffic where you want it | not verified |
| 16 | Service mesh | Mesh dependencies | See who calls whom | needs a mesh and settings |
| 17 | Disaster recovery | Create a recovery plan | Write down how you recover | drills and live RPO have no backend |
| **Operate** |||||
| 18 | Observability | Logs, latency, uptime, status page | One view of health | needs Prometheus and Loki connections |
| 19 | Health checks | A check and its history | Know it is up | not verified |
| 20 | SLO management | Error budget | Reliability as a number | not verified |
| 21 | Incident management | Open an incident, on-call | The right person, fast | not verified |
| **Govern** |||||
| 22 | Identity | Members and offboarding | People in, people out | reads timed out under load |
| 23 | Role-based access | Role matrix, access request | Only the access needed | not verified |
| 24 | Secrets | Add and rotate a test secret (value hidden) | Secrets stay secret | not verified |
| 25 | Policy as code | A blocked deployment | Rules that enforce themselves | not verified |
| 26 | Platform regime | Regime settings | Your operating rules in one place | not verified |
| 27 | Cost allocation | Cost by service | See where the money goes | needs cloud billing access |
| 28 | Audit trail | The events from the scenes above | Deployments and secret changes, on record | identity, roles, incidents, SLO, policy and cost events are not recorded |
| 29 | Closing | Overview, call to action | (owner to give) | - |

Left out: Developer portal (not built).

Never on screen: tokens, passwords, real customer names, private server addresses.

## Owner to decide
Product name: IDP. Voiceover and captions. Still open: call to action, target length, 16:9 or also vertical.

## Narration (draft; also the caption text)
Scene numbers match the table. Cut a line if its scene cannot be shown working. The closing has no call to action yet.

0. This is IDP. One place to build, ship and run your services.
1. Connect GitHub and pick your repository.
2. Start new services from your own templates.
3. The service catalog shows what runs, and who owns it.
4. Scan images and see what is inside before it ships.
5. Deploy an image as a running service.
6. Release gradually with canary and blue-green strategies.
7. A bad release? Roll back to the last good version.
8. Keep clusters in step with what is in Git.
9. Create an environment for each change.
10. Read your Kubernetes workloads, pods and logs.
11. Connect plain servers and follow their logs.
12. Review infrastructure changes with a Terraform plan.
13. Provision clusters and cloud resources from one place.
14. Check a scaling plan before you rely on it.
15. Send traffic where you want it.
16. See which services call each other.
17. Write your disaster recovery plan.
18. Logs, latency, uptime and status pages in one view.
19. Health checks tell you what is up.
20. Track reliability with service level objectives.
21. Open incidents and reach the person on call.
22. Manage members, including offboarding.
23. Give each person only the access they need.
24. Keep secrets secret, and rotate them.
25. Policies stop deployments that break your rules.
26. Keep your platform operating rules in one place.
27. See what each service costs.
28. Deployments and secret changes are on the audit trail.
29. IDP. Build, ship and run, in one place.

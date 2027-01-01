/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP CLI HELP & SHELL COMPLETION

 1. Role:
    - Serves per-command help pages and bash/zsh/fish autocomplete scripts under `idp help`.
    - Keeps top-level operational commands strictly backward-compatible while supporting `--help`.
 2. Invariants:
    - Zero inline comments below this header; <= 30 lines per function.
    - Pure template constants; never mutates cluster or local state.
*/
package main

import (
	"fmt"
	"strings"
)

const usageOverview = `Usage: idp <command> [subcommand] [args]

Commands:
  install [cluster|--bootstrap-gcp]  Install dependencies, cluster, platform stack, and port-forwards
  start [stack|local [target]]       Start cluster stack or local api/frontend for rapid testing
  stop [stack|local [target]]        Stop cluster/forwards or local dev processes
  deploy <dir-or-image> [flags]      Build/load Dockerfile or image and deploy via orchestrator
  view [local]                       Open the Developer Portal (auto-starts local UI if needed)
  run [script] [args]                List or run any repository script (check, test, deploy, ...)
  ai                                 Reserved for future terminal chat integration
  <resource> <action> [args]         Cluster management API; resources: cluster node namespace workload pod service ingress network-policy endpoints storage-class pv pvc config-map secret local-cluster provision cloud-resource
                                     (see 'idp help <resource>')
  help [command|completion <shell>]  Show command help or generate shell autocomplete scripts
`

const helpInstallText = `Usage: idp install [--force] [--bootstrap-gcp ...]

Install local prerequisites (docker, kubectl, kind), provision the Kind cluster,
install addons, load images, apply Kustomize manifests, run migrations, and start
durable port-forwards. Already-healthy components and addons are skipped unless --force is set.

It asks for the cluster name, and for a new cluster its network (standard, or Cilium with
Hubble to see network flows) and the ports on this computer. It then asks which parts to
install: web portal, monitoring, Argo CD, image scanner, ingress controller and metrics server.
Enter keeps the default. A part you skip is not removed if the cluster already has it.
A new installation gets its own random passwords and keys; existing ones are kept.

Options:
  --force            Re-apply cluster addons and restart workloads even if already healthy
  --bootstrap-gcp    Provision GCP control-plane service accounts via platform API
  -h, --help         Show this help text
`

const helpStartText = `Usage: idp start

Modes:
  In the source folder it runs scripts/run/dev.sh, which asks what to run and how (Ctrl+C stops it).
  Without the source it starts the installed cluster and its port-forwards.
`

const helpStopText = `Usage: idp stop [stack | local [api|frontend|all]]

Modes:
  stack (default)    Stop local dev processes, supervised port-forwards, and Kind cluster
  local [target]     Stop only locally started dev processes (all, api, frontend)
`

const helpDeployText = `Usage: idp deploy <dir-or-image> [flags]

Flags:
  --name <string>        Service name override
  --env <string>         Target environment (default: staging)
  --namespace <string>   Target namespace (default: env)
  --tenant <string>      Tenant ID (default: IDP_TENANT_ID or DEV_TENANT_ID, else tenant-fintech)

Repository, branch and commit are read from the git remote of the folder and linked automatically.
  --port <int>           Container port (default: Dockerfile EXPOSE or 8080)
  --replicas <int>       Replica count (default: 1)
  --strategy <string>    Deployment strategy (default: rolling)
  --dockerfile <path>    Dockerfile to build, relative to the directory (default: auto-detected; fails with the list when several exist)
  --build-mode <mode>    local (default, docker build on this machine) or ci (premium, not available yet)
`

const helpViewText = `Usage: idp view [local]

Checks whether the Developer Portal is already healthy on portalURL()/healthcheck.
If healthy, opens the browser immediately without restarting tunnels.
Otherwise connects to the cluster portal or falls back to starting the local frontend
(forced with 'idp view local') when the cluster portal is absent or not built.
`

const helpAIText = `Usage: idp ai

Reserved for future terminal chat integration.
`

const helpRootText = `Usage: idp help [command | completion <bash|zsh|fish>]

Examples:
  idp help start
  idp start --help
  source <(idp help completion bash)
  idp help completion zsh > "${fpath[1]}/_idp"
  idp help completion fish > ~/.config/fish/completions/idp.fish
`

const bashCompletionScript = `_idp_complete() {
  local cur prev cmd sub
  COMPREPLY=()
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"
  cmd="${COMP_WORDS[1]}"
  sub="${COMP_WORDS[2]}"
  if [[ ${COMP_CWORD} -eq 1 ]]; then
    COMPREPLY=( $(compgen -W "install start stop deploy view run ai help cluster node namespace workload pod service ingress network-policy endpoints storage-class pv pvc config-map secret local-cluster provision cloud-resource" -- "${cur}") )
    return 0
  fi
  case "${cmd}" in
    install)
      COMPREPLY=( $(compgen -W "--force --bootstrap-gcp --gcp-project --gcp-folder --gcp-runtime-sa --gcp-topology --config --dry-run --yes --help" -- "${cur}") )
      ;;
    start|stop)
      if [[ ${COMP_CWORD} -eq 2 ]]; then
        COMPREPLY=( $(compgen -W "stack local --help" -- "${cur}") )
      elif [[ "${sub}" == "local" && ${COMP_CWORD} -eq 3 ]]; then
        COMPREPLY=( $(compgen -W "all api frontend --help" -- "${cur}") )
      fi
      ;;
    view)
      COMPREPLY=( $(compgen -W "local --help" -- "${cur}") )
      ;;
    deploy)
      COMPREPLY=( $(compgen -W "--name --env --namespace --tenant --port --replicas --strategy --help" -- "${cur}") )
      ;;
    help)
      if [[ ${COMP_CWORD} -eq 2 ]]; then
        COMPREPLY=( $(compgen -W "install start stop deploy view run ai completion cluster node namespace workload pod service ingress network-policy endpoints storage-class pv pvc config-map secret local-cluster provision cloud-resource" -- "${cur}") )
      elif [[ "${sub}" == "completion" && ${COMP_CWORD} -eq 3 ]]; then
        COMPREPLY=( $(compgen -W "bash zsh fish" -- "${cur}") )
      fi
      ;;
  esac
}
complete -F _idp_complete idp
`

const zshCompletionScript = `#compdef idp
_idp() {
  local -a commands
  commands=(
    'install:Install dependencies, cluster, platform stack, and port-forwards'
    'start:Start cluster stack or local api/frontend'
    'stop:Stop cluster/forwards or local dev processes'
    'deploy:Build/load Dockerfile or image and deploy via orchestrator'
    'view:Open the Developer Portal'
    'ai:Reserved for future terminal chat integration'
    'help:Show help or generate shell completion'
  )
  _arguments '1:command:->cmd' '2:subcommand:->sub' '3:target:->tgt'
  case $state in
    cmd) _describe 'command' commands ;;
    sub)
      case $words[2] in
        start|stop) _values 'mode' stack local --help ;;
        view) _values 'mode' local --help ;;
        install) _values 'flags' --force --bootstrap-gcp --help ;;
        deploy) _values 'flags' --name --env --namespace --tenant --port --replicas --strategy --dockerfile --build-mode --help ;;
        help) _values 'topic' install start stop deploy view run ai completion ;;
      esac ;;
    tgt)
      if [[ $words[2] == "help" && $words[3] == "completion" ]]; then
        _values 'shell' bash zsh fish
      elif [[ ($words[2] == "start" || $words[2] == "stop") && $words[3] == "local" ]]; then
        _values 'target' all api frontend
      fi ;;
  esac
}
compdef _idp idp
`

const fishCompletionScript = `complete -c idp -f
complete -c idp -n '__fish_use_subcommand' -a 'install start stop deploy view run ai help cluster node namespace workload pod service ingress network-policy endpoints storage-class pv pvc config-map secret local-cluster provision cloud-resource'
complete -c idp -n '__fish_seen_subcommand_from install' -l force -l bootstrap-gcp -l help
complete -c idp -n '__fish_seen_subcommand_from start stop; and not __fish_seen_subcommand_from stack local' -a 'stack local'
complete -c idp -n '__fish_seen_subcommand_from start stop; and __fish_seen_subcommand_from local' -a 'all api frontend'
complete -c idp -n '__fish_seen_subcommand_from view' -a 'local'
complete -c idp -n '__fish_seen_subcommand_from deploy' -l name -l env -l namespace -l tenant -l port -l replicas -l strategy -l help
complete -c idp -n '__fish_seen_subcommand_from help; and not __fish_seen_subcommand_from completion' -a 'install start stop deploy view run ai completion'
complete -c idp -n '__fish_seen_subcommand_from help; and __fish_seen_subcommand_from completion' -a 'bash zsh fish'
`

func hasHelpFlag(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func runHelpCommand(args []string) error {
	if len(args) == 0 {
		fmt.Print(usageOverview)
		return nil
	}
	if args[0] == "completion" {
		return runCompletionCommand(args[1:])
	}
	return printCommandHelp(args[0])
}

func printCommandHelp(cmd string) error {
	switch strings.ToLower(strings.TrimSpace(cmd)) {
	case "install":
		fmt.Print(helpInstallText)
	case "start":
		fmt.Print(helpStartText)
	case "stop":
		fmt.Print(helpStopText)
	case "deploy":
		fmt.Print(helpDeployText)
	case "view":
		fmt.Print(helpViewText)
	case "ai":
		fmt.Print(helpAIText)
	case "help":
		fmt.Print(helpRootText)
	default:
		if text, ok := resourceHelp(strings.ToLower(strings.TrimSpace(cmd))); ok {
			fmt.Print(text)
			return nil
		}
		fmt.Print(usageOverview)
		return fmt.Errorf("unknown help topic: %s", cmd)
	}
	return nil
}

func runCompletionCommand(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: idp help completion <bash|zsh|fish>")
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "bash":
		fmt.Print(bashCompletionScript)
	case "zsh":
		fmt.Print(zshCompletionScript)
	case "fish":
		fmt.Print(fishCompletionScript)
	default:
		return fmt.Errorf("unsupported shell %q (supported: bash, zsh, fish)", args[0])
	}
	return nil
}

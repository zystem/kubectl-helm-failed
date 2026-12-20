// Package cli is the command line of kubectl helm-failed.
package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/zystem/kubectl-helm-failed/internal/fix"
	"github.com/zystem/kubectl-helm-failed/internal/helmrel"
)

// Build information, set by -ldflags.
var (
	Version = "dev"
	Commit  = "unknown"
)

// Env is what Run needs from the outside, so that tests can replace it.
type Env struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// StdinIsTTY says whether Stdin is a terminal (fzf is used only then).
	StdinIsTTY bool
	// Client builds the Kubernetes client for the given kubeconfig path and context.
	Client func(kubeconfig, context string) (kubernetes.Interface, error)
	// PollInterval is passed to the repair (zero: the default).
	PollInterval time.Duration
	// Getenv reads the environment.
	Getenv func(string) string
	// Pick lets a test replace the menu. Nil means the real menu.
	Pick func(items []string) (int, error)
}

// DefaultEnv is the environment of the real program.
func DefaultEnv() Env {
	st, err := os.Stdin.Stat()
	tty := err == nil && st.Mode()&os.ModeCharDevice != 0
	return Env{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, StdinIsTTY: tty,
		Client: newClient, Getenv: os.Getenv}
}

func newClient(kubeconfig, kctx string) (kubernetes.Interface, error) {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfig != "" {
		rules.ExplicitPath = kubeconfig
	}
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules,
		&clientcmd.ConfigOverrides{CurrentContext: kctx}).ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("kubeconfig: %w", err)
	}
	// Server warnings (for example PodSecurity) are printed the way kubectl prints them,
	// once each, not as a log line of client-go.
	cfg.WarningHandler = rest.NewWarningWriter(os.Stderr, rest.WarningWriterOptions{Deduplicate: true})
	return kubernetes.NewForConfig(cfg)
}

const usage = `kubectl helm-failed: repair a Helm release that failed because Kubernetes refused to
patch a StatefulSet (a changed size in volumeClaimTemplates).

Usage:
  kubectl helm-failed [flags] [namespace/release]
  kubectl helm-failed version

Flags:
`

// Run runs the program and returns its exit code.
func Run(args []string, env Env) int {
	if err := run(args, env); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		_, _ = fmt.Fprintln(env.Stderr, "error:", err)
		return 1
	}
	return 0
}

// options is what the command line says.
type options struct {
	kubeconfig, kctx, ns, backup string
	timeout                      time.Duration
	list, dry, yes, verbose      bool
	noReady                      bool
	wantNS, wantName             string
}

// parseArgs reads the flags and the one optional argument namespace/release.
func parseArgs(args []string, env Env) (*options, error) {
	fs := flag.NewFlagSet("kubectl helm-failed", flag.ContinueOnError)
	fs.SetOutput(env.Stderr)
	var (
		kubeconfig = fs.String("kubeconfig", "", "path to the kubeconfig (default: $KUBECONFIG or ~/.kube/config)")
		kctx       = fs.String("context", "", "kubeconfig context (default: the current one)")
		ns         = fs.String("n", "", "namespace (default: all namespaces)")
		backup     = fs.String("backup-dir", "", "where the backup of the StatefulSet goes (default: $XDG_STATE_HOME/kubectl-helm-failed)")
		timeout    = fs.Duration("timeout", 10*time.Minute, "longest wait for each step that waits")
		list       = fs.Bool("list", false, "only list the failed releases")
		dry        = fs.Bool("dry-run", false, "only show the plan")
		yes        = fs.Bool("yes", false, "do not ask for confirmation")
		verbose    = fs.Bool("v", false, "show the full error text of Helm (it can be very long)")
		noReady    = fs.Bool("no-wait-ready", false, "do not wait for the replicas to be ready at the end")
	)
	fs.Usage = func() {
		_, _ = fmt.Fprint(env.Stderr, usage)
		fs.PrintDefaults()
	}
	fs.StringVar(ns, "namespace", "", "same as -n")
	fs.BoolVar(verbose, "verbose", false, "same as -v")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if fs.NArg() > 1 {
		return nil, errors.New("at most one argument: namespace/release")
	}
	var wantNS, wantName string
	if fs.NArg() == 1 {
		var ok bool
		wantNS, wantName, ok = strings.Cut(fs.Arg(0), "/")
		if !ok || wantNS == "" || wantName == "" {
			return nil, fmt.Errorf("argument %q is not namespace/release", fs.Arg(0))
		}
		if *ns != "" && *ns != wantNS {
			return nil, fmt.Errorf("-n %s and argument %s name different namespaces", *ns, fs.Arg(0))
		}
		*ns = wantNS
	}
	o := &options{kubeconfig: *kubeconfig, kctx: *kctx, ns: *ns, backup: *backup, timeout: *timeout,
		list: *list, dry: *dry, yes: *yes, verbose: *verbose, noReady: *noReady, wantNS: wantNS, wantName: wantName}
	return o, nil
}

func run(args []string, env Env) error {
	if len(args) == 1 && args[0] == "version" {
		_, _ = fmt.Fprintf(env.Stdout, "kubectl-helm_failed version %s commit %s\n", Version, Commit)
		return nil
	}
	o, err := parseArgs(args, env)
	if err != nil {
		return err
	}
	wantNS, wantName := o.wantNS, o.wantName

	cs, err := env.Client(o.kubeconfig, o.kctx)
	if err != nil {
		return err
	}
	ctx := context.Background()
	rels, err := helmrel.ListFailed(ctx, cs, o.ns)
	if err != nil {
		return err
	}
	if wantName != "" {
		if rels, err = onlyNamed(rels, wantNS, wantName); err != nil {
			return err
		}
	}
	if len(rels) == 0 {
		_, _ = fmt.Fprintln(env.Stdout, "no Helm release has a failed newest revision")
		return nil
	}

	// Which of them can this tool repair? Build changes nothing in the cluster.
	cands := make([]cand, len(rels))
	for i, r := range rels {
		pl, err := fix.Build(ctx, cs, r)
		cands[i] = cand{r, pl, err}
	}
	line := func(c cand) string {
		head := fmt.Sprintf("%s/%s\trevision %d\t", c.rel.Namespace, c.rel.Name, c.rel.Version)
		if c.err == nil {
			return head + "fixable\t" + c.plan.Sizes()
		}
		return head + "not fixable\t" + c.rel.Short() + ": " + c.err.Error()
	}
	showFull := func(c cand) {
		if o.verbose {
			_, _ = fmt.Fprintf(env.Stdout, "  full error of Helm: %s\n", c.rel.Description)
		}
	}

	if o.list {
		for _, c := range cands {
			_, _ = fmt.Fprintln(env.Stdout, line(c))
			showFull(c)
		}
		return nil
	}

	var fixable []cand
	for _, c := range cands {
		if c.err == nil {
			fixable = append(fixable, c)
		}
	}
	if wantName != "" {
		c := cands[0]
		if c.err != nil {
			showFull(c)
			return fmt.Errorf("%s/%s: %s: %w", c.rel.Namespace, c.rel.Name, c.rel.Short(), c.err)
		}
	} else {
		if len(fixable) == 0 {
			for _, c := range cands {
				_, _ = fmt.Fprintln(env.Stdout, line(c))
				showFull(c)
			}
			return errors.New("no failed release can be repaired by this tool (see above; -v shows the full error of Helm)")
		}
		if n := len(cands) - len(fixable); n > 0 {
			_, _ = fmt.Fprintf(env.Stdout, "%d more failed release(s) cannot be repaired by this tool: see --list\n", n)
		}
	}

	chosen, err := choose(fixable, env)
	if err != nil {
		return err
	}
	plan := chosen.plan
	plan.Describe(env.Stdout)
	if o.dry {
		return nil
	}
	if plan.NothingToDo() {
		return nil
	}
	if !o.yes {
		_, _ = fmt.Fprint(env.Stdout, "\nDo it? [y/N] ")
		line, _ := bufio.NewReader(env.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
			_, _ = fmt.Fprintln(env.Stdout, "nothing was changed")
			return nil
		}
	}
	dir, err := backupDir(o.backup, env.Getenv)
	if err != nil {
		return err
	}
	err = fix.Execute(ctx, cs, plan, fix.Options{BackupDir: dir, Timeout: o.timeout,
		PollInterval: env.PollInterval, WaitReady: !o.noReady, Out: env.Stdout})
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(env.Stdout, "\nDone. Run your deploy (helm upgrade or helmfile apply) again: there is no diff left in the StatefulSet,\nand release %s/%s becomes deployed.\n", plan.Namespace, plan.Release.Name)
	return nil
}

// cand is a failed release and what Build said about it.
type cand struct {
	rel  *helmrel.Release
	plan *fix.Plan
	err  error
}

// choose takes the only fixable release, or lets the user pick one.
func choose(fixable []cand, env Env) (cand, error) {
	if len(fixable) == 1 {
		return fixable[0], nil
	}
	items := make([]string, len(fixable))
	for i, c := range fixable {
		items[i] = fmt.Sprintf("%s/%s (revision %d)  %s", c.rel.Namespace, c.rel.Name, c.rel.Version, c.plan.Sizes())
	}
	pick := env.Pick
	if pick == nil {
		pick = func(items []string) (int, error) { return menu(items, env) }
	}
	i, err := pick(items)
	if err != nil {
		return cand{}, err
	}
	return fixable[i], nil
}

// onlyNamed keeps the releases that have the given name.
func onlyNamed(rels []*helmrel.Release, ns, name string) ([]*helmrel.Release, error) {
	var one []*helmrel.Release
	for _, r := range rels {
		if r.Name == name {
			one = append(one, r)
		}
	}
	if len(one) == 0 {
		return nil, fmt.Errorf("release %s/%s has no failed newest revision", ns, name)
	}
	return one, nil
}

func backupDir(flagValue string, getenv func(string) string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	if x := getenv("XDG_STATE_HOME"); x != "" {
		return filepath.Join(x, "kubectl-helm-failed"), nil
	}
	home := getenv("HOME")
	if home == "" {
		return "", errors.New("cannot find a place for the backup: set --backup-dir")
	}
	return filepath.Join(home, ".local", "state", "kubectl-helm-failed"), nil
}

// menu lets the user choose: fzf when it is on PATH and stdin is a terminal, else a numbered list.
func menu(items []string, env Env) (int, error) {
	if env.StdinIsTTY {
		if path, err := exec.LookPath("fzf"); err == nil {
			cmd := exec.Command(path, "--prompt", "release> ", "--height", "40%", "--reverse") //nolint:gosec // path is the result of LookPath("fzf"); every argument is a constant
			cmd.Stdin = strings.NewReader(strings.Join(items, "\n") + "\n")
			cmd.Stderr = env.Stderr
			out, err := cmd.Output()
			if err != nil {
				return 0, errors.New("no release chosen")
			}
			got := strings.TrimSpace(string(out))
			for i, it := range items {
				if it == got {
					return i, nil
				}
			}
			return 0, errors.New("no release chosen")
		}
	}
	for i, it := range items {
		_, _ = fmt.Fprintf(env.Stdout, "%3d) %s\n", i+1, it)
	}
	_, _ = fmt.Fprint(env.Stdout, "Number: ")
	line, _ := bufio.NewReader(env.Stdin).ReadString('\n')
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(items) {
		return 0, errors.New("no release chosen")
	}
	return n - 1, nil
}

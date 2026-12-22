package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
	"sigs.k8s.io/yaml"

	cloudafrica "github.com/CloudAfrica/cloudafrica-go"

	"github.com/CloudAfrica/cloudafrica-cli/internal/profile"
)

// execAPIVersion is the client-go exec credential version the token route
// answers in, and the one the rewritten kubeconfig asks kubectl for.
const execAPIVersion = "client.authentication.k8s.io/v1beta1"

// The remedies for a refused cluster token: tokenNotFoundHint for any
// credential, the other two for CLOUDAFRICA_TOKEN.
const (
	tokenNotFoundHint = "Check the cluster ID, and that you are an owner or admin of its account. " +
		"A service account cannot get a cluster token."
	tokenRefusedHint = "CLOUDAFRICA_TOKEN was refused; check that it is your own API token and has not expired."
	tokenScopeHint   = "CLOUDAFRICA_TOKEN was not granted protected:compute; use your own API token that has it, " +
		"then pair it with `CLOUDAFRICA_ELEVATION=$(ca auth elevate)`."
)

// execInstallHint is what kubectl prints when the exec command fails to start;
// pinned is the profile the kubeconfig pins, "" for CLOUDAFRICA_TOKEN, and
// savedToken whether it holds an API token, which cannot be elevated.
func execInstallHint(exe, pinned string, savedToken bool) string {
	elevate := exe + " auth elevate"
	if pinned != "" {
		elevate = profileCmd(elevate, pinned)
	}
	signIn := "Run `" + elevate + "`"
	if savedToken {
		signIn = "Write this kubeconfig again from a `ca auth login` sign-in"
	}
	return fmt.Sprintf("Needs the CloudAfrica CLI as `%s` on PATH (https://github.com/CloudAfrica/cloudafrica-cli). "+
		"%s, or set CLOUDAFRICA_TOKEN to your own API token with protected:compute and "+
		"CLOUDAFRICA_ELEVATION to the secret paired with it, then run kubectl again.", exe, signIn)
}

// mintRefusal adds to a refused mint the remedy the generic hint would miss.
func mintRefusal(s *session, err error) error {
	var ae *cloudafrica.APIError
	if !errors.As(err, &ae) {
		return err
	}
	switch {
	case ae.Status == http.StatusNotFound:
		return &hintedError{err: err, hint: tokenNotFoundHint}
	case ae.Status != http.StatusUnauthorized && ae.Status != http.StatusForbidden:
		return err
	case s.tokenProfile:
		// A token profile is never paired, so a new token would be refused too.
		return &hintedError{err: err, hint: "Profile " + s.name + " holds a saved API token, which cannot get a " +
			"cluster token. Run `ca k8s kubeconfig` again with a `ca auth login` sign-in under another profile, " +
			"or set CLOUDAFRICA_TOKEN to your own paired API token."}
	case s.envToken && ae.Status == http.StatusUnauthorized:
		return &hintedError{err: err, hint: tokenRefusedHint}
	case s.envToken && refusedScope(err) != "":
		return &hintedError{err: err, hint: tokenScopeHint}
	case s.envToken || s.name == profile.Default || (refusesScope(err) && s.limitedCannotFix(err)):
		return err
	}
	// kubectl runs this with the pinned profile, which the user's shell may not select.
	return &hintedError{err: err, hint: hint(err, false, false) + "\nThe sign-in is profile " + s.name +
		": add `--profile " + s.name + "` to the command."}
}

// exe is the name the CLI was run as, which kubectl runs again by PATH.
func (a *App) exe() string {
	if a.Exe == "" {
		return "ca"
	}
	return a.Exe
}

func (a *App) k8sToken() *cobra.Command {
	return &cobra.Command{
		Use:   "token CLUSTER_ID",
		Short: "Print a 15-minute cluster-admin token as a kubectl ExecCredential",
		Long: "Prints the ExecCredential JSON kubectl's exec plugin reads; `ca k8s kubeconfig` writes a kubeconfig " +
			"that runs this. It always prints JSON, whatever --output says. Only an account owner or admin can get one, " +
			"with protected:compute: from a `ca auth login` sign-in after `ca auth elevate`, or from your own API " +
			"token in CLOUDAFRICA_TOKEN with its paired CLOUDAFRICA_ELEVATION. A service account cannot.",
		Args: exactArgs(1, "CLUSTER_ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.withSession(cmd.Context(), func(s *session) error {
				cred, err := mintClusterToken(cmd.Context(), s, args[0])
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(a.Stdout, "%s\n", cred)
				return err
			})
		},
	}
}

// mintClusterToken is the ExecCredential JSON for cluster id. An answer
// without a token and expiry (a replayed request answers an empty 200) is
// an error, so kubectl never reads an empty credential.
func mintClusterToken(ctx context.Context, s *session, id string) ([]byte, error) {
	r, err := s.client.API.CreateKubernetesClusterTokenWithResponse(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := cloudafrica.CheckResponse(r.HTTPResponse, r.Body); err != nil {
		return nil, mintRefusal(s, err)
	}
	c := r.JSON200
	if c == nil || c.Status == nil || c.Status.Token == nil || *c.Status.Token == "" ||
		c.Status.ExpirationTimestamp == nil || *c.Status.ExpirationTimestamp == "" {
		return nil, errors.New("the API answered without a cluster token; run the command again")
	}
	return json.Marshal(map[string]any{
		"apiVersion": execAPIVersion,
		"kind":       "ExecCredential",
		"status":     map[string]string{"token": *c.Status.Token, "expirationTimestamp": *c.Status.ExpirationTimestamp},
	})
}

func (a *App) k8sKubeconfig() *cobra.Command {
	var managedVPN bool
	cmd := &cobra.Command{
		Use:   "kubeconfig CLUSTER_ID",
		Short: "Print a kubeconfig for a cluster that gets its token from `ca k8s token`",
		Long: "Prints the cluster's kubeconfig as YAML, whatever --output says, with its user running `ca k8s token` " +
			"in place of the downloaded shell and curl command, so it also works on Windows. Save it and point " +
			"KUBECONFIG at it. kubectl then needs an elevated sign-in or a paired token (see `ca k8s token " +
			"--help`); the kubeconfig itself holds no credential. It pins CLOUDAFRICA_ENDPOINT to the API it came from, and CLOUDAFRICA_PROFILE to the profile " +
			"whose sign-in fetched it.",
		Args: exactArgs(1, "CLUSTER_ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			return a.withSession(cmd.Context(), func(s *session) error {
				var body []byte
				var hr *http.Response
				if managedVPN {
					r, err := s.client.API.GetKubernetesClusterManagedVpnKubeconfigWithResponse(cmd.Context(), id)
					if err != nil {
						return err
					}
					hr, body = r.HTTPResponse, r.Body
				} else {
					r, err := s.client.API.GetKubernetesClusterKubeconfigWithResponse(cmd.Context(), id)
					if err != nil {
						return err
					}
					hr, body = r.HTTPResponse, r.Body
				}
				if err := cloudafrica.CheckResponse(hr, body); err != nil {
					return err
				}
				if hr.StatusCode != http.StatusOK || len(body) == 0 {
					return fmt.Errorf("HTTP %d with no kubeconfig", hr.StatusCode)
				}
				out, err := rewriteKubeconfig(body, a.exe(), id, s.endpoint, s.name, s.tokenProfile)
				if err != nil {
					return err
				}
				_, err = a.Stdout.Write(out)
				return err
			})
		},
	}
	cmd.Flags().BoolVar(&managedVPN, "managed-vpn", false, "the kubeconfig that reaches the cluster over the account's Managed VPN")
	return cmd
}

// credentialFields are the kubeconfig user fields that hold or point at a
// credential other than exec.
var credentialFields = []string{"token", "tokenFile", "client-certificate", "client-certificate-data", "client-key",
	"client-key-data", "username", "password", "auth-provider"}

// rewriteKubeconfig replaces the exec command of every user in kubeconfig
// with `<exe> k8s token <id>`, run against endpoint with the sign-in of the pinned
// profile ("" for CLOUDAFRICA_TOKEN). A user holding one of
// credentialFields is refused, so the output never carries a credential, and so
// is a kubeconfig with no exec user: kubectl would sign in some other way
// than this command says.
func rewriteKubeconfig(kubeconfig []byte, exe, id, endpoint, pinned string, savedToken bool) ([]byte, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(kubeconfig, &doc); err != nil {
		return nil, fmt.Errorf("reading the kubeconfig: %w", err)
	}
	users, _ := doc["users"].([]any)
	rewritten := 0
	for _, u := range users {
		named, _ := u.(map[string]any)
		user, _ := named["user"].(map[string]any)
		var held []string
		for _, k := range credentialFields {
			if _, ok := user[k]; ok {
				held = append(held, k)
			}
		}
		if len(held) > 0 {
			return nil, fmt.Errorf("the kubeconfig's user %v carries %s, which `ca k8s token` does not replace",
				named["name"], strings.Join(held, ", "))
		}
		if user["exec"] == nil {
			continue
		}
		env := []map[string]string{{"name": "CLOUDAFRICA_ENDPOINT", "value": endpoint}}
		if pinned != "" {
			env = append(env, map[string]string{"name": "CLOUDAFRICA_PROFILE", "value": pinned})
		}
		user["exec"] = map[string]any{
			"apiVersion":      execAPIVersion,
			"command":         exe,
			"args":            []string{"k8s", "token", id},
			"env":             env,
			"interactiveMode": "Never",
			"installHint":     execInstallHint(exe, pinned, savedToken),
		}
		rewritten++
	}
	if rewritten == 0 {
		return nil, errors.New("the kubeconfig has no exec user to point at `ca k8s token`")
	}
	return yaml.Marshal(doc)
}

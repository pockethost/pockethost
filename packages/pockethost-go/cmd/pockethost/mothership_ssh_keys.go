package main

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// registerSSHKeyHooks checks the SSH keys users add for file access: one ssh-ed25519 key, a SHA256 fingerprint, and
// instances the user owns (or all of them). The key's owner is the signed-in user.
func registerSSHKeyHooks(app core.App) {
	app.OnRecordCreateRequest("ssh_keys").Bind(&hook.Handler[*core.RecordRequestEvent]{
		Func: func(e *core.RecordRequestEvent) error {
			if e.Auth == nil {
				return apis.NewBadRequestError("Authentication required.", nil)
			}
			e.Record.Set("user", e.Auth.Id)
			if err := validateSSHKeyRecord(e.App, e.Record, e.Auth.Id); err != nil {
				return err
			}
			return e.Next()
		},
	})
	app.OnRecordUpdateRequest("ssh_keys").Bind(&hook.Handler[*core.RecordRequestEvent]{
		Func: func(e *core.RecordRequestEvent) error {
			if e.Auth == nil {
				return apis.NewBadRequestError("Authentication required.", nil)
			}
			if e.Record.GetString("user") != e.Auth.Id {
				return apis.NewForbiddenError("You can only update your own SSH keys.", nil)
			}
			if err := validateSSHKeyRecord(e.App, e.Record, e.Auth.Id); err != nil {
				return err
			}
			return e.Next()
		},
	})
}

func validateSSHKeyRecord(app core.App, r *core.Record, authID string) error {
	normalized, err := parseSSHEd25519PublicKey(r.GetString("public_key"))
	if err != nil {
		return apis.NewBadRequestError(err.Error(), nil)
	}
	r.Set("public_key", normalized)
	if !strings.HasPrefix(strings.TrimSpace(r.GetString("fingerprint")), "SHA256:") {
		return apis.NewBadRequestError("Invalid fingerprint.", nil)
	}
	all := r.GetBool("all_instances")
	ids := r.GetStringSlice("instances")
	if all {
		r.Set("instances", []string{})
		return nil
	}
	if len(ids) == 0 {
		return apis.NewBadRequestError("Select at least one instance or choose all instances.", nil)
	}
	for _, id := range ids {
		if owner, _ := instanceOwner(app, id); owner != authID {
			app.Logger().Info("ssh-keys: instance not owned", "instance", id, "auth", authID, "owner", owner)
			return apis.NewBadRequestError("One or more selected instances are not owned by you.", nil)
		}
	}
	return nil
}

const sshEd25519 = "ssh-ed25519"

var sshBase64Re = regexp.MustCompile(`^[A-Za-z0-9+/]+=*$`)

// parseSSHEd25519PublicKey checks one `ssh-ed25519 <base64> [comment]` line and returns it with single spaces (same
// rules as packages/server/src/common/sshPublicKey.ts, which the file-access server uses).
func parseSSHEd25519PublicKey(input string) (string, error) {
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(input), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return "", errors.New("Public key is required.")
	}
	if len(lines) > 1 {
		return "", errors.New("Paste a single public key line only.")
	}
	parts := strings.Fields(lines[0])
	if len(parts) < 2 {
		return "", errors.New("Public key must look like: ssh-ed25519 AAAA… comment")
	}
	if parts[0] != sshEd25519 {
		return "", errors.New("Only ssh-ed25519 public keys are supported.")
	}
	data := parts[1]
	if len(data)%4 == 1 || !sshBase64Re.MatchString(data) {
		return "", errors.New("Public key base64 is invalid.")
	}
	wire, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(data, "="))
	if err != nil {
		return "", errors.New("Public key base64 is invalid.")
	}
	// string "ssh-ed25519" + string <32-byte key>, each with a 4-byte big-endian length
	if len(wire) != 4+len(sshEd25519)+4+32 {
		return "", errors.New("Invalid Ed25519 public key length.")
	}
	if binary.BigEndian.Uint32(wire) != uint32(len(sshEd25519)) {
		return "", errors.New("Invalid public key encoding.")
	}
	if string(wire[4:4+len(sshEd25519)]) != sshEd25519 {
		return "", errors.New("Public key algorithm must be ssh-ed25519.")
	}
	if binary.BigEndian.Uint32(wire[4+len(sshEd25519):]) != 32 {
		return "", errors.New("Invalid Ed25519 public key length.")
	}
	out := sshEd25519 + " " + data
	if comment := strings.Join(parts[2:], " "); comment != "" {
		out += " " + comment
	}
	return out, nil
}

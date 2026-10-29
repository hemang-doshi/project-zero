package agents

import (
	"path"
	"path/filepath"
	"strings"

	"projectzero.local/zero/core/runtime"
)

// Pattern derives the grant capability and pattern for a permission request.
// ok is false when the request is not grantable, so the owner is always asked:
// unknown kind, shell metacharacters or fewer than two tokens in a command, or
// anything but exactly one path inside projectRoot (the root itself excluded).
// Path patterns have glob characters escaped so a grant is exact.
func Pattern(req PermissionRequest, projectRoot string) (capability, pattern string, ok bool) {
	capability = "agent.tool." + req.ToolKind
	switch req.ToolKind {
	case "execute":
		p := commandPattern(req.Command)
		return capability, p, p != ""
	case "edit", "delete", "move":
		rels, ok := relPaths(req.Paths, projectRoot)
		if !ok || len(rels) != 1 || rels[0] == "." {
			return capability, "", false
		}
		return capability, escapeGlob(rels[0]), true
	}
	return capability, "", false
}

func escapeGlob(s string) string {
	var b strings.Builder
	for _, c := range s {
		if strings.ContainsRune(`*?[\`, c) {
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// commandPattern returns "" for commands that must always be asked about.
func commandPattern(cmd string) string {
	if strings.ContainsAny(cmd, ";&|$`><()\n\r") {
		return ""
	}
	toks := strings.Fields(cmd)
	if len(toks) == 0 {
		return ""
	}
	n := 1
	for n < len(toks) && !stops(toks[n]) {
		n++
	}
	if n < 2 {
		return ""
	}
	return strings.Join(toks[:n], " ")
}

func stops(t string) bool {
	return strings.HasPrefix(t, "-") || strings.ContainsAny(t, "/.=")
}

func relPaths(paths []string, root string) ([]string, bool) {
	if len(paths) == 0 {
		return nil, false
	}
	root = filepath.Clean(root)
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		rel, err := filepath.Rel(root, filepath.Clean(p))
		if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, false
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out, true
}

// Decision is the policy outcome for one permission request.
type Decision struct {
	Option      string
	By          string
	GrantTarget string
	Ask         bool
}

// Decide applies owner grants: DENIED beats allow; no match (or no usable
// option) means ask the owner.
func Decide(grants []runtime.Grant, project string, req PermissionRequest, root string) Decision {
	capability, pattern, ok := Pattern(req, root)
	if !ok {
		return Decision{Ask: true}
	}
	var rels []string
	if capability != "agent.tool.execute" {
		rels, _ = relPaths(req.Paths, root)
	}
	prefix := project + ":"
	var allowed *runtime.Grant
	for i, g := range grants {
		if g.Capability != capability || !strings.HasPrefix(g.Target, prefix) {
			continue
		}
		if !matches(capability, strings.TrimPrefix(g.Target, prefix), pattern, rels) {
			continue
		}
		switch g.State {
		case "DENIED":
			if o := firstOption(req.Options, "reject_once"); o != "" {
				return Decision{Option: o, By: "grant", GrantTarget: g.Target}
			}
			return Decision{Ask: true}
		case "ALWAYS_ALLOWED", "SESSION_ALLOWED":
			if allowed == nil {
				allowed = &grants[i]
			}
		}
	}
	if allowed != nil {
		o := firstOption(req.Options, "allow_once")
		if o == "" {
			o = firstOption(req.Options, "allow_always")
		}
		if o != "" {
			return Decision{Option: o, By: "grant", GrantTarget: allowed.Target}
		}
	}
	return Decision{Ask: true}
}

func matches(capability, grantPattern, pattern string, rels []string) bool {
	if capability == "agent.tool.execute" {
		return grantPattern == pattern
	}
	for _, rel := range rels {
		if m, err := path.Match(grantPattern, rel); err != nil || !m {
			return false
		}
	}
	return len(rels) > 0
}

func firstOption(opts []PermissionOption, kind string) string {
	for _, o := range opts {
		if o.Kind == kind {
			return o.ID
		}
	}
	return ""
}

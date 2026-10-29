package agents

import (
	"context"
	"testing"
	"time"

	"projectzero.local/zero/core/runtime"
)

var opts = []PermissionOption{{ID: "a1", Kind: "allow_once"}, {ID: "r1", Kind: "reject_once"}}

func TestPatternExecute(t *testing.T) {
	for cmd, want := range map[string]string{
		"go test ./...":        "go test",
		"npm run build -- --x": "npm run build",
		"rm -rf /":             "rm",
		"./x.sh":               "./x.sh",
	} {
		c, p, ok := Pattern(PermissionRequest{ToolKind: "execute", Command: cmd}, "/p")
		if !ok || c != "agent.tool.execute" || p != want {
			t.Errorf("%q -> %q %q %v, want %q", cmd, c, p, ok, want)
		}
	}
}

func TestPatternEditOutsideRootRejected(t *testing.T) {
	_, p, ok := Pattern(PermissionRequest{ToolKind: "edit", Paths: []string{"/p/src/a.go"}}, "/p")
	if !ok || p != "src/a.go" {
		t.Fatalf("inside: %q %v", p, ok)
	}
	for _, bad := range []string{"/other/a.go", "/p/../etc/passwd", "/pp/a.go"} {
		if _, _, ok := Pattern(PermissionRequest{ToolKind: "edit", Paths: []string{"/p/src/a.go", bad}}, "/p"); ok {
			t.Errorf("%s accepted", bad)
		}
	}
}

func execReq(o []PermissionOption) PermissionRequest {
	return PermissionRequest{ToolKind: "execute", Command: "go test ./...", Options: o}
}

func TestDecideDenyBeatsAllow(t *testing.T) {
	g := []runtime.Grant{
		{Capability: "agent.tool.execute", Target: "zero:go test", State: "ALWAYS_ALLOWED"},
		{Capability: "agent.tool.execute", Target: "zero:go test", State: "DENIED"},
	}
	d := Decide(g, "zero", execReq(opts), "/p")
	if d.Ask || d.Option != "r1" || d.By != "grant" {
		t.Fatalf("%+v", d)
	}
	g = g[:1]
	if d = Decide(g, "zero", execReq(opts), "/p"); d.Option != "a1" || d.GrantTarget != "zero:go test" {
		t.Fatalf("%+v", d)
	}
	if d = Decide(g, "other", execReq(opts), "/p"); !d.Ask {
		t.Fatalf("other project: %+v", d)
	}
}

func TestDecideNoAllowOptionAsks(t *testing.T) {
	g := []runtime.Grant{{Capability: "agent.tool.execute", Target: "zero:go test", State: "ALWAYS_ALLOWED"}}
	if d := Decide(g, "zero", execReq([]PermissionOption{{ID: "r1", Kind: "reject_once"}}), "/p"); !d.Ask {
		t.Fatalf("%+v", d)
	}
}

func TestDecideEditGlob(t *testing.T) {
	g := []runtime.Grant{{Capability: "agent.tool.edit", Target: "zero:src/*.go", State: "ALWAYS_ALLOWED"}}
	req := PermissionRequest{ToolKind: "edit", Paths: []string{"/p/src/a.go", "/p/src/b.go"}, Options: opts}
	if d := Decide(g, "zero", req, "/p"); d.Option != "a1" {
		t.Fatalf("%+v", d)
	}
	req.Paths = append(req.Paths, "/p/main.go")
	if d := Decide(g, "zero", req, "/p"); !d.Ask {
		t.Fatalf("%+v", d)
	}
}

func TestDecideExpiredSessionGrantAsks(t *testing.T) {
	r, e := runtime.Open(t.TempDir() + "/z.db")
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	now := time.Now()
	r.Now = func() time.Time { return now }
	if e = r.PutOwnerGrant(context.Background(), "agent.tool.execute", "zero:go test", "SESSION_ALLOWED", "g1"); e != nil {
		t.Fatal(e)
	}
	gs, e := r.OwnerGrants(context.Background(), "agent.tool.execute", "zero:")
	if e != nil || len(gs) != 1 {
		t.Fatalf("%v %v", gs, e)
	}
	if d := Decide(gs, "zero", execReq(opts), "/p"); d.Ask || d.Option != "a1" {
		t.Fatalf("%+v", d)
	}
	r.Now = func() time.Time { return now.Add(9 * time.Hour) }
	gs, _ = r.OwnerGrants(context.Background(), "agent.tool.execute", "zero:")
	if d := Decide(gs, "zero", execReq(opts), "/p"); !d.Ask {
		t.Fatalf("%+v", d)
	}
}

package stop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/opencharly/sdk/plugintest"
	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/schemacompose"
)

func TestTheRepositorySaysWhatThePluginDescribes(t *testing.T) {
	plugintest.Repository(t, plugintest.Start(t, "./cmd/serve", nil))
}

func TestTheCommandTakesOneDeployment(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{
		"#StopSubcommand.argument": {
			`{deployment: "web"}`:              true,
			`{deployment: "web.db"}`:           true,
			`{deployment: "Web"}`:              false,
			`{}`:                               false,
			`{deployment: "web", force: true}`: false,
		},
	})
}

// Every kind of deployment, as the design lists them (DESIGN section 2, D-CLI-1): the attribute is the one list of the
// kinds that the command takes (D-VAL-2).
func TestTheCommandTakesEveryKindOfDeployment(t *testing.T) {
	module, err := schemacompose.ServedSchema(cuecontext.New(), os.DirFS("."), "schema")
	if err != nil {
		t.Fatal(err)
	}
	argument := module.LookupPath(cue.MakePath(cue.Def("#StopArgument"), cue.Str("deployment").Required()))
	reference := argument.Attribute("ref")
	var kinds []string
	for i := range reference.NumArgs() {
		kind, _ := reference.Arg(i)
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	if want := []string{"agent", "kubernetes", "local", "pod", "vm", "volume"}; !slices.Equal(kinds, want) {
		t.Errorf("the argument takes the kinds %q, want %q (%v)", kinds, want, argument.Err())
	}
}

// core stands for charly: every node is of one kind, and it keeps each transition it is asked for.
type core struct {
	pb.UnimplementedCharlyServer
	kind                string
	noNode, noStop      error
	askedNode, askedFor []string
}

func (c *core) Project(_ context.Context, in *pb.ProjectInput) (*pb.ProjectOutput, error) {
	c.askedNode = append(c.askedNode, string(in.GetProject()))
	if c.noNode != nil {
		return nil, c.noNode
	}
	return &pb.ProjectOutput{Project: fmt.Appendf(nil, `{"kind":%q,"digest":"sha256:%s","value":{}}`, c.kind, strings.Repeat("a", 64))}, nil
}

func (c *core) Transition(_ context.Context, in *pb.TransitionInput) (*pb.TransitionOutput, error) {
	var header struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(in.GetHeaderJson(), &header); err != nil {
		return nil, err
	}
	c.askedFor = append(c.askedFor, header.Key+" "+string(in.GetTransition()))
	if c.noStop != nil {
		return nil, c.noStop
	}
	return &pb.TransitionOutput{Transition: []byte(`{}`)}, nil
}

func TestADeploymentOfAnyKindIsStopped(t *testing.T) {
	host := &core{}
	plugin := plugintest.Start(t, "./cmd/serve", host)
	for _, kind := range []string{"pod", "vm", "balloon"} {
		host.kind, host.askedNode, host.askedFor = kind, nil, nil
		stdout, stderr, exit := call(t, plugin, "web.db")
		if stdout != "" || stderr != "" || exit != 0 {
			t.Errorf("%s: exit status %d, stdout %q, stderr %q", kind, exit, stdout, stderr)
		}
		if want := []string{`{"identity":"web.db"}`}; !slices.Equal(host.askedNode, want) {
			t.Errorf("%s: asked for the nodes %q, want %q", kind, host.askedNode, want)
		}
		if want := []string{"kind:" + kind + ` {"identity":"web.db","to":"stopped"}`}; !slices.Equal(host.askedFor, want) {
			t.Errorf("%s: asked for %q, want %q", kind, host.askedFor, want)
		}
	}
}

func TestAStopThatFailsSaysWhy(t *testing.T) {
	host := &core{kind: "pod", noStop: callerror.Errorf("unavailable", "the container did not end")}
	stdout, stderr, exit := call(t, plugintest.Start(t, "./cmd/serve", host), "web")
	if exit != 1 || stdout != "" || !strings.Contains(stderr, "the container did not end") {
		t.Errorf("exit status %d, stdout %q, stderr %q", exit, stdout, stderr)
	}
}

func TestNothingIsStoppedWhereTheNodeIsUnknown(t *testing.T) {
	host := &core{kind: "pod", noNode: callerror.Errorf("not_found", `no node is named "web"`)}
	stdout, stderr, exit := call(t, plugintest.Start(t, "./cmd/serve", host), "web")
	if exit != 1 || stdout != "" || !strings.Contains(stderr, `no node is named "web"`) || len(host.askedFor) != 0 {
		t.Errorf("exit status %d, stdout %q, stderr %q, asked for %q", exit, stdout, stderr, host.askedFor)
	}
}

// call runs the command on one deployment, as core does.
func call(t *testing.T, plugin pb.CharlyClient, deployment string) (stdout, stderr string, exit int) {
	t.Helper()
	stream, err := plugin.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("0", 32)
	if err := stream.Send(&pb.TerminalFrame{
		CallId:     id,
		HeaderJson: fmt.Appendf(nil, `{"call_id":%q,"key":"subcommand:stop","project":"sha256:%s","deadline":"60s"}`, id, strings.Repeat("a", 64)),
		InputJson:  fmt.Appendf(nil, `{"config":{"deployment":%q},"directory":"/","format":"text"}`, deployment),
	}); err != nil {
		t.Fatal(err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	exit = -1
	for {
		frame, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return stdout, stderr, exit
		}
		if err != nil {
			t.Fatal(err)
		}
		var arm struct {
			Chunk struct {
				Stream string `json:"stream"`
				Data   []byte `json:"data"`
			} `json:"chunk"`
			Exit *struct {
				Status int `json:"exit_status"`
			} `json:"exit"`
		}
		if err := json.Unmarshal(frame.GetStreamJson(), &arm); err != nil {
			t.Fatal(err)
		}
		switch arm.Chunk.Stream {
		case "stdout":
			stdout += string(arm.Chunk.Data)
		case "stderr":
			stderr += string(arm.Chunk.Data)
		}
		if arm.Exit != nil {
			exit = arm.Exit.Status
		}
	}
}

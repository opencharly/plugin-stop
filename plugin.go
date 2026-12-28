// Package stop is the command `charly stop`: it asks core to move a deployment to the state `stopped`. How a
// deployment ends, and how long that may take, is its driver's (D-DEP-12).
//
// One server serves it in both places a plugin runs: core calls NewServer in its own process for the copy its binary
// carries, and cmd/serve starts the same server as a process of its own (D-CORE-4, D-PROTO-3).
package stop

import (
	"context"

	"github.com/opencharly/plugin-stop/params"
	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

type server struct{ *sdk.Meta }

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	describe := spec.DescribeOutput{Module: "github.com/opencharly/plugin-stop"}
	describe.Method.Subcommand = map[string][]spec.Word{"stop": {"run"}}
	return server{sdk.NewMeta(describe)}
}

func (server) Run(stream pb.Charly_RunServer) error {
	return sdk.ServeCommandOf(stream, "stop", run)
}

func run(ctx context.Context, _ sdk.Command, a params.StopArgument) error {
	core, err := sdk.ExecutorForInvoke(ctx, "")
	if err != nil {
		return err
	}
	node, err := core.Project(ctx, string(a.Deployment)) // its kind is part of the key that is asked for
	if err != nil {
		return err
	}
	return core.Transition(ctx, "kind:"+string(node.Kind), spec.TransitionRequest{Identity: a.Deployment, To: "stopped"})
}

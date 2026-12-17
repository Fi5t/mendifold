package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Fi5t/mendifold/internal/mesh"
	"github.com/Fi5t/mendifold/internal/version"
)

const usage = `Usage:
  mendifold inspect [--deep] [--independent-solids] [--near-vertices] [--json] INPUT.stl
  mendifold repair --output OUTPUT.stl [--format binary|ascii] [--guidance] [--json] INPUT.stl
  mendifold --help
  mendifold --version

  --near-vertices  Find close, distinct boundary vertices (advisory, JSON schema 5).
  --guidance  Include structured repair refusals in JSON (schema 4).
  --deep  Scan for intersecting faces. Exit status still reflects edge checks.
  --independent-solids  Check shell orientation as separate solids. Includes --deep.
`

type options struct {
	command, input, output       string
	format                       string
	json                         bool
	deep, solids, guidance, near bool
}

func parseOptions(args []string) (options, error) {
	var o options
	if len(args) == 0 || (args[0] != "inspect" && args[0] != "repair") {
		return o, fmt.Errorf("expected inspect or repair")
	}
	o.command = args[0]
	seen := make(map[string]bool)
	positional := false
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !positional && arg == "--" {
			positional = true
			continue
		}
		if !positional && strings.HasPrefix(arg, "-") {
			key, value, hasValue := strings.Cut(arg, "=")
			if seen[key] {
				return o, fmt.Errorf("repeated option %q", key)
			}
			seen[key] = true
			switch key {
			case "--deep", "--independent-solids":
				if o.command != "inspect" || hasValue {
					return o, fmt.Errorf("%s takes no value and is only valid for inspect", key)
				}
				o.deep = true
				o.solids = o.solids || key == "--independent-solids"
			case "--near-vertices":
				if o.command != "inspect" || hasValue {
					return o, fmt.Errorf("--near-vertices takes no value and is only valid for inspect")
				}
				o.near = true
			case "--guidance":
				if o.command != "repair" || hasValue {
					return o, fmt.Errorf("--guidance takes no value and is only valid for repair")
				}
				o.guidance = true
			case "--json":
				if hasValue {
					return o, fmt.Errorf("--json takes no value")
				}
				o.json = true
			case "--output", "--format":
				if o.command != "repair" {
					return o, fmt.Errorf("%s is only valid for repair", key)
				}
				if !hasValue && i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
					i++
					value = args[i]
				}
				if value == "" {
					return o, fmt.Errorf("%s requires a value", key)
				}
				if key == "--output" {
					o.output = value
					continue
				}
				o.format = value
				if o.format != "binary" && o.format != "ascii" {
					return o, fmt.Errorf("unknown format %q", value)
				}
			default:
				return o, fmt.Errorf("unknown option %q", key)
			}
		} else {
			if o.input != "" {
				return o, fmt.Errorf("expected exactly one input path")
			}
			if arg == "" {
				return o, fmt.Errorf("missing input path")
			}
			o.input = arg
		}
	}
	if o.input == "" {
		return o, fmt.Errorf("missing input path")
	}
	if o.command == "repair" && o.output == "" {
		return o, fmt.Errorf("repair requires --output")
	}
	return o, nil
}

type report struct {
	SchemaVersion int                     `json:"schema_version"`
	Status        string                  `json:"status"`
	InputFormat   string                  `json:"input_format"`
	Before        mesh.Assessment         `json:"before"`
	After         *mesh.Assessment        `json:"after"`
	Output        *string                 `json:"output"`
	Reason        *string                 `json:"reason"`
	NearVertices  *mesh.Proximity         `json:"near_vertices,omitempty"`
	Refusal       *mesh.Refusal           `json:"refusal,omitempty"`
	Intersections *mesh.Intersections     `json:"intersections,omitempty"`
	Shells        []mesh.ShellOrientation `json:"shells,omitzero"`
}

func printReport(w io.Writer, jsonOutput bool, r report) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	a := r.Before
	if r.After != nil {
		a = *r.After
	}
	if _, err := fmt.Fprintf(w, "%s (%s input): %d triangles, %d vertices, %d boundary edges, %d overincident edges, %d winding conflicts, %d duplicates, %d degenerates, %d disconnected vertex links, %d edge-connected components, %d stored normal mismatches\n",
		r.Status, r.InputFormat, a.Triangles, a.Vertices, a.BoundaryEdges, a.OverincidentEdges, a.InconsistentWindingEdges, a.DuplicateFaces, a.DegenerateFaces, a.DisconnectedVertexLinks, a.EdgeConnectedComponents, a.StoredNormalMismatches); err != nil {
		return err
	}
	if hits := r.Intersections; hits != nil {
		_, err := fmt.Fprintf(w, "Intersecting face pairs: %d, affected faces: %d\n", hits.Pairs, hits.Faces)
		if err != nil {
			return err
		}
	}
	if r.Shells != nil {
		if _, err := fmt.Fprintf(w, "Shells under the independent solids assumption: %d\n", len(r.Shells)); err != nil {
			return err
		}
		for i, shell := range r.Shells {
			if _, err := fmt.Fprintf(w, "Shell %d (%d faces): %s — %s\n", i+1, len(shell.Records), strings.ReplaceAll(shell.Status, "_", " "), shell.Reason); err != nil {
				return err
			}
		}
	}
	if near := r.NearVertices; near != nil {
		if _, err := fmt.Fprintf(w, "Nearby boundary vertex pairs: %d among %d boundary vertices (advisory, distance/local scale <= %g, showing %d)\n", near.Pairs, near.BoundaryVertices, near.Threshold, len(near.Examples)); err != nil {
			return err
		}
		measurement := func(v *float64) string {
			if v == nil {
				return "outside numeric range"
			}
			return fmt.Sprint(*v)
		}
		for _, p := range near.Examples {
			if _, err := fmt.Fprintf(w, "Vertices %d and %d (zero-based) at %v and %v, distance %s, local scale %s, ratio %s\n", p.IDs[0], p.IDs[1], p.Points[0], p.Points[1], measurement(p.Distance), measurement(p.Scale), measurement(p.Ratio)); err != nil {
				return err
			}
		}
	}
	if r.Reason != nil {
		_, err := fmt.Fprintln(w, *r.Reason)
		return err
	}
	if r.Output != nil {
		_, err := fmt.Fprintln(w, *r.Output)
		return err
	}
	return nil
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithPublisher(args, stdout, stderr, mesh.NewPublisher())
}

type command struct {
	stdout, stderr io.Writer
	publisher      mesh.Publisher
}

func (cmd command) fail(code int, err error) int {
	_, _ = fmt.Fprintln(cmd.stderr, err)
	return code
}

func runWithPublisher(args []string, stdout, stderr io.Writer, publisher mesh.Publisher) int {
	cmd := command{stdout: stdout, stderr: stderr, publisher: publisher}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "--version") {
		text := usage
		if args[0] == "--version" {
			text = "mendifold " + version.Version + "\n"
		}
		if _, err := io.WriteString(stdout, text); err != nil {
			return cmd.fail(4, err)
		}
		return 0
	}
	o, err := parseOptions(args)
	if err != nil {
		return cmd.fail(2, err)
	}
	data, err := os.ReadFile(o.input)
	if err != nil {
		return cmd.fail(4, err)
	}
	ctx := context.Background()
	input, err := mesh.Parse(ctx, data)
	if err != nil {
		return cmd.fail(2, fmt.Errorf("malformed STL: %w", err))
	}
	before, err := input.Assess(ctx)
	if err != nil {
		return cmd.fail(4, err)
	}
	return cmd.complete(ctx, o, input, before)
}

func (cmd command) complete(ctx context.Context, o options, input mesh.Input, before mesh.Assessment) int {
	r := report{SchemaVersion: 1, InputFormat: input.Format(), Before: before}
	if o.solids {
		hits, shells, err := input.InspectSolids(ctx)
		if err != nil {
			return cmd.fail(4, fmt.Errorf("inspect solids: %w", err))
		}
		r.SchemaVersion = 3
		r.Intersections, r.Shells = &hits, shells
	} else if o.deep {
		hits, err := input.Intersections(ctx)
		if err != nil {
			return cmd.fail(4, fmt.Errorf("scan intersections: %w", err))
		}
		r.SchemaVersion = 2
		r.Intersections = &hits
	}
	if o.near {
		near, err := input.NearVertices(ctx)
		if err != nil {
			return cmd.fail(4, err)
		}
		r.SchemaVersion = 5
		r.NearVertices = &near
	}
	exit := 0
	switch {
	case o.command == "repair":
		result, ioErr := cmd.publisher.RepairFile(input, o.output, o.format)
		if ioErr != nil {
			return cmd.fail(4, fmt.Errorf("%w. Choose a new output filename in a writable folder and retry", ioErr))
		}
		if o.guidance {
			r.SchemaVersion = 4
			if result.Unresolved != nil {
				errors.As(result.Unresolved, &r.Refusal)
			}
		}
		r.After = result.After
		if result.Unresolved != nil {
			reason := result.Unresolved.Error()
			r.Status, r.Reason, exit = "unresolved", &reason, 3
		} else {
			r.Status, r.Output = "repaired", &o.output
			if result.Warning != "" {
				_, _ = fmt.Fprintln(cmd.stderr, "warning:", result.Warning)
			}
		}
	case r.Before.EdgeValid:
		r.Status = "edge_valid"
	default:
		r.Status, exit = "edge_invalid", 1
	}
	if err := printReport(cmd.stdout, o.json, r); err != nil {
		if r.Output != nil {
			err = fmt.Errorf("write assessment after verified STL was already published to %q: %w", *r.Output, err)
		}
		return cmd.fail(4, err)
	}
	return exit
}

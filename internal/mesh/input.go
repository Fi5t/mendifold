// Package mesh inspects and locally repairs STL surfaces using exact decoded
// vertex identity. Edge validity alone does not establish global printability.
package mesh

import (
	"context"
	"fmt"
)

// Input is a decoded STL. File commands can assess it without allocating
// render data and retain the same source records for repair.
type Input struct {
	facets []facet
	format encoding
}

func Parse(ctx context.Context, data []byte) (Input, error) {
	faces, format, err := parseSTL(ctx, data)
	if err != nil {
		return Input{}, err
	}
	return Input{faces, format}, nil
}

func (in Input) Format() string { return string(in.format) }

func (in Input) Assess(ctx context.Context) (Assessment, error) {
	t, err := newTopology(ctx, in.facets)
	if err != nil {
		return Assessment{}, err
	}
	return t.assess(ctx, in.facets, nil)
}

func (in Input) outputFormat(format string) (encoding, error) {
	switch encoding(format) {
	case "":
		return in.format, nil
	case binarySTL, asciiSTL:
		return encoding(format), nil
	default:
		return "", fmt.Errorf("unknown format %q", format)
	}
}

// RepairResult retains the assessment on refusal and on successful
// publication, including when the temporary name could not be removed.
type RepairResult struct {
	After      *Assessment
	Unresolved error
	Warning    string
}

func (p Publisher) RepairFile(in Input, path, format string) (RepairResult, error) {
	enc, err := in.outputFormat(format)
	if err != nil {
		return RepairResult{Unresolved: err}, nil
	}
	_, result, err := p.repairFile(in.facets, path, enc)
	return result, err
}

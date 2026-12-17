package mesh

import (
	"context"
	"slices"
)

// An interior point must be strictly inside the container's bounds. Even
// for defective geometry, a disjoint component that reaches or exceeds a
// bounding plane has a point with an unobstructed path outwards.
func canEnclose(container, component bounds) bool {
	for axis := range 3 {
		if container.lower[axis] >= component.lower[axis] || container.upper[axis] <= component.upper[axis] {
			return false
		}
	}
	return true
}

func (in Input) checkOrientationContainment(ctx context.Context, shells []orientationShell, result []ShellOrientation) error {
	if len(shells) < 2 {
		return ctx.Err()
	}
	boxes := make([]bounds, len(shells))
	for i, shell := range shells {
		if err := ctx.Err(); err != nil {
			return err
		}
		boxes[i] = shell.box
	}
	containers := make([]orientationContainer, len(shells))
	return visitOrientationCandidates(ctx, shells, boxes, func(i, j int) error {
		if result[i].Reason != "" && result[j].Reason != "" {
			return nil // Both shells already have an indeterminate verdict.
		}
		p := in.facets[result[i].Records[0]].p[0]
		location, err := in.locateInOrientationContainer(ctx, p, result[j].Records, &containers[j], shells[j].closed)
		switch location {
		case orientationInterior:
			flagOrientation(&result[i], orientationNested)
			flagOrientation(&result[j], orientationNested)
		case orientationAmbiguous:
			flagOrientation(&result[i], orientationUncertain)
			flagOrientation(&result[j], orientationUncertain)
		}
		return err
	})
}

// Check multi-shell groups after individual surfaces so a definite nesting
// retains its reason even if the enclosing shell touches a defective patch.
// Every member already has a contact or topology defect. Only an otherwise
// eligible shell can still need a verdict here.
func (in Input) checkOrientationGroups(ctx context.Context, shells []orientationShell, result []ShellOrientation, contacts disjointSet) error {
	byRoot := make(map[int]int)
	var boxes []bounds
	var records [][]int
	for i, shell := range shells {
		if err := ctx.Err(); err != nil {
			return err
		}
		root := contacts.root(i)
		if root == i {
			continue // Include the root once, when its first partner appears.
		}
		j, found := byRoot[root]
		if !found {
			j = len(boxes)
			byRoot[root] = j
			boxes = append(boxes, shells[root].box)
			records = append(records, slices.Clone(result[root].Records))
		}
		boxes[j] = boxes[j].include(shell.box.lower).include(shell.box.upper)
		records[j] = append(records[j], result[i].Records...)
	}
	if len(boxes) == 0 {
		return ctx.Err()
	}
	containers := make([]orientationContainer, len(boxes))
	return visitOrientationCandidates(ctx, shells, boxes, func(i, j int) error {
		if result[i].Reason != "" {
			return nil
		}
		p := in.facets[result[i].Records[0]].p[0]
		location, err := in.locateInOrientationContainer(ctx, p, records[j], &containers[j], false)
		if location != orientationExterior {
			flagOrientation(&result[i], orientationUncertain)
		}
		return err
	})
}

func visitOrientationCandidates(ctx context.Context, shells []orientationShell, boxes []bounds, visit func(int, int) error) error {
	indices := make([]int, len(boxes))
	for i := range indices {
		if err := ctx.Err(); err != nil {
			return err
		}
		indices[i] = i
	}
	tree, err := buildBoundsTree(ctx, boxes, indices)
	if err != nil {
		return err
	}
	for i, shell := range shells {
		err := visitOrientationContainers(ctx, tree, boxes, shell.box, func(j int) error {
			return visit(i, j)
		})
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}

func visitOrientationContainers(ctx context.Context, tree *boundsTree, boxes []bounds, b bounds, visit func(int) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !canEnclose(tree.bounds, b) {
		return nil
	}
	if tree.left != nil {
		if err := visitOrientationContainers(ctx, tree.left, boxes, b, visit); err != nil {
			return err
		}
		return visitOrientationContainers(ctx, tree.right, boxes, b, visit)
	}
	for _, id := range tree.indices {
		if canEnclose(boxes[id], b) {
			if err := visit(id); err != nil {
				return err
			}
		}
	}
	return nil
}

type orientationContainer struct {
	boxes []bounds
	tree  *boundsTree
}

func (in Input) prepareOrientationContainer(ctx context.Context, container *orientationContainer, records []int) error {
	container.boxes = make([]bounds, len(records))
	indices := make([]int, len(records))
	for i, record := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		container.boxes[i], indices[i] = triangleBounds(in.facets[record].p), i
	}
	var err error
	container.tree, err = buildBoundsTree(ctx, container.boxes, indices)
	return err
}

type orientationLocation int

const (
	orientationExterior orientationLocation = iota
	orientationInterior
	orientationAmbiguous
)

func (in Input) locateInOrientationContainer(ctx context.Context, p point, records []int, container *orientationContainer, closed bool) (orientationLocation, error) {
	if container.tree == nil {
		if err := in.prepareOrientationContainer(ctx, container, records); err != nil {
			return orientationAmbiguous, err
		}
	}
	for axis := range 3 {
		ray := pointBounds(p)
		ray.upper[axis] = container.tree.bounds.upper[axis]
		if !closed {
			ray.lower[axis] = container.tree.bounds.lower[axis]
		}
		ahead, behind := 0, 0
		ok := container.tree.overlaps(ctx, container.boxes, ray, func(i int) bool {
			if ctx.Err() != nil {
				return false
			}
			switch orientationRayCrossing(p, in.facets[records[i]].p, axis) {
			case rayAhead:
				ahead++
			case rayBehind:
				behind++
			case rayAtStart:
				return false
			}
			return true
		})
		if !ok {
			return orientationAmbiguous, ctx.Err()
		}
		if closed {
			if ahead%2 == 1 {
				return orientationInterior, nil
			}
			return orientationExterior, nil
		}
		// For a defective surface, parity cannot prove the result. A
		// crossing-free ray still proves a path to the unbounded region.
		if ahead == 0 || behind == 0 {
			return orientationExterior, nil
		}
	}
	return orientationAmbiguous, nil
}

"""Check saved ASCII facet directions against exact decoded geometry."""

import itertools
import json
import math
import subprocess
import sys
import tempfile
from fractions import Fraction
from pathlib import Path


def direction_error(vertices, normal):
    u, v = [
        [Fraction(x) - Fraction(y) for x, y in zip(p, vertices[0])]
        for p in vertices[1:]
    ]
    cross = [u[j] * v[k] - u[k] * v[j] for j, k in ((1, 2), (2, 0), (0, 1))]
    if sum(x * Fraction(y) for x, y in zip(cross, normal)) <= 0:
        raise ValueError(f"nonpositive alignment for {vertices} and {normal}")
    # Scale before conversion so the float norm cannot overflow or underflow.
    largest = max(map(abs, cross))
    scaled = [float(x / largest) for x in cross]
    length = math.hypot(*scaled)
    return max(abs(x / length - y) for x, y in zip(scaled, normal))


def tetrahedron(exponent, order, reverse):
    vertices = (
        (0, 0, 0),
        (536870921, 536870919, 0),
        (536870919, 536870917, 2**-29),
        (0, 0, 100),
    )
    lines = ["solid test"]
    for face in ((0, 1, 2), (0, 3, 1), (0, 2, 3), (1, 3, 2)):
        lines.extend(("facet normal 0 0 0", "outer loop"))
        for index in (face[::-1] if reverse else face):
            coords = (math.ldexp(vertices[index][i], exponent) for i in order)
            lines.append("vertex " + " ".join(map(str, coords)))
        lines.extend(("endloop", "endfacet"))
    return "\n".join(lines) + "\nendsolid test\n"


def verify(cli, directory, case):
    src, dst = directory / "source.stl", directory / "output.stl"
    src.write_text(tetrahedron(*case), encoding="ascii")
    result = subprocess.run(
        [cli, "repair", "--json", "--output", dst, src],
        check=True, stdout=subprocess.PIPE,
    )
    if json.loads(result.stdout)["after"]["stored_normal_mismatches"] != 0:
        raise ValueError(f"reported normal mismatch for {case}")
    normals, vertices = [], []
    for line in dst.read_text(encoding="ascii").splitlines():
        fields = line.split()
        if fields[:2] == ["facet", "normal"]:
            normals.append(tuple(map(float, fields[2:])))
        if fields[:1] == ["vertex"]:
            vertices.append(tuple(map(float, fields[1:])))
    if len(normals) != 4 or len(vertices) != 12 or any(
        len(p) != 3 or not all(map(math.isfinite, p)) for p in normals + vertices
    ):
        raise ValueError(f"invalid output records for {case}")
    return max(direction_error(vertices[3*i:3*i+3], n) for i, n in enumerate(normals))


def main(cli):
    scales = (-550, -380, -20, 0, 20, 380, 550)
    cases = itertools.product(scales, itertools.permutations(range(3)), (False, True))
    worst = 0
    for count, case in enumerate(cases, 1):
        with tempfile.TemporaryDirectory() as folder:
            error = verify(cli, Path(folder), case)
        if error > 1e-12:
            raise ValueError(f"direction error {error} for {case}")
        worst = max(worst, error)
    print(f"{count} repairs, {4*count} positive alignments, maximum component error {worst}")


if __name__ == "__main__":
    main(Path(sys.argv[1]).resolve())

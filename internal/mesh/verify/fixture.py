#!/usr/bin/env python3
"""Independent binary STL acceptance oracle, version 1. Uses only the standard library."""

from collections import Counter, defaultdict
from fractions import Fraction
from hashlib import sha256
from math import dist, fsum, isfinite, sqrt
from pathlib import Path
from struct import iter_unpack, pack, unpack, unpack_from
import json
import sys


def add(a, b):
    return tuple(x + y for x, y in zip(a, b))


def sub(a, b):
    return tuple(x - y for x, y in zip(a, b))


def scale(a, n):
    return tuple(x * n for x in a)


def dot(a, b):
    return sum(x * y for x, y in zip(a, b))


def cross(a, b):
    x, y, z = a
    i, j, k = b
    return y*k-z*j, z*i-x*k, x*j-y*i


def edges(face):
    a, b, c = face
    return (a, b), (b, c), (c, a)


def key_edge(a, b):
    return min(a, b), max(a, b)


def oriented(face):
    a, b, c = face
    return min((a, b, c), (b, c, a), (c, a, b))


def box(points):
    return tuple((min(axis), max(axis)) for axis in zip(*points))


def norm(a):
    return sqrt(dot(a, a))


def area(face):
    a, b, c = face
    return norm(cross(sub(b, a), sub(c, a))) / 2


def centroid(face):
    return tuple(fsum(axis)/3 for axis in zip(*face))


def check(condition, message):
    if not condition:
        raise ValueError(message)


def read_binary(raw):
    check(len(raw) >= 84, "incomplete STL prefix")
    count, = unpack_from("<I", raw, 80)
    check(count and 84+50*count == len(raw), "invalid STL record count")
    faces, normals = [], []
    for record in iter_unpack("<12fH", raw[84:]):
        face = tuple(record[i:i+3] for i in (3, 6, 9))
        check(all(isfinite(x) for p in face for x in p), "nonfinite vertex")
        faces.append(face)
        normals.append(record[:3])
    return faces, normals


def connected(nodes, arcs):
    adjacency = defaultdict(list)
    for a, b in arcs:
        adjacency[a].append(b)
        adjacency[b].append(a)
    remaining = set(nodes)
    groups = []
    while remaining:
        seed = remaining.pop()
        group, queue = {seed}, [seed]
        while queue:
            for other in adjacency[queue.pop()]:
                if other in remaining:
                    remaining.remove(other)
                    group.add(other)
                    queue.append(other)
        groups.append(group)
    return groups


def incidence(faces):
    uses, links, active = defaultdict(list), defaultdict(list), []
    for i, f in enumerate(faces):
        if area(f) == 0:
            continue
        active.append(i)
        for (a, b), c in zip(edges(f), (f[2], f[0], f[1])):
            uses[key_edge(a, b)].append((i, a < b))
            links[a].append((b, c))
    return uses, links, active


def topology(faces, normals):
    uses, links, active = incidence(faces)
    components = connected(active, ((g[0][0], i) for g in uses.values() for i, _ in g[1:]))
    pinches = sorted(v for v, link in links.items() if len(connected({p for arc in link for p in arc}, link)) > 1)
    histogram = Counter(map(len, uses.values()))
    winding = sum(len(g) == 2 and g[0][1] == g[1][1] for g in uses.values())
    duplicates = len(faces)-len({tuple(sorted(f)) for f in faces})
    degenerates = len(faces)-len(active)
    normal_mismatches = sum(
        not all(map(isfinite, normals[i]))
        or dot(normals[i], cross(sub(faces[i][1], faces[i][0]), sub(faces[i][2], faces[i][0]))) <= 0
        for i in active
    )
    return dict(faces=len(faces), vertices=len({p for f in faces for p in f}),
                incidence=dict(sorted(histogram.items())), winding=winding, pinches=pinches,
                components=sorted(map(len, components)), duplicates=duplicates, degenerates=degenerates,
                normal_mismatches=normal_mismatches,
                edge_valid=bool(faces) and set(histogram) == {2} and not (winding or duplicates or degenerates))


def tetra(a, b, c, d):
    return [(a, c, b), (a, b, d), (b, c, d), (c, a, d)]


def self_test():
    o, x, y, z = (0,0,0), (1,0,0), (0,1,0), (0,0,1)
    f = tetra(o,x,y,z)
    disjoint = [tuple(add(p,(2,2,2)) for p in t) for t in f]
    for name, fs, valid, histogram, shells, pinches in (
        ("tetrahedron", f, True, {2:6}, 1, 0),
        ("boundary", f[:3], False, {1:3,2:3}, 1, 0),
        ("four-use edge", f+tetra(o,x,(0,-1,0),(0,0,-1)), False, {2:10,4:1}, 1, 0),
        ("vertex contact", f+tetra(o,(-1,0,0),(0,-1,0),(0,0,-1)), True, {2:12}, 2, 1),
        ("disjoint shells", f+disjoint, True, {2:12}, 2, 0),
    ):
        raw = bytes(80)+pack("<I",len(fs))+b"".join(pack("<12fH",0,0,0,*a,*b,*c,0) for a,b,c in fs)
        result = topology(*read_binary(raw))
        check((result["edge_valid"], result["incidence"], len(result["components"]), len(result["pinches"]))
              == (valid, histogram, shells, pinches), f"oracle self-test failed for {name}: {result}")
    a = ((0,0,0),(4,0,0),(0,4,0))
    check(contact(a,((1,1,-1),(1,1,1),(3,1,0))), "oracle missed crossing")
    check(contact(a,((1,1,0),(2,1,0),(1,2,0))), "oracle missed coplanar overlap")
    check(not contact(a,((0,0,0),(4,0,0),(0,-4,0))), "oracle rejected shared edge")


def distance2(p, q):
    return sum((x-y)**2 for x,y in zip(p,q))


def nearest_on_triangle(p, f):
    a,b,c = f
    n = cross(sub(b,a),sub(c,a))
    n2 = dot(n,n)
    if n2:
        height = dot(sub(p,a),n)
        projection = sub(p,scale(n,height/n2))
        if all(dot(cross(sub(y,x),sub(projection,x)),n) >= 0 for x,y in edges(f)):
            return height*height/n2, projection
    def on_edge(x,y):
        d = sub(y,x)
        d2 = dot(d,d)
        q = add(x, scale(d,max(0,min(1,dot(sub(p,x),d)/d2)))) if d2 else x
        return distance2(p,q),q
    return min(on_edge(x,y) for x,y in edges(f))


def box_distance(p, bounds):
    return sum(max(lo-x,0,x-hi)**2 for x,(lo,hi) in zip(p,bounds))


def overlaps(a,b):
    return all(lo<=hi2 and lo2<=hi for (lo,hi),(lo2,hi2) in zip(a,b))


class SearchTree:
    def __init__(self, records):
        self.bounds = tuple((min(r[1][i][0] for r in records), max(r[1][i][1] for r in records))
                            for i in range(3))
        self.records = records if len(records) <= 7 else None
        if self.records is None:
            axis = max(range(3), key=lambda i: self.bounds[i][1]-self.bounds[i][0])
            records.sort(key=lambda r: sum(r[1][axis]))
            half = len(records)//2
            self.children = SearchTree(records[:half]), SearchTree(records[half:])

    def nearest(self, p, best=(float("inf"), None, None)):
        if self.records is not None:
            for i,b,f in self.records:
                if box_distance(p,b) < best[0]:
                    d,q = nearest_on_triangle(p,f)
                    if d < best[0]:
                        best = d,i,q
        else:
            for subtree in sorted(self.children,key=lambda c: box_distance(p,c.bounds)):
                if box_distance(p,subtree.bounds)<best[0]:
                    best = subtree.nearest(p,best)
        return best

    def candidates(self, b):
        if not overlaps(b,self.bounds):
            return
        if self.records is None:
            for child in self.children:
                yield from child.candidates(b)
        else:
            for i,a,_ in self.records:
                if overlaps(a,b):
                    yield i


class Surface:
    def __init__(self, faces):
        self.faces = faces
        self.vertices = {p for f in faces for p in f}
        self.face_keys = {oriented(f) for f in faces}
        self.canonical = {tuple(sorted(f)) for f in faces}
        self.tree = SearchTree([(i,box(f),f) for i,f in enumerate(faces)])

    def samples_to(self, target, face_ids=None):
        ids = range(len(self.faces)) if face_ids is None else sorted(face_ids)
        points = self.vertices if face_ids is None else {p for i in ids for p in self.faces[i]}
        maximum = dict(distance=0.0)
        for kind, entries in (
            ("vertex", ((i,p,p in target.vertices) for i,p in enumerate(sorted(points)))),
            ("centroid", ((i,centroid(self.faces[i]),tuple(sorted(self.faces[i])) in target.canonical) for i in ids)),
        ):
            for i,p,shared in entries:
                if shared:
                    continue
                d,nearest,q = target.tree.nearest(p)
                if d > maximum["distance"]**2:
                    maximum = dict(distance=sqrt(d), kind=kind, index=i, point=p, target_face=nearest, nearest=q)
        return maximum


def contact(a,b):
    """Exact witness test on integer or rational coordinates."""
    shared = tuple(set(a)&set(b))
    if len(shared) == 3:
        return True

    def allowed(p):
        if len(shared) < 2:
            return p in shared
        direction = sub(shared[1],shared[0])
        displacement = sub(p,shared[0])
        return cross(direction,displacement) == (0,0,0) and 0<=dot(direction,displacement)<=dot(direction,direction)

    for left,right in ((a,b),(b,a)):
        n = cross(sub(right[1],right[0]),sub(right[2],right[0]))
        check(n != (0,0,0), "degenerate face in exact contact check")
        def contains(p):
            return all(dot(n,cross(sub(y,x),sub(p,x)))>=0 for x,y in edges(right))
        for p,q in edges(left):
            dp,dq = dot(n,sub(p,right[0])),dot(n,sub(q,right[0]))
            if not dp and contains(p) and not allowed(p):
                return True
            if dp*dq < 0:
                hit = add(p,scale(sub(q,p),Fraction(dp,dp-dq)))
                if contains(hit) and not allowed(hit):
                    return True
            if dp or dq:
                continue
            r = sub(q,p)
            for x,y in edges(right):
                s,u = sub(y,x),sub(x,p)
                denominator = dot(n,cross(r,s))
                if denominator:
                    v = Fraction(dot(n,cross(u,s)),denominator)
                    w = Fraction(dot(n,cross(u,r)),denominator)
                    if 0<=v<=1 and 0<=w<=1 and not allowed(add(p,scale(r,v))):
                        return True
    return False


def contact_pairs(surface, changes):
    ratios = {p: [x.as_integer_ratio() for x in p] for p in surface.vertices}
    denominator = max(d for r in ratios.values() for _,d in r)
    lattice = {p:tuple(n*(denominator//d) for n,d in r) for p,r in ratios.items()}
    exact = [tuple(lattice[p] for p in f) for f in surface.faces]
    pairs, hits = 0, []
    for i in sorted(changes):
        for j in surface.tree.candidates(box(surface.faces[i])):
            if i==j or (j in changes and j<i):
                continue
            pairs += 1
            if contact(exact[i],exact[j]):
                hits.append((i,j))
    return dict(pairs=pairs, lattice_denominator=denominator, unexpected=hits)


def volume(faces):
    return fsum(dot(a,cross(b,c))/6 for a,b,c in faces)


def serialized(p):
    return unpack("<3f",pack("<3f",*p))


def check_ledger(source, candidate, ledger):
    faces = source.faces
    uses,_,_ = incidence(faces)
    initial_sheets = connected(range(len(faces)), (tuple(i for i,_ in g) for g in uses.values() if len(g)==2))
    sheets = {min(s):s for s in initial_sheets}
    removed, recorded_attachments, patch_stats = set(), set(), []
    check(not ledger["removed_duplicate_or_degenerate_records"], "unexpected duplicate or degenerate cleanup")
    for p in ledger["discarded_patches"]:
        ids = set(p["source_faces"])
        check(ids and ids == sheets.get(min(ids)), "discarded patch is not an input sheet")
        check(removed.isdisjoint(ids), "duplicate discard")
        parent = sheets[p["parent_first_face"]]
        own = defaultdict(list)
        for i in ids:
            for a,b in edges(faces[i]):
                own[key_edge(a,b)].append(a<b)
        check(all(len(g)==2 and g[0]!=g[1] for g in own.values()),"discarded sheet is not closed with opposed faces")
        attachments = {e for e in own if len(uses[e])>2}
        claimed = {key_edge(tuple(a),tuple(b)) for a,b in p["attachment"]}
        check(attachments and claimed==attachments and recorded_attachments.isdisjoint(attachments), "invalid patch attachments")
        check(all(len(uses[e])==4 and sum(i in parent for i,_ in uses[e])==2 for e in attachments), "discarded patch lacks unique parent")
        recorded_attachments.update(attachments)
        removed.update(ids)
        child = [faces[i] for i in sorted(ids)]
        parent_faces = [faces[i] for i in sorted(parent)]
        diagonal = dist(*zip(*box([v for f in parent_faces for v in f])))
        area_sum = fsum(map(area,child))
        extent = dist(*zip(*box([v for f in child for v in f])))
        absolute_volume = abs(volume(child))
        ar,vr,er = area_sum/fsum(map(area,parent_faces)),absolute_volume/diagonal**3,extent/diagonal
        check(len(ids)<=18 and er<=.01 and ar<=3e-6 and vr<=2e-11,
              f"discarded patch exceeds eligibility: {len(ids),er,ar,vr}")
        patch_stats.append(dict(first=min(ids), faces=len(ids), area=area_sum, extent=extent, volume=absolute_volume,
                                area_ratio=ar, volume_ratio=vr, extent_ratio=er,
                                forward=source.samples_to(candidate,ids)))
    check(len(patch_stats)<=22 and len(removed)<=198, "discard footprint exceeds envelope")
    check(fsum(p["area_ratio"] for p in patch_stats)<=5e-5 and
          fsum(p["volume_ratio"] for p in patch_stats)<=3e-10,"aggregate discard exceeds bounds")

    residual = {e:[u for u in g if u[0] not in removed] for e,g in uses.items()
                if sum(i not in removed for i,_ in g)>2}
    splits = defaultdict(list)
    used = set(source.vertices)
    descendants = defaultdict(list)
    for r in ledger["edge_splits"]:
        a,b = map(tuple,r["edge"])
        pair = tuple(r["source_faces"])
        e = key_edge(a,b)
        memberships = dict(residual.get(e,()))
        check(len(memberships)==4 and len(set(pair))==2 and all(i in memberships for i in pair)
              and memberships[pair[0]]!=memberships[pair[1]], "bad or unauthorized split pairing")
        p,q = tuple(r["proposed_point"]),tuple(r["encoded_point"])
        middle = scale(add(a,b),.5)
        limit = min(.1*dist(a,b),.000002)
        check(q==serialized(p) and q not in used and dist(p,middle)<=limit+1e-14 and dist(q,middle)<=2*limit
              and dist(p,q)<=limit, "split coordinate or serialized offset outside bound")
        used.add(q)
        splits[e].extend(pair)
        for i in pair:
            active = descendants[i] or [faces[i]]
            out = []
            matches = 0
            for f in active:
                for (x,y),z in zip(edges(f),(f[2],f[0],f[1])):
                    if key_edge(x,y)==e:
                        out.extend(((x,q,z),(q,y,z)))
                        matches += 1
                        break
                else:
                    out.append(f)
            check(matches==1, f"source face {i} lacks one descendant containing split edge")
            descendants[i] = out
    check(set(splits)==set(residual) and len(splits)<=19, "residual edge footprint mismatch")
    check(all(sorted(v)==sorted(i for i,_ in residual[e]) for e,v in splits.items()),"residual edge uses not covered once")

    replacements = set()
    covered = defaultdict(list)
    for r in ledger["replacements"]:
        i,j = r["source_face"],r["output_face"]
        f = tuple(map(tuple,r["geometry"]))
        check(j not in replacements and candidate.faces[j]==f and i in descendants, "invalid replacement record")
        check(dot(cross(sub(f[1],f[0]),sub(f[2],f[0])),
                  cross(sub(faces[i][1],faces[i][0]),sub(faces[i][2],faces[i][0])))>0,"inverted replacement")
        replacements.add(j)
        covered[i].append(oriented(f))
    check(len(descendants)<=71 and len(replacements)<=147 and descendants.keys()==covered.keys(),"replacement footprint mismatch")
    check(all(Counter(map(oriented,v))==Counter(covered[i]) for i,v in descendants.items()),"replacement ancestry mismatch")
    unchanged = Counter(oriented(f) for i,f in enumerate(faces) if i not in removed and i not in descendants)
    check(unchanged==Counter(oriented(f) for j,f in enumerate(candidate.faces) if j not in replacements),
          "output geometry outside the approved edit neighborhood changed")
    claims = {int(k):tuple(map(tuple,v)) for k,v in ledger["changed_source_geometry"].items()}
    check(claims=={i:faces[i] for i in removed|descendants.keys()},"changed source geometry in ledger differs from fixture")

    groups = connected(residual, ((e,f) for e in residual for f in residual if e<f and set(e)&set(f)))
    local = []
    for g in sorted(groups,key=min):
        originals = {i for e in g for i,_ in residual[e]}
        edited = {r["output_face"] for r in ledger["replacements"] if r["source_face"] in originals}
        local.append(dict(edges=sorted(g), area=fsum(area(faces[i]) for i in sorted(originals)),
                          forward=source.samples_to(candidate,originals), reverse=candidate.samples_to(source,edited)))
    return replacements, dict(patches=patch_stats, residual_regions=local,
                              removed_faces=len(removed), split_edges=len(residual),
                              touched_faces=len(descendants), replacement_faces=len(replacements))


def load(path):
    raw = Path(path).read_bytes()
    faces,normals = read_binary(raw)
    info = topology(faces,normals)
    info.update(sha256=sha256(raw).hexdigest(), bounds=box([p for f in faces for p in f]),
                area=fsum(map(area,faces)), oriented_volume=volume(faces))
    return faces,info


def main(args):
    self_test()
    if args[0] == "--edge-valid":
        _,stats = load(args[1])
        print(json.dumps(stats,sort_keys=True))
        check(stats["edge_valid"], f"edge contract failed: incidence {stats['incidence']}, winding {stats['winding']}")
        return

    broken,reference,out,ledger_path = args
    native,base = load(broken)
    ref,baseline = load(reference)
    repaired,result = load(out)
    check((base["faces"],base["incidence"],len(base["components"]))==(28192,{2:42032,4:128},1),
          f"source incidence baseline changed: {base['incidence']}")
    check(baseline["edge_valid"] and baseline["faces"]==28402 and len(baseline["pinches"])==71
          and len(baseline["components"])==1,"reference baseline changed")
    check(result["edge_valid"] and result["normal_mismatches"]==0 and len(result["components"])==1,
          "candidate failed serialized edge, normal or component validation")

    source,candidate,reference=map(Surface,(native,repaired,ref))
    ledger=json.loads(Path(ledger_path).read_text())
    changes,regions=check_ledger(source,candidate,ledger)
    safety=contact_pairs(candidate,changes)
    check(safety["pairs"]==ledger["checked_contact_pairs"] and not safety["unexpected"],
          f"unexpected replacement contacts or pair count disagreement: {safety}")
    check(sorted(map(tuple,ledger["disconnected_vertex_links"]))==result["pinches"],"pinch location disagreement")

    bounds_delta=[y-x for a,b in zip(base["bounds"],result["bounds"]) for x,y in zip(a,b)]
    area_delta=abs(base["area"]-result["area"])/base["area"]
    volume_delta=abs(base["oriented_volume"]-result["oriented_volume"])/abs(base["oriented_volume"])
    forward,reverse=source.samples_to(candidate),candidate.samples_to(source)
    distances=dict(source_to_candidate=forward, candidate_to_source=reverse,
                   candidate_to_reference=candidate.samples_to(reference), reference_to_candidate=reference.samples_to(candidate),
                   reference_to_source=reference.samples_to(source),source_to_reference=source.samples_to(reference))
    check(max(map(abs,bounds_delta))<=.003 and area_delta<=.0001 and volume_delta<=.0001
          and max(forward["distance"],reverse["distance"])<=.012,
          f"preservation budget exceeded: {bounds_delta}, {area_delta}, {volume_delta}, {forward}, {reverse}")
    print(json.dumps(dict(version=1,python=sys.version.split()[0],precision="binary64 measures, exact integer/rational contacts",
          source=base,reference=baseline,candidate=result,bounds_delta=bounds_delta,relative_area_delta=area_delta,
          relative_volume_delta=volume_delta,distances=distances,contact=safety,local=regions,
          reference_geometry_diff=dict(candidate_only=len(candidate.face_keys-reference.face_keys),
                                       reference_only=len(reference.face_keys-candidate.face_keys)),
          checker_sha256=sha256(Path(__file__).read_bytes()).hexdigest()),sort_keys=True))


if __name__ == "__main__":
    try:
        main(sys.argv[1:])
    except (OSError, ValueError, KeyError, IndexError) as exc:
        print(f"independent STL check: {exc}",file=sys.stderr)
        sys.exit(1)

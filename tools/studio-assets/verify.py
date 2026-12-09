"""Validate the public GLB hierarchy and print model statistics."""
import json
from pathlib import Path
import struct

import numpy as np

PUBLIC = Path(__file__).resolve().parents[2] / 'web/public/studio'
EXPECTED = {
    'perelist': [
        'front-frame', 'spare-01', 'spare-02',
        *(f'slot-{i:02}' for i in range(1,13)), *(f'flap-{i:02}' for i in range(1,13)),
    ],
    'diafragma': [
        'front-lens', 'lens-group', 'ring', 'housing', *(f'blade-{i:02}' for i in range(1,9)),
    ],
    'skladen': ['hinge', 'front-frame', 'handlebar', 'cargo-old', 'cargo-new'],
    'oranzhereya': [
        'end-panel', *(f'bay-{i:02}' for i in range(1,5)), *(f'roof-{i:02}' for i in range(1,5)),
    ],
}


def glb_json(path):
    raw = path.read_bytes()
    magic, version, reported_size, text_size, chunk_type = struct.unpack_from('<4sIII4s', raw)
    assert (magic, version, reported_size, chunk_type) == (b'glTF', 2, len(raw), b'JSON')
    return json.loads(raw[20:20+text_size])


def matrix(node):
    if 'matrix' in node:
        return np.array(node['matrix']).reshape((4,4)).T
    x,y,z,w = node.get('rotation', [0,0,0,1])
    rotation = np.array([
        [1-2*(y*y+z*z), 2*(x*y-z*w), 2*(x*z+y*w)],
        [2*(x*y+z*w), 1-2*(x*x+z*z), 2*(y*z-x*w)],
        [2*(x*z-y*w), 2*(y*z+x*w), 1-2*(x*x+y*y)],
    ])
    result = np.eye(4)
    result[:3,:3] = rotation @ np.diag(node.get('scale', [1,1,1]))
    result[:3,3] = node.get('translation', [0,0,0])
    return result


def hierarchy(document):
    nodes = document['nodes']
    world = {}
    triangles = 0
    bounds = []

    def walk(index, parent):
        nonlocal triangles
        node = nodes[index]
        obj = parent @ matrix(node)
        world[index] = obj
        if 'mesh' in node:
            for primitive in document['meshes'][node['mesh']]['primitives']:
                positions = document['accessors'][primitive['attributes']['POSITION']]
                corners = np.array([[x,y,z,1] for x in (positions['min'][0],positions['max'][0])
                    for y in (positions['min'][1],positions['max'][1])
                    for z in (positions['min'][2],positions['max'][2])])
                bounds.extend((obj @ corners.T).T[:,:3])
                vertex_count = document['accessors'][primitive['indices']]['count'] if 'indices' in primitive else positions['count']
                triangles += vertex_count // 3
        for child in node.get('children', []):
            walk(child, obj)

    for index in document['scenes'][document.get('scene',0)]['nodes']:
        walk(index, np.eye(4))
    return world, np.min(bounds, axis=0), np.max(bounds, axis=0), triangles


def check(scene, required):
    path = PUBLIC / scene / 'assembly.glb'
    document = glb_json(path)
    nodes = document['nodes']
    names = {node['name']: i for i,node in enumerate(nodes)}
    assert set(required).issubset(names), (scene, sorted(set(required) - names.keys()))
    assert not document.get('animations'), scene
    if scene == 'perelist':
        for i in range(1,13):
            assert names[f'flap-{i:02}'] in nodes[names[f'slot-{i:02}']]['children'], i
        assert len(nodes[names['flap-12']]['children']) >= 4
    if scene == 'oranzhereya':
        for i in range(1,5):
            assert names[f'roof-{i:02}'] in nodes[names[f'bay-{i:02}']]['children'], i
    if scene == 'skladen':
        assert names['handlebar'] in nodes[names['front-frame']]['children']
    world, low, high, triangles = hierarchy(document)
    if scene == 'diafragma':
        for name in ('lens-group', 'front-lens', 'ring'):
            assert np.allclose(world[names[name]][:2,3], [.041,.279])
    assert abs(low[1]) < .02, (scene, low)
    still = path.with_name('still.webp')
    assert still.read_bytes()[:4] == b'RIFF'
    print(f'{scene}: {path.stat().st_size:,} GLB bytes, {still.stat().st_size:,} WebP bytes, '
          f'{triangles:,} rendered triangles, {len(document.get("images", []))} maps')
    print(f'  bounds [{low.round(3)}] to [{high.round(3)}]')
    for name in required:
        print(f'  {name}: {world[names[name]][:3,3].round(3)}')


if __name__ == '__main__':
    for scene, required in EXPECTED.items():
        check(scene, required)

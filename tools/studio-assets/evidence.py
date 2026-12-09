"""Render comparison evidence from the exact authored component variants."""
import argparse
from pathlib import Path
import sys

import bpy

sys.path.insert(0, str(Path(__file__).resolve().parent))
from common import PROJECT, aim, reset, studio

PUBLIC = PROJECT / 'web/public/studio'


def write_frame(scene, filename):
    filename.parent.mkdir(parents=True, exist_ok=True)
    scene.render.image_settings.file_format = 'WEBP'
    scene.render.image_settings.quality = 89
    scene.render.resolution_x = 1000
    scene.render.resolution_y = 670
    scene.cycles.samples = 12
    scene.render.filepath = str(filename)
    bpy.ops.render.render(write_still=True)


def show_branch(name, visible):
    root = bpy.data.objects[name]
    for obj in [root, *root.children_recursive]:
        obj.hide_render = not visible


def bicycle_photos():
    bpy.ops.wm.open_mainfile(filepath=str(PROJECT / 'tools/studio-assets/sources/skladen.blend'))
    scene = bpy.context.scene
    camera = scene.camera
    camera.location = (1.32,-1.37,1.14)
    camera.data.lens = 90
    aim(camera, (.54,-.023,.606))
    for variant, group in (('city', 'cargo-old'), ('cargo', 'cargo-new')):
        show_branch('cargo-old', group == 'cargo-old')
        show_branch('cargo-new', group == 'cargo-new')
        write_frame(scene, PUBLIC / 'skladen' / f'rack-{variant}.webp')


def table_photos():
    reset()
    bpy.ops.import_scene.gltf(filepath=str(PROJECT / 'web/public/demo/media/table.glb'))
    for part in bpy.context.scene.objects:
        mechanism = part.get('mechanism')
        if mechanism == 'stand':
            part.scale.z *= 1.25
            part.location.z += .0025
        elif mechanism in ('board', 'screws'):
            part.location.z += .005
    lights = (
        ('Softbox', (-.16,-.16,.27), 10, .20, 'FFEBCC', .16),
        ('Far light', (.18,.08,.20), 4, .12, 'DCE7FF', .08),
    )
    studio((.174,-.239,.126), (0,0,.019), 76, '9B9990', 'CBCBC4', lights, (1000,670))
    scene = bpy.context.scene
    camera = scene.camera
    camera.data.type = 'ORTHO'
    camera.data.ortho_scale = .180
    write_frame(scene, PUBLIC / 'prosvet/seat-r4.webp')
    camera.location = (.090,-.197,.071)
    aim(camera, (.029,-.021,.020))
    camera.data.ortho_scale = .104
    write_frame(scene, PUBLIC / 'prosvet/seat-r5.webp')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('scene', choices=['skladen','prosvet'])
    args = parser.parse_args(sys.argv[sys.argv.index('--')+1:])
    if args.scene == 'skladen':
        bicycle_photos()
    else:
        table_photos()

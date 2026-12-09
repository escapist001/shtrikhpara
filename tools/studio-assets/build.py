"""Build the authoring files, web assets and stills with Blender in background mode."""
import argparse
import importlib
from pathlib import Path
import sys

import bpy

sys.path.insert(0, str(Path(__file__).resolve().parent))
from common import PROJECT, export_glb, reset, save_source, use_master_maps


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('scenes', nargs='+', choices=('perelist', 'diafragma', 'skladen', 'oranzhereya'))
    parser.add_argument('--master', action='store_true', help='Render 4K master stills alongside source files')
    parser.add_argument('--master-only', action='store_true', help='Render just the 4K still from an existing source')
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--no-render', action='store_true', help='Only export the GLB and Blender source')
    mode.add_argument('--render-only', action='store_true', help='Render from an existing Blender source')
    args = parser.parse_args(sys.argv[sys.argv.index('--')+1:])
    for name in args.scenes:
        out = PROJECT / 'web/public/studio' / name
        source = PROJECT / 'tools/studio-assets/sources' / f'{name}.blend'
        if args.render_only or args.master_only:
            bpy.ops.wm.open_mainfile(filepath=str(source))
        else:
            reset()
            scene = importlib.import_module(name)
            scene.build()
            out.mkdir(parents=True, exist_ok=True)
            export_glb(out / 'assembly.glb')
            use_master_maps()
            scene.photograph('quick')
            save_source(source)
        if args.no_render:
            continue
        settings = bpy.context.scene.render
        if not args.master_only:
            settings.filepath = str(out / 'still.webp')
            bpy.ops.render.render(write_still=True)
        if args.master or args.master_only:
            bpy.context.scene.cycles.samples = 16
            bpy.context.scene.cycles.adaptive_threshold = .04
            settings.resolution_x = 4096
            settings.resolution_y = 2730
            settings.filepath = str(PROJECT / 'tools/studio-assets/sources' / f'{name}-master.webp')
            bpy.ops.render.render(write_still=True)


if __name__ == '__main__':
    main()

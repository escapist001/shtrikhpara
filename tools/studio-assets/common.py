"""Common Blender modeling, materials, lighting and GLB export for the studio."""
from math import cos, sin, tau
from pathlib import Path
import math
import os

import bpy
from mathutils import Vector

PROJECT = Path(__file__).resolve().parents[2]
FONT_PATH = PROJECT / "web/src/fonts/ibm-plex-mono.ttf"


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.scene.unit_settings.system = 'METRIC'
    bpy.context.scene.unit_settings.length_unit = 'METERS'


def color(hex_color):
    values = (int(hex_color[i:i+2], 16) / 255 for i in (0, 2, 4))
    return tuple(value / 12.92 if value <= 0.04045 else ((value + 0.055) / 1.055) ** 2.4 for value in values)


def material(name, tint, metal=0, rough=.35, grain=None, alpha=1, coat=0, transmission=0):
    mat = bpy.data.materials.new(name)
    rgba = (*color(tint), alpha)
    mat.diffuse_color = rgba
    mat.use_nodes = True
    nodes = mat.node_tree.nodes
    surface = nodes.get('Principled BSDF')
    surface.inputs['Base Color'].default_value = rgba
    surface.inputs['Metallic'].default_value = metal
    surface.inputs['Roughness'].default_value = rough
    surface.inputs['Alpha'].default_value = alpha
    surface.inputs['Coat Weight'].default_value = coat
    surface.inputs['Transmission Weight'].default_value = transmission
    if grain:
        scale, strength, distance = grain
        coords = nodes.new('ShaderNodeTexCoord')
        noise = nodes.new('ShaderNodeTexNoise')
        noise.inputs['Scale'].default_value = scale
        noise.inputs['Detail'].default_value = 2
        bump = nodes.new('ShaderNodeBump')
        bump.inputs['Strength'].default_value = strength
        bump.inputs['Distance'].default_value = distance
        mat.node_tree.links.new(coords.outputs['Object'], noise.inputs['Vector'])
        mat.node_tree.links.new(noise.outputs['Fac'], bump.inputs['Height'])
        mat.node_tree.links.new(bump.outputs['Normal'], surface.inputs['Normal'])
    return mat


def attach_color_map(mat, stem):
    texture = mat.node_tree.nodes.new('ShaderNodeTexImage')
    texture.image = bpy.data.images.load(str(PROJECT / 'tools/studio-assets/sources' / f'{stem}.jpg'), check_existing=True)
    mat.node_tree.links.new(texture.outputs['Color'], mat.node_tree.nodes.get('Principled BSDF').inputs['Base Color'])
    return texture


def use_master_maps():
    for image in list(bpy.data.images):
        path = Path(image.filepath)
        master = path.with_stem(path.stem + '-master')
        if not path.is_file() or not master.is_file():
            continue
        replacement = bpy.data.images.load(str(master), check_existing=True)
        for material in bpy.data.materials:
            if not material.use_nodes:
                continue
            for node in material.node_tree.nodes:
                if node.type == 'TEX_IMAGE' and node.image == image:
                    node.image = replacement
        if not image.users:
            bpy.data.images.remove(image)


def align_board_uvs(part):
    uv = part.data.uv_layers.active
    if not uv:
        return
    for polygon in part.data.polygons:
        side = 0 if abs(polygon.normal.y) > .5 else 1
        for loop_index in polygon.loop_indices:
            p = part.data.vertices[part.data.loops[loop_index].vertex_index].co
            uv.data[loop_index].uv = (p[side] * 2.45 + .46, p.z * .37 + .46)


def parent_to(obj, parent):
    if parent is not None:
        matrix = obj.matrix_world.copy()
        obj.parent = parent
        obj.matrix_world = matrix
    return obj


def empty(name, position=(0, 0, 0), parent=None):
    obj = bpy.data.objects.new(name, None)
    bpy.context.collection.objects.link(obj)
    obj.location = position
    bpy.context.view_layer.update()
    return parent_to(obj, parent)


def finish(obj, name, mat, parent=None, bevel=0, segments=2):
    obj.name = name
    if mat:
        obj.data.materials.append(mat)
        if mat.get('linearGrain') and obj.type == 'MESH':
            align_board_uvs(obj)
    if bevel:
        rounding = obj.modifiers.new('Machined edges', 'BEVEL')
        rounding.width = bevel
        rounding.segments = 4 if bevel >= .019 else segments
        rounding.harden_normals = True
        normal = obj.modifiers.new('Weighted normals', 'WEIGHTED_NORMAL')
        normal.keep_sharp = True
    bpy.context.view_layer.update()
    return parent_to(obj, parent)


def box(name, p, size, mat, parent=None, bevel=.006, angle=None):
    bpy.ops.mesh.primitive_cube_add(size=1, location=p)
    obj = bpy.context.object
    obj.dimensions = size
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    if angle:
        obj.rotation_euler = angle
    return finish(obj, name, mat, parent, bevel)


def cylinder(name, start, end, radius, mat, parent=None, bevel=0, sides=32):
    a, b = Vector(start), Vector(end)
    bpy.ops.mesh.primitive_cylinder_add(vertices=sides, radius=radius, depth=(b-a).length, location=(a+b)/2)
    obj = bpy.context.object
    obj.rotation_mode = 'QUATERNION'
    obj.rotation_quaternion = (b-a).to_track_quat('Z', 'Y')
    for polygon in obj.data.polygons:
        polygon.use_smooth = polygon.loop_total == 4
    return finish(obj, name, mat, parent, bevel)


def bar(name, start, end, width, depth, mat, parent=None, bevel=.005):
    a, b = Vector(start), Vector(end)
    obj = box(name, (a+b)/2, (width, depth, (b-a).length), mat, None, bevel)
    obj.rotation_mode = 'QUATERNION'
    obj.rotation_quaternion = (b-a).to_track_quat('Z', 'Y')
    bpy.context.view_layer.update()
    return parent_to(obj, parent)


def mesh(name, verts, faces, mat, parent=None, bevel=0, smooth=False):
    data = bpy.data.meshes.new(name)
    data.from_pydata(verts, [], faces)
    data.update()
    obj = bpy.data.objects.new(name, data)
    bpy.context.collection.objects.link(obj)
    if smooth:
        for face in data.polygons:
            face.use_smooth = True
    return finish(obj, name, mat, parent, bevel)


def lathe(name, origin, profile, mat, parent=None, sides=80, axis='Y', closed=True):
    """Build a surface of revolution from (depth, radius) profile coordinates."""
    def vertex(depth, radius, angle):
        x, y = radius*cos(angle), radius*sin(angle)
        if axis == 'Y':
            return (origin[0]+x, origin[1]+depth, origin[2]-y)
        if axis == 'X':
            return (origin[0]+depth, origin[1]+x, origin[2]+y)
        return (origin[0]+x, origin[1]+y, origin[2]+depth)
    verts = [vertex(depth, radius, tau*j/sides) for depth, radius in profile for j in range(sides)]
    faces = []
    for i in range(len(profile) if closed else len(profile)-1):
        next_i = (i+1) % len(profile)
        for j in range(sides):
            k = (j+1) % sides
            faces.append((i*sides+j, i*sides+k, next_i*sides+k, next_i*sides+j))
    return mesh(name, verts, faces, mat, parent, smooth=True)


def tube(name, points, radius, mat, parent=None, resolution=5):
    curve = bpy.data.curves.new(name, 'CURVE')
    curve.dimensions = '3D'
    curve.resolution_u = 14
    curve.bevel_depth = radius
    curve.bevel_resolution = resolution
    spline = curve.splines.new('BEZIER')
    spline.bezier_points.add(len(points)-1)
    for vertex, position in zip(spline.bezier_points, points):
        vertex.co = position
        vertex.handle_left_type = 'AUTO'
        vertex.handle_right_type = 'AUTO'
    obj = bpy.data.objects.new(name, curve)
    bpy.context.collection.objects.link(obj)
    return finish(obj, name, mat, parent)


def label(name, string, p, size, mat, parent=None, align='CENTER', angle=None, font_path=FONT_PATH):
    curve = bpy.data.curves.new(name, 'FONT')
    curve.body = string
    curve.font = bpy.data.fonts.load(str(font_path), check_existing=True)
    curve.align_x = align
    curve.align_y = 'CENTER'
    curve.size = size
    curve.resolution_u = 5
    obj = bpy.data.objects.new(name, curve)
    bpy.context.collection.objects.link(obj)
    obj.location = p
    obj.rotation_euler = angle or (math.pi / 2, 0, 0)
    return finish(obj, name, mat, parent)


def aim(obj, point):
    obj.rotation_euler = (Vector(point) - obj.location).to_track_quat('-Z', 'Y').to_euler()


def softbox(name, p, point, watts, size, tint, height=None):
    light = bpy.data.lights.new(name, 'AREA')
    light.energy = watts
    light.color = color(tint)
    light.shape = 'RECTANGLE' if height else 'DISK'
    light.size = size
    if height:
        light.size_y = height
    obj = bpy.data.objects.new(name, light)
    bpy.context.collection.objects.link(obj)
    obj.location = p
    aim(obj, point)
    return obj


def studio(camera, point, focal, floor, world, lights, size, quality='quick'):
    scene = bpy.context.scene
    bpy.ops.mesh.primitive_plane_add(size=200, location=(0, 0, -.006))
    bpy.context.object.name = 'Studio ground'
    bpy.context.object.data.materials.append(material('Cyclorama', floor, rough=.58))
    data = bpy.data.cameras.new('Studio camera')
    obj = bpy.data.objects.new('Studio camera', data)
    bpy.context.collection.objects.link(obj)
    scene.camera = obj
    obj.location = camera
    data.lens = focal
    aim(obj, point)
    for name, position, watts, width, tint, height in lights:
        softbox(name, position, point, watts, width, tint, height)
    scene.world = bpy.data.worlds.new('Studio ambient')
    scene.world.use_nodes = True
    bg = scene.world.node_tree.nodes.get('Background')
    bg.inputs['Color'].default_value = (*color(world), 1)
    bg.inputs['Strength'].default_value = .35
    scene.view_settings.view_transform = 'AgX'
    scene.render.engine = 'CYCLES'
    scene.cycles.samples = 18 if quality == 'quick' else 64
    scene.cycles.use_denoising = True
    scene.cycles.max_bounces = 6
    scene.cycles.transmission_bounces = 5
    scene.render.image_settings.file_format = 'WEBP'
    scene.render.image_settings.quality = 90
    scene.render.resolution_x, scene.render.resolution_y = size
    scene.render.resolution_percentage = 100
    scene.render.threads_mode = 'FIXED'
    scene.render.threads = min(6, os.cpu_count() or 2)


def export_glb(path):
    bpy.ops.object.select_all(action='SELECT')
    bpy.ops.export_scene.gltf(
        filepath=str(path), export_format='GLB', use_selection=True,
        export_yup=True, export_apply=True, export_animations=False,
        export_cameras=False, export_lights=False, export_extras=True,
    )


def save_source(path):
    path.parent.mkdir(parents=True, exist_ok=True)
    bpy.context.preferences.filepaths.save_version = 0
    bpy.ops.file.pack_all()
    bpy.ops.wm.save_as_mainfile(filepath=str(path), compress=True)

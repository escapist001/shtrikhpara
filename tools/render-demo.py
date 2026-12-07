"""Render the authored fixture photos or export their geometry for the 3D viewer.

blender --background --python tools/render-demo.py -- /path/to/output
blender --background --python tools/render-demo.py -- /path/to/output --model
"""
import math
import sys
from pathlib import Path

import bpy
from mathutils import Vector

args = sys.argv[sys.argv.index("--") + 1:]
output = Path(args[0])
output.mkdir(parents=True, exist_ok=True)
bpy.ops.object.select_all(action="SELECT")
bpy.ops.object.delete(use_global=False)

def material(name, color, metallic=0, roughness=.45):
    item = bpy.data.materials.new(name)
    item.use_nodes = True
    shader = item.node_tree.nodes.get("Principled BSDF")
    shader.inputs["Base Color"].default_value = (*color, 1)
    shader.inputs["Metallic"].default_value = metallic
    shader.inputs["Roughness"].default_value = roughness
    return item

def edges(obj, width):
    bevel = obj.modifiers.new("Machined edges", "BEVEL")
    bevel.width = width
    bevel.segments = 4
    obj.modifiers.new("Face normals", "WEIGHTED_NORMAL")

def box(name, location, size, finish, bevel=.0003):
    bpy.ops.mesh.primitive_cube_add(size=1, location=location)
    obj = bpy.context.object
    obj.name = name
    obj.dimensions = size
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    obj.data.materials.append(finish)
    if bevel:
        edges(obj, bevel)
    return obj

def cylinder(name, center, radius, depth, finish, sides=32):
    bpy.ops.mesh.primitive_cylinder_add(vertices=sides, radius=radius, depth=depth, location=center)
    obj = bpy.context.object
    obj.name = name
    obj.data.materials.append(finish)
    edges(obj, .0002)
    return obj

def point(obj, target):
    obj.rotation_euler = (Vector(target) - obj.location).to_track_quat("-Z", "Y").to_euler()

def light(name, location, energy, size, color):
    data = bpy.data.lights.new(name, "AREA")
    data.energy, data.shape, data.size, data.color = energy, "DISK", size, color
    obj = bpy.data.objects.new(name, data)
    bpy.context.collection.objects.link(obj)
    obj.location = location
    point(obj, (0, 0, 0.02))

table = material("Warm porcelain surface", (.41, .40, .35), roughness=.64)
base = material("Pale anodized aluminum", (.64, .62, .53), .74, .37)
board = material("Solder mask, forest", (.023, .11, .073), .22, .45)
metal = material("Satin brass", (.58, .36, .12), .78, .35)
steel = material("Fasteners", (.45, .47, .46), .81, .34)
chip = material("Ceramic black", (.033, .04, .044), .06, .52)
silk = material("Silkscreen", (.68, .68, .56), roughness=.54)
connector = material("Ivory polymer", (.68, .61, .46), roughness=.36)
box("Work surface", (0, 0, -.008), (2, 2, .009), table, 0)
plate = box("Aluminum bottom plate", (0, 0, 0), (.136, .097, .006), base, .0017)

assembly = []
assembly.append(box("Controller PCB", (0, 0, 0), (.108, .073, .0028), board, .00085))
for x,y,sx,sy in ((-.019,.005,.021,.017),(.016,-.016,.014,.009),(.043,.008,.01,.019)):
    assembly.append(box("Integrated circuit", (x,y,.0028),(sx,sy,.0028),chip))
for x in (-.039, .035):
    assembly.append(box("Wire header", (x,.029,.0048),(.018,.007,.0065),connector))
    for index in range(5):
        assembly.append(cylinder("Header pin", (x+(index-2)*.0026,.0282,.0089),.00062,.0035,metal,12))
for i in range(6):
    y=-.024+i*.003
    assembly.append(box("Resistor", (.003,y,.0019),(.004,.0015,.0009),silk,.00012))
    assembly.append(box("Exposed solder pad", (-.044,y,.0016),(.006,.001,.00027),metal,.00005))
    assembly.append(box("PCB ink", (.022,y,.00151),(.015,.0003,.00008),silk,0))
for i in range(5):
    x=-.028+i*.004
    assembly.append(box("Chip pad", (x,.015,.0016),(.0011,.005,.00025),steel,.00005))
    assembly.append(box("Chip pad", (x,-.005,.0016),(.0011,.005,.00025),steel,.00005))
posts = []
screws = []
for x in (-.045, .045):
    for y in (-.029, .029):
        posts.append(cylinder("Hexagonal standoff", (x,y,0), .0045, 1, metal, 6))
        screw = cylinder("Steel screw", (x,y,.0024), .003,.0019,steel)
        screw_slot=box("Screw drive", (x,y,.00339),(.004,.00065,.00018),chip,.00008)
        screw_slot.rotation_euler.z=math.radians(25)
        screws.extend((screw, screw_slot))
        assembly.extend((screw, screw_slot))

scene = bpy.context.scene
scene.render.engine = "CYCLES"
scene.cycles.samples = 32
scene.cycles.use_denoising = True
scene.render.resolution_x = 1280
scene.render.resolution_y = 840
scene.render.resolution_percentage = 100
scene.render.image_settings.file_format = "PNG"
scene.world.use_nodes = True
scene.world.node_tree.nodes.get("Background").inputs["Strength"].default_value = .24
light("Key softbox", (-.16,-.16,.27), 10, .2, (1,.94,.81))
light("Rail reflection", (.18,.08,.2), 4, .12, (.79,.86,1))
bpy.ops.object.camera_add(location=(.174,-.239,.126))
camera = bpy.context.object
camera.data.type = "ORTHO"
camera.data.ortho_scale = .208
camera_target_height = .017
point(camera,(0,0,camera_target_height))
scene.camera = camera

def set_standoff_height(height):
    for post in posts:
        post.scale.z = height
        post.location.z = .003 + height/2

def shift_board(distance):
    for part in assembly:
        part.location.z += distance

if "--model" in args:
    set_standoff_height(.020)
    shift_board(.0044 + .020)
    plate["mechanism"] = "base"
    camera["targetHeight"] = camera_target_height
    camera["frameWidth"] = camera.data.ortho_scale
    for post in posts:
        post["mechanism"] = "stand"
    for part in assembly:
        part["mechanism"] = "screws" if part in screws else "board"

    base_screws = []
    for x in (-.050, .050):
        y = -.042
        head = cylinder("Additional base screw", (x,y,.0039), .0032,.0018,steel)
        drive = box("Additional screw drive", (x,y,.00483), (.004,.00065,.00018), chip,.00008)
        drive.rotation_euler.z = math.radians(25)
        for part in (head, drive):
            part["mechanism"] = "baseScrews"
        base_screws.extend((head, drive))

    bpy.ops.object.select_all(action="DESELECT")
    for obj in [plate, camera, *posts, *assembly, *base_screws]:
        obj.select_set(True)
    bpy.ops.export_scene.gltf(
        filepath=str(output / "table.glb"),
        export_format="GLB",
        use_selection=True,
        export_apply=True,
        export_cameras=True,
        export_extras=True,
    )
else:
    for revision,height in (("r3",.020),("r4",.025)):
        set_standoff_height(height)
        shift_board(.0044 + height)
        scene.render.filepath = str(output/f"{revision}.png")
        bpy.ops.render.render(write_still=True)
        shift_board(-(.0044 + height))

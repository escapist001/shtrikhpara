"""Modular laminated-timber pavilion built from four linked structural bays."""
import bpy

from common import attach_color_map, bar, box, cylinder, empty, label, material, mesh, studio


def wood_material():
    wood = material('Laminated larch board', 'BE8E58', .02, .44, coat=.17)
    wood['linearGrain'] = True
    attach_color_map(wood, 'larch-diffuse')
    nodes = wood.node_tree.nodes
    links = wood.node_tree.links
    surface = nodes.get('Principled BSDF')
    coords = nodes.new('ShaderNodeTexCoord')
    stretch = nodes.new('ShaderNodeVectorMath')
    stretch.operation = 'MULTIPLY'
    stretch.inputs[1].default_value = (14, 14, 1)
    links.new(coords.outputs['Object'], stretch.inputs[0])
    grain = nodes.new('ShaderNodeTexNoise')
    grain.inputs['Scale'].default_value = 31
    grain.inputs['Detail'].default_value = 3
    links.new(stretch.outputs['Vector'], grain.inputs['Vector'])
    bump = nodes.new('ShaderNodeBump')
    bump.inputs['Strength'].default_value = .18
    bump.inputs['Distance'].default_value = .012
    links.new(grain.outputs['Fac'], bump.inputs['Height'])
    links.new(bump.outputs['Normal'], surface.inputs['Normal'])
    return wood


def roof_panel(name, a, b, y0, y1, panel, ribs, edge, parent):
    ax, az = a
    bx, bz = b
    verts = [(ax,y0,az),(bx,y0,bz),(bx,y1,bz),(ax,y1,az)]
    panel_mesh = mesh(name, verts, [(0,1,2,3)], panel, parent)
    solidify = panel_mesh.modifiers.new('Twinwall sheet thickness', 'SOLIDIFY')
    solidify.thickness = .017
    for i in range(1,10):
        p = i/10
        x, z = ax*(1-p)+bx*p, az*(1-p)+bz*p
        bar('Translucent sheet rib', (x,y0,z+.002),(x,y1,z+.002),.007,.010,ribs,parent,.001)
    for y in (y0,y1):
        bar('Panel cap extrusion',(ax,y,az+.004),(bx,y,bz+.004),.027,.023,edge,parent,.004)
    return panel_mesh


def clone_bay(original, name, shift, parent):
    """Reuse the same section geometry while retaining independently pickable transforms."""
    def copy_branch(source, target_parent):
        target = source.copy()
        bpy.context.collection.objects.link(target)
        target.parent = target_parent
        target.matrix_basis = source.matrix_basis.copy()
        if source.name == 'roof-01':
            target.name = 'roof-' + name.rsplit('-', 1)[1]
            target['occurrenceId'] = target.name
        for child in source.children:
            copy_branch(child, target)
        return target

    bay = copy_branch(original, parent)
    bay.name = name
    bay['occurrenceId'] = name
    bay.location.y += shift
    return bay


def build():
    wood = wood_material()
    wood_end = material('Larch endgrain and sapwood', 'BA8751', .025, .49, (335,.31,.002))
    footing = material('Aggregate walkway concrete', '827C6D', .03, .76, (215,.43,.009))
    charcoal = material('Galvanized structural shoe', '4C5851', .78, .43, (670,.25,.001))
    bolts = material('Zinc plated hardware', 'AAB3A7', .76, .27)
    cap = material('Silicone roof cap extrusion', '546B60', .20, .41)
    panel = material('Opal polycarbonate roof', 'BCE0C9', .02, .23, alpha=.35, coat=.23, transmission=.12)
    seam = material('Coextruded translucent ribs', 'CFE5D5', .02, .36, alpha=.56, coat=.22)
    end_sheet = material('End-wall clear panel', 'CAE0D8', .02, .18, alpha=.28, coat=.24, transmission=.13)
    enamel = material('Brick red identification clips', 'AD673C', .18, .41)
    lettering = material('Lettering on anodized plate', 'F3E2B9', rough=.48)
    root = empty('Oranzhereya')
    spacing = 1.18
    front = -2.36
    bay = empty('bay-01', (0,front,0), root)
    bay['occurrenceId'] = bay.name
    roof = empty('roof-01', (0,front,2.1), bay)
    roof['occurrenceId'] = roof.name
    post_x, eaves, crown = 1.30, 1.92, 2.62

    for side in (-1,1):
        x = side*post_x
        box('Concrete cast footing',(x,front,.075),(.30,.30,.15),footing,bay,.013)
        box('Galvanized upright bracket',(x,front,.151),(.204,.202,.084),charcoal,bay,.008)
        box('Larch post',(x,front,(eaves+.15)/2),(.151,.139,eaves-.15),wood,bay,.009)
        for z in (.177,.244,1.837):
            cylinder('Hex timber bolt',(x,front-.082,z),(x,front-.069,z),.018,bolts,bay,.002,6)
        for offset in (-1,1):
            box('Laminated timber glue line',(x+offset*.039,front-.070,1.028),(.0023,.0015,1.620),wood_end,bay,.0006)
        a,b = (x,front,eaves-.004),(0,front,crown)
        bar('Pitched larch rafter',a,b,.142,.133,wood,bay,.008)
        bar('Eave purlin',(x,front,eaves-.06),(x,front+spacing,eaves-.06),.078,.081,wood,bay)
        bar('Lateral knee brace',(x,front,1.51),(side*.938,front,1.893),.060,.073,wood,bay)
        bar('Longitudinal knee brace',(x,front+.011,1.560),(x,front+.355,eaves-.043),.047,.063,wood,bay)
        bar('Seat rail',(x,front,.45),(x,front+spacing,.45),.072,.081,wood,bay)
        for rail in range(4):
            rail_x=side*(1.025+rail*.068)
            bar('Larch plinth slat',(rail_x,front+.028,.483),(rail_x,front+spacing-.029,.483),.056,.027,wood,bay,.004)
        if side == 1:
            low,high=front+.135,front+spacing-.125
            wall=mesh('Side diffuser panel',[(x+.077,low,.68),(x+.077,high,.68),
                (x+.077,high,1.82),(x+.077,low,1.82)],[(0,1,2,3)],end_sheet,bay)
            solidify=wall.modifiers.new('Profile thickness','SOLIDIFY')
            solidify.thickness=.012
            for z in (.680,1.819):
                bar('Side diffuser trim',(x+.078,low,z),(x+.078,high,z),.036,.028,cap,bay,.004)
        roof_panel('Twinwall polycarbonate slope',(x+side*.138,eaves-.022), (side*.013,crown+.055),
            front+.017,front+spacing-.004,panel,seam,cap,roof)
        x_purlin = x*.52
        bar('Mid-slope stringer',(x_purlin,front,2.237),(x_purlin,front+spacing,2.237),.049,.057,wood,bay)
    bar('Ridge purlin',(0,front,crown-.032),(0,front+spacing,crown-.032),.099,.077,wood,bay)
    bar('Weather ridge cap',(0,front,crown+.068),(0,front+spacing,crown+.068),.081,.029,cap,roof)
    box('Apex joinery plate',(0,front-.067,crown-.056),(.179,.020,.071),charcoal,bay,.009)
    for x in (-.058,.058):
        cylinder('Apex fastener',(x,front-.082,crown-.056),(x,front-.075,crown-.056),.013,bolts,bay,.001,8)
    for tile in (-1,1):
        box('Walkway cast panel',(tile*.42,front+spacing*.5,.030),(.814,spacing-.018,.060),footing,bay,.009)
    for idx in range(2,5):
        clone_bay(bay,f'bay-{idx:02}',spacing*(idx-1),root)

    end_y = front+spacing*4
    end = empty('end-panel',(0,end_y,1.4),root)
    end['occurrenceId'] = end.name
    for side in (-1,1):
        x=side*post_x
        box('Terminal footing',(x,end_y,.075),(.30,.30,.15),footing,end,.013)
        box('Terminal shoe',(x,end_y,.151),(.204,.202,.084),charcoal,end,.008)
        box('Gable post',(x,end_y,(eaves+.15)/2),(.150,.139,eaves-.15),wood,end,.009)
        bar('Gable rafter',(x,end_y,eaves-.004),(0,end_y,crown),.142,.133,wood,end,.008)
        box('Door jamb',(side*.47,end_y,1.017),(.105,.100,1.929),wood,end,.006)
        box('Panel closure clip',(side*.445,end_y+.048,1.232),(.032,.025,.102),enamel,end,.004)
        leaves=[(side*.53,end_y,.131),(side*1.22,end_y,.131),(side*1.22,end_y,1.907),(side*.53,end_y,1.907)]
        mesh('Gable polycarbonate infill',leaves,[(0,1,2,3)],end_sheet,end)
        mesh('Gable ventilation triangle',[(0,end_y,2.551),(x,end_y,1.931),(0,end_y,1.931)],[(0,1,2)],panel,end)
        bar('Terminal glazing mullion',(side*.87,end_y,.13),(side*.87,end_y,2.15),.049,.045,wood,end,.003)
    bar('Door header',(-1.22,end_y,1.969),(1.22,end_y,1.969),.107,.099,wood,end,.008)
    bar('Door threshold',(-1.22,end_y,.126),(1.22,end_y,.126),.070,.077,wood,end,.006)
    tag = empty('Exterior identification plate',(-1.3,front-.075,1.33),root)
    box('Silkscreen plate',(-1.300,front-.080,1.340),(.110,.016,.218),charcoal,tag,.008)
    label('Pavilion model','05',(-1.300,front-.090,1.373),.055,lettering,tag)
    label('Pavilion unit','ОРЖ',(-1.300,front-.090,1.326),.027,lettering,tag)
    label('Pavilion index','01–04',(-1.300,front-.090,1.278),.017,lettering,tag)
    return root


def photograph(quality):
    studio((5.57,-7.47,4.17), (0,.02,1.23), 48, '939B91', 'C4D8C5', (
        ('Sunlight through silk', (-3.35,-4.55,7.3), 5370, 3.03, 'FFF1D6', 3.2),
        ('Diffuse morning sky', (1.8,1.0,6.6), 1750, 6, 'DAF0FF', 2.9),
        ('Garden bounce', (4.8,-1.7,2.95), 370, 4.5, 'D7F2D8', 3.2),
    ), (1500,1000), quality)
    if quality == 'quick':
        bpy.context.scene.cycles.samples = 12
        bpy.context.scene.cycles.max_bounces = 4

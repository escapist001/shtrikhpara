"""Folding city bicycle with an offset frame hinge and independent cargo fittings."""
from math import cos, sin, tau

import bpy

from common import bar, box, cylinder, empty, label, lathe, material, mesh, studio, tube


def tire(name, center, radius, depth, crown, mat, parent):
    section = 14
    profile = [(depth*sin(tau*i/section), radius+crown*cos(tau*i/section)) for i in range(section)]
    return lathe(name, center, profile, mat, parent, sides=88)


def wheel(name, x, centered_height, group, tires, sidewall, alloy, steel, black):
    group = empty(f'{name} wheel', (x,0,centered_height), group)
    wheel_center = (x,0,centered_height)
    tire('Moulded rubber tyre carcass', wheel_center, .237, .029, .028, tires, group)
    tire('Continuous outer tread band', wheel_center, .251, .018, .0148, tires, group)
    tire('Aramid sidewall bead', wheel_center, .225, .026, .008, sidewall, group)
    lathe('Anodized 406 mm rim', wheel_center, [(-.022,.222),(.022,.222),(.024,.218),(.022,.205),
          (.013,.198),(-.013,.198),(-.022,.205),(-.024,.218)], alloy, group)
    tire('Machined bead seat', (x,-.021,centered_height), .211, .0028, .004, steel, group)
    tire('Machined bead seat', (x,.021,centered_height), .211, .0028, .004, steel, group)
    cylinder('Wheel axle shell', (x,-.058,centered_height), (x,.058,centered_height), .023, black, group, .003)
    cylinder('Wheel through axle', (x,-.084,centered_height), (x,.084,centered_height), .008, steel, group, .001)
    for side in (-1,1):
        for i in range(12):
            angle = tau*i/12 + (.052 if side == 1 else -.052)
            hub_angle = angle+(.58 if i % 2 == 0 else -.58)
            start = (x+.023*cos(hub_angle),side*.054,centered_height+.023*sin(hub_angle))
            end = (x+.200*cos(angle),side*.009,centered_height+.200*sin(angle))
            cylinder('Tensioned stainless spoke', start, end, .00135, steel, group, .00015, 8)
            start_nipple = tuple(a*.034+b*.966 for a,b in zip(start,end))
            cylinder('Spoke nipple', start_nipple, end, .0021, black, group, sides=8)
        cylinder('Hub spoke flange', (x,side*.052,centered_height), (x,side*.047,centered_height), .035, alloy, group, .001)
    tire('Disc brake friction rotor', (x,.064,centered_height), .066, .0018, .0076, steel, group)
    for i in range(6):
        angle = tau*i/6
        bar('Rotor spider', (x+.017*cos(angle),.063,centered_height+.017*sin(angle)),
            (x+.066*cos(angle+.28),.063,centered_height+.066*sin(angle+.28)), .011,.004,steel,group,.001)
    return group


def build():
    frame_color = material('Burnt sienna powder coat', 'A75335', .29, .31, (750,.25,.00035), coat=.43)
    accent = material('Vermilion latch paint', 'C7784D', .28, .38, coat=.34)
    black = material('Graphite anodized alloy', '28332E', .64, .35, (720,.16,.00026))
    steel = material('Bright bead blasted steel', 'A4AA9B', .85, .27)
    rim = material('Black anodized wheel rim', '303639', .76, .28)
    tires = material('Carbon rubber tread', '212622', .0, .66, (780,.33,.0013))
    sidewall = material('Natural aramid rubber sidewall', '7F6B4E', .03, .61, (790,.29,.0006))
    foam = material('Dust green saddle and grips', '3C4B3E', .03, .58, (680,.37,.0008))
    electric = material('Polymer light glazing', 'DDCD9C', .27, .23, coat=.42)
    stripe = material('Cream frame decals', 'E3D0AB', .02, .44)
    root = empty('Skladen')
    rear_x, front_x, axle_z = -.624, .618, .267
    hinge_pivot = (.024,-.024,.496)
    hinge = empty('hinge', hinge_pivot, root)
    hinge['occurrenceId'] = 'hinge'
    front = empty('front-frame', hinge_pivot, root)
    front['hingeAxis'] = 'Y'
    front['occurrenceId'] = 'front-frame'

    wheel('Rear', rear_x, axle_z, root, tires, sidewall, rim, steel, black)
    wheel('Front', front_x, axle_z, front, tires, sidewall, rim, steel, black)
    bottom = (-.223,0,.331)
    seat_joint = (-.372,0,.589)
    head_top = (.455,0,.640)
    head_bottom = (.486,0,.535)
    tube('Rear monocoque main beam', [(-.367,0,.565),(-.239,0,.528),(-.074,0,.499),(.015,0,.496)], .041, frame_color, root)
    tube('Front monocoque main beam', [(.042,0,.496),(.211,0,.517),(.357,0,.555),(.471,0,.592)], .040, frame_color, front)
    cylinder('Seat tube', bottom, seat_joint, .029, frame_color, root, .003, 40)
    cylinder('Head tube', head_bottom, head_top, .034, frame_color, front, .005, 40)
    cylinder('Headset top cup', (.452,0,.662),(.461,0,.630),.036,black,front,.004,40)
    cylinder('Headset bottom cup', (.480,0,.550),(.493,0,.515),.036,black,front,.003,40)
    for side in (-1,1):
        tube('Rear seat stay', [(-.367,0,.548),(-.483,side*.044,.445),(-.576,side*.065,.315),(rear_x,side*.073,axle_z)],
            .0135,frame_color,root)
        tube('Rear chain stay', [(-.232,side*.025,.334),(-.387,side*.057,.321),(-.546,side*.072,.284),(rear_x,side*.073,axle_z)],
            .0145,frame_color,root)
        tube('Curved fork blade', [(.493,side*.030,.512),(.524,side*.049,.447),(.568,side*.055,.335),(front_x,side*.070,axle_z)],
            .0175,frame_color,front)
        cylinder('Rear dropout cap', (rear_x,side*.061,axle_z),(rear_x,side*.079,axle_z),.018,black,root,.002)
        cylinder('Front dropout cap', (front_x,side*.062,axle_z),(front_x,side*.077,axle_z),.020,black,front,.002)
    box('Fork bridge', (.508,0,.466), (.045,.111,.032), frame_color,front,.013)
    cylinder('Frame pivot axle', (.024,-.024,.425), (.024,-.024,.565), .019, steel, hinge, .003, 40)
    box('Upper hinge plate', (-.010,.000,.548), (.114,.079,.023), black, hinge,.008)
    box('Lower hinge plate', (-.010,.000,.451), (.114,.078,.024), black, hinge,.008)
    box('Over-center hinge latch', (-.015,-.052,.499),(.116,.025,.039),accent,hinge,.010)
    cylinder('Latch hexagonal bearing',(-.050,-.068,.499),(-.050,-.046,.499),.010,steel,hinge,.0016,6)
    box('Hinge caution inset', (-.006,-.066,.500),(.038,.004,.004), stripe,hinge,.0007)
    label('Frame transfer', 'СКЛАДЕНЬ', (.235,-.041,.537), .037, stripe, front, angle=(tau/4,-.17,0))

    saddle_post = (-.425,0,.795)
    cylinder('Sliding alloy seat post', seat_joint, saddle_post, .0185, steel, root, .001)
    cylinder('Seatpost clamp', (-.381,0,.612),(-.365,0,.566),.030,black,root,.004)
    cylinder('Seatpost latch pin',(-.382,-.035,.600),(-.382,.028,.600),.007,steel,root,.001)
    box('Saddle cradle', (-.430,0,.798), (.073,.052,.025),black,root,.007)
    saddle_section = [(-.565,.008,.827),(-.551,.048,.837),(-.523,.066,.839),(-.476,.063,.831),
                      (-.430,.047,.822),(-.382,.032,.822),(-.338,.029,.831),(-.327,.003,.831)]
    saddle_vertices = [(x, radius*cos(tau*i/16), z+.015*sin(tau*i/16)) for x,radius,z in saddle_section for i in range(16)]
    saddle_faces = [(16*j+i,16*j+(i+1)%16,16*(j+1)+(i+1)%16,16*(j+1)+i)
                    for j in range(len(saddle_section)-1) for i in range(16)]
    saddle_faces += [tuple(range(15,-1,-1)), tuple(range(len(saddle_vertices)-16,len(saddle_vertices)))]
    mesh('Shaped saddle cushion', saddle_vertices, saddle_faces, foam, root, smooth=True)
    for side in (-1,1):
        tube('Saddle steel rail', [(-.527,side*.037,.812),(-.501,side*.025,.790),(-.411,side*.024,.791),(-.360,side*.018,.813)],
            .0045, steel, root)
    cylinder('Crank bottom bracket',(-.223,-.043,.331),(-.223,.043,.331),.037,frame_color,root,.004)
    x,z = bottom[0],bottom[2]
    lathe('Crank chain ring', (x,-.066,z), [(-.004,.095),(.003,.095),(.005,.086),(.004,.072),(-.004,.072)], rim, root)
    for i in range(34):
        angle=tau*i/34
        p=(x+.095*cos(angle),-.066,z+.095*sin(angle))
        box('Chain ring tooth',p,(.009,.005,.006),steel,root,.0009,(0,-angle,0))
    for i in range(5):
        angle = tau*i/5
        bar('Crank chainring arm', (x,-.068,z),(x+.080*cos(angle),-.068,z+.080*sin(angle)),.019,.005,black,root,.002)
    tire('Rear drive sprocket', (rear_x,-.067,axle_z), .046,.005,.005,steel,root)
    for direction in (-1,1):
        cylinder('Chain run', (x,-.068,z+direction*.089),(rear_x,-.068,axle_z+direction*.049),.004,steel,root,sides=8)
    for side in (-1,1):
        pedal=(x+side*.12,side*.098,z+side*.086)
        bar('Crank arm',(x,side*.063,z),pedal,.019,.012,black,root,.004)
        box('Flat pedal platform',(pedal[0],side*.136,pedal[2]),(.078,.094,.020),black,root,.004)
        box('Pedal reflector',(pedal[0]+.038,side*.136,pedal[2]),(.006,.072,.011),electric,root,.002)

    handle = empty('handlebar', (.447,0,.681), front)
    handle['hingeAxis'] = 'Z'
    handle['occurrenceId'] = handle.name
    box('Stem folding hinge', (.445,0,.680),(.066,.065,.044),black,front,.012)
    cylinder('Stem hinge pin',(.444,-.043,.683),(.444,.043,.683),.009,steel,front,.002)
    tube('Folding stem', [(.443,0,.687),(.419,0,.772),(.388,0,.904),(.385,0,.958)], .0195,black,handle)
    cylinder('Stem quick release',(.396,0,.885),(.392,0,.916),.023,steel,handle,.003)
    box('Stem clamp lever',(.421,-.025,.903),(.052,.019,.014),black,handle,.004)
    tube('Swept handlebar', [(.338,-.226,.967),(.360,-.135,.956),(.385,0,.944),(.360,.135,.956),(.338,.226,.967)],
      .013,black,handle)
    for side in (-1,1):
        cylinder('Rubber grip',(.353,side*.152,.959),(.334,side*.237,.967), .018,foam,handle,.003)
        cylinder('Machined end plug',(.334,side*.232,.967),(.333,side*.239,.967), .017,steel,handle,.001)
        tube('Brake lever',[(.370,side*.141,.948),(.402,side*.157,.939),(.401,side*.202,.934)],.0058,steel,handle,3)
    tube('Front brake housing',[(.381,-.135,.949),(.481,-.130,.832),(.537,-.085,.711),(.533,-.039,.475)], .0032,black,front,3)
    tube('Rear brake housing',[(.385,.106,.947),(.470,.107,.764),(.303,.039,.615),(.006,.030,.529),(-.286,.051,.445),(-.611,.065,.326)],
      .0031,black,root,3)
    front_light=empty('Front lighting bracket', (.525,0,.527), front)
    box('Headlamp casing',(.539,0,.534),(.060,.060,.045),black,front_light,.009)
    box('Headlamp diffuser',(.570,0,.534),(.005,.050,.034),electric,front_light,.005)

    old = empty('cargo-old', (.507,0,.596), front)
    old['occurrenceId'] = old.name
    box('Compact city carrier plate',(.612,0,.609),(.176,.144,.012),black,old,.006)
    bar('City carrier stay',(.490,0,.558),(.630,0,.604),.019,.023,steel,old,.003)
    new = empty('cargo-new', (.507,0,.596), front)
    new['occurrenceId'] = new.name
    box('Cargo mounting boss',(.480,0,.577),(.060,.087,.038),black,new,.007)
    for side in (-1,1):
        tube('Cargo carrier tubular rail',[(.503,side*.063,.574),(.531,side*.100,.595),
             (.649,side*.139,.612),(.733,side*.136,.611),(.765,side*.109,.611)],.009,steel,new)
        bar('Cargo triangulation leg',(.508,side*.049,.539),(.703,side*.134,.608),.010,.012,steel,new,.003)
        cylinder('Carrier mount bolt',(.490,side*.049,.575),(.490,side*.044,.575),.009,accent,new,.001,8)
    for x in (.574,.613,.652,.691,.730):
        box('Cargo platform slat',(x,0,.615),(.024,.256,.013),black,new,.004)
    return root


def photograph(quality):
    old = bpy.data.objects['cargo-old']
    for obj in [old, *old.children_recursive]:
        obj.hide_render = True
    studio((1.18,-3.46,1.56), (.0,.0,.493), 69, '858986', 'B5C9B6', (
        ('Softbox key', (-1.38,-1.03,1.9), 265, 1.53, 'FFF0DE', 1.04),
        ('Long window behind', (.33,.90,1.81), 285, 1.65, 'E1F7EE', .47),
        ('Warm cargo fill', (1.71,-.68,1.45), 94, 1.05, 'FFD8A8', .63),
    ), (1500,1000), quality)

"""Diaphragm camera with independent retaining ring, lens cells and iris blades."""
from math import cos, sin, tau

from common import box, cylinder, empty, label, lathe, material, mesh, studio


def annulus(name, origin, front, back, outside, opening, mat, parent, edge=.003):
    return lathe(name, origin, [
        (front, opening+edge), (front+edge, opening), (back-edge, opening),
        (back, opening+edge), (back, outside-edge), (back-edge, outside),
        (front+edge, outside), (front, outside-edge),
    ][::-1], mat, parent)


def lens(name, origin, depth, radius, sag, green, group):
    front = [(depth - sag*(1-(i/10)**2), max(.0001, radius*i/10)) for i in range(11)]
    back = [(depth + .023 + sag*.3*(1-(i/10)**2), max(.0001, radius*i/10)) for i in range(10, -1, -1)]
    return lathe(name, origin, front+back, green, group)


def fastener(name, pos, steel, black, group):
    x, y, z = pos
    cylinder(name, (x, y+.005, z), (x,y,z), .010, steel, group, .001, 24)
    box('Slotted screw drive', (x,y-.0005,z), (.012,.001,.002), black, group, .0003)


def build():
    rubber = material('Mineral black textured rubber', '28332F', .03, .59, (620,.36,.0006))
    black = material('Black anodized alloy', '181F22', .63, .34, (1200,.18,.0004))
    paint = material('Vitreous graphite enamel', '343C39', .31, .29, (750,.25,.0006), coat=.32)
    rim = material('Bright lathe-cut nickel alloy', 'A4AAA2', .84, .26, (1100,.16,.00018))
    tooth = material('Knurling steel', '49524B', .72, .29)
    dark_inner = material('Light absorbing flock', '111919', .04, .69)
    brass = material('Milled brass spacer', 'D5A562', .81, .26, (900,.16,.0002))
    amber = material('Shutter red-amber enamel', 'B85D37', .12, .29)
    print_ink = material('Parchment silk screen', 'DED5B4', rough=.58)
    iris = [material('Oiled steel iris', '4B625A', .70, .29), material('Blued steel iris', '384E48', .73, .32)]
    front_glass = material('Green multicoated optical glass', '9FDCC0', .03, .075, coat=.65, transmission=.94)
    rear_glass = material('Violet optical cell coating', 'A99ABC', .05, .095, coat=.46, transmission=.90)
    meter_glass = material('Blue optical meter glazing', '537A71', .25, .18, coat=.65)
    root = empty('Diafragma')
    housing = empty('housing', (0,.025,.285), root)
    housing['occurrenceId'] = 'housing'
    box('Cast alloy camera body', (0,.058,.278), (.885,.27,.546), paint, housing, .059)
    box('Leatherette grip wrap', (0,-.071,.260), (.872,.054,.379), rubber, housing, .028)
    box('Top silver extrusion', (0,.059,.513), (.859,.268,.062), rim, housing, .022)
    box('Bottom metal end cap', (0,.065,.028), (.836,.248,.055), black, housing, .019)
    box('Rubber side grip pad', (.435,.040,.253), (.036,.214,.33), rubber, housing, .013)
    box('Optical viewfinder frame', (-.280,-.109,.460), (.195,.028,.098), black, housing, .013)
    box('Optical viewfinder glazing', (-.295,-.127,.460), (.106,.006,.058), meter_glass, housing, .009)
    box('Photometer glazing', (-.217,-.128,.460), (.031,.008,.055), front_glass, housing, .006)
    box('Exposure check light', (.292,-.103,.451), (.069,.013,.024), amber, housing, .006)
    label('Body model number', 'ДФ–02', (.345,-.106,.394), .045, print_ink, housing)
    label('Body serial', '02.804', (.323,-.104,.126), .020, print_ink, housing)
    for x,z in ((-.369,.373),(-.369,.101),(.373,.102)):
        fastener('Body corner screw', (x,-.104,z), rim, dark_inner, housing)
    for x, radius in ((-.27,.073),(.266,.055)):
        cylinder('Shutter speed mount', (x,.041,.533), (x,.041,.560), radius+.009, black, housing, .003)
        cylinder('Control dial', (x,.041,.551), (x,.041,.579), radius, rim, housing, .003, 48)
        cylinder('Control inset', (x,.041,.578), (x,.041,.583), radius*.82, black, housing, .001, 48)
        for i in range(24):
            angle = tau*i/24
            ridge = (x+radius*cos(angle), .041+radius*sin(angle))
            box('Control dial serration', (*ridge,.566), (.006,.008,.014), tooth, housing, .001, (0,0,angle))
    cylinder('Shutter release', (.267,.041,.581), (.267,.041,.603), .028, rim, housing, .004)
    cylinder('Release cable socket', (.267,.041,.603), (.267,.041,.605), .007, dark_inner, housing, .0006)
    box('Flash shoe base', (0,.060,.553), (.120,.100,.014), black, housing, .004)
    for x in (-.052,.052):
        box('Hot shoe rail', (x,.060,.569), (.019,.102,.017), rim, housing, .002)
    box('Rear film door', (0,.190,.262), (.805,.020,.395), rubber, housing, .024)

    axis = (.041, 0, .279)
    ax, _, az = axis
    annulus('Bayonet receiver', axis, -.146, -.071, .222, .156, rim, housing)
    annulus('Mount throat', axis, -.149, -.105, .159, .143, dark_inner, housing, .002)
    cylinder('Shutter curtain', (ax,-.096,az), (ax,-.082,az), .150, dark_inner, housing, .001)
    for i in range(6):
        angle = tau*i/6
        fastener('Lens mount M2 screw', (ax+.200*cos(angle),-.148,az+.200*sin(angle)), rim, black, housing)

    rear = empty('lens-group', (ax,-.220,az), root)
    rear['occurrenceId'] = rear.name
    annulus('Rear group barrel', axis, -.258, -.143, .199, .159, black, rear, .005)
    annulus('Focusing scale insert', axis, -.252, -.171, .207, .192, rubber, rear, .004)
    annulus('Rear radial tracer', axis, -.167, -.160, .203, .185, rim, rear, .001)
    annulus('Rear glass collar', axis, -.225, -.194, .169, .139, black, rear, .003)
    lens('Rear multi-coated lens', axis, -.183, .143, .021, rear_glass, rear)
    for i in range(40):
        angle = tau*i/40
        box('Rear barrel rib', (ax+.208*cos(angle),-.210,az+.208*sin(angle)), (.006,.070,.003), tooth, rear, .001, (0,-angle,0))

    spacer = empty('ring', (ax,-.269,az), root)
    spacer['occurrenceId'] = spacer.name
    annulus('Intermediate spacer', axis, -.284, -.250, .198, .168, brass, spacer, .002)
    annulus('Turned satin edge', axis, -.287, -.280, .199, .190, brass, spacer, .001)
    for i in range(3):
        angle = tau*i/3+tau/12
        x, z = ax+.181*cos(angle), az+.181*sin(angle)
        fastener('Retaining M2 screw', (x,-.287,z), black, brass, spacer)

    for i in range(8):
        angle = tau*i/8
        pin_x, pin_z = ax+.174*cos(angle), az+.174*sin(angle)
        depth = -.295 - i*.00046
        blade = empty(f'blade-{i+1:02}', (pin_x, depth, pin_z), root)
        blade['hingeAxis'] = 'Z'
        blade['occurrenceId'] = blade.name
        outline = [(12,.173),(19,.153),(9,.106),(-17,.071),(-43,.072),(-65,.090),
                   (-75,.114),(-67,.145),(-42,.174),(-15,.186),(4,.185)]
        coords = [(ax+r*cos(angle+tau*a/360), az+r*sin(angle+tau*a/360)) for a,r in outline]
        verts = [(x,y,z) for y in (depth,depth+.0007) for x,z in coords]
        n = len(coords)
        faces = [tuple(range(n-1,-1,-1)), tuple(range(n,2*n))]
        faces.extend((j,(j+1)%n,n+(j+1)%n,n+j) for j in range(n))
        mesh('Stamped iris leaf', verts, faces, iris[i % 2], blade, .00023)
        cylinder('Leaf hinge pin', (pin_x,depth-.001,pin_z), (pin_x,depth+.006,pin_z), .007, rim, blade, .0009, 20)

    front = empty('front-lens', (ax,-.349,az), root)
    front['occurrenceId'] = front.name
    annulus('Front lens barrel', axis, -.423, -.307, .220, .170, black, front, .005)
    annulus('Lens lip', axis, -.427, -.404, .225, .163, tooth, front, .004)
    annulus('Concave light trap', axis, -.418, -.388, .174, .149, dark_inner, front, .003)
    annulus('Fine plated rim', axis, -.426, -.418, .226, .220, rim, front, .001)
    lens('Convex front lens', axis, -.398, .151, .023, front_glass, front)
    for i in range(48):
        angle = tau*i/48
        p = (ax+.222*cos(angle),-.351,az+.222*sin(angle))
        box('Focusing ring knurl', p, (.0055,.037,.005), tooth, front, .001, (0,-angle,0))
    for i in range(1,8):
        angle = tau*(i-4)/31 + tau/4
        p = (ax+.206*cos(angle),-.428,az+.206*sin(angle))
        box('Focusing distance index', p, (.0016,.0007,.008), print_ink, front, .0003, (0,-angle+tau/4,0))
    label('Front optical marking', '1 : 2.8   /   42', (ax,-.428,az-.186), .021, print_ink, front)
    return root


def photograph(quality):
    studio((1.05,-1.92,.94), (.022,-.104,.300), 67, '464D4A', 'B6CABD', (
        ('Large reflected strip', (-.73,-1.18,1.30), 168, 1.15, 'F8F0D8', .37),
        ('Soft overhead foil', (.28,.22,1.39), 117, .79, 'DDF9E7', .48),
        ('Gold edge strip', (.77,-.32,.52), 38, .20, 'FFCF9D', .62),
        ('Soft optical reflection', (-.38,-1.23,.58), 13, .52, 'DDF8FC', .24),
    ), (1500,1000), quality)

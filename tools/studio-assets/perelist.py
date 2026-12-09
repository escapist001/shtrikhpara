"""Perelist split-flap cabinet with a physical center hinge per cassette."""
import bpy

from common import attach_color_map, box, cylinder, empty, label, material, mesh, studio


def printed_half(name, index, center, stock, parent, upper):
    x, y, z = center
    bottom, top = ((.0048,.117) if upper else (-.117,-.0048))
    pts = [(x-.087,y,z+bottom), (x+.087,y,z+bottom),
           (x+.087,y,z+top), (x-.087,y,z+top)]
    part = mesh(name, pts, [(0,1,2,3)], stock, parent)
    column, row = (index % 4) * 1024, (index // 4) * 1344
    left, right = (column+20)/4096, (column+1004)/4096
    v_mid = 1 - (row+672)/4096
    v_min, v_max = ((v_mid+.007,v_mid+.159) if upper else (v_mid-.159,v_mid-.007))
    uv = part.data.uv_layers.new(name='Atlas')
    for corner, position in zip(uv.data, ((left,v_min),(right,v_min),(right,v_max),(left,v_max))):
        corner.uv = position


def build():
    shell = material('Graphite powder coat', '292F2A', .42, .34, (820, .24, .0007))
    black = material('Cooled interior enclosure', '111916', .22, .52, (520, .24, .001))
    frame_material = material('Anodized face moldings', '444C40', .58, .36)
    metal = material('Satin 304 spindle', 'AAA99A', .86, .23, (930, .12, .00035))
    pinned = material('Phosphate screws', '525850', .72, .29)
    card_material = material('Warm printed paper stock', 'E2CD9D', .03, .67, (1700, .26, .00025))
    stock = material('Paper and carbon-pigment print', 'E2CD9D', rough=.68, grain=(1700,.23,.00021))
    attach_color_map(stock, 'paper-atlas')
    rear_card = material('Pressed graphite laminate', '79705D', .04, .62)
    accent = material('Tangerine enamel', 'DB885B', .18, .4)
    gold = material('Brass bushings', 'B48F4F', .77, .31)
    ink = material('Dense black ink', '222820', rough=.78)
    warm_ink = material('Warm silk screen', 'D8CAAA', rough=.57)

    root = empty('Perelist')
    center_x = -.10
    front = -.139
    width = 1.55
    depth = .262
    height = .716
    base = .054
    frame = empty('front-frame', (center_x, -.147, .39), root)
    box('Back cover', (center_x, .111, base+height/2), (width-.012, .032, height-.01), shell, root, .012)
    box('Top extruded case', (center_x, 0, base+height-.020), (width, depth, .040), shell, root, .012)
    box('Bottom extruded case', (center_x, 0, base+.023), (width, depth, .046), shell, root, .010)
    for sign in (-1, 1):
        x = center_x + sign*(width/2-.022)
        box('End cheek', (x, 0, base+height/2), (.045, depth, height-.039), shell, root, .013)
        box('Rubber pedestal', (center_x + sign*.55, .012, .025), (.26, .217, .051), black, root, .014)
        box('Front vertical molding', (x, front, .413), (.043, .035, .675), frame_material, frame, .007)
    for z, h in ((.108,.060), (.40,.025), (.714,.095)):
        box('Front horizontal molding', (center_x, front, z), (1.493,.036,h), frame_material, frame, .006)
    box('Header inlay', (-.548, front-.025, .712), (.50,.010,.057), shell, frame, .004)
    label('Cabinet identification', 'ПЕРЕЛИСТ  /  СП–03', (-.764, front-.031, .711), .036, warm_ink, frame, 'LEFT')
    label('Specification plate', '12  КАССЕТ', (.585, front-.021, .710), .027, warm_ink, frame, 'RIGHT')
    for z in (.107,.708):
        for x in (-.843,.642):
            cylinder('Front trim fastener', (x, front-.025,z), (x,front-.016,z), .010, pinned, frame, .002, 20)
            box('Slotted drive', (x,front-.0257,z), (.012,.001,.002), black, frame, .0004)
    for i in range(5):
        x = center_x - .570 + .228*i + .114
        for z in (.257,.543):
            box('Front cell divider', (x, front, z), (.012,.036,.235), frame_material, frame, .004)
    label('Serial plate', 'МОД.  03–12      24 В', (center_x, front-.020,.107), .021, warm_ink, frame)
    box('Status marker', (.466,front-.021,.107), (.088,.006,.005), accent, frame, .001)

    lettering = tuple('ШТРИХ') + ('·',) + tuple('ПАРА') + ('·', '')
    for i, glyph in enumerate(lettering):
        x = center_x-.570+.228*(i % 6)
        z = .541 if i < 6 else .257
        slot = empty(f'slot-{i+1:02}', (x, -.077, z), root)
        slot['occurrenceId'] = slot.name
        box('Cassette socket', (x,.018,z), (.209,.176,.250), black, slot, .010)
        for side in (-1,1):
            box('Cassette side flange', (x+side*.099,-.063,z), (.012,.106,.236), shell, slot, .004)
        flap = empty(f'flap-{i+1:02}', (x,-.113,z), slot)
        flap['hingeAxis'] = 'X'
        slot['occupied'] = bool(glyph)
        if not glyph:
            box('Recessed mounting plate', (x,-.072,z), (.163,.009,.193), shell, slot, .009)
            for direction in (-1,1):
                hole_x = x+direction*.069
                cylinder('Exposed mounting hole', (hole_x,-.077,z), (hole_x,-.075,z), .010, gold, slot, .002, 24)
            box('Unbound location marker', (x,-.074,z-.073), (.039,.007,.004), accent, slot, .001)
            label('Machined socket tag', '12', (x,-.078,z-.045), .029, warm_ink, slot)
        cassette = slot if glyph else flap
        cylinder('Hinge pin', (x-.101,-.121,z), (x+.101,-.121,z), .0049, metal, cassette, .0005, 16)
        for side in (-1,1):
            cap_x = x+side*.090
            cylinder('Pin collar', (cap_x-.003,-.121,z), (cap_x+.003,-.121,z), .009, gold, cassette, .001, 20)
        for upper in (True, False):
            row = flap if upper or not glyph else slot
            box('Paper leaf upper' if upper else 'Paper leaf lower', (x,-.116,z+(.061 if upper else -.061)),
                (.180,.0055,.112), card_material, row, .0034)
            box('Paper backing', (x,-.1116,z+(.061 if upper else -.061)),
                (.180,.0033,.112), rear_card, row, .002)
            printed_half('Upper printed sheet' if upper else 'Lower printed sheet', i, (x,-.1192,z), stock, row, upper)
        label('Cassette position stamp', f'{i+1:02}', (x-.070,-.1193,z-.103), .009, ink, cassette)

    drawer = empty('Service tray', (.744, -.011, .232), root)
    box('Spare tray floor', (.754,.000,.172), (.319,.221,.027), shell, drawer, .011)
    box('Spare tray outer lip', (.907,0,.200), (.023,.221,.080), frame_material, drawer, .007)
    box('Spare tray front lip', (.755,-.109,.203), (.320,.019,.073), frame_material, drawer, .006)
    box('Spare tray rear lip', (.755,.101,.203), (.320,.018,.073), frame_material, drawer, .006)
    label('Spare tray tag', 'РЕЗЕРВ', (.784,-.121,.200), .026, warm_ink, drawer)
    for i, x in enumerate((.727,.844)):
        part = empty(f'spare-{i+1:02}', (x,-.009,.210), root)
        part['occurrenceId'] = part.name
        box('Spare cassette chassis', (x, -.011, .218), (.092,.147,.069), black, part, .010)
        box('Spare cassette leaf', (x, -.011, .255), (.076,.128,.006), card_material, part, .004)
        box('Spare cassette label', (x, -.011, .259), (.041,.039,.0025), accent, part, .003)
        cylinder('Spare cassette spindle', (x-.048,-.034,.254),(x+.048,-.034,.254), .0038, metal, part, .001, 16)
    return root


def photograph(quality):
    flap = bpy.data.objects['flap-12']
    for obj in [flap, *flap.children_recursive]:
        obj.hide_render = True
    studio((1.45,-3.45,1.52), (.005,-.015,.372), 68, '98988C', 'A4AAAB', (
        ('Large window', (-1.6,-2.05,2.0), 430, 1.65, 'FFF0D7', .92),
        ('Long overhead', (.42,.55,2.0), 500, 2.3, 'E5FFE9', .67),
        ('Edge card', (1.56,-.39,.86), 180, .62, 'FFD3A7', 1.2),
    ), (1500,1000), quality)

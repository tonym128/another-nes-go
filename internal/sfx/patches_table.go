package sfx

// Code-generated from tools/sfx_patches.py (PATCHES): the handcrafted
// 2A03 multi-voice SFX patches, byte for byte. Each entry is keyed by
// sound resource number; expected is the PCM resource size the patch
// was written for (BuildScript accepts +/-40%, min +/-300 B), mode is
// the DIR_SFX mode byte and script the 2A03 sequencer program.

var patches = map[int]patch{
	// # 0x03 (3): Lab particle accelerator hum (loop; VM ramps vol 18->2)
	0x03: {expected: 27128, mode: 0xC0, script: hexBytes("80 20 3c 00 82 18 3c 00 b3 05 ff 00")},
	// # 0x05 (5): Computer / retinal scanner confirmation chime (f=30, ~1480 Hz)
	0x05: {expected: 3834, mode: 0x80, script: hexBytes("82 3b 0e 00 b1 0a fc 05 85 00 f2 00")},
	// # 0x08 (8): Rain / storm / wind ambience (also 0x66)
	0x08: {expected: 9844, mode: 0xC0, script: hexBytes("81 a0 00 01 5f 03 ff 00")},
	// # 0x09 (9): Ferrari entering garage — V8 engine approach & rev into wet tire skid & halt
	0x09: {expected: 11190, mode: 0x80, script: hexBytes("80 24 3c f8 81 90 fb 80 3e 04 0b 0c 84 0a 83 00 60 02 02 82 3c 2c ff 31 01 06 07 85 02 ff 83 ff ff 02 ff 14 85 02 fb 83 ff ff 03 fa 84 0e 00")},
	// # 0x0A (10): Thunderclap / lightning explosion — sharp crack into rolling thunder
	0x0A: {expected: 11188, mode: 0x80, script: hexBytes("80 24 20 0e 81 40 08 01 36 0e fc 05 83 ff b0 01 fd 0e 86 07 fc 83 ff d0 01 fc 00")},
	// # 0x0B (11): Lab keypad / retinal scanner clean beep (f=18,20,22, ~846 Hz)
	0x0B: {expected: 1062, mode: 0xC0, script: hexBytes("82 3b 06 00 b1 0a f8 00")},
	// # 0x0C (12): Retinal scanner laser beam / elevator air-rush hiss (f=10,15)
	0x0C: {expected: 6226, mode: 0x80, script: hexBytes("81 30 00 01 2c 08 03 82 44 2c 00 33 02 01 0c 83 ff 40 00 00 85 00 00 14 83 ff ff 02 f4 85 03 f8 00")},
	// # 0x0D (13): Car door unlatch (f=20, v=25) & heavy door slam (f=12, v=63)
	0x0D: {expected: 1428, mode: 0xC0, script: hexBytes("80 2a 06 38 81 60 0e 01 07 0c e4 00")},
	// # 0x0E (14): Deep earthquake / shockwave / thunder roll (Parts 1, 7)
	0x0E: {expected: 5104, mode: 0x80, script: hexBytes("80 2e 32 06 81 c0 01 01 38 08 03 0e 83 ff d0 01 fe 84 04 16 83 ff ff 01 fa 00")},
	// # 0x0F (15): Heavy low boom / teleport thud (Parts 1, 7)
	0x0F: {expected: 1950, mode: 0xC0, script: hexBytes("80 30 12 1c 81 b0 04 01 12 0a f7 00")},
	// # 0x10 (16): Underwater / cavern eerie submerged hum (loop)
	0x10: {expected: 22178, mode: 0xC0, script: hexBytes("80 36 6e 00 81 c0 00 01 6e 02 00 00")},
	// # 0x2C (44): Crisp hard-floor lab footsteps (f=15) & sharp electrical sparks (f=20..30)
	0x2C: {expected: 882, mode: 0xC0, script: hexBytes("80 2e 02 40 81 50 0e 01 05 0b dc 00")},
	// # 0x2D (45): Lester's death scream ("YAAA!") — sharp vocal yell dropping into agonised gasp
	0x2D: {expected: 7684, mode: 0x80, script: hexBytes("82 32 26 fe 35 0b 03 80 3e 1c 02 81 50 02 00 24 07 ff 06 85 04 fe 0e 85 08 f9 83 ff ff 04 fa 00")},
	// # 0x30 (48): Black Beast ferocious guttural panther growl & roar!
	0x30: {expected: 13374, mode: 0x80, script: hexBytes("81 b0 ff 81 3a 0c 04 80 25 34 fe 82 1c 2e ff 35 04 02 0c 83 80 a0 01 ff 84 03 85 02 fe 18 83 00 c0 01 fa 84 06 85 05 fa 00")},
	// # 0x31 (49): Underwater rising bubbles ("blub-blub-BLOOP!") (also 0x6D)
	0x31: {expected: 5278, mode: 0x80, script: hexBytes("80 31 07 ea 08 80 34 07 ec 08 80 39 0a ee 00")},
	// # 0x32 (50): Deeper surfacing bubbles ("glug-BLOOP") + subtle water froth
	0x32: {expected: 6246, mode: 0x80, script: hexBytes("80 30 09 f0 81 90 fe 00 14 04 fd 0a 80 35 0a ec 00")},
	// # 0x33 (51): Mechanical keyboard click-clack (Lester typing on Peanut 3000)
	0x33: {expected: 614, mode: 0xC0, script: hexBytes("81 20 0c 01 03 09 d0 82 42 02 12 31 05 d0 00")},
	// # 0x35 (53): Tiny crisp click / worm / twig snap
	0x35: {expected: 424, mode: 0xC0, script: hexBytes("81 30 0e 01 03 0a d0 80 38 02 30 00")},
	// # 0x36 (54): Pneumatic/hydraulic sliding door (garage & elevator) — Triangle + Noise only
	0x36: {expected: 8172, mode: 0x80, script: hexBytes("80 24 1c 05 81 50 10 01 2a 09 f2 03 83 ff 80 01 ff 19 83 ff ff 03 f9 00")},
	// # 0x39 (57): Beast swipe / tentacle wet slash-hiss
	0x39: {expected: 3626, mode: 0x80, script: hexBytes("81 50 06 01 18 0c f9 82 30 10 0e 35 07 f8 80 2e 0e 12 08 83 ff ff 04 f7 00")},
	// # 0x3A (58): Short dull fleshy thud / slug bump
	0x3A: {expected: 870, mode: 0xC0, script: hexBytes("80 28 05 2c 81 a0 08 01 05 07 e8 00")},
	// # 0x3C (60): Heavy outdoor/corridor boot footsteps — tight heel thud + gravel crunch
	0x3C: {expected: 5010, mode: 0xC0, script: hexBytes("80 2a 03 40 81 80 08 01 08 0c e8 00")},
	// # 0x3D (61): Wet slap / tentacle splash / mud impact
	0x3D: {expected: 1760, mode: 0x80, script: hexBytes("80 2c 06 20 81 80 fa 01 10 0b f8 05 83 ff 60 06 f2 00")},
	// # 0x3E (62): Colossal beast crash / seismic teleport boom
	0x3E: {expected: 8622, mode: 0x80, script: hexBytes("80 32 26 0c 81 a0 02 01 44 0e fe 82 26 18 10 b1 08 fb 10 83 ff d0 01 fc 84 08 1a 83 ff ff 01 fa 00")},
	// # 0x3F (63): Soda can pull-tab metallic snap + carbonated fizz!
	0x3F: {expected: 1274, mode: 0x80, script: hexBytes("82 48 02 0e 31 09 d8 81 10 02 00 09 0c fa 02 83 ff 20 04 e8 00")},
	// # 0x40 (64): Soda can sip / wet glug & soft fizzy swallow
	0x40: {expected: 4766, mode: 0x80, script: hexBytes("80 2c 06 f2 81 80 02 00 12 06 fd 08 80 2e 06 f2 08 81 50 08 00 06 05 f0 00")},
	// # 0x41 (65): Setting aluminum soda can down on console (hollow clink + settle)
	0x41: {expected: 2484, mode: 0x80, script: hexBytes("80 34 04 24 81 60 08 80 04 08 e4 04 80 36 03 2c 81 50 0a 00 05 06 ea 00")},
	// # 0x4A (74): Quick dry footstep / scuff on alien soil
	0x4A: {expected: 960, mode: 0xC0, script: hexBytes("80 2c 02 40 81 50 0c 01 05 0a e0 00")},
	// # 0x4B (75): Water splash / plunge (also 0x6C)
	0x4B: {expected: 5094, mode: 0x80, script: hexBytes("80 2c 08 1c 81 70 f8 01 1e 0b 02 06 83 ff 40 04 fa 0c 83 ff 60 05 f6 00")},
	// # 0x4D (77): Meaty body punch / knockback thwack
	0x4D: {expected: 1530, mode: 0xC0, script: hexBytes("80 30 08 20 81 80 08 01 09 0c ec 00")},
	// # 0x4E (78): Slug squish / quick wet snap
	0x4E: {expected: 606, mode: 0xC0, script: hexBytes("80 28 03 34 81 60 0e 01 04 09 dc 00")},
	// # 0x4F (79): Heavy landing stomp / kick impact
	0x4F: {expected: 1602, mode: 0xC0, script: hexBytes("80 28 05 34 81 70 0a 01 08 0c e8 00")},
	// # 0x50 (80): Black Beast low menacing snarl / stalking growl
	0x50: {expected: 6608, mode: 0x80, script: hexBytes("81 b0 fe 81 22 08 fe 80 28 1e fe 0e 83 00 a0 02 fa 84 06 00")},
	// # 0x51 (81): Ultra-short soft tap / pebble (also 0x60)
	0x51: {expected: 232, mode: 0xC0, script: hexBytes("81 40 10 01 03 05 e0 00")},
	// # 0x52 (82): Alien laser pistol shot / stun zap (Parts 2-6)
	0x52: {expected: 4130, mode: 0x80, script: hexBytes("82 32 0e 0e 31 0c f6 81 40 0a 81 0c 0b f4 80 2c 08 24 05 83 00 70 06 ee 85 16 ee 00")},
	// # 0x54 (84): Distant cavern / storm ambient rumble (also 0x6E)
	0x54: {expected: 22698, mode: 0xC0, script: hexBytes("80 2c 64 01 81 d0 00 01 73 05 ff 00")},
	// # 0x55 (85): Quick light running footsteps on stone/metal
	0x55: {expected: 2448, mode: 0xC0, script: hexBytes("80 2c 02 40 81 60 0c 01 05 07 e6 00")},
	// # 0x56 (86): Massive laser / force-field disintegration blast!
	0x56: {expected: 11330, mode: 0x80, script: hexBytes("82 38 2a 0a 35 0d fe 81 30 06 80 36 0e ff 80 2e 24 0a 0a 83 00 90 02 fd 85 10 fb 16 83 ff c0 01 fa 84 0c 00")},
	// # 0x57 (87): Shield-buster laser blast / sizzling plasma whip (Parts 3-7)
	0x57: {expected: 5420, mode: 0x80, script: hexBytes("82 3a 12 0a 35 0b f8 81 30 08 01 14 0c f8 06 83 80 60 06 f4 85 12 f2 00")},
	// # 0x58 (88): Sharp laser shot / shield ricochet crack (Parts 3-6)
	0x58: {expected: 1460, mode: 0xC0, script: hexBytes("82 40 08 10 31 0d ea 81 20 0c 81 09 0d ec 00")},
	// # 0x59 (89): Charging laser pistol — deep throbbing sci-fi hum (loop)
	0x59: {expected: 9140, mode: 0x80, script: hexBytes("82 1e 38 00 73 08 fc 80 2a 38 00 81 b0 00 81 38 05 fe 0c 87 0b fc 86 07 fe 0c 87 08 fd 86 05 ff 0c 87 0b fb 86 07 fc 0a 85 00 f6 83 ff ff 01 f8 00")},
	// # 0x5A (90): Crumbling rock / breaking door / shattering debris
	0x5A: {expected: 8100, mode: 0x80, script: hexBytes("80 2a 0c 1c 81 70 05 01 2a 0c fa 0a 86 09 fb 83 ff 90 03 fb 80 2c 08 20 0e 83 ff b0 02 f9 00")},
	// # 0x5B (91): Heavy plasma impact / door hit thump
	0x5B: {expected: 3360, mode: 0xC0, script: hexBytes("80 2e 0a 22 81 40 0e 01 0c 0c f0 82 38 05 18 31 08 e4 00")},
	// # 0x5C (92): Sharp laser pew / high-tech ricochet ping
	0x5C: {expected: 1320, mode: 0xC0, script: hexBytes("82 42 05 0e 31 0b e0 81 20 0e 81 05 0a e0 00")},
	// # 0x5D (93): Heavy plasma blast / blowing open armored door
	0x5D: {expected: 5640, mode: 0x80, script: hexBytes("80 2e 14 12 81 50 06 01 20 0d fc 82 34 0c 12 31 09 f4 0a 83 ff b0 02 f8 00")},
	// # 0x5E (94): Razor-sharp metallic trigger click / switch snap
	0x5E: {expected: 490, mode: 0xC0, script: hexBytes("81 10 10 81 03 0b cc 82 48 02 10 31 07 cc 00")},
	// # 0x5F (95): Fast metallic laser ricochet zip
	0x5F: {expected: 2026, mode: 0xC0, script: hexBytes("81 10 06 81 08 0a ee 82 40 07 fa 33 08 ee 00")},
	// # 0x60 (96): Ultra-short soft tap (= 0x51)
	0x60: {expected: 232, mode: 0xC0, script: hexBytes("81 40 10 01 03 05 e0 00")},
	// # 0x61 (97): Hanging prison cage swinging creak / pulley hum (loop)
	0x61: {expected: 14712, mode: 0xC0, script: hexBytes("80 32 5a 01 82 2a 55 00 b3 05 ff 00")},
	// # 0x62 (98): Short steam / air puff hiss
	0x62: {expected: 4472, mode: 0xC0, script: hexBytes("81 30 06 01 0b 09 f2 00")},
	// # 0x63 (99): Metallic clank / cage rattle / weapon drop (two-hit bounce)
	0x63: {expected: 5296, mode: 0x80, script: hexBytes("81 40 08 81 08 0a ee 82 38 05 0c 31 07 e8 07 81 30 0a 81 09 07 f2 82 3c 04 10 31 05 e8 00")},
	// # 0x64 (100): Alien guard hit grunt ("UGH!")
	0x64: {expected: 2724, mode: 0x80, script: hexBytes("82 24 0e fc 75 0a f8 80 2e 0a 10 81 80 04 00 0c 06 f7 06 85 0c f2 00")},
	// # 0x65 (101): Crystalline cave water drip ("plip!")
	0x65: {expected: 730, mode: 0xC0, script: hexBytes("80 36 04 ee 82 34 02 f4 b1 06 dc 00")},
	// # 0x66 (102): Cavern wind / rain (= 0x08)
	0x66: {expected: 9844, mode: 0xC0, script: hexBytes("81 a0 00 01 5f 03 ff 00")},
	// # 0x67 (103): Hanging metal cage crashing onto floor + bouncing rattle!
	0x67: {expected: 4848, mode: 0x80, script: hexBytes("80 2c 0a 22 81 50 08 80 0e 0d f2 82 36 08 10 31 09 ee 0e 81 60 06 80 0c 08 f6 80 2e 06 28 00")},
	// # 0x68 (104): Dungeon / cell eerie low subterranean synth drone (loop)
	0x68: {expected: 23896, mode: 0xC0, script: hexBytes("80 2a 73 00 82 1e 6e 00 b3 04 ff 00")},
	// # 0x69 (105): Haunting slow-swelling cavern synth pad (3s atmospheric chord)
	0x69: {expected: 41506, mode: 0x80, script: hexBytes("80 26 82 ff 82 1c 87 ff b3 03 02 28 85 00 00 84 00 2d 85 01 fd 84 02 00")},
	// # 0x6A (106): Rushing floodwater / cavern waterfall roar (loop; one-shot so splashes layer)
	0x6A: {expected: 11880, mode: 0xC0, script: hexBytes("81 90 00 01 73 09 ff 80 28 6e 00 00")},
	// # 0x6B (107): Shattering glass / chandelier & metal cascade!
	0x6B: {expected: 20934, mode: 0x80, script: hexBytes("81 30 08 01 0e 0d f6 82 48 06 08 31 0b ee 80 2e 08 20 06 82 4e 05 04 31 09 e8 81 10 04 81 08 08 f2 07 82 4a 05 06 31 08 e8 08 82 50 06 04 31 07 ee 81 20 06 81 0a 06 f6 09 82 4c 06 06 31 06 f2 0a 82 51 05 04 31 05 ee 0b 82 4d 06 08 31 04 f4 00")},
	// # 0x6C (108): Water splash (= 0x4B)
	0x6C: {expected: 5094, mode: 0x80, script: hexBytes("80 2c 08 1c 81 70 f8 01 1e 0b 02 06 83 ff 40 04 fa 0c 83 ff 60 05 f6 00")},
	// # 0x6D (109): Water bubbles (= 0x31)
	0x6D: {expected: 5278, mode: 0x80, script: hexBytes("80 31 07 ea 08 80 34 07 ec 08 80 39 0a ee 00")},
	// # 0x6E (110): Distant cavern rumble (= 0x54)
	0x6E: {expected: 22698, mode: 0xC0, script: hexBytes("80 2c 64 01 81 d0 00 01 73 05 ff 00")},
	// # 0x6F (111): Alien sci-fi ray / teleporter — sparkling high warble into deep rumble
	0x6F: {expected: 17500, mode: 0x80, script: hexBytes("82 46 18 fe 37 0a ff 81 30 04 80 14 06 fd 0a 82 42 10 03 37 09 fc 0e 80 2a 2c 04 81 90 02 00 30 0c fe 18 83 ff c0 01 f9 00")},
	// # 0x70 (112): Alien speech #1 ("A-LES-TA!" — 3-syllable guard shout)
	0x70: {expected: 3472, mode: 0x80, script: hexBytes("82 2a 07 fe 75 0a fe 80 36 07 00 07 81 40 04 01 04 07 ec 82 2e 08 04 35 0b fc 80 3a 08 04 09 81 30 08 01 03 08 e0 82 2b 08 08 75 09 f2 00")},
	// # 0x71 (113): Alien speech #2 ("NO!" — sharp stern guard bark)
	0x71: {expected: 2532, mode: 0x80, script: hexBytes("82 2c 10 fd 75 0b 02 80 38 0f 04 81 70 04 01 0c 06 f8 07 85 0a f2 00")},
	// # 0x72 (114): Alien speech #3 ("MOO-CHA-NA!" — expressive 3-syllable phrase)
	0x72: {expected: 6538, mode: 0x80, script: hexBytes("82 26 0e fe b5 08 03 80 32 0e ff 0f 81 50 04 01 05 08 ec 82 2d 0d 02 75 0b fe 80 38 0d 02 0e 82 2a 0f 05 75 0a f7 80 35 0e 04 00")},
	// # 0x73 (115): Alien speech #4 ("MAI-TU-BA!" — iconic Buddy greeting!)
	0x73: {expected: 9682, mode: 0x80, script: hexBytes("82 27 0d fd 75 09 02 80 33 0d fe 0e 81 40 08 00 03 06 e8 82 2c 0c 01 75 0a fe 80 38 0c 00 0e 82 30 10 fd 75 0b fa 80 3c 0e fe 00")},
	// # 0x74 (116): Heavy rockfall / explosive blast rumble
	0x74: {expected: 9264, mode: 0x80, script: hexBytes("80 2c 20 0e 81 60 04 01 40 0d fe 0e 80 2a 10 12 86 0a fd 83 ff a0 02 fd 18 83 ff d0 01 fa 00")},
	// # 0x75 (117): Alien guard dying pain scream ("AAAH!")
	0x75: {expected: 4886, mode: 0x80, script: hexBytes("82 3a 22 fe 35 0b 02 81 50 03 01 1e 07 fe 0c 85 06 fb 83 ff ff 04 fa 00")},
	// # 0x77 (119): Heavy knuckle punch / body blow
	0x77: {expected: 1514, mode: 0xC0, script: hexBytes("80 2e 07 26 81 70 0a 01 07 0c e6 00")},
	// # 0x78 (120): Quick whip-snap / sharp light hit
	0x78: {expected: 1084, mode: 0xC0, script: hexBytes("81 30 0e 00 05 0b de 80 32 03 30 00")},
	// # 0x79 (121): Heavy kick impact / low grunt thump
	0x79: {expected: 2282, mode: 0xC0, script: hexBytes("80 2a 07 28 81 60 0a 01 07 0b e8 82 2e 04 14 71 07 e4 00")},
	// # 0x7A (122): Choking / struggle gasp ("UHHH")
	0x7A: {expected: 5240, mode: 0x80, script: hexBytes("82 24 1a 04 75 09 fd 80 30 14 0a 81 80 02 00 18 06 fd 0c 85 08 f7 83 ff ff 04 f9 00")},
	// # 0x7B (123): Giant rolling boulders / seismic rumble
	0x7B: {expected: 17198, mode: 0xC0, script: hexBytes("80 2e 82 01 81 d0 00 01 8c 08 ff 00")},
	// # 0x7C (124): Crisp rock chip / sharp crack
	0x7C: {expected: 1742, mode: 0xC0, script: hexBytes("81 20 0c 01 05 0a e0 82 42 02 10 31 06 d4 00")},
	// # 0x84 (132): Battle Tank engine idle — deep rhythmic diesel armored rumble (loop)
	0x84: {expected: 26414, mode: 0xC0, script: hexBytes("80 1e 73 00 81 d0 00 81 73 08 ff 00")},
	// # 0x88 (136): Deep echoing cave creature groan / distant monster roar
	0x88: {expected: 9340, mode: 0x80, script: hexBytes("80 30 36 05 82 2a 38 04 75 08 01 81 b0 01 81 3a 07 ff 18 83 00 d0 01 fc 85 06 fb 84 06 00")},
	// # 0x8B (139): Battle Tank turbine / thruster rev roar (loop; scales with VM freq 10..34)
	0x8B: {expected: 20314, mode: 0xC0, script: hexBytes("81 90 fe 81 41 09 ff 80 28 3c fe 82 24 37 fe 35 05 ff 00")},
	// # 0x8C (140): Tank cannon / heavy missile explosion!
	0x8C: {expected: 17432, mode: 0x80, script: hexBytes("80 30 1c 12 81 40 07 01 3a 0f fd 82 2e 12 14 31 0b f8 0a 83 ff a0 02 fc 84 0a 16 83 ff d0 01 fa 00")},
	// # 0x8D (141): Sparkling alien laser / teleporter / bird — cascading 3-pulse crystal trill!
	0x8D: {expected: 10556, mode: 0x80, script: hexBytes("82 3c 0b 02 37 0a fe 80 46 0a 02 0a 82 39 0c 03 77 09 fd 80 43 0b 03 0b 82 35 0e 05 77 08 f9 80 3f 0c 05 00")},
	// # 0x8E (142): Tank plasma cannon / massive fiery ejection blast!
	0x8E: {expected: 16328, mode: 0x80, script: hexBytes("81 30 05 01 42 0e fe 82 36 20 0c 35 0b fc 80 2e 1e 0e 0e 83 ff 90 02 fd 18 83 ff c0 01 fa 00")},
}

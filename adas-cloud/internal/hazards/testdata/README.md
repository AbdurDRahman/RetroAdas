# Test data: real roads

These files hold real road shapes for the road-following search tests
(`docs/design.md` section 5). GitHub shows a `.geojson` file as a map.

**Map data © OpenStreetMap contributors**, available under the Open Database
License (ODbL) 1.0: https://www.openstreetmap.org/copyright

In every file, coordinates are `[longitude, latitude]`, as GeoJSON requires, and
the points of a road are in driving order. The tests do not download anything;
they read these files.

All three were made the same way: downloaded from OpenStreetMap's public query
service (Overpass), the pieces of a road joined end to end into one line, and a
stretch cut out at existing points. Nothing was moved, smoothed or added.

## `salt_range_m2.geojson` — the M-2 motorway through the Salt Range

| Road | What it is |
|---|---|
| `m2_southbound` | About 5 kilometers of the southbound carriageway, the descent south of Kallar Kahar. |
| `m2_northbound` | The northbound carriageway along the same stretch, 13 to 25 meters from the other. |
| `service_road_1`, `service_road_2` | Two short service roads (about 150 meters each) that touch the motorway. |

This stretch was chosen because it is the most winding 5 kilometers of the M-2
in the area: in its first kilometer the distance by road is 2.2 times the
straight line. No other mapped road runs beside it; the nearest is about 680
meters away.

Downloaded on 2026-11-15 with `way["highway"](32.645,72.730,32.690,72.765); out geom;`
and the same for the larger roads of the area `(32.66,72.70,32.80,72.95)`; the
motorway's pieces are those with `ref = M-2`.

## `monte_limbara_sp51.geojson` — hairpins on Monte Limbara, Sardinia

| Road | What it is |
|---|---|
| `sp51_eastbound` | The first 3 kilometers of the provincial road SP51, eastwards from its junction with the SS392. |

The road runs in a zigzag: 19 hairpins (a turn of 150° or more within 100
meters) in 3 kilometers. Measured 50 meters either side of each tip, the two
sides of a hairpin are 18 to 50 meters apart, 14 of them under 40. The legs of
the zigzag are stacked at least 21 meters apart (54 meters is typical), so a
vehicle on one leg is close to the legs above and below it. The road is 2,984
meters long; its two ends are 835 meters apart in a straight line.

Downloaded on 2026-11-27 with `way["highway"]["ref"~"^(SP51|SS392)$"](40.80,9.05,40.90,9.20); out tags geom;`.

## `campidano_ss131.geojson` — a road beside a main road, Sardinia

| Road | What it is |
|---|---|
| `ss131_southbound` | About 4.8 kilometers of the SS131 "Carlo Felice", southbound carriageway, on the flat plain between Sardara and Sanluri. |
| `ss131_northbound` | The northbound carriageway along the same stretch, 8 to 12 meters from the other. |
| `service_road_southbound` | The "Complanare sinistra", a two-way service road beside the southbound carriageway (OpenStreetMap way 139845553), its points in the southbound direction. |

From 520 meters along the service road to its end, 4,830 meters along (a
stretch of about 4,300 meters), it runs 14 to 40 meters from the southbound
carriageway, and within 20 meters of it for 1,505 meters of that.

Downloaded on 2026-11-27 with `way["highway"="trunk"]["ref"="SS131"](39.53,8.82,39.61,8.92); way(id:139845553); out tags geom;`.

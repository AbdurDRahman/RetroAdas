package hazards_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/AbdurDRahman/RetroAdas/adas-cloud/database/testdatabase"
	"github.com/AbdurDRahman/RetroAdas/adas-cloud/internal/devices"
	"github.com/AbdurDRahman/RetroAdas/adas-cloud/internal/hazards"
)

// --- fixtures: real roads ---
//
// The files in testdata/ hold real road shapes from OpenStreetMap (credit and
// details in testdata/README.md). These helpers let a test say "the vehicle
// is 300 meters along the southbound carriageway" and get the real position
// and the real direction of the road there.

// The test data files, one per place.
const (
	// About 5 kilometers of the M-2 motorway through the Salt Range, both
	// carriageways: bends on a fast road.
	saltRangeTestDataFile = "salt_range_m2.geojson"

	// About 3 kilometers of the SP51 on Monte Limbara, Sardinia: a zigzag of
	// 19 hairpins, its legs stacked 21 meters apart or more.
	monteLimbaraTestDataFile = "monte_limbara_sp51.geojson"

	// About 5 kilometers of the SS131 on the Campidano plain, Sardinia: two
	// carriageways 8 to 12 meters apart, and a service road beside them going
	// the same way.
	campidanoTestDataFile = "campidano_ss131.geojson"
)

// testRoad is one road of a file: its points in driving order.
type testRoad struct {
	longitudes []float64
	latitudes  []float64
}

// loadTestRoad reads one road, by its name, from one file in testdata/. A
// file can hold several roads (two carriageways and a service road, for
// example), so a test asks for each road it needs.
func loadTestRoad(test *testing.T, fileName string, roadName string) testRoad {
	test.Helper()
	fileContent, err := os.ReadFile(filepath.Join("testdata", fileName))
	require.NoError(test, err)

	var file struct {
		Features []struct {
			Properties struct {
				Name string `json:"name"`
			} `json:"properties"`
			Geometry struct {
				// GeoJSON writes a point as [longitude, latitude].
				Coordinates [][2]float64 `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	require.NoError(test, json.Unmarshal(fileContent, &file))

	for _, feature := range file.Features {
		if feature.Properties.Name != roadName {
			continue
		}
		var road testRoad
		for _, coordinate := range feature.Geometry.Coordinates {
			road.longitudes = append(road.longitudes, coordinate[0])
			road.latitudes = append(road.latitudes, coordinate[1])
		}
		return road
	}
	require.FailNow(test, "no road named "+roadName+" in testdata/"+fileName)
	return testRoad{}
}

// roadLineSQL starts every query below: it turns the road's two lists of
// numbers ($1 longitudes, $2 latitudes) into one line.
const roadLineSQL = `
	WITH road AS (
	    SELECT ST_MakeLine(ST_SetSRID(ST_MakePoint(longitude, latitude), 4326) ORDER BY point_number)::geography AS line
	    FROM unnest($1::double precision[], $2::double precision[])
	         WITH ORDINALITY AS points (longitude, latitude, point_number)
	)`

// placeOnRoad returns the position a distance along the road from its start,
// and the compass direction the road runs right there: from 1 meter before to
// 1 meter after. That is the heading a receiver reports, worked out from the
// vehicle's velocity at that moment. A direction towards a point further
// ahead would already be turned into a bend, by up to about 30° at a tight
// hairpin tip, and would make the vehicle seem to point where it doesn't.
func placeOnRoad(test *testing.T, transaction *sql.Tx, road testRoad, metersAlong float64) (hazards.Position, float64) {
	test.Helper()
	var position hazards.Position
	var headingDegrees float64
	err := transaction.QueryRow(
		roadLineSQL+`
		 SELECT ST_Y(place::geometry), ST_X(place::geometry),
		        degrees(ST_Azimuth(
		            ST_LineInterpolatePoint(line, greatest(($3::double precision - 1) / ST_Length(line), 0)),
		            ST_LineInterpolatePoint(line, least(($3::double precision + 1) / ST_Length(line), 1))))
		 FROM road,
		      LATERAL (SELECT ST_LineInterpolatePoint(line, $3::double precision / ST_Length(line)) AS place) AS located`,
		pq.Array(road.longitudes), pq.Array(road.latitudes), metersAlong,
	).Scan(&position.Latitude, &position.Longitude, &headingDegrees)
	require.NoError(test, err)
	return position, headingDegrees
}

// The device's recording rule (docs/design.md section 5). The server doesn't
// know these numbers, it only checks the trail's limits, so they live here.
const (
	deviceTrailPointEveryMeters         = 25
	deviceTrailPointAfterTurningDegrees = 30
)

// roadSample is where a vehicle driving the road is at one meter, and which
// way it is heading there.
type roadSample struct {
	metersAlong    float64
	position       hazards.Position
	headingDegrees float64
}

// trailAlongRoad is what a device driving the road would have recorded, from
// fromMeters up to (not including) toMeters, where it sends its report. Like a
// device, it records a point every 25 meters driven, and also as soon as its
// heading has turned more than 30° since the last point, so a bend keeps its
// shape.
func trailAlongRoad(test *testing.T, transaction *sql.Tx, road testRoad, fromMeters float64, toMeters float64) []hazards.Position {
	test.Helper()
	samples := samplesEveryMeter(test, transaction, road, fromMeters, toMeters)

	lastRecorded := samples[0]
	trail := []hazards.Position{lastRecorded.position}
	for _, sample := range samples[1:] {
		drivenSinceLastPointMeters := sample.metersAlong - lastRecorded.metersAlong
		turnedSinceLastPointDegrees := smallerAngleBetweenDegrees(sample.headingDegrees, lastRecorded.headingDegrees)
		if drivenSinceLastPointMeters < deviceTrailPointEveryMeters && turnedSinceLastPointDegrees <= deviceTrailPointAfterTurningDegrees {
			continue
		}
		trail = append(trail, sample.position)
		lastRecorded = sample
	}
	return trail
}

// samplesEveryMeter plays the role of the device's positioning receiver: the
// vehicle's position and heading at every meter of the road, so that
// trailAlongRoad can apply the recording rule exactly as a device would. The
// heading is the road's direction over the next meter, as a receiver works it
// out from movement.
func samplesEveryMeter(test *testing.T, transaction *sql.Tx, road testRoad, fromMeters float64, toMeters float64) []roadSample {
	test.Helper()
	rows, err := transaction.Query(
		roadLineSQL+`,
		 placed AS (
		     -- One point every meter along the whole road, placed in a single
		     -- pass: the n-th point is n meters along. Placing each point
		     -- separately (ST_LineInterpolatePoint) walks the line from its
		     -- start every time and made these tests fifteen times slower; cutting
		     -- the stretch out first (ST_LineSubstring) gave the wrong part of
		     -- the road on a geography line.
		     SELECT (ST_DumpPoints(ST_LineInterpolatePoints(line, 1 / ST_Length(line))::geometry)).*
		     FROM road
		 ),
		 samples AS (
		     SELECT path[1]::double precision AS meters_along,
		            geom::geography AS place,
		            -- The heading is the direction to the next sample, one
		            -- meter on.
		            degrees(ST_Azimuth(geom::geography, lead(geom::geography) OVER (ORDER BY path[1]))) AS heading_degrees
		     FROM placed
		 )
		 SELECT meters_along, ST_Y(place::geometry), ST_X(place::geometry), heading_degrees
		 FROM samples
		 WHERE meters_along >= $3 AND meters_along < $4
		   -- The road's last point has no next one, so no heading.
		   AND heading_degrees IS NOT NULL
		 ORDER BY meters_along`,
		pq.Array(road.longitudes), pq.Array(road.latitudes), fromMeters, toMeters,
	)
	require.NoError(test, err)
	defer rows.Close()

	var samples []roadSample
	for rows.Next() {
		var sample roadSample
		require.NoError(test, rows.Scan(&sample.metersAlong, &sample.position.Latitude, &sample.position.Longitude, &sample.headingDegrees))
		samples = append(samples, sample)
	}
	require.NoError(test, rows.Err())
	require.NotEmpty(test, samples, "no road between %.0f and %.0f meters", fromMeters, toMeters)
	return samples
}

// smallerAngleBetweenDegrees is the smaller angle between two compass
// directions: 350° and 10° are 20° apart, not 340°.
func smallerAngleBetweenDegrees(firstDegrees float64, secondDegrees float64) float64 {
	difference := math.Mod(math.Abs(firstDegrees-secondDegrees), 360)
	return math.Min(difference, 360-difference)
}

// metersAlongRoadNearestTo returns how far along the road its nearest place to
// a position lies. It is how a test finds "the spot on the other carriageway
// right beside this one".
func metersAlongRoadNearestTo(test *testing.T, transaction *sql.Tx, road testRoad, position hazards.Position) float64 {
	test.Helper()
	var metersAlong float64
	err := transaction.QueryRow(
		roadLineSQL+`
		 SELECT ST_LineLocatePoint(line, ST_SetSRID(ST_MakePoint($3, $4), 4326)::geography) * ST_Length(line)
		 FROM road`,
		pq.Array(road.longitudes), pq.Array(road.latitudes), position.Longitude, position.Latitude,
	).Scan(&metersAlong)
	require.NoError(test, err)
	return metersAlong
}

// potholeMetersAlong is where the pothole of these tests lies on the
// southbound carriageway: just after the winding first kilometer, where the
// road swings from south to south-east, west, north-west and back to south.
const potholeMetersAlong = 1100

// reportPotholeOnTheSouthboundCarriageway reports the M-2 tests' pothole.
func reportPotholeOnTheSouthboundCarriageway(test *testing.T, transaction *sql.Tx, southbound testRoad, withTrail bool) int64 {
	test.Helper()
	return reportPotholeOnRoad(test, transaction, southbound, potholeMetersAlong, withTrail)
}

// reportPotholeOnRoad sends a real report through ProcessReport, as a Jetson
// driving the road would: the pothole's position a distance along the road,
// the road's direction there and, if asked, the trail of the kilometer before
// it.
func reportPotholeOnRoad(test *testing.T, transaction *sql.Tx, road testRoad, potholeMetersAlong float64, withTrail bool) int64 {
	test.Helper()
	seedDevice(test, transaction, jetsonDeviceID, devices.DeviceTypeJetsonUnit)
	potholePosition, roadDirectionDegrees := placeOnRoad(test, transaction, road, potholeMetersAlong)
	report := hazards.Report{
		EventTag:       "pothole",
		Latitude:       potholePosition.Latitude,
		Longitude:      potholePosition.Longitude,
		HeadingDegrees: pointerTo(roadDirectionDegrees),
		Confidence:     pointerTo(0.9),
		ReportedBy:     jetsonDeviceID,
		DeviceType:     devices.DeviceTypeJetsonUnit,
	}
	if withTrail {
		report.ApproachPath = trailAlongRoad(test, transaction, road, potholeMetersAlong-1000, potholeMetersAlong)
	}
	outcome, err := hazards.ProcessReport(transaction, report)
	require.NoError(test, err)
	require.Equal(test, withTrail, outcome.ApproachPathStored)
	return outcome.ID
}

// searchFromRoad polls as a vehicle driving a road at 100 kilometers per hour,
// a distance along it, heading the way the road runs there.
func searchFromRoad(test *testing.T, transaction *sql.Tx, road testRoad, metersAlong float64) []hazards.NearbyHazard {
	test.Helper()
	return searchFromRoadAtSpeed(test, transaction, road, metersAlong, 100)
}

// searchFromRoadAtSpeed is searchFromRoad at another speed. The speed sets the
// size of the straight-ahead circle (docs/design.md section 5); it doesn't
// change which paths match.
func searchFromRoadAtSpeed(test *testing.T, transaction *sql.Tx, road testRoad, metersAlong float64, speedKilometersPerHour float64) []hazards.NearbyHazard {
	test.Helper()
	position, roadDirectionDegrees := placeOnRoad(test, transaction, road, metersAlong)
	return searchFromPosition(test, transaction, position, roadDirectionDegrees, speedKilometersPerHour)
}

// searchFromPosition polls with exactly what a device would send: a position,
// a heading and a speed. Tests use it directly when the position is not on
// the road, as with positioning error.
func searchFromPosition(test *testing.T, transaction *sql.Tx, position hazards.Position, headingDegrees float64, speedKilometersPerHour float64) []hazards.NearbyHazard {
	test.Helper()
	searchResult, err := hazards.FindNearby(transaction, searchTestPollingRules, hazards.SearchQuery{
		Latitude:               position.Latitude,
		Longitude:              position.Longitude,
		HeadingDegrees:         headingDegrees,
		SpeedKilometersPerHour: speedKilometersPerHour,
	})
	require.NoError(test, err)
	return searchResult.Hazards
}

// reversedRoad is the same road driven the other way: its points in the
// opposite order.
func reversedRoad(road testRoad) testRoad {
	var reversed testRoad
	for index := len(road.longitudes) - 1; index >= 0; index-- {
		reversed.longitudes = append(reversed.longitudes, road.longitudes[index])
		reversed.latitudes = append(reversed.latitudes, road.latitudes[index])
	}
	return reversed
}

// assertNoRoadMatch checks that none of the hazards was found by following a
// path. The straight-ahead circle may still return them (docs/design.md
// section 5), marked as such, so this is the claim about the road search
// alone: no path says "someone drove from here to that hazard".
func assertNoRoadMatch(test *testing.T, nearbyHazards []hazards.NearbyHazard) {
	test.Helper()
	for _, nearbyHazard := range nearbyHazards {
		assert.NotEqual(test, hazards.MatchedByRoad, nearbyHazard.MatchedBy, "hazard %d", nearbyHazard.ID)
	}
}

// --- tests on the real roads ---

// The test trails must look like the trails real devices send, or the tests
// below would check the search against shapes no device produces. A device
// adds a point whenever its heading has turned more than 30°, so on a hairpin
// its trail follows the bend instead of cutting straight across it, and the
// trail is as long as the road (docs/design.md section 5).
func TestRealRoadATestTrailFollowsTheHairpinsLikeADeviceTrail(test *testing.T) {
	sp51 := loadTestRoad(test, monteLimbaraTestDataFile, "sp51_eastbound")
	transaction := testdatabase.NewTransaction(test)

	// 1,250 to 2,250 meters along holds 10 of the road's hairpins.
	trail := trailAlongRoad(test, transaction, sp51, 1250, 2250)
	// The server ends every path with the reported position.
	reportPosition, _ := placeOnRoad(test, transaction, sp51, 2250)
	trail = append(trail, reportPosition)

	var trailLengthMeters float64
	err := transaction.QueryRow(
		`SELECT ST_Length(ST_MakeLine(ST_SetSRID(ST_MakePoint(longitude, latitude), 4326) ORDER BY point_number)::geography)
		 FROM unnest($1::double precision[], $2::double precision[])
		      WITH ORDINALITY AS points (longitude, latitude, point_number)`,
		pq.Array(longitudesOf(trail)), pq.Array(latitudesOf(trail)),
	).Scan(&trailLengthMeters)
	require.NoError(test, err)

	// 1% of the road: a straight piece between two points stays within about
	// 2 meters of the curve, so the pieces add up to almost the road's length.
	assert.InDelta(test, 1000, trailLengthMeters, 10)
}

// longitudesOf and latitudesOf split positions into the two lists of numbers
// that PostGIS queries take.
func longitudesOf(positions []hazards.Position) []float64 {
	longitudes := make([]float64, 0, len(positions))
	for _, position := range positions {
		longitudes = append(longitudes, position.Longitude)
	}
	return longitudes
}

func latitudesOf(positions []hazards.Position) []float64 {
	latitudes := make([]float64, 0, len(positions))
	for _, position := range positions {
		latitudes = append(latitudes, position.Latitude)
	}
	return latitudes
}

// The whole point of approach paths, on a real mountain road: from every place
// in the bends before the pothole, the vehicle is told about it, with the
// distance by road.
func TestRealRoadAHazardBeyondTheBendsIsFoundAllTheWayThroughThem(test *testing.T) {
	southbound := loadTestRoad(test, saltRangeTestDataFile, "m2_southbound")
	for _, vehicleMetersAlong := range []float64{120, 300, 500, 700, 900, 1050} {
		test.Run(fmt.Sprintf("vehicle %.0f meters along", vehicleMetersAlong), func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			hazardID := reportPotholeOnTheSouthboundCarriageway(test, transaction, southbound, true)

			nearbyHazards := searchFromRoad(test, transaction, southbound, vehicleMetersAlong)

			require.Equal(test, 1, len(nearbyHazards), "number of hazards returned")
			assert.Equal(test, hazardID, nearbyHazards[0].ID)
			assert.Equal(test, hazards.MatchedByRoad, nearbyHazards[0].MatchedBy)
			// 5 meters of tolerance: the trail has a point every 25 meters,
			// so its straight pieces are a little shorter than the real bends.
			assert.InDelta(test, potholeMetersAlong-vehicleMetersAlong, nearbyHazards[0].DistanceMeters, 5)
		})
	}
}

// The same pothole reported without a trail, so only the straight-ahead circle
// can find it. This test records what the circle does on real bends, which is
// the reason the paths were built (docs/design.md section 5).
func TestRealRoadWithoutATrailTheCircleLosesTheHazardInTheBends(test *testing.T) {
	southbound := loadTestRoad(test, saltRangeTestDataFile, "m2_southbound")

	// In the bends the road points away from the pothole, and the circle
	// looks where the road points. Not at 120 meters: there the pothole lies
	// at the circle's edge, so a degree or two of heading decides whether
	// the circle catches it, and the test would check the noise.
	for _, vehicleMetersAlong := range []float64{300, 700} {
		test.Run(fmt.Sprintf("vehicle %.0f meters along gets nothing", vehicleMetersAlong), func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			reportPotholeOnTheSouthboundCarriageway(test, transaction, southbound, false)

			assert.Empty(test, searchFromRoad(test, transaction, southbound, vehicleMetersAlong))
		})
	}

	// Where the circle does catch it, the distance is the straight line
	// across the bend: far less than the 600 meters the vehicle will drive.
	test.Run("vehicle 500 meters along gets the straight-line distance", func(test *testing.T) {
		transaction := testdatabase.NewTransaction(test)
		reportPotholeOnTheSouthboundCarriageway(test, transaction, southbound, false)

		nearbyHazards := searchFromRoad(test, transaction, southbound, 500)

		require.Equal(test, 1, len(nearbyHazards), "number of hazards returned")
		assert.Equal(test, hazards.MatchedByStraightAhead, nearbyHazards[0].MatchedBy)
		assert.Less(test, nearbyHazards[0].DistanceMeters, 400.0)
	})
}

func TestRealRoadAVehiclePastTheHazardIsNotToldAboutIt(test *testing.T) {
	southbound := loadTestRoad(test, saltRangeTestDataFile, "m2_southbound")
	transaction := testdatabase.NewTransaction(test)
	reportPotholeOnTheSouthboundCarriageway(test, transaction, southbound, true)

	assert.Empty(test, searchFromRoad(test, transaction, southbound, potholeMetersAlong+100))
}

// The two carriageways are 13 to 25 meters apart here, so the pothole's path
// passes within reach of a vehicle on the northbound side. Only the direction
// rule keeps it out, and it must: that pothole is not on the northbound
// carriageway.
func TestRealRoadTheOppositeCarriagewayIsNotToldAboutTheHazard(test *testing.T) {
	southbound := loadTestRoad(test, saltRangeTestDataFile, "m2_southbound")
	northbound := loadTestRoad(test, saltRangeTestDataFile, "m2_northbound")

	// Places beside the path (300 and 800 meters along the southbound side)
	// and one beyond the pothole, driving towards it (1,400 meters along).
	for _, southboundMetersAlong := range []float64{300, 800, 1400} {
		test.Run(fmt.Sprintf("beside southbound %.0f meters along", southboundMetersAlong), func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			reportPotholeOnTheSouthboundCarriageway(test, transaction, southbound, true)
			placeOnSouthbound, _ := placeOnRoad(test, transaction, southbound, southboundMetersAlong)
			northboundMetersAlong := metersAlongRoadNearestTo(test, transaction, northbound, placeOnSouthbound)

			assert.Empty(test, searchFromRoad(test, transaction, northbound, northboundMetersAlong))
		})
	}
}

// A service road leaves the motorway about 200 meters along the southbound
// side. A vehicle that has followed it to its end, 130 meters on, has left the
// pothole's road and is no longer told about it.
func TestRealRoadAVehicleThatLeftTheMotorwayIsNotToldAboutTheHazard(test *testing.T) {
	southbound := loadTestRoad(test, saltRangeTestDataFile, "m2_southbound")
	serviceRoad := loadTestRoad(test, saltRangeTestDataFile, "service_road_2")
	transaction := testdatabase.NewTransaction(test)
	reportPotholeOnTheSouthboundCarriageway(test, transaction, southbound, true)

	assert.Empty(test, searchFromRoad(test, transaction, serviceRoad, 130))
}

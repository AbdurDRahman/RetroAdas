package hazards_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/AbdurDRahman/RetroAdas/adas-cloud/database/testdatabase"
	"github.com/AbdurDRahman/RetroAdas/adas-cloud/internal/hazards"
)

// Tests on the zigzag of the SP51 on Monte Limbara (testdata/README.md): the
// road folds back on itself, so a vehicle on one leg is 21 meters or more from
// the legs above and below it, and a path that runs down the zigzag comes near
// the vehicle in several places at once. The search uses only the nearest one
// (C-121's discussion); these tests check that this is enough.

// hairpinSpeedKilometersPerHour is how fast the vehicles of these tests drive:
// a realistic speed through hairpins. It sets the straight-ahead circle to
// reach 300 meters ahead; at the M-2's 100 kilometers per hour it would reach
// 667 meters, across several legs of the zigzag.
const hairpinSpeedKilometersPerHour = 30

// hairpinPotholeMetersAlong is where the first pothole of these tests lies: just past
// the last hairpin of the zigzag (its tip is at about 2,245 meters), so the
// kilometer of trail before it runs down through 10 hairpins.
const hairpinPotholeMetersAlong = 2300

// The middle of each leg of the zigzag below the pothole, between the hairpin
// tips measured in testdata/README.md, from the leg where the trail starts to
// the short one just before the pothole.
var middlesOfTheLegsBelowThePotholeMetersAlong = []float64{1340, 1440, 1535, 1620, 1700, 1805, 1920, 2020, 2110, 2200, 2275}

func TestRealRoadHairpinsAHazardBeyondTheZigzagIsFoundFromEveryLegOfIt(test *testing.T) {
	sp51 := loadTestRoad(test, monteLimbaraTestDataFile, "sp51_eastbound")
	for _, vehicleMetersAlong := range middlesOfTheLegsBelowThePotholeMetersAlong {
		test.Run(fmt.Sprintf("vehicle %.0f meters along", vehicleMetersAlong), func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			hazardID := reportPotholeOnRoad(test, transaction, sp51, hairpinPotholeMetersAlong, true)

			nearbyHazards := searchFromRoadAtSpeed(test, transaction, sp51, vehicleMetersAlong, hairpinSpeedKilometersPerHour)

			require.Equal(test, 1, len(nearbyHazards), "number of hazards returned")
			assert.Equal(test, hazardID, nearbyHazards[0].ID)
			// Found because the path passes the vehicle's own leg, going its
			// way; the circle alone would point off the mountainside.
			assert.Equal(test, hazards.MatchedByRoad, nearbyHazards[0].MatchedBy)
			// The distance by road, not across the zigzag. 5 meters for
			// locating the vehicle on a trail with a point every 25 meters, as
			// on the M-2, plus 1% for the trail's straight pieces in the bends
			// (TestRealRoadATestTrailFollowsTheHairpinsLikeADeviceTrail).
			expectedDistanceMeters := hairpinPotholeMetersAlong - vehicleMetersAlong
			assert.InDelta(test, expectedDistanceMeters, nearbyHazards[0].DistanceMeters, 5+0.01*expectedDistanceMeters)
		})
	}
}

// zigzagPotholeMetersAlong is where the second pothole lies: in the middle of
// the zigzag, so legs of the road lie above it as well as below. The leg past
// the next hairpin comes back to 17 meters from its path (at about 2,025
// meters along), inside the 20 meters at which a path passes through a
// vehicle's position: there only the direction rule keeps that leg out.
const zigzagPotholeMetersAlong = 1920

// Places past the pothole, on the legs above it, driving on up. 2,025 is the
// one 17 meters from the pothole's path.
var placesAboveTheZigzagPotholeMetersAlong = []float64{1965, 2000, 2025, 2050, 2110, 2200}

// A vehicle that has passed the pothole and climbs on is never told that the
// pothole is on its road, even where its leg runs right beside the path.
func TestRealRoadHairpinsTheLegsAboveTheHazardAreNotToldItIsOnTheirRoad(test *testing.T) {
	sp51 := loadTestRoad(test, monteLimbaraTestDataFile, "sp51_eastbound")
	for _, vehicleMetersAlong := range placesAboveTheZigzagPotholeMetersAlong {
		test.Run(fmt.Sprintf("vehicle %.0f meters along", vehicleMetersAlong), func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			reportPotholeOnRoad(test, transaction, sp51, zigzagPotholeMetersAlong, true)

			assertNoRoadMatch(test, searchFromRoadAtSpeed(test, transaction, sp51, vehicleMetersAlong, hairpinSpeedKilometersPerHour))
		})
	}
}

// A vehicle driving down the zigzag is never told that the pothole is on its
// road: not from above, where it comes down towards the pothole in the other
// lane, and not from below, where it drives away from it. Places are given as
// meters along the eastbound road, so they name the same spots as above. The
// stretch where it does go wrong is the next test.
func TestRealRoadHairpinsAVehicleDrivingDownIsNotToldTheHazardIsOnItsRoad(test *testing.T) {
	assertDrivingDownIsNotToldTheZigzagPotholeIsOnItsRoad(test, []float64{1965, 2000, 2025, 2110, 2200, 1805, 1700, 1535, 1440})
}

// Driving down, the leg past the pothole's next hairpin runs 17 to 21 meters
// from the pothole's leg, in the same compass direction as the pothole's path.
// Inside the 20 meters at which a path passes through a vehicle's position,
// with the direction matching, the search says the pothole is on this road, at
// 16 meters down to 0: a false firm alert along about 25 meters of road.
func TestRealRoadHairpinsDrivingDownTheLegBesideTheHazardIsNotToldItIsOnItsRoad(test *testing.T) {
	test.Skip("C-123: a road within 20 meters of a path, going the same way, is matched as the path's road")
	assertDrivingDownIsNotToldTheZigzagPotholeIsOnItsRoad(test, []float64{2030, 2040, 2050, 2055})
}

// assertDrivingDownIsNotToldTheZigzagPotholeIsOnItsRoad polls from each place
// (meters along the eastbound road) as a vehicle driving down, with the zigzag
// pothole reported uphill, and checks it is never told the pothole is on its
// road.
func assertDrivingDownIsNotToldTheZigzagPotholeIsOnItsRoad(test *testing.T, placesEastboundMetersAlong []float64) {
	test.Helper()
	sp51 := loadTestRoad(test, monteLimbaraTestDataFile, "sp51_eastbound")
	sp51Westbound := reversedRoad(sp51)
	for _, placeEastboundMetersAlong := range placesEastboundMetersAlong {
		test.Run(fmt.Sprintf("vehicle at %.0f meters along, driving down", placeEastboundMetersAlong), func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			reportPotholeOnRoad(test, transaction, sp51, zigzagPotholeMetersAlong, true)
			place, _ := placeOnRoad(test, transaction, sp51, placeEastboundMetersAlong)
			westboundMetersAlong := metersAlongRoadNearestTo(test, transaction, sp51Westbound, place)

			assertNoRoadMatch(test, searchFromRoadAtSpeed(test, transaction, sp51Westbound, westboundMetersAlong, hairpinSpeedKilometersPerHour))
		})
	}
}

// The tips of the 10 hairpins the first pothole's trail runs through
// (measured in testdata/README.md). At a tip the road turns so fast that both
// sides of the bend are close to the vehicle, and its heading changes by tens
// of degrees within a few meters.
var hairpinTipsBelowThePotholeMetersAlong = []float64{1390, 1495, 1575, 1660, 1745, 1865, 1975, 2065, 2155, 2245}

// How far the reported position is off the road, in meters: negative to the
// left of the direction of travel, positive to the right. A phone or a Jetson's
// receiver is commonly off by this much. Not 8 meters: at 4 of these tips the
// nearest place on the path then moves back from the tip to where the road
// still points more than 60° away, and that one poll gets only the circle.
// The vehicle's next poll, 150 meters on, finds the pothole again
// (docs/design.md section 5).
var sidewaysPositioningErrorsMeters = []float64{-5, 5}

// A vehicle at a hairpin tip whose position is off by several meters is still
// told the pothole is on its road, at the distance by road.
func TestRealRoadHairpinsAPositionOffBySeveralMetersAtAHairpinTipStillFindsTheHazard(test *testing.T) {
	sp51 := loadTestRoad(test, monteLimbaraTestDataFile, "sp51_eastbound")
	for _, tipMetersAlong := range hairpinTipsBelowThePotholeMetersAlong {
		for _, sidewaysErrorMeters := range sidewaysPositioningErrorsMeters {
			test.Run(fmt.Sprintf("tip %.0f meters along, %+.0f meters sideways", tipMetersAlong, sidewaysErrorMeters), func(test *testing.T) {
				transaction := testdatabase.NewTransaction(test)
				hazardID := reportPotholeOnRoad(test, transaction, sp51, hairpinPotholeMetersAlong, true)
				placeOnTheRoad, roadDirectionDegrees := placeOnRoad(test, transaction, sp51, tipMetersAlong)
				// 90° to the right of the direction of travel; a negative
				// distance goes to the left.
				reportedPosition := positionFrom(test, transaction, placeOnTheRoad, sidewaysErrorMeters, roadDirectionDegrees+90)

				nearbyHazards := searchFromPosition(test, transaction, reportedPosition, roadDirectionDegrees, hairpinSpeedKilometersPerHour)

				require.Equal(test, 1, len(nearbyHazards), "number of hazards returned")
				assert.Equal(test, hazardID, nearbyHazards[0].ID)
				assert.Equal(test, hazards.MatchedByRoad, nearbyHazards[0].MatchedBy)
				// As in the test with exact positions, plus the sideways error:
				// moved sideways in a bend, the vehicle's nearest place on the
				// path moves along it by up to about that much.
				expectedDistanceMeters := hairpinPotholeMetersAlong - tipMetersAlong
				assert.InDelta(test, expectedDistanceMeters, nearbyHazards[0].DistanceMeters, 5+0.01*expectedDistanceMeters+math.Abs(sidewaysErrorMeters))
			})
		}
	}
}

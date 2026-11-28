package hazards_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/AbdurDRahman/RetroAdas/adas-cloud/database/testdatabase"
	"github.com/AbdurDRahman/RetroAdas/adas-cloud/internal/hazards"
)

// Tests on the SS131 across the Campidano plain (testdata/README.md): a
// straight, flat dual carriageway, with a service road beside it. Here no
// bend separates the roads; only the distance between them and the direction
// they run do.

// campidanoPotholeMetersAlong is where the pothole of these tests lies on the
// southbound carriageway. The kilometer of trail before it runs beside both
// kinds of service road stretch: 14 to 19 meters from the carriageway (from
// about 2,620 to 3,220 meters along), then 22 to 27 meters (from about 3,320
// to 3,520).
const campidanoPotholeMetersAlong = 3600

// A vehicle on the pothole's own carriageway is told it is on its road, at
// the distance by road, from all along the trail.
func TestRealRoadParallelAHazardOnTheCarriagewayIsFoundAlongIt(test *testing.T) {
	southbound := loadTestRoad(test, campidanoTestDataFile, "ss131_southbound")
	for _, vehicleMetersAlong := range []float64{2700, 3000, 3300, 3500} {
		test.Run(fmt.Sprintf("vehicle %.0f meters along", vehicleMetersAlong), func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			hazardID := reportPotholeOnRoad(test, transaction, southbound, campidanoPotholeMetersAlong, true)

			nearbyHazards := searchFromRoad(test, transaction, southbound, vehicleMetersAlong)

			require.Equal(test, 1, len(nearbyHazards), "number of hazards returned")
			assert.Equal(test, hazardID, nearbyHazards[0].ID)
			assert.Equal(test, hazards.MatchedByRoad, nearbyHazards[0].MatchedBy)
			// 5 meters for locating the vehicle on a trail with a point every
			// 25 meters; the road is straight, so nothing more.
			assert.InDelta(test, campidanoPotholeMetersAlong-vehicleMetersAlong, nearbyHazards[0].DistanceMeters, 5)
		})
	}
}

// The northbound carriageway runs 8 to 9 meters from the pothole's path, well
// inside the 20 meters at which a path passes through a vehicle's position,
// and closer than the M-2's 13 to 25. Only the direction rule keeps it out:
// the pothole is not on the northbound carriageway, and its lane is not the
// one a northbound vehicle drives over.
func TestRealRoadParallelTheOppositeCarriagewayIsNotToldAboutTheHazard(test *testing.T) {
	southbound := loadTestRoad(test, campidanoTestDataFile, "ss131_southbound")
	northbound := loadTestRoad(test, campidanoTestDataFile, "ss131_northbound")

	// Places beside the path, and one beyond the pothole (4,000 meters along
	// the southbound side), driving towards it.
	for _, southboundMetersAlong := range []float64{2700, 3100, 3500, 4000} {
		test.Run(fmt.Sprintf("beside southbound %.0f meters along", southboundMetersAlong), func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			reportPotholeOnRoad(test, transaction, southbound, campidanoPotholeMetersAlong, true)
			placeOnSouthbound, _ := placeOnRoad(test, transaction, southbound, southboundMetersAlong)
			northboundMetersAlong := metersAlongRoadNearestTo(test, transaction, northbound, placeOnSouthbound)

			assert.Empty(test, searchFromRoad(test, transaction, northbound, northboundMetersAlong))
		})
	}
}

// serviceRoadSpeedKilometersPerHour is how fast the vehicles on the service
// road drive: a realistic speed for a two-way road beside a main road. It only
// changes how far ahead the straight-ahead circle reaches.
const serviceRoadSpeedKilometersPerHour = 70

// Where the service road runs 22 to 27 meters from the pothole's path, a
// vehicle on it is outside the 20 meters at which a path passes through its
// position, and is never told the pothole is on its road. It may still be
// told about it by the straight-ahead circle, which is not a claim about
// which road the pothole is on.
func TestRealRoadParallelTheServiceRoadOutsideTheReachIsNotToldTheHazardIsOnItsRoad(test *testing.T) {
	assertServiceRoadIsNotToldTheHazardIsOnItsRoad(test, []float64{3350, 3425, 3525})
}

// Where the service road runs 14 to 19 meters from the pothole's path, going
// the same way, a vehicle on it is inside the 20 meters, the direction
// matches, and the search says the pothole is on its road: a false firm alert,
// the same limit as on the SP51's zigzag.
func TestRealRoadParallelTheServiceRoadInsideTheReachIsNotToldTheHazardIsOnItsRoad(test *testing.T) {
	test.Skip("C-123: a road within 20 meters of a path, going the same way, is matched as the path's road")
	assertServiceRoadIsNotToldTheHazardIsOnItsRoad(test, []float64{2700, 2900, 3100})
}

// assertServiceRoadIsNotToldTheHazardIsOnItsRoad polls from the service road,
// at its nearest place to each place on the southbound carriageway, driving
// the same way, with the pothole reported on the carriageway, and checks the
// vehicle is never told the pothole is on its road.
func assertServiceRoadIsNotToldTheHazardIsOnItsRoad(test *testing.T, besideSouthboundMetersAlong []float64) {
	test.Helper()
	southbound := loadTestRoad(test, campidanoTestDataFile, "ss131_southbound")
	serviceRoad := loadTestRoad(test, campidanoTestDataFile, "service_road_southbound")
	for _, southboundMetersAlong := range besideSouthboundMetersAlong {
		test.Run(fmt.Sprintf("beside southbound %.0f meters along", southboundMetersAlong), func(test *testing.T) {
			transaction := testdatabase.NewTransaction(test)
			reportPotholeOnRoad(test, transaction, southbound, campidanoPotholeMetersAlong, true)
			placeOnSouthbound, _ := placeOnRoad(test, transaction, southbound, southboundMetersAlong)
			serviceRoadMetersAlong := metersAlongRoadNearestTo(test, transaction, serviceRoad, placeOnSouthbound)

			assertNoRoadMatch(test, searchFromRoadAtSpeed(test, transaction, serviceRoad, serviceRoadMetersAlong, serviceRoadSpeedKilometersPerHour))
		})
	}
}

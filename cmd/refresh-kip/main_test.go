package main

import "testing"

func TestNormalizeKeepsPassengerCommuterJourneysOnly(t *testing.T) {
	stations := []kipStation{{ID: "MRI", Name: "MANGGARAI", Active: "Y", Group: 0}, {ID: "BKS", Name: "BEKASI", Active: "Y", Group: 0}}
	records := map[string][]kipRecord{
		"MRI": {
			{TrainID: "100", Name: "COMMUTER LINE BOGOR", RouteName: "BOGOR-JAKARTA KOTA", StationID: "MRI", Departure: "07:00:00", Arrival: "06:59:00"},
			{TrainID: "200", Name: "KA JARAK JAUH (TIDAK ANGKUT PENUMPANG)", RouteName: "GAMBIR-BEKASI", StationID: "MRI", Departure: "07:05:00", Arrival: "07:05:00"},
		},
		"BKS": {
			{TrainID: "100", Name: "COMMUTER LINE BOGOR", RouteName: "BOGOR-JAKARTA KOTA", StationID: "BKS", Departure: "07:30:00", Arrival: "07:29:00"},
		},
	}

	trains := normalize(stations, records)
	if len(trains) != 1 || trains[0].Number != "100" || len(trains[0].Stops) != 2 {
		t.Fatalf("normalized trains = %#v", trains)
	}
}

func TestFilterStationsSelectsActiveJabodetabekGroups(t *testing.T) {
	stations := []kipStation{
		{ID: "MRI", Active: "Y", Group: 0},
		{ID: "RKS", Active: "Y", Group: 1},
		{ID: "BD", Active: "Y", Group: 2},
		{ID: "OLD", Active: "N", Group: 0},
	}

	filtered := filterStations(stations)
	if len(filtered) != 2 || filtered[0].ID != "MRI" || filtered[1].ID != "RKS" {
		t.Fatalf("filtered stations = %#v", filtered)
	}
}

package processor

import (
	"math"
)

type Location struct {
	Latitude  float64
	Longitude float64
}

// https://community.fabric.microsoft.com/t5/Desktop/How-to-calculate-lat-long-distance/td-p/1488227#:~:text=You%20need%20Latitude%20and%20Longitude,is%20Earth%20radius%20in%20km.)
func (l Location) Distance(l2 Location) float64 {
	factor := 1 / (math.Pi / 180.0)
	// Floating point rounding can put the cosine just outside [-1, 1]
	// for identical coordinates.
	cosine := math.Sin(l.Latitude/factor)*math.Sin(l2.Latitude/factor) + math.Cos(l.Latitude/factor)*math.Cos(l2.Latitude/factor)*math.Cos((l2.Longitude-l.Longitude)/factor)
	return math.Acos(max(-1, min(1, cosine))) * 6371
}

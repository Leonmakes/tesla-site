package siteui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Leonmakes/tesla-site/internal/vehicle"
)

func StateLabel(state string) string {
	switch state {
	case "parked":
		return "停车"
	case "charging":
		return "充电"
	case "driving":
		return "行驶"
	default:
		return "状态未知"
	}
}

func trackBounds(segments [][]vehicle.TrackPoint) string {
	var minX, minY, maxX, maxY int
	first := true
	for _, s := range segments {
		for _, p := range s {
			if first {
				minX, minY, maxX, maxY = p.X, p.Y, p.X, p.Y
				first = false
			}
			minX = min(minX, p.X)
			maxX = max(maxX, p.X)
			minY = min(minY, p.Y)
			maxY = max(maxY, p.Y)
		}
	}
	const pad = 12
	return fmt.Sprintf("%d %d %d %d", minX-pad, minY-pad, maxX-minX+2*pad, maxY-minY+2*pad)
}
func segmentPoints(segment []vehicle.TrackPoint) string {
	var b strings.Builder
	for i, p := range segment {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strconv.Itoa(p.X))
		b.WriteByte(',')
		b.WriteString(strconv.Itoa(p.Y))
	}
	return b.String()
}

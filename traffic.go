package main

import (
	"fmt"
	"math"
	"time"

	"zvpn/internal/tunnel"
)

type trafficReading struct{ down, up uint64 }

type trafficSession struct {
	stats          tunnel.Stats
	total          trafficReading
	perSecond      trafficReading
	showsSidebar   bool
	showsAllRoutes bool
	copiedText     string
	copiedAt       time.Time
}

func (s *trafficSession) record(total trafficReading) {
	s.perSecond = trafficReading{down: total.down - s.total.down, up: total.up - s.total.up}
	s.total = total
}

func rateLevel(bytesPerSecond uint64) float32 {
	if bytesPerSecond == 0 {
		return 0
	}
	return float32(min(1, max(0.04, math.Log10(float64(bytesPerSecond)/100)/6)))
}

func rateText(bytesPerSecond uint64) string {
	if bytesPerSecond == 0 {
		return "此刻空闲"
	}
	return amountText(bytesPerSecond) + "/s"
}

func activityText(perSecond trafficReading) string {
	switch total := perSecond.down + perSecond.up; {
	case total == 0:
		return "通道已就绪 · 静默待机"
	case total < 1<<20:
		return "低速内网通信中"
	default:
		return "高吞吐传输中"
	}
}

func amountText(bytes uint64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value, index := float64(bytes), 0
	for value >= 1024 && index < len(units)-1 {
		value /= 1024
		index++
	}
	decimals := 2
	switch {
	case index == 0 || value >= 100:
		decimals = 0
	case value >= 10:
		decimals = 1
	}
	return fmt.Sprintf("%.*f %s", decimals, value, units[index])
}

func elapsedText(since time.Time) string {
	seconds := int(time.Since(since).Seconds())
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}
